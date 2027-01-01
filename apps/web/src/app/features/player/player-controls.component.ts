import { Component, HostListener, Injector, Input, OnDestroy, afterNextRender, inject, signal } from '@angular/core';
import type { CatalogItem } from '../../models';
import { PlayerVolumeComponent } from './player-volume.component';
import type { PlayerComponent } from './player.component';

type MorePanel = 'root' | 'versions' | 'speed' | 'volume' | 'sync';

@Component({
  selector: 'wtv-player-controls',
  standalone: true,
  imports: [PlayerVolumeComponent],
  templateUrl: './player-controls.component.html',
  styleUrl: './player-controls.component.css',
})
export class PlayerControlsComponent implements OnDestroy {
  @Input({ required: true }) host!: PlayerComponent;
  private readonly injector = inject(Injector);

  readonly moreOpen = signal(false);
  readonly panel = signal<MorePanel>('root');
  private trigger: HTMLElement | null = null;

  private focusAfterRender(focus: () => void): void {
    afterNextRender(focus, { injector: this.injector });
  }

  openMore(event: Event): void {
    this.trigger = event.currentTarget as HTMLElement;
    this.panel.set('root');
    this.moreOpen.set(true);
    this.host.controlSheetOpen.set(true);
    this.host.revealControls();
    this.focusAfterRender(() => document.querySelector<HTMLElement>('.more-sheet-close')?.focus());
  }

  closeMore(restoreFocus = true): void {
    if (!this.moreOpen()) return;
    this.moreOpen.set(false);
    this.panel.set('root');
    const trigger = this.trigger;
    this.trigger = null;
    this.focusAfterRender(() => {
      this.host.revealControls();
      this.host.controlSheetOpen.set(false);
      if (restoreFocus && trigger?.isConnected) trigger.focus();
    });
  }

  openPanel(panel: Exclude<MorePanel, 'root'>): void {
    this.panel.set(panel);
    if (panel === 'versions') void this.host.loadPlaybackVersions(true);
    this.focusAfterRender(() => document.querySelector<HTMLElement>('.more-sheet-back')?.focus());
  }

  backToRoot(): void {
    this.panel.set('root');
    this.focusAfterRender(() => document.querySelector<HTMLElement>('.more-sheet-root .more-item')?.focus() ?? document.querySelector<HTMLElement>('.more-sheet-close')?.focus());
  }

  panelTitle(): string {
    switch (this.panel()) {
      case 'versions': return 'Versiones';
      case 'sync': return 'Sincronización';
      case 'speed': return 'Velocidad';
      case 'volume': return 'Volumen';
      default: return 'Más controles';
    }
  }

  setRate(rate: number): void { this.host.setPlaybackRate(rate); }

  chooseVersion(version: CatalogItem): void {
    void this.host.selectPlaybackVersion(version);
    this.closeMore(false);
  }

  onSheetKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      this.closeMore();
      return;
    }
    if (event.key !== 'Tab') return;
    const dialog = event.currentTarget as HTMLElement;
    const controls = Array.from(dialog.querySelectorAll<HTMLElement>('button:not([disabled]), input:not([disabled]), a[href]'))
      .filter(control => control.getClientRects().length > 0);
    if (!controls.length) { event.preventDefault(); dialog.focus(); return; }
    const first = controls[0], last = controls[controls.length - 1];
    if (event.shiftKey && (document.activeElement === first || !dialog.contains(document.activeElement))) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && (document.activeElement === last || !dialog.contains(document.activeElement))) { event.preventDefault(); first.focus(); }
  }

  @HostListener('document:keydown.escape', ['$event'])
  onEscape(event: KeyboardEvent): void {
    if (!this.moreOpen() || event.defaultPrevented) return;
    event.preventDefault();
    event.stopPropagation();
    this.closeMore();
  }

  ngOnDestroy(): void {
    if (this.moreOpen()) this.host.controlSheetOpen.set(false);
  }
}
