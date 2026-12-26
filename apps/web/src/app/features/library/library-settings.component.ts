import { Component, Input, inject, signal } from '@angular/core';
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
  readonly activeTab = signal<SettingsTab>('reproduccion');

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

  selectTab(tab: SettingsTab): void { this.activeTab.set(tab); }

  update<K extends keyof PlaybackPreferences>(key: K, value: PlaybackPreferences[K]): void {
    this.playbackPrefs.update({ [key]: value } as Partial<PlaybackPreferences>);
  }

  setAudioLanguage(event: Event): void {
    this.update('audioLanguage', (event.target as HTMLSelectElement).value as PlaybackAudioLanguage);
  }

  setSubtitleLanguage(event: Event): void {
    this.update('subtitleLanguage', (event.target as HTMLSelectElement).value as PlaybackSubtitleLanguage);
  }

  setSpeed(event: Event): void {
    const value = Number((event.target as HTMLSelectElement).value);
    const speed = this.speeds.find(item => item.value === value)?.value || 1;
    this.update('playbackSpeed', speed);
  }

  setNextEpisodeTrigger(event: Event): void {
    const value = (event.target as HTMLSelectElement).value === 'end' ? 'end' : 'credits';
    this.update('nextEpisodeTrigger', value);
  }

  setStillWatchingEvery(event: Event): void {
    const value = Number((event.target as HTMLSelectElement).value);
    if (Number.isInteger(value) && value >= 2 && value <= 10) this.update('stillWatchingEvery', value);
  }

  toggle(key: 'forcedSubtitles' | 'onlyPreferredTracks' | 'rememberTracks' | 'autoSkipIntro' | 'autoSkipRecap' | 'autoplayNext' | 'stillWatching' | 'blurUnwatched'): void {
    this.update(key, !this.playbackPrefs.preferences()[key]);
  }

  setStyle<K extends keyof SubtitleStyle>(key: K, value: SubtitleStyle[K]): void {
    this.playbackPrefs.updateSubtitleStyle({ [key]: value } as Partial<SubtitleStyle>);
  }
}
