import { Component, DestroyRef, ElementRef, HostListener, Injector, Input, afterNextRender, computed, effect, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { HomeSportsComponent } from './home-sports.component';
import type { CatalogItem, HomeRowPreference, LibraryItemAction, Progress } from '../../models';
import type { LibraryComponent } from './library.component';

interface EditRow { id: string; title: string; visible: boolean; locked: boolean; }
interface MoodChoice { id: string; label: string; note: string; genres: string[]; }

type ProgressMenuMode = 'pointer' | 'sheet';
type ProgressMenuAnchor = { x: number; y: number } | { top: number; right: number; bottom: number; left: number };
const MENU_VIEWPORT_MARGIN = 12;
const MENU_ESTIMATED_WIDTH = 304;
const MENU_ESTIMATED_HEIGHT = 396;

@Component({
  selector: 'wtv-library-home',
  standalone: true,
  imports: [FormsModule, RouterLink, HomeSportsComponent],
  templateUrl: './library-home.component.html',
  styleUrl: './library-home.component.css',
})
export class LibraryHomeComponent {
  @Input({ required: true }) host!: LibraryComponent;

  readonly menuEntry = signal<Progress | null>(null);
  readonly menuMode = signal<ProgressMenuMode | null>(null);
  readonly menuPosition = signal({ x: MENU_VIEWPORT_MARGIN, y: MENU_VIEWPORT_MARGIN });
  readonly actionErrorKey = signal('');
  readonly editOpen = signal(false);
  readonly editDraft = signal<EditRow[]>([]);
  readonly feedbackItem = signal<CatalogItem | null>(null);
  readonly moodOpen = signal(false);
  readonly moodChoice = signal('familia');
  readonly featuredPaused = signal(true);
  readonly featuredHovered = signal(false);
  private static readonly featuredRotationMs = 9000;
  readonly moods: MoodChoice[] = [
    { id: 'ligero', label: 'Algo ligero', note: 'Comedia o romance para desconectar', genres: ['comedia', 'romance', 'comedy'] },
    { id: 'intenso', label: 'Algo intenso', note: 'Drama o thriller que te deje pensando', genres: ['drama', 'thriller', 'suspense', 'ciencia ficción', 'science fiction', 'crimen'] },
    { id: 'familia', label: 'En familia', note: 'Para ver acompañado, sin sustos', genres: ['familia', 'family', 'animación', 'aventura', 'adventure'] },
    { id: 'poco', label: 'Tengo poco tiempo', note: 'Un episodio o una película que empieza pronto', genres: [] },
    { id: 'nostalgia', label: 'Con nostalgia', note: 'Clásicos y títulos que dejaste pasar', genres: ['drama', 'música', 'history', 'historia', 'western'] },
  ];

  readonly displayedRows = computed(() => {
    const prefs = this.host.homeRowPrefs();
    const order = new Map(prefs.map((row, index) => [row.id, index]));
    const visibility = new Map(prefs.map(row => [row.id, row.visible]));
    return this.host.homeVisibleRecommendations()
      .filter(row => visibility.get(row.id) !== false)
      .map(row => ({ ...row, items: row.items.filter(item => !item.contentKey || !this.host.isContentDismissed(item.contentKey)) }))
      .filter(row => row.items.length > 0)
      .sort((a, b) => (order.get(a.id) ?? 1000) - (order.get(b.id) ?? 1000));
  });
  readonly moodResults = computed<CatalogItem[]>(() => {
    const choice = this.moods.find(mood => mood.id === this.moodChoice()) || this.moods[2];
    const items = new Map<string, CatalogItem>();
    for (const row of this.host.homeVisibleRecommendations()) {
      for (const item of row.items) {
        if (!item.contentKey || this.host.isContentDismissed(item.contentKey)) continue;
        const key = item.kind + ':' + item.id;
        if (!items.has(key)) items.set(key, item);
      }
    }
    const all = [...items.values()];
    if (!choice.genres.length) return all.slice(0, 8);
    const matched = all.filter(item => {
      const genres = (item.genres || []).map(genre => String(genre).toLowerCase());
      const title = (item.title || '').toLowerCase();
      return genres.some(genre => choice.genres.some(wanted => genre.includes(wanted))) || choice.genres.some(wanted => title.includes(wanted));
    });
    return (matched.length ? matched : all).slice(0, 8);
  });

  private readonly hostElement: ElementRef<HTMLElement> = inject(ElementRef);
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  private menuTrigger: HTMLElement | null = null;
  private menuAnchor: ProgressMenuAnchor | null = null;
  private menuResizeObserver?: ResizeObserver;
  private previousBodyOverflow: string | null = null;

  constructor() {
    this.destroyRef.onDestroy(() => { this.menuResizeObserver?.disconnect(); this.unlockBodyScroll(); });
    effect(onCleanup => {
      if (!this.host) return;
      const poolSize = this.host.homeFeaturedPool().length;
      const activeIndex = this.host.homeFeaturedActiveIndex();
      const paused = this.featuredPaused() || this.featuredHovered() || this.host.homeLoading() || this.menuEntry() || this.editOpen() || this.moodOpen() || this.feedbackItem();
      if (poolSize < 2 || paused) return;
      const timer = setInterval(() => {
        if (typeof document !== 'undefined' && document.hidden) return;
        if (this.host.homeFeaturedActiveIndex() !== activeIndex) return;
        this.host.advanceHomeFeatured(1);
      }, LibraryHomeComponent.featuredRotationMs);
      onCleanup(() => clearInterval(timer));
    });
  }

  previousFeatured(): void { this.host.advanceHomeFeatured(-1); }
  nextFeatured(): void { this.host.advanceHomeFeatured(1); }
  selectFeatured(index: number): void { this.host.selectHomeFeatured(index); }
  toggleFeaturedPaused(): void { this.featuredPaused.update(value => !value); }
  onFeaturedMouseEnter(): void { this.featuredHovered.set(true); }
  onFeaturedMouseLeave(): void { this.featuredHovered.set(false); }
  onFeaturedFocusIn(event: FocusEvent): void {
    const target = event.target as HTMLElement | null;
    if (target?.matches?.(':focus-visible')) this.featuredHovered.set(true);
  }
  onFeaturedFocusOut(event: FocusEvent): void {
    const next = event.relatedTarget as Node | null;
    const current = event.currentTarget as HTMLElement | null;
    if (!next || !current?.contains(next)) this.featuredHovered.set(false);
  }

  setContentFeedbackAction(item: CatalogItem, action: 'like' | 'seen' | 'dismiss'): void {
    if (!item.contentKey) return;
    const current = this.host.feedbackFor(item.contentKey);
    if (action === 'like') void this.host.setContentFeedback(item.contentKey, { liked: !current.liked });
    if (action === 'seen') void this.host.setContentFeedback(item.contentKey, { seen: true });
    if (action === 'dismiss') void this.host.setContentFeedback(item.contentKey, { dismissed: true });
    this.feedbackItem.set(null);
  }
  openFeedback(event: Event, item: CatalogItem): void {
    event.preventDefault();
    event.stopPropagation();
    this.feedbackItem.set(item);
  }
  closeFeedback(): void { this.feedbackItem.set(null); }
  itemFeedback(item: CatalogItem) { return this.host.feedbackFor(item.contentKey); }
  isItemDismissed(item: CatalogItem): boolean { return !!item.contentKey && this.host.isContentDismissed(item.contentKey); }

  openCustomize(): void {
    const rows = this.host.homeRecommendations();
    const titles = new Map(rows.map(row => [row.id, row.title]));
    const current = this.host.homeRowPrefs();
    const visibility = new Map(current.map(row => [row.id, row.visible]));
    const order = new Map(current.map((row, index) => [row.id, index]));
    const ordered = [...rows].sort((a, b) => (order.get(a.id) ?? 1000) - (order.get(b.id) ?? 1000));
    const draft: EditRow[] = [{ id: 'continue', title: 'Seguir viendo', visible: true, locked: true }];
    for (const row of ordered) draft.push({ id: row.id, title: titles.get(row.id) || row.id, visible: visibility.get(row.id) !== false, locked: false });
    for (const pref of current) if (pref.id !== 'continue' && !draft.some(row => row.id === pref.id)) draft.push({ id: pref.id, title: pref.id, visible: pref.visible, locked: false });
    this.editDraft.set(draft);
    this.editOpen.set(true);
  }
  closeCustomize(): void { this.editOpen.set(false); }
  toggleEditRow(id: string): void {
    this.editDraft.update(rows => rows.map(row => row.id === id && !row.locked ? { ...row, visible: !row.visible } : row));
  }
  moveEditRow(id: string, delta: number): void {
    this.editDraft.update(rows => {
      const index = rows.findIndex(row => row.id === id);
      const target = index + delta;
      if (index <= 0 || target <= 0 || target >= rows.length || rows[index].locked) return rows;
      const copy = rows.slice();
      [copy[index], copy[target]] = [copy[target], copy[index]];
      return copy;
    });
  }
  async saveCustomize(): Promise<void> {
    const rows: HomeRowPreference[] = this.editDraft().map(row => ({ id: row.id, visible: row.visible }));
    const saved = await this.host.saveHomeRows(rows);
    if (saved) this.editOpen.set(false);
  }
  resetCustomize(): void {
    const rows = this.host.homeRecommendations();
    const draft: EditRow[] = [{ id: 'continue', title: 'Seguir viendo', visible: true, locked: true }];
    for (const row of rows) draft.push({ id: row.id, title: row.title, visible: true, locked: false });
    this.editDraft.set(draft);
  }

  openMood(): void { this.moodChoice.set('familia'); this.moodOpen.set(true); }
  closeMood(): void { this.moodOpen.set(false); }
  chooseMood(id: string): void { this.moodChoice.set(id); }
  moodLabel(id: string): string { return this.moods.find(mood => mood.id === id)?.label || ''; }
  moodNote(id: string): string { return this.moods.find(mood => mood.id === id)?.note || ''; }

  @HostListener('document:keydown.escape')
  onAuxiliaryEscape(): void {
    if (this.feedbackItem()) this.feedbackItem.set(null);
    else if (this.moodOpen()) this.moodOpen.set(false);
    else if (this.editOpen()) this.editOpen.set(false);
  }

  openContextMenu(event: MouseEvent, entry: Progress): void {
    event.preventDefault();
    event.stopPropagation();
    const card = event.currentTarget as HTMLElement | null;
    this.menuTrigger = card?.querySelector<HTMLElement>('.home-progress-item') ?? card;
    if (this.isSheetViewport()) {
      this.openMenu(entry, 'sheet', null);
      return;
    }
    this.openMenu(entry, 'pointer', { x: event.clientX, y: event.clientY });
  }

  openActionsMenu(event: MouseEvent, entry: Progress): void {
    event.preventDefault();
    event.stopPropagation();
    const trigger = event.currentTarget as HTMLElement | null;
    this.menuTrigger = trigger;
    if (this.isSheetViewport()) {
      this.openMenu(entry, 'sheet', null);
      return;
    }
    const rect = trigger?.getBoundingClientRect();
    this.openMenu(entry, 'pointer', rect && rect.width > 0 && rect.height > 0
      ? { top: rect.top, right: rect.right, bottom: rect.bottom, left: rect.left }
      : { x: window.innerWidth - MENU_VIEWPORT_MARGIN, y: MENU_VIEWPORT_MARGIN });
  }

  isMenuOpen(entry: Progress): boolean {
    const current = this.menuEntry();
    if (!current) return false;
    if (current.progressId && entry.progressId) return current.progressId === entry.progressId;
    return current.contentKey === entry.contentKey && current.kind === entry.kind && current.title === entry.title;
  }

  triggerResume(event: MouseEvent, entry: Progress): void {
    event.preventDefault();
    event.stopPropagation();
    this.closeMenu(false);
    void this.host.resume(entry);
  }

  triggerDetails(event: MouseEvent, entry: Progress): void {
    event.preventDefault();
    event.stopPropagation();
    this.closeMenu(false);
    void this.host.openProgressDetails(entry);
  }

  closeMenu(restoreFocus = false): void {
    const trigger = this.menuTrigger;
    const wasOpen = !!this.menuEntry();
    this.menuResizeObserver?.disconnect();
    this.menuResizeObserver = undefined;
    this.menuEntry.set(null);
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

  triggerAction(event: MouseEvent, entry: Progress, action: LibraryItemAction): void {
    if (!entry.contentKey) return;
    event.preventDefault();
    event.stopPropagation();
    const trigger = this.menuTrigger;
    this.actionErrorKey.set(entry.contentKey);
    if (action === 'hidden') this.host.scheduleHide(entry);
    else this.host.requestLibraryAction(event, entry.contentKey, this.host.progressHeading(entry), action, trigger);
    this.closeMenu(false);
    if (trigger?.isConnected) trigger.focus({ preventScroll: true });
  }

  retryLibraryState(event: MouseEvent, entry: Progress): void {
    event.preventDefault();
    event.stopPropagation();
    if (!entry.contentKey) return;
    this.host.loadLibraryItemState(entry.contentKey, true);
    try {
      afterNextRender(() => this.focusMenu(), { injector: this.injector });
    } catch { /* The menu closed before the retry finished rendering. */ }
  }

  onProgressScroll(): void {
    if (this.menuEntry() && this.menuMode() === 'pointer' && !this.host.pendingLibraryAction()) this.closeMenu(false);
  }

  @HostListener('document:click', ['$event'])
  onDocumentClick(event: MouseEvent): void {
    if (!this.menuEntry() || this.host.pendingLibraryAction()) return;
    const target = event.target as Node | null;
    if (target && this.menuElement()?.contains(target)) return;
    if (target && this.menuTrigger?.contains(target)) return;
    this.closeMenu(true);
  }

  @HostListener('document:keydown', ['$event'])
  onDocumentKeydown(event: KeyboardEvent): void {
    if (!this.menuEntry() || this.host.pendingLibraryAction()) return;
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
    if (this.menuEntry() && !this.host.pendingLibraryAction()) this.closeMenu(false);
  }

  @HostListener('window:scroll')
  onWindowScroll(): void {
    if (this.menuEntry() && this.menuMode() === 'pointer' && !this.host.pendingLibraryAction()) this.closeMenu(false);
  }

  private openMenu(entry: Progress, mode: ProgressMenuMode, anchor: ProgressMenuAnchor | null): void {
    this.actionErrorKey.set('');
    this.menuAnchor = anchor;
    this.menuEntry.set(entry);
    this.menuMode.set(mode);
    if (mode === 'sheet') this.lockBodyScroll();
    else this.unlockBodyScroll();
    if (mode === 'pointer' && anchor) this.menuPosition.set(this.clampMenuPosition(anchor, MENU_ESTIMATED_WIDTH, MENU_ESTIMATED_HEIGHT));
    if (entry.contentKey) this.host.loadLibraryItemState(entry.contentKey);
    try {
      afterNextRender(() => {
        if (!this.menuEntry()) return;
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
      if (!this.menuEntry() || this.menuMode() !== 'pointer' || !this.menuAnchor) return;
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

  private clampMenuPosition(anchor: ProgressMenuAnchor, width: number, height: number): { x: number; y: number } {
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
