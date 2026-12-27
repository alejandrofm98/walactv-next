import { Component, HostListener, Input, OnDestroy, signal } from '@angular/core';
import type { PlayerComponent } from './player.component';

@Component({
  selector: 'wtv-player-volume',
  standalone: true,
  templateUrl: './player-volume.component.html',
  styleUrl: './player-volume.component.css',
})
export class PlayerVolumeComponent implements OnDestroy {
  @Input({ required: true }) host!: PlayerComponent;
  readonly percentVisible = signal(false);
  private percentTimer: ReturnType<typeof setTimeout> | undefined;

  onMuteClick(): void {
    this.hidePercent();
    this.host.toggleMute();
  }

  onSliderInput(event: Event): void {
    this.host.setVolume(event);
    this.flashPercent();
  }

  onWheel(event: WheelEvent): void {
    if (!event.deltaY) return;
    event.preventDefault();
    this.host.stepVolume(event.deltaY < 0 ? 0.05 : -0.05);
    this.flashPercent();
  }

  @HostListener('document:keydown', ['$event'])
  onDocumentKeydown(event: KeyboardEvent): void {
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return;
    const key = event.key;
    if (key !== 'ArrowUp' && key !== 'ArrowDown' && key !== 'm' && key !== 'M') return;
    const target = event.target;
    if (target instanceof HTMLElement && (target.isContentEditable || target.closest('select,textarea,input:not([type="range"]),[contenteditable="true"]'))) return;
    if (this.host.confirmOpen() || this.host.stillWatchingOpen()) return;
    if (target instanceof Element && target.closest('details.track-picker[open],details.version-picker[open],.more-sheet')) return;
    event.preventDefault();
    if (key === 'm' || key === 'M') {
      this.hidePercent();
      this.host.toggleMute();
    } else {
      this.host.stepVolume(key === 'ArrowUp' ? 0.05 : -0.05);
      this.flashPercent();
    }
  }

  ngOnDestroy(): void {
    this.clearPercentTimer();
  }

  private flashPercent(): void {
    this.clearPercentTimer();
    this.percentVisible.set(true);
    this.percentTimer = setTimeout(() => {
      this.percentVisible.set(false);
      this.percentTimer = undefined;
    }, 1100);
  }

  private hidePercent(): void {
    this.clearPercentTimer();
    this.percentVisible.set(false);
  }

  private clearPercentTimer(): void {
    if (this.percentTimer === undefined) return;
    clearTimeout(this.percentTimer);
    this.percentTimer = undefined;
  }
}
