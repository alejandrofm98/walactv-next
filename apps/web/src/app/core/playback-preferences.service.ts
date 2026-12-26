import { DestroyRef, Injectable, inject, signal } from '@angular/core';
import { Subject, catchError, concatMap, firstValueFrom, map, of, timeout } from 'rxjs';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ApiService } from './api.service';
import type { PlaybackPreferences } from '../models';

export const DEFAULT_PLAYBACK_PREFERENCES: PlaybackPreferences = {
  audioLanguage: 'es',
  subtitleLanguage: 'es',
  forcedSubtitles: true,
  onlyPreferredTracks: false,
  subtitleStyle: { size: 'M', color: 'white', background: 'dark', bold: false, outline: true, position: 'down' },
  playbackSpeed: 1,
  rememberTracks: true,
  autoSkipIntro: false,
  autoSkipRecap: false,
  autoplayNext: false,
  nextEpisodeTrigger: 'credits',
  stillWatching: true,
  stillWatchingEvery: 3,
  blurUnwatched: true,
};

function clonePreferences(preferences: PlaybackPreferences): PlaybackPreferences {
  return { ...preferences, subtitleStyle: { ...preferences.subtitleStyle } };
}

@Injectable({ providedIn: 'root' })
export class PlaybackPreferencesService {
  private readonly api = inject(ApiService);
  private readonly destroyRef = inject(DestroyRef);
  private loadPromise?: Promise<PlaybackPreferences>;
  private readonly saveQueue = new Subject<PlaybackPreferences>();
  private pendingSaves = 0;
  private lastSaved = clonePreferences(DEFAULT_PLAYBACK_PREFERENCES);

  readonly preferences = signal<PlaybackPreferences>(clonePreferences(DEFAULT_PLAYBACK_PREFERENCES));
  readonly loaded = signal(false);
  readonly loading = signal(false);
  readonly saving = signal(false);
  readonly error = signal('');
  readonly notice = signal('');

  constructor() {
    this.saveQueue.pipe(
      concatMap(preferences => this.api.savePlaybackPreferences(preferences).pipe(
        map(saved => ({ ok: true as const, saved })),
        catchError(() => of({ ok: false as const })),
      )),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(result => {
      this.pendingSaves = Math.max(0, this.pendingSaves - 1);
      this.saving.set(this.pendingSaves > 0);
      if (result.ok) {
        this.lastSaved = clonePreferences(result.saved);
        if (this.pendingSaves === 0) {
          this.preferences.set(clonePreferences(this.lastSaved));
          this.error.set('');
          this.notice.set('Preferencias guardadas');
        }
        return;
      }
      if (this.pendingSaves === 0) {
        this.preferences.set(clonePreferences(this.lastSaved));
        this.error.set('No se pudieron guardar las preferencias de reproducción. Se conservan las últimas guardadas.');
        this.notice.set('');
      }
    });
  }

  load(force = false): void { void this.ensureLoaded(force); }

  ensureLoaded(force = false): Promise<PlaybackPreferences> {
    if (!force && this.loaded()) return Promise.resolve(this.preferences());
    if (!force && this.loadPromise) return this.loadPromise;
    this.loading.set(true);
    this.error.set('');
    this.loadPromise = firstValueFrom(this.api.playbackPreferences().pipe(timeout(5_000))).then(preferences => {
      this.lastSaved = clonePreferences(preferences);
      this.preferences.set(clonePreferences(preferences));
      this.loaded.set(true);
      return preferences;
    }).catch(() => {
      this.preferences.set(clonePreferences(DEFAULT_PLAYBACK_PREFERENCES));
      this.lastSaved = clonePreferences(DEFAULT_PLAYBACK_PREFERENCES);
      this.loaded.set(true);
      this.error.set('No se pudieron cargar las preferencias de reproducción. Se usan las predeterminadas.');
      return clonePreferences(DEFAULT_PLAYBACK_PREFERENCES);
    }).finally(() => {
      this.loading.set(false);
      this.loadPromise = undefined;
    });
    return this.loadPromise;
  }

  save(next: PlaybackPreferences): void {
    const preferences = clonePreferences(next);
    this.preferences.set(preferences);
    this.pendingSaves++;
    this.saving.set(true);
    this.error.set('');
    this.notice.set('');
    this.saveQueue.next(preferences);
  }

  update(patch: Partial<PlaybackPreferences>): void {
    this.save({ ...this.preferences(), ...patch, subtitleStyle: { ...this.preferences().subtitleStyle, ...(patch.subtitleStyle || {}) } });
  }

  updateSubtitleStyle(patch: Partial<PlaybackPreferences['subtitleStyle']>): void {
    this.update({ subtitleStyle: { ...this.preferences().subtitleStyle, ...patch } });
  }

  dismissNotice(): void { this.notice.set(''); }
}
