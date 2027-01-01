import { Component, DestroyRef, ElementRef, HostListener, effect, inject, input, output, signal, viewChild } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import type Hls from 'hls.js';
import { ApiService } from '../../core/api.service';
import type { CatalogItem, Playback, Source } from '../../models';
import { LiveRecoveryBudget } from '../player/live-recovery';
import { liveHlsConfig } from '../player/live-hls-config';

@Component({
  selector: 'wtv-multiview-tile',
  standalone: true,
  templateUrl: './multiview-tile.component.html',
  styleUrl: './multiview-tile.component.css',
})
export class MultiviewTileComponent {
  private readonly api = inject(ApiService);
  private readonly destroyRef = inject(DestroyRef);

  readonly source = input.required<Source>();
  readonly channel = input.required<CatalogItem>();
  readonly active = input(false);
  readonly slotNumber = input(1);

  readonly activate = output<void>();
  readonly replace = output<void>();
  readonly remove = output<void>();

  private readonly frame = viewChild<ElementRef<HTMLElement>>('frame');
  private readonly videoElement = viewChild<ElementRef<HTMLVideoElement>>('video');

  readonly state = signal<'loading' | 'playing' | 'error'>('loading');
  readonly error = signal('');
  readonly needsSound = signal(false);
  readonly fullscreen = signal(false);

  private hls?: Hls;
  private playbackId = '';
  private generation = 0;
  private lifecycle: Promise<void> = Promise.resolve();
  private heartbeatTimer?: ReturnType<typeof setInterval>;
  private heartbeatInFlight = false;
  private destroyed = false;
  private readonly recoveryBudget = new LiveRecoveryBudget();
  private recoveryTimer?: ReturnType<typeof setTimeout>;
  private retryKey = '';

  constructor() {
    effect(() => {
      const source = this.source();
      const channel = this.channel();
      if (source && channel) this.start(source, channel);
    });
    effect(() => {
      const active = this.active();
      const video = this.videoElement()?.nativeElement;
      if (!video) return;
      video.muted = !active;
      if (active) {
        this.needsSound.set(false);
        void video.play().then(() => {
          if (!video.muted) return;
        }).catch(() => {
          if (this.state() === 'playing' && this.active()) this.needsSound.set(true);
        });
      }
    });
    this.destroyRef.onDestroy(() => {
      this.destroyed = true;
      this.stop();
    });
  }

  @HostListener('document:fullscreenchange')
  onFullscreenChange(): void {
    this.fullscreen.set(!!this.frame()?.nativeElement && document.fullscreenElement === this.frame()?.nativeElement);
  }

  retry(): void {
    const source = this.source(), channel = this.channel();
    this.start(source, channel, false);
  }

  onTimeUpdate(): void {
    const video = this.videoElement()?.nativeElement;
    if (!video || video.paused || this.state() !== 'playing') return;
    this.recoveryBudget.observeProgress(video.currentTime, Date.now());
  }

  enableSound(event: Event): void {
    event.stopPropagation();
    const video = this.videoElement()?.nativeElement;
    if (!video) return;
    this.activate.emit();
    video.muted = false;
    this.needsSound.set(false);
    void video.play().catch(() => { this.needsSound.set(true); });
  }

  toggleFullscreen(): void {
    const frame = this.frame()?.nativeElement;
    if (!frame) return;
    if (document.fullscreenElement === frame) void document.exitFullscreen().catch(() => undefined);
    else void frame.requestFullscreen?.().catch(() => undefined);
  }

  private start(source: Source, channel: CatalogItem, preserveBudget = false): void {
    const key = `${source.id}:${channel.id}`;
    if (!preserveBudget || key !== this.retryKey) this.recoveryBudget.reset();
    this.retryKey = key;
    if (this.recoveryTimer) { clearTimeout(this.recoveryTimer); this.recoveryTimer = undefined; }
    const generation = ++this.generation;
    this.destroyMedia();
    this.state.set('loading');
    this.error.set('');
    this.needsSound.set(false);
    this.lifecycle = this.lifecycle.catch(() => undefined).then(() => this.runStart(source, channel, generation));
  }

  private scheduleRecovery(message: string): void {
    if (this.destroyed) return;
    const attempt = this.recoveryBudget.consumeAttempt();
    if (attempt === null) { this.fail(message); return; }
    const delay = this.recoveryBudget.retryDelayMs(attempt);
    this.destroyMedia();
    this.state.set('loading');
    this.error.set('');
    this.recoveryTimer = setTimeout(() => {
      this.recoveryTimer = undefined;
      if (!this.destroyed) this.start(this.source(), this.channel(), true);
    }, delay);
  }

  private async runStart(source: Source, channel: CatalogItem, generation: number): Promise<void> {
    if (this.destroyed || generation !== this.generation) return;
    const closed = await this.closeCurrentPlayback();
    if (this.destroyed || generation !== this.generation) return;
    if (!closed) {
      this.fail('No se pudo cerrar la reproducción anterior. Vuelve a intentarlo.');
      return;
    }
    try {
      const playback = await firstValueFrom(this.api.openPlayback(source.id, 'live', channel.id));
      if (generation !== this.generation || this.destroyed) {
        await firstValueFrom(this.api.closePlayback(playback.id)).catch(() => undefined);
        return;
      }
      this.playbackId = playback.id;
      this.startHeartbeat(playback.id);
      await this.loadMedia(playback, generation);
    } catch (error) {
      if (generation !== this.generation || this.destroyed) return;
      this.fail(this.describeError(error));
    }
  }

  private async loadMedia(playback: Playback, generation: number): Promise<void> {
    const video = this.videoElement()?.nativeElement;
    if (!video) { this.fail('No se pudo preparar el vídeo.'); return; }
    video.muted = !this.active();
    if (playback.format === 'hls') {
      const { default: Hls } = await import('hls.js');
      if (generation !== this.generation || this.destroyed) return;
      if (Hls.isSupported()) {
        const hls = new Hls({ enableWorker: true, lowLatencyMode: true, ...liveHlsConfig() });
        this.hls = hls;
        hls.on(Hls.Events.ERROR, (_event, data) => {
          if (!data.fatal) return;
          hls.destroy();
          if (this.hls === hls) this.hls = undefined;
          if (generation === this.generation && !this.destroyed) this.scheduleRecovery('No se pudo reproducir este canal.');
        });
        hls.on(Hls.Events.MANIFEST_PARSED, () => { if (generation === this.generation) void this.beginPlayback(); });
        hls.loadSource(playback.url);
        hls.attachMedia(video);
        return;
      }
      if (!video.canPlayType('application/vnd.apple.mpegurl')) { this.fail('Este navegador no puede reproducir el canal.'); return; }
      video.src = playback.url;
    } else {
      video.src = playback.url;
    }
    video.addEventListener('loadedmetadata', () => { if (generation === this.generation) void this.beginPlayback(); }, { once: true });
    video.addEventListener('error', () => { if (generation === this.generation) this.fail('No se pudo reproducir este canal.'); }, { once: true });
  }

  private async beginPlayback(): Promise<void> {
    const video = this.videoElement()?.nativeElement;
    if (!video || this.destroyed) return;
    this.state.set('playing');
    const active = this.active();
    video.muted = !active;
    try {
      await video.play();
      if (active) {
        video.muted = false;
        await video.play().catch(() => { this.needsSound.set(true); });
      }
    } catch {
      if (active) {
        video.muted = true;
        this.needsSound.set(true);
        await video.play().catch(() => undefined);
      }
    }
  }

  private startHeartbeat(playbackId: string): void {
    if (this.heartbeatTimer) clearInterval(this.heartbeatTimer);
    this.heartbeatTimer = setInterval(() => {
      if (this.heartbeatInFlight || this.destroyed || this.playbackId !== playbackId) return;
      this.heartbeatInFlight = true;
      this.api.heartbeatPlayback(playbackId).pipe().subscribe({
        complete: () => { this.heartbeatInFlight = false; },
        error: () => { this.heartbeatInFlight = false; },
      });
    }, 5_000);
  }

  private destroyMedia(): void {
    if (this.heartbeatTimer) { clearInterval(this.heartbeatTimer); this.heartbeatTimer = undefined; }
    this.heartbeatInFlight = false;
    this.hls?.destroy();
    this.hls = undefined;
    const video = this.videoElement()?.nativeElement;
    if (video) {
      video.pause();
      video.removeAttribute('src');
      video.load();
    }
  }

  private async closeCurrentPlayback(): Promise<boolean> {
    const id = this.playbackId;
    this.playbackId = '';
    if (!id) return true;
    try {
      await firstValueFrom(this.api.closePlayback(id));
      return true;
    } catch {
      return false;
    }
  }

  private releasePlayback(): void {
    this.lifecycle = this.lifecycle.catch(() => undefined).then(async () => { await this.closeCurrentPlayback(); });
  }

  private stop(): void {
    this.generation++;
    if (this.recoveryTimer) { clearTimeout(this.recoveryTimer); this.recoveryTimer = undefined; }
    this.destroyMedia();
    this.releasePlayback();
  }

  private fail(message: string): void {
    if (this.recoveryTimer) { clearTimeout(this.recoveryTimer); this.recoveryTimer = undefined; }
    this.destroyMedia();
    this.error.set(message);
    this.state.set('error');
    this.releasePlayback();
  }

  private describeError(error: unknown): string {
    if (error instanceof HttpErrorResponse) {
      const code = error.error?.error?.code;
      if (error.status === 409 && code === 'PLAYBACK_LIMIT') {
        const limit = this.source().maxConnections;
        if (limit === 1) return 'Tu cuenta permite 1 conexión simultánea. Solo puede reproducirse un canal a la vez.';
        if (limit && limit > 1) return `Tu cuenta permite ${limit} conexiones simultáneas y ya están todas en uso.`;
        return 'Límite de conexiones de tu cuenta alcanzado.';
      }
      if (error.status === 401) return 'La sesión ha caducado.';
      if (error.status === 404) return 'Este canal ya no está disponible.';
      if (error.status === 503) return 'La fuente no está disponible.';
    }
    return 'No se pudo abrir el canal.';
  }
}
