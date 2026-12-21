import { Component, DestroyRef, ElementRef, HostListener, Injector, Input, afterNextRender, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import type { LibraryItemAction, Progress } from '../../models';
import type { LibraryComponent } from './library.component';

type ProgressMenuMode = 'pointer' | 'sheet';
type ProgressMenuAnchor = { x: number; y: number } | { top: number; right: number; bottom: number; left: number };
const MENU_VIEWPORT_MARGIN = 12;
const MENU_ESTIMATED_WIDTH = 304;
const MENU_ESTIMATED_HEIGHT = 340;

@Component({
  selector: 'wtv-library-home',
  standalone: true,
  imports: [FormsModule, RouterLink],
  templateUrl: './library-home.component.html',
  styleUrl: './library-home.component.css',
})
export class LibraryHomeComponent {
  @Input({ required: true }) host!: LibraryComponent;

  readonly menuEntry = signal<Progress | null>(null);
  readonly menuMode = signal<ProgressMenuMode | null>(null);
  readonly menuPosition = signal({ x: MENU_VIEWPORT_MARGIN, y: MENU_VIEWPORT_MARGIN });
  readonly actionErrorKey = signal('');

  private readonly hostElement: ElementRef<HTMLElement> = inject(ElementRef);
  private readonly injector = inject(Injector);
  private readonly destroyRef = inject(DestroyRef);
  private menuTrigger: HTMLElement | null = null;
  private menuAnchor: ProgressMenuAnchor | null = null;
  private previousBodyOverflow: string | null = null;

  constructor() {
    this.destroyRef.onDestroy(() => this.unlockBodyScroll());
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

  closeMenu(restoreFocus = false): void {
    const trigger = this.menuTrigger;
    const wasOpen = !!this.menuEntry();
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
    this.host.requestLibraryAction(event, entry.contentKey, this.host.progressHeading(entry), action, trigger);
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
        if (this.menuMode() === 'pointer' && this.menuAnchor) this.positionPointerMenu();
        this.focusMenu();
      }, { injector: this.injector });
    } catch {
      this.focusMenu();
    }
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
