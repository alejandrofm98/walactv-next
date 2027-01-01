import { Component, DestroyRef, ElementRef, HostListener, Injector, Input, afterNextRender, computed, effect, inject, signal, viewChild } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import type { CatalogCardStatus, CatalogItem } from '../../models';
import type { LibraryComponent } from './library.component';
import { LibraryLiveGuideComponent } from './library-live-guide.component';

const LIVE_QUALITY_TOKEN = '(?:8k|4k|uhd|fhd|full\\s*hd|hd|sd|raw|ᴿᴬᵂ|2160[pi]?|1080[pi]?|720p?|576[pi]?|480p?)';

type CardMenuMode = 'pointer' | 'sheet';
type CardMenuAnchor = { x: number; y: number } | { top: number; right: number; bottom: number; left: number };
type CardActionErrorSource =
  | { type: 'library'; contentKey: string }
  | { type: 'series-follow'; item: CatalogItem }
  | { type: 'series-watch'; item: CatalogItem };
const MENU_VIEWPORT_MARGIN = 12;
const MENU_ESTIMATED_WIDTH = 304;
const MENU_ESTIMATED_HEIGHT = 396;

/** Quita marcas habituales del proveedor sin tocar el título original de búsqueda. */
function cleanLiveChannelTitle(raw: string): string {
  const original = raw.trim();
  if (!original) return 'Canal sin nombre';
  let value = original
    .replace(/^\s*AV\s*[:\-]\s*/i, '')
    .replace(/\s+/g, ' ')
    .trim();
  const trailing = new RegExp(`(?:\\s*[\\-–—|:(\\[]?\\s*${LIVE_QUALITY_TOKEN}\\s*[\\)\\]]?)+\\s*$`, 'i');
  const cleaned = value.replace(trailing, '').replace(/\s*[-–—|]\s*$/, '').replace(/\s+/g, ' ').trim();
  return cleaned || original;
}

@Component({
  selector: 'wtv-library-catalog',
  standalone: true,
  imports: [FormsModule, RouterLink, LibraryLiveGuideComponent],
  templateUrl: './library-catalog.component.html',
  styleUrl: './library-catalog.component.css',
})
export class LibraryCatalogComponent {
  @Input({ required: true }) host!: LibraryComponent;
  readonly filtersOpen = signal(false);
  readonly menuItem = signal<CatalogItem | null>(null);
  readonly menuMode = signal<CardMenuMode | null>(null);
  readonly menuPosition = signal({ x: MENU_VIEWPORT_MARGIN, y: MENU_VIEWPORT_MARGIN });
  readonly actionErrorSource = signal<CardActionErrorSource | null>(null);
  readonly actionError = computed(() => {
    const source = this.actionErrorSource();
    if (!source) return '';
    if (source.type === 'library') return this.host.libraryActionError(source.contentKey);
    if (source.type === 'series-follow') return this.host.seriesFollowActionError(source.item);
    return this.host.seriesWatchError(source.item);
  });
  readonly cardStatuses = computed(() => {
    const statuses = new Map<string, CatalogCardStatus>();
    for (const item of this.host.visibleCatalogItems()) {
      const status = this.host.catalogCardStatus(item);
      if (status) statuses.set(this.cardStatusKey(item), status);
    }
    return statuses;
  });
  private readonly sentinel = viewChild<ElementRef<HTMLElement>>('catalogSentinel');
  private readonly hostElement: ElementRef<HTMLElement> = inject(ElementRef);
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  private menuTrigger: HTMLElement | null = null;
  private menuAnchor: CardMenuAnchor | null = null;
  private menuResizeObserver?: ResizeObserver;
  private previousBodyOverflow: string | null = null;
  private menuContextKey = '';

  liveTitle(item: CatalogItem): string {
    return cleanLiveChannelTitle(this.host.displayTitle(item.title, item.kind));
  }

  liveMonogram(item: CatalogItem): string {
    const title = this.liveTitle(item).trim();
    const firstToken = title.split(/\s+/)[0] || '';
    if (/^\d{1,4}\/\d{1,2}$/.test(firstToken)) return firstToken;
    const parts = title.replace(/[^\p{L}\p{N}+]/gu, ' ').trim().split(/\s+/).filter(Boolean);
    if (!parts.length) return 'TV';
    if (parts.length > 1) return `${Array.from(parts[0])[0]}${Array.from(parts[1])[0]}`.toUpperCase();
    return Array.from(parts[0]).slice(0, 3).join('').toUpperCase();
  }

  liveOnAirCount(): number {
    let count = 0;
    for (const item of this.host.visibleCatalogItems()) {
      if (item.kind !== 'live') continue;
      const guide = this.host.liveGuideFor(item);
      if (guide && this.host.liveGuideCurrent(guide)) count++;
    }
    return count;
  }

  constructor() {
    this.destroyRef.onDestroy(() => {
      this.menuResizeObserver?.disconnect();
      this.unlockBodyScroll();
    });
    effect(onCleanup => {
      const sentinel = this.sentinel()?.nativeElement;
      if (!sentinel || typeof IntersectionObserver === 'undefined') return;
      const host = this.host;
      if (!host) return;
      // Track list state so the observer re-checks the sentinel after every
      // appended page, retry or filter change while keeping the scroll position.
      host.section();
      host.liveView();
      host.busy();
      host.items();
      host.page();
      host.loadingMore();
      host.loadMoreError();
      host.hasNextCatalogPage();
      const observer = new IntersectionObserver(entries => {
        if (!entries.some(entry => entry.isIntersecting)) return;
        if (host.busy() || host.loadingMore() || host.loadMoreError() || !host.hasNextCatalogPage()) return;
        host.loadMoreCatalog();
      }, { rootMargin: '600px 0px' });
      observer.observe(sentinel);
      onCleanup(() => observer.disconnect());
    });
    effect(() => {
      if (!this.host) return;
      const contextKey = `${this.host.section()}:${this.host.source()?.id || ''}`;
      if (this.menuItem() && this.menuContextKey && this.menuContextKey !== contextKey) this.closeMenu(false);
      this.menuContextKey = contextKey;
    });
  }

  isMenuOpen(item: CatalogItem): boolean {
    const current = this.menuItem();
    return !!current && current.kind === item.kind && current.id === item.id;
  }

  cardStatus(item: CatalogItem): CatalogCardStatus | null {
    return this.cardStatuses().get(this.cardStatusKey(item)) || null;
  }

  private cardStatusKey(item: CatalogItem): string {
    return `${item.kind}:${item.id}:${item.categoryId}`;
  }

  openCardMenu(event: MouseEvent, item: CatalogItem): void {
    event.preventDefault();
    event.stopPropagation();
    if (this.isMenuOpen(item)) {
      this.closeMenu(true);
      return;
    }
    const trigger = event.currentTarget as HTMLElement | null;
    this.menuTrigger = trigger;
    if (this.isSheetViewport()) {
      this.openMenu(item, 'sheet', null);
      return;
    }
    const rect = trigger?.getBoundingClientRect();
    this.openMenu(item, 'pointer', rect && rect.width > 0 && rect.height > 0
      ? { top: rect.top, right: rect.right, bottom: rect.bottom, left: rect.left }
      : { x: window.innerWidth - MENU_VIEWPORT_MARGIN, y: MENU_VIEWPORT_MARGIN });
  }

  openCardContextMenu(event: MouseEvent, item: CatalogItem): void {
    event.preventDefault();
    event.stopPropagation();
    const card = event.currentTarget as HTMLElement | null;
    this.menuTrigger = card?.querySelector<HTMLElement>('.media-card-more') ?? card;
    if (this.isSheetViewport()) {
      this.openMenu(item, 'sheet', null);
      return;
    }
    this.openMenu(item, 'pointer', { x: event.clientX, y: event.clientY });
  }

  triggerDetails(event: MouseEvent, item: CatalogItem): void {
    event.preventDefault();
    event.stopPropagation();
    this.closeMenu(false);
    void this.host.openCatalogDetail(item);
  }

  triggerFavorite(event: MouseEvent, item: CatalogItem): void {
    event.preventDefault();
    event.stopPropagation();
    const trigger = this.menuTrigger;
    this.closeMenu(false);
    if (item.kind === 'series') {
      this.actionErrorSource.set({ type: 'series-follow', item });
      this.host.toggleSeriesFollow(item);
    } else {
      this.host.toggleFavorite(item);
    }
    if (trigger?.isConnected) trigger.focus({ preventScroll: true });
  }

  triggerWatched(event: MouseEvent, item: CatalogItem): void {
    if (item.kind !== 'movie' || !item.contentKey) return;
    event.preventDefault();
    event.stopPropagation();
    const contentKey = item.contentKey;
    const state = this.host.libraryStateFor(contentKey);
    const action = state?.watched ? 'unwatched' : 'watched';
    const trigger = this.menuTrigger;
    this.actionErrorSource.set({ type: 'library', contentKey });
    this.closeMenu(false);
    this.host.requestLibraryAction(event, contentKey, this.host.displayTitle(item.title, item.kind), action, trigger);
    if (action === 'watched' && trigger?.isConnected) trigger.focus({ preventScroll: true });
  }

  triggerSeriesWatched(event: MouseEvent, item: CatalogItem): void {
    if (item.kind !== 'series') return;
    event.preventDefault();
    event.stopPropagation();
    const trigger = this.menuTrigger;
    this.actionErrorSource.set({ type: 'series-watch', item });
    this.closeMenu(false);
    void this.host.markSeriesWatchedFromCatalog(item);
    if (trigger?.isConnected) trigger.focus({ preventScroll: true });
  }

  retryLibraryState(event: MouseEvent, item: CatalogItem): void {
    event.preventDefault();
    event.stopPropagation();
    if (!item.contentKey) return;
    this.host.loadLibraryItemState(item.contentKey, true);
    try {
      afterNextRender(() => this.focusMenu(), { injector: this.injector });
    } catch { /* The menu closed before the retry finished rendering. */ }
  }

  dismissActionError(): void {
    this.actionErrorSource.set(null);
  }

  closeMenu(restoreFocus = false): void {
    const trigger = this.menuTrigger;
    const wasOpen = !!this.menuItem();
    this.menuResizeObserver?.disconnect();
    this.menuResizeObserver = undefined;
    this.menuItem.set(null);
    this.menuMode.set(null);
    this.menuAnchor = null;
    this.unlockBodyScroll();
    if (!restoreFocus) this.menuTrigger = null;
    if (!wasOpen || !restoreFocus) return;
    const restore = () => {
      if (trigger?.isConnected && !(trigger instanceof HTMLButtonElement && trigger.disabled)) {
        trigger.focus({ preventScroll: true });
      }
    };
    restore();
    try { afterNextRender(restore, { injector: this.injector }); } catch { /* The view was replaced before the hook registered. */ }
  }

  @HostListener('document:click', ['$event'])
  onDocumentClick(event: MouseEvent): void {
    if (!this.menuItem()) return;
    const target = event.target as Node | null;
    if (target && this.menuElement()?.contains(target)) return;
    if (target && this.menuTrigger?.contains(target)) return;
    this.closeMenu(true);
  }

  @HostListener('document:keydown', ['$event'])
  onDocumentKeydown(event: KeyboardEvent): void {
    if (!this.menuItem()) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      this.closeMenu(true);
      return;
    }
    const menu = this.menuElement();
    if (!menu) return;
    if (event.key === 'Tab') {
      event.preventDefault();
      event.stopPropagation();
      const controls = this.menuControls(menu);
      if (!controls.length) { menu.focus({ preventScroll: true }); return; }
      const current = controls.indexOf(document.activeElement as HTMLElement);
      const next = event.shiftKey
        ? (current <= 0 ? controls.length - 1 : current - 1)
        : (current < 0 || current >= controls.length - 1 ? 0 : current + 1);
      controls[next].focus();
      return;
    }
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return;
    const controls = this.menuControls(menu);
    if (!controls.length) return;
    event.preventDefault();
    event.stopPropagation();
    const current = controls.indexOf(document.activeElement as HTMLElement);
    let next = 0;
    if (event.key === 'End') next = controls.length - 1;
    else if (event.key === 'ArrowDown') next = current < 0 || current >= controls.length - 1 ? 0 : current + 1;
    else if (event.key === 'ArrowUp') next = current <= 0 ? controls.length - 1 : current - 1;
    controls[next].focus();
  }

  @HostListener('window:resize')
  onWindowResize(): void {
    if (this.menuItem()) this.closeMenu(false);
  }

  @HostListener('window:scroll')
  onWindowScroll(): void {
    if (this.menuItem() && this.menuMode() === 'pointer') this.closeMenu(false);
  }

  private openMenu(item: CatalogItem, mode: CardMenuMode, anchor: CardMenuAnchor | null): void {
    this.actionErrorSource.set(null);
    this.host.notice.set('');
    this.menuAnchor = anchor;
    this.menuItem.set(item);
    this.menuMode.set(mode);
    if (mode === 'sheet') this.lockBodyScroll();
    else this.unlockBodyScroll();
    if (mode === 'pointer' && anchor) this.menuPosition.set(this.clampMenuPosition(anchor, MENU_ESTIMATED_WIDTH, MENU_ESTIMATED_HEIGHT));
    if (item.kind === 'movie' && item.contentKey) this.host.loadLibraryItemState(item.contentKey);
    try {
      afterNextRender(() => {
        if (!this.menuItem()) return;
        if (this.menuMode() === 'pointer' && this.menuAnchor) {
          this.positionPointerMenu();
          this.observeMenuResize();
        }
        this.focusMenu();
      }, { injector: this.injector });
    } catch {
      this.focusMenu();
    }
  }

  private observeMenuResize(): void {
    this.menuResizeObserver?.disconnect();
    const menu = this.menuElement();
    if (!menu || typeof ResizeObserver === 'undefined') return;
    this.menuResizeObserver = new ResizeObserver(() => {
      if (!this.menuItem() || this.menuMode() !== 'pointer' || !this.menuAnchor) return;
      this.positionPointerMenu();
    });
    this.menuResizeObserver.observe(menu);
  }

  private positionPointerMenu(): void {
    const menu = this.menuElement();
    if (!menu || !this.menuAnchor) return;
    const rect = menu.getBoundingClientRect();
    this.menuPosition.set(this.clampMenuPosition(this.menuAnchor, rect.width || MENU_ESTIMATED_WIDTH, rect.height || MENU_ESTIMATED_HEIGHT));
  }

  private clampMenuPosition(anchor: CardMenuAnchor, width: number, height: number): { x: number; y: number } {
    const viewportWidth = window.innerWidth;
    const viewportHeight = window.innerHeight;
    let x = 'x' in anchor ? anchor.x : anchor.right - width;
    let y = 'y' in anchor ? anchor.y : anchor.bottom + 8;
    if (!('y' in anchor) && y + height > viewportHeight - MENU_VIEWPORT_MARGIN) y = anchor.top - height - 8;
    x = Math.min(x, viewportWidth - width - MENU_VIEWPORT_MARGIN);
    y = Math.min(y, viewportHeight - height - MENU_VIEWPORT_MARGIN);
    return {
      x: Math.round(Math.max(MENU_VIEWPORT_MARGIN, x)),
      y: Math.round(Math.max(MENU_VIEWPORT_MARGIN, y)),
    };
  }

  private isSheetViewport(): boolean {
    return typeof window !== 'undefined' && window.matchMedia('(max-width: 760px)').matches;
  }

  private menuElement(): HTMLElement | null {
    return this.hostElement.nativeElement.querySelector<HTMLElement>('.progress-menu');
  }

  private menuControls(menu: HTMLElement): HTMLElement[] {
    return Array.from(menu.querySelectorAll<HTMLElement>('button:not([disabled]), [href], [tabindex]:not([tabindex="-1"])'))
      .filter(control => control.getClientRects().length > 0);
  }

  private focusMenu(): void {
    this.menuElement()?.focus({ preventScroll: true });
  }

  private lockBodyScroll(): void {
    if (this.previousBodyOverflow !== null) return;
    this.previousBodyOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
  }

  private unlockBodyScroll(): void {
    if (this.previousBodyOverflow === null) return;
    document.body.style.overflow = this.previousBodyOverflow;
    this.previousBodyOverflow = null;
  }
}
