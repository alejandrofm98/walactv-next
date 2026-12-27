import { Component, DestroyRef, Input, effect, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ConfirmDialogComponent } from '../../shared/confirm-dialog.component';
import { PlaybackPreferencesService } from '../../core/playback-preferences.service';
import type { PlaybackAudioLanguage, PlaybackPreferences, PlaybackSubtitleLanguage, SubtitleStyle } from '../../models';
import type { LibraryComponent } from './library.component';

type SettingsTab = 'reproduccion' | 'maraton' | 'cuenta';

@Component({
  selector: 'wtv-library-settings',
  standalone: true,
  imports: [FormsModule, ConfirmDialogComponent],
  templateUrl: './library-settings.component.html',
  styleUrl: './library-settings.component.css',
})
export class LibrarySettingsComponent {
  @Input({ required: true }) host!: LibraryComponent;
  readonly playbackPrefs = inject(PlaybackPreferencesService);
  private readonly destroyRef = inject(DestroyRef);
  readonly activeTab = signal<SettingsTab>('reproduccion');
  readonly saveToastVisible = signal(false);
  private saveToastTimer: ReturnType<typeof setTimeout> | undefined;

  readonly tabs: Array<{ id: SettingsTab; label: string; note: string }> = [
    { id: 'reproduccion', label: 'Reproducción', note: 'Audio, subtítulos y velocidad' },
    { id: 'maraton', label: 'Maratón', note: 'Saltos y siguiente episodio' },
    { id: 'cuenta', label: 'Cuenta y fuente', note: 'Idioma, progreso e IPTV' },
  ];

  readonly speeds: Array<{ value: PlaybackPreferences['playbackSpeed']; label: string }> = [
    { value: 0.5, label: '0,5×' },
    { value: 0.75, label: '0,75×' },
    { value: 1, label: '1×' },
    { value: 1.25, label: '1,25×' },
    { value: 1.5, label: '1,5×' },
    { value: 1.75, label: '1,75×' },
    { value: 2, label: '2×' },
  ];
  readonly subtitleSizes: Array<{ value: SubtitleStyle['size']; label: string }> = [
    { value: 'S', label: 'S' }, { value: 'M', label: 'M' }, { value: 'L', label: 'L' },
  ];
  readonly subtitleBackgrounds: Array<{ value: SubtitleStyle['background']; label: string }> = [
    { value: 'dark', label: 'Oscuro' }, { value: 'soft', label: 'Suave' }, { value: 'none', label: 'Sin fondo' },
  ];
  readonly subtitlePositions: Array<{ value: SubtitleStyle['position']; label: string }> = [
    { value: 'down', label: 'Abajo' }, { value: 'center', label: 'Centro' }, { value: 'up', label: 'Arriba' },
  ];
  readonly subtitleColors: Array<{ value: SubtitleStyle['color']; label: string; hex: string }> = [
    { value: 'white', label: 'Blanco', hex: '#F6F1E9' },
    { value: 'menta', label: 'Menta', hex: '#7FE0B8' },
    { value: 'amber', label: 'Ámbar', hex: '#F4D58D' },
  ];
  readonly everyOptions = [2, 3, 4, 5, 6];
  readonly speedLabel = (value: number): string => this.speeds.find(speed => speed.value === value)?.label || '1×';

  constructor() {
    effect(() => {
      const notice = this.playbackPrefs.notice();
      if (!notice) return;
      this.saveToastVisible.set(true);
      clearTimeout(this.saveToastTimer);
      this.saveToastTimer = setTimeout(() => this.saveToastVisible.set(false), 2400);
    });
    this.destroyRef.onDestroy(() => clearTimeout(this.saveToastTimer));
  }

  selectTab(tab: SettingsTab): void { this.activeTab.set(tab); }

  update<K extends keyof PlaybackPreferences>(key: K, value: PlaybackPreferences[K]): void {
    this.playbackPrefs.update({ [key]: value } as Partial<PlaybackPreferences>);
  }

  setAudioLanguageValue(value: PlaybackAudioLanguage): void { this.update('audioLanguage', value); }

  setSubtitleLanguageValue(value: PlaybackSubtitleLanguage): void { this.update('subtitleLanguage', value); }

  setSpeedValue(value: number): void {
    const speed = this.speeds.find(item => item.value === Number(value))?.value || 1;
    this.update('playbackSpeed', speed);
  }

  setNextEpisodeTriggerValue(value: string): void {
    this.update('nextEpisodeTrigger', value === 'end' ? 'end' : 'credits');
  }

  setStillWatchingEveryValue(value: number): void {
    const count = Number(value);
    if (Number.isInteger(count) && count >= 2 && count <= 10) this.update('stillWatchingEvery', count);
  }

  toggle(key: 'forcedSubtitles' | 'onlyPreferredTracks' | 'rememberTracks' | 'autoSkipIntro' | 'autoSkipRecap' | 'autoplayNext' | 'stillWatching' | 'blurUnwatched'): void {
    this.update(key, !this.playbackPrefs.preferences()[key]);
  }

  setStyle<K extends keyof SubtitleStyle>(key: K, value: SubtitleStyle[K]): void {
    this.playbackPrefs.updateSubtitleStyle({ [key]: value } as Partial<SubtitleStyle>);
  }
}
