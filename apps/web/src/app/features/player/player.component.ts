import { Component, DestroyRef, ElementRef, HostListener, OnDestroy, OnInit, ViewChild, computed, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { ActivatedRoute, Router } from '@angular/router';
import { catchError, firstValueFrom, filter, forkJoin, map, of, Subscription, switchMap, timeout } from 'rxjs';
import { NavigationEnd } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import type Hls from 'hls.js';
import { ApiService } from '../../core/api.service';
import { PlaybackStateService } from '../../core/playback-state.service';
import type { CatalogItem, CatalogKind, Episode, EpisodeSegments, ExternalSubtitleCandidate, ExternalSubtitleDownload, LiveChannelNavigation, MetadataEpisode, Playback, PlaybackKind, PlaybackSegment, SeriesContinuation, Source, TranscodePlayback, VodTrack, VodTracks } from '../../models';
import { ContentRoutes } from '../../core/content-routes';
import { liveEventOtherChannelCount, liveEventOtherSignalCount, liveEventWhenLabel, readLiveEventContext, selectLiveEventVariant, type LiveEventContext } from '../../core/live-event-context';
import { AuthService } from '../../core/auth.service';
import { PlayerTimers } from '../../core/player-timers';
import { ConfirmDialogComponent } from '../../shared/confirm-dialog.component';
import { PlayerLiveChannelsComponent } from './player-live-channels.component';
import { PlayerControlsComponent } from './player-controls.component';
import { PlayerVolumeComponent } from './player-volume.component';
import { PlayerNextEpisodeComponent } from './player-next-episode.component';
import { PlayerEpisodePromptsComponent } from './player-episode-prompts.component';
import { displayMediaTitle, formatMediaCodec, inferMediaQuality, normalizeFrameRate } from '../../core/media-info';
import { DEFAULT_PLAYBACK_PREFERENCES, PlaybackPreferencesService } from '../../core/playback-preferences.service';
import { progressCompleted } from '../../core/progress';
import { BingeSessionService } from '../../core/binge-session.service';
import type { PlaybackPreferences } from '../../models';
import { LiveRecoveryBudget } from './live-recovery';
import { alignExternalSubtitleCues } from './subtitle-sync';
import { liveHlsConfig } from './live-hls-config';

type TrackChoice = { key: string; label: string; disabled?: boolean; lang?: string; forced?: boolean };
type SubtitleCue = { start: number; end: number; text: string };
type ExternalSubtitleState = { id: string; label: string; language: string };
const PLAYBACK_RATES = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2] as const;
const SUBTITLE_OFFSET_STEP = 0.5;
const SUBTITLE_OFFSET_LIMIT = 60;
const EXTERNAL_SUBTITLE_LANGUAGE_OPTIONS = [
  { code: 'es', label: 'Español' },
  { code: 'en', label: 'Inglés' },
  { code: 'fr', label: 'Francés' },
  { code: 'de', label: 'Alemán' },
  { code: 'it', label: 'Italiano' },
  { code: 'pt-br', label: 'Portugués (Brasil)' },
  { code: 'pt-pt', label: 'Portugués (Portugal)' },
  { code: 'ru', label: 'Ruso' },
  { code: 'ja', label: 'Japonés' },
  { code: 'zh-cn', label: 'Chino (simplificado)' },
  { code: 'ar', label: 'Árabe' },
  { code: 'ko', label: 'Coreano' },
] as const;

type NativeAudioTrack = { language: string; label: string; enabled: boolean };
type NativeAudioTrackList = { length: number; [index: number]: NativeAudioTrack; addEventListener(type: string, listener: () => void): void; removeEventListener(type: string, listener: () => void): void };
const VOD_CUE_TRACK_LABEL = 'WalacTV · Subtítulos compatibles';
const SEGMENT_PROMPT_DURATION_MS = 7_000;
const NEXT_EPISODE_COUNTDOWN_MS = 8_000;
const EPISODE_PROMPT_TICK_MS = 250;
const SKIP_RING_CIRCUMFERENCE = 2 * Math.PI * 16;

type WebkitFullscreenVideo = HTMLVideoElement & {
  webkitEnterFullscreen?: () => void;
  webkitExitFullscreen?: () => void;
  webkitDisplayingFullscreen?: boolean;
};
type LandscapeScreenOrientation = ScreenOrientation & {
  lock?: (orientation: 'landscape') => Promise<void>;
};
type SegmentMarkerStyle = { leftPercent: number; widthPercent: number };
type SkipPromptKind = 'recap' | 'intro';
type SkipPromptState = { kind: SkipPromptKind; segment: PlaybackSegment; remainingMs: number; durationMs: number };
type NextEpisodeContext = { playbackId: string; contentKey: string; routeGeneration: number; routeUrl: string; sourceId: string; seriesId: string; episodeId: string };
type PlaybackCompletionContext = { playbackId: string; contentKey: string; kind: PlaybackKind; sourceId: string | null; seriesId?: string; episodeId: string };

@Component({
  selector: 'wtv-player',
  standalone: true,
  imports: [PlayerLiveChannelsComponent, PlayerControlsComponent, PlayerVolumeComponent, PlayerNextEpisodeComponent, PlayerEpisodePromptsComponent, ConfirmDialogComponent],
  templateUrl: './player.component.html',
  styleUrl: './player.component.css',
})
export class PlayerComponent implements OnInit, OnDestroy {
  readonly self = this;
  @ViewChild('video') private videoRef?: ElementRef<HTMLVideoElement>;
  @ViewChild('playerSurface') private playerSurfaceRef?: ElementRef<HTMLElement>;
  readonly playbackState = inject(PlaybackStateService);
  private readonly api = inject(ApiService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly contentRoutes = inject(ContentRoutes);
  private readonly auth = inject(AuthService);
  private readonly playbackPreferences = inject(PlaybackPreferencesService);
  private readonly bingeSession = inject(BingeSessionService);
  private readonly destroyRef = inject(DestroyRef);
  readonly loading = signal(true);
  readonly failed = signal(false);
  readonly invalidLink = signal(false);
  readonly progressSyncWarning = signal(false);
  readonly traktSyncWarning = signal('');
  readonly nextEpisode = signal<Episode | null>(null);
  readonly nextEpisodeStatus = signal<''|'loading'|'ready'|'finished'|'ambiguous'|'unavailable'|'error'|'save_failed'|'dismissed'>('');
  readonly nextEpisodeBusy = signal(false);
  readonly nextEpisodeMetadata = signal<MetadataEpisode | null>(null);
  readonly nextEpisodeStillUrl = computed(() => (this.nextEpisodeMetadata()?.stillUrl || '').trim());
  readonly nextEpisodeHovered = signal(false);
  readonly nextEpisodeFocused = signal(false);
  readonly nextEpisodeCountdownMs = signal(0);
  readonly episodeSegments = signal<EpisodeSegments | null>(null);
  readonly recapSegment = computed(() => this.episodeSegments()?.recap ?? null);
  readonly introSegment = computed(() => this.episodeSegments()?.intro ?? null);
  readonly outroSegment = computed(() => this.episodeSegments()?.outro ?? null);
  readonly skipPrompt = signal<SkipPromptState | null>(null);
  readonly skipPromptHovered = signal(false);
  readonly skipPromptFocused = signal(false);
  readonly skipPromptPaused = computed(() => this.skipPromptHovered() || this.skipPromptFocused());
  readonly nativeDurationValue = signal(0);
  readonly timelineDuration = computed(() => this.transcoding() ? this.transcodeDuration() : this.nativeDurationValue());
  readonly creditOfferCardVisible = computed(() => {
    if (this.playbackState.kind() !== 'episode' || this.failed() || this.loading() || this.naturalEndState()) return false;
    const outro = this.outroSegment();
    if (!outro || this.shownPosition() < outro.startSeconds) return false;
    return this.nextEpisodeStatus() === 'ready' && !!this.nextEpisode();
  });
  readonly nextEpisodeCountdownVisible = computed(() => this.autoplayWindowVisible());
  readonly nextEpisodeCountdownPaused = computed(() =>
    this.autoplayWindowVisible() && (this.nextEpisodeBusy() || this.nextEpisodeHovered() || this.nextEpisodeFocused() || (this.creditOfferCardVisible() && !this.isPlaying()) || this.stillWatchingOpen()));
  readonly activeIntroSkip = computed<PlaybackSegment | null>(() => {
    if (this.playbackState.kind() !== 'episode' || this.failed() || this.loading() || this.needsTap() || this.naturalEndState()) return null;
    const intro = this.introSegment();
    if (!intro) return null;
    const position = this.shownPosition();
    if (position < intro.startSeconds || position >= intro.endSeconds) return null;
    const duration = this.timelineDuration();
    return duration > 0 && position >= duration ? null : intro;
  });
  readonly showOutroNextAction = computed(() => this.creditOfferCardVisible());
  readonly inOutroOffer = computed(() => this.creditOfferCardVisible());
  readonly readyOfferVisible = computed(() => {
    if (this.playbackState.kind() !== 'episode' || this.failed() || this.loading()) return false;
    if (this.nextEpisodeStatus() !== 'ready' || !this.nextEpisode()) return false;
    return this.naturalEndState() || this.creditOfferCardVisible();
  });
  readonly nextEpisodeOfferVisible = computed(() => {
    const status = this.nextEpisodeStatus();
    if (!status || status === 'dismissed') return false;
    return status === 'ready' ? this.readyOfferVisible() : true;
  });
  readonly recapMarker = computed<SegmentMarkerStyle | null>(() => this.markerFor(this.recapSegment()));
  readonly introMarker = computed<SegmentMarkerStyle | null>(() => this.markerFor(this.introSegment()));
  readonly outroMarker = computed<SegmentMarkerStyle | null>(() => this.markerFor(this.outroSegment()));
  readonly segmentSummary = computed(() => {
    const duration = this.timelineDuration();
    if (duration <= 0) return '';
    const parts: string[] = [];
    const recap = this.recapSegment();
    if (recap && this.markerFor(recap)) parts.push(`resumen ${this.formatTime(recap.startSeconds)}–${this.formatTime(recap.endSeconds)}`);
    const intro = this.introSegment();
    if (intro && this.markerFor(intro)) parts.push(`intro ${this.formatTime(intro.startSeconds)}–${this.formatTime(intro.endSeconds)}`);
    const outro = this.outroSegment();
    if (outro && this.markerFor(outro)) parts.push(`créditos ${this.formatTime(outro.startSeconds)}–${this.formatTime(outro.endSeconds)}`);
    return parts.length ? `Marcas: ${parts.join('; ')}.` : '';
  });
  readonly naturalEndState = signal(false);
  readonly heartbeatWarning = signal(false);
  readonly liveStateLabel = signal('Conectando');
  readonly liveChannelListOpen = signal(false);
  readonly liveChannelListLoading = signal(false);
  readonly liveChannelListHasMore = signal(false);
  readonly liveChannelListPage = signal(1);
  readonly liveChannelListError = signal('');
  readonly liveChannelSearch = signal('');
  private readonly liveSourceId = signal('');
  private readonly liveItemId = signal('');
  readonly liveChannelItems = signal<CatalogItem[]>([]);
  readonly liveChannelListNumbers = signal<Record<string, number>>({});
  readonly liveChannelSelectionPending = signal(false);
  readonly liveChannelNavigation = signal<LiveChannelNavigation | null>(null);
  readonly liveChannelNavigationLoading = signal(false);
  readonly liveChannelNavigationError = signal('');
  readonly liveEventContext = signal<LiveEventContext | null>(null);
  readonly liveEventActive = computed(() => this.playbackState.kind() === 'live' ? this.liveEventContext() : null);
  readonly liveEventChannels = computed(() => this.liveEventActive()?.channels || []);
  readonly liveEventHasOtherSignals = computed(() => {
    const context = this.liveEventActive();
    return !!context && liveEventOtherSignalCount(context) > 0;
  });
  readonly liveEventSwitchLabel = computed(() => {
    const context = this.liveEventActive();
    if (!context) return '';
    return liveEventOtherChannelCount(context) > 0 ? 'Otros canales' : 'Otras señales';
  });
  readonly liveEventSwitchCount = computed(() => {
    const context = this.liveEventActive();
    if (!context) return 0;
    const channels = liveEventOtherChannelCount(context);
    return channels > 0 ? channels : liveEventOtherSignalCount(context);
  });
  readonly liveChannelPanelTab = signal<'event' | 'all'>('all');
  readonly transcoding = signal(false);
  readonly transcodeBusy = signal(false);
  readonly transcodeDuration = signal(0);
  readonly transcodeOffset = signal(0);
  readonly shownPosition = signal(0);
  readonly timelinePreview = signal<number | null>(null);
  readonly allowExplicitTranscode = signal(false);
  readonly isPlaying = signal(false);
  readonly muted = signal(false);
  readonly volume = signal(1);
  private readonly lastAudibleVolume = signal(1);
  readonly volumePercent = computed(() => Math.round(Math.min(1, Math.max(0, this.volume())) * 100));
  readonly volumePercentLabel = computed(() => `${this.volumePercent()}%`);
  readonly volumeOff = computed(() => this.muted() || this.volume() <= 0);
  readonly volumeSliderValue = computed(() => this.volumeOff() ? 0 : Math.min(1, Math.max(0, this.volume())));
  readonly volumeSliderPercent = computed(() => Math.round(this.volumeSliderValue() * 100));
  readonly volumeSliderValueText = computed(() => this.volumeOff() ? 'Silenciado' : this.volumePercentLabel());
  readonly volumeRestorePercent = computed(() => {
    const current = this.volume();
    const level = current > 0.001 ? current : this.lastAudibleVolume();
    return Math.round(Math.min(1, Math.max(0, level)) * 100);
  });
  readonly volumeLabel = computed(() => this.volumeOff() ? `Activar sonido (${this.volumeRestorePercent()}%)` : 'Silenciar');
  readonly volumeIconHref = computed(() => {
    // La consulta evita que un service worker antiguo sirva el sprite sin volume-low.
    const sprite = '/icons.svg?v=2';
    return this.volumeOff() ? `${sprite}#volume-off` : this.volumeSliderPercent() <= 50 ? `${sprite}#volume-low` : `${sprite}#volume`;
  });
  readonly fullscreen = signal(false);
  readonly nativeFullscreen = signal(false);
  readonly pictureInPicture = signal(false);
  readonly pictureInPictureSupported = signal(false);
  readonly mediaResolution = signal('');
  readonly mediaFrameRate = signal<number | null>(null);
  readonly mediaVideoCodec = signal('');
  readonly mediaAudioCodec = signal('');
  readonly activeMediaFormat = signal('');
  readonly mediaChips = computed<string[]>(() => {
    const chips: string[] = [];
    const quality = inferMediaQuality(this.playbackState.title());
    if (quality) chips.push(quality);
    const resolution = this.mediaResolution();
    if (resolution) chips.push(resolution);
    const frameRate = this.mediaFrameRate();
    if (frameRate !== null) chips.push(`${frameRate} fps`);
    const videoCodec = this.mediaVideoCodec();
    if (videoCodec) chips.push(formatMediaCodec(videoCodec));
    const audioCodec = this.mediaAudioCodec();
    if (audioCodec) chips.push(`Audio ${formatMediaCodec(audioCodec)}`);
    const playback = this.playback();
    const format = this.transcoding() || playback?.format === 'hls' ? 'HLS' : this.activeMediaFormat();
    if (format) chips.push(format);
    return chips;
  });
  readonly controlsVisible = signal(true);
  readonly controlSheetOpen = signal(false);
  readonly playbackRateChoices = PLAYBACK_RATES;
  readonly audioChoices = signal<TrackChoice[]>([]);
  readonly subtitleChoices = signal<TrackChoice[]>([]);
  readonly externalSubtitle = signal<ExternalSubtitleState | null>(null);
  readonly externalSubtitleResults = signal<ExternalSubtitleCandidate[]>([]);
  readonly externalSearchBusy = signal(false);
  readonly externalSearchMessage = signal('');
  readonly externalDownloadBusy = signal(false);
  readonly externalSubtitleLanguages = signal<string[]>(['es', 'en']);
  readonly externalLanguageOptions = EXTERNAL_SUBTITLE_LANGUAGE_OPTIONS;
  readonly subtitleOffset = signal(0);
  readonly subtitleOffsetStep = SUBTITLE_OFFSET_STEP;
  readonly subtitleOffsetLimit = SUBTITLE_OFFSET_LIMIT;
  readonly subtitleAutoSyncBusy = signal(false);
  readonly subtitleAutoSyncApplied = signal(false);
  readonly subtitleAutoSyncMessage = signal('');
  readonly playbackRate = signal(1);
  readonly stillWatchingOpen = signal(false);
  readonly visibleAudioChoices = computed(() => this.filterPreferredTrackChoices(this.audioChoices(), 'audio'));
  readonly visibleSubtitleChoices = computed(() => this.filterPreferredTrackChoices(this.subtitleChoices(), 'subtitle'));
  private readonly activePrefs = signal<PlaybackPreferences>({ ...DEFAULT_PLAYBACK_PREFERENCES, subtitleStyle: { ...DEFAULT_PLAYBACK_PREFERENCES.subtitleStyle } });
  private audioPreferencesApplied = false;
  private subtitlePreferencesApplied = false;
  private lastEpisodeSeriesId = '';
  private rememberedAudioLanguage = '';
  private rememberedAudioForced = false;
  private rememberedSubtitleLanguage = '';
  private rememberedSubtitleForced = false;
  private readonly autoSkippedSegments = new Set<string>();
  readonly selectedAudio = signal('');
  readonly selectedSubtitle = signal('off');
  readonly tracksBusy = signal(false);
  readonly tracksMessage = signal('');
  readonly playbackVersions = signal<CatalogItem[]>([]);
  readonly versionsLoading = signal(false);
  readonly versionsError = signal('');
  readonly versionsErrorRetryable = signal(false);
  readonly versionsHasMore = signal(false);
  readonly versionSwitching = signal('');
  readonly Math = Math;
  readonly needsTap = signal(false);
  readonly failureTitle = signal('No se pudo reproducir este contenido');
  readonly failureDetail = signal('Comprueba tu conexión e inténtalo de nuevo.');
  readonly confirmOpen = signal(false);
  readonly confirmMessage = signal('');
  private readonly timers = new PlayerTimers();
  private confirmResolver?: (confirmed: boolean) => void;
  private hls?: Hls;
  private heartbeatRequest?: Subscription;
  private liveChannelRequest?: Subscription;
  private liveChannelNavigationRequest?: Subscription;
  private liveChannelSource?: Source;
  private liveChannelGeneration = 0;
  private liveChannelNavigationGeneration = 0;
  readonly cssFullscreen = signal(false);
  readonly rotatedFullscreen = signal(false);
  private fullscreenOrientationActive = false;
  private orientationLockRequest = 0;
  private progressSave: Promise<void> = Promise.resolve();
  private progressSequence = 0;
  private heartbeatInFlight = false;
  private heartbeatReopenPending = false;
  private readonly liveRecoveryBudget = new LiveRecoveryBudget();
  private liveRecoveryInFlight = false;
  private liveMediaRecoveryUsed = false;
  private liveFallbackEventKey = '';
  private liveFallbackHops = 0;
  private readonly liveFallbackTried = new Set<string>();
  private lastLiveAdvanceAt = 0;
  private previousLivePosition = -1;
  private userPausedLive = false;
  private closing = false;
  private finalProgressConfirmed = false;
  private finalSnapshot?: { position: number; duration: number };
  private frameSampleToken = 0;
  private frameRateSampling = false;
  private mediaAttempt = 0;
  private diagnosticRequestedAttempt = -1;
  private automaticFallbackAttempted = false;
  private transcodeRequested = false;
  private transcodeTask?: Promise<void>;
  private sourcePlayback?: Playback;
  private activeManifest?: string;
  private transcodeGeneration = '';
  private transcodeResumeAfterStart = true;
  private cueAttempt = 0;
  private cueFetchToken = 0;
  private cueAbort?: AbortController;
  private cueTrack?: TextTrack;
  private externalSubtitleCues: SubtitleCue[] = [];
  private externalSubtitleBaseCues: SubtitleCue[] = [];
  private subtitleAutoSyncGeneration = 0;
  private serverSubtitleCues: SubtitleCue[] = [];
  private externalSearchGeneration = 0;
  private generationSubtitleTrackId = '';
  private autoTrackInspectionAttempted = false;
  private autoTrackInspectionScheduled = false;
  private autoExternalSubtitleAttempted = false;
  private autoExternalSubtitleScheduled = false;
  private nativeMirrorKey = '';
  private subtitleSelectionTouched = false;
  private trackRevision = '';
  private inspectedTracks: VodTrack[] = [];
  private transcodeSelection: {trackRevision?: string; audioTrackId?: string; subtitleTrackId?: string} = {};
  private nativeAudioList?: NativeAudioTrackList;
  private nativeTextList?: TextTrackList;
  private readonly nativeTrackChange = () => this.refreshNativeTracks();
  private pausedAt?: number;
  private pausedPosition = 0;
  private readonly longPauseMs = 45_000;
  private routeGeneration = 0;
  private routeKey = '';
  private routeObservedUrl = '';
  private historyExitPending = false;
  private homeNavigationPending = false;
  private selectionPendingKey = '';
  private pendingSelection?: { sourceId: string; kind: CatalogKind; itemId: string; episodeId: string | null };
  private sourceLookupFailed = false;
  private pendingOpen?: Promise<void>;
  private closeOperation?: Promise<boolean>;
  private readonly closeOperations = new Map<string, Promise<boolean>>();
  private legacyAdopting = false;
  private activeSeason?: number;
  private activeEpisodeNumber?: number;
  private versionsCursorValue = '';
  private versionsRequestGeneration = 0;
  private pendingVersionResume?: { key: string; position: number };
  private traktScrobbleState: 'idle' | 'playing' | 'paused' | 'stopped' = 'idle';
  private naturalEndPlaybackId = '';
  private naturalEndSavedPlaybackId = '';
  private completionPlaybackId = '';
  private completionPromise?: Promise<void>;
  private shouldFocusNextOffer = false;
  private nextEpisodeContext?: NextEpisodeContext;
  private segmentsRequestGeneration = 0;
  private outroOfferPlaybackId = '';
  private skipPromptSegmentKey = '';
  private nextEpisodeMetadataGeneration = 0;
  private nextEpisodeCountdownKey = '';
  private liveTuneTrigger: HTMLElement | null = null;

  displayPlaybackTitle(title: string, kind: PlaybackKind): string {
    return displayMediaTitle(title, kind);
  }

  private syncMediaSessionMetadata(): void {
    if (typeof navigator === 'undefined' || !('mediaSession' in navigator)) return;
    try {
      const artwork = [{ src: `${location.origin}/logo.png`, sizes: '875x458', type: 'image/png' }];
      const event = this.playbackState.kind() === 'live' ? this.liveEventContext() : null;
      navigator.mediaSession.metadata = new MediaMetadata({
        title: event?.teams || this.playbackState.title() || 'WalacTV',
        artist: event ? [event.channelName, event.competition].filter(Boolean).join(' · ') : this.playbackState.kind() === 'live' ? 'En directo' : 'WalacTV',
        album: event ? 'Evento en directo' : 'WalacTV',
        artwork,
      });
    } catch { /* media session is an optional enhancement */ }
  }

  private setupMediaSession(): void {
    if (typeof navigator === 'undefined' || !('mediaSession' in navigator)) return;
    try {
      const session = navigator.mediaSession;
      this.syncMediaSessionMetadata();
      session.setActionHandler('play', () => { void this.play(); });
      session.setActionHandler('pause', () => { this.videoRef?.nativeElement?.pause(); });
      session.setActionHandler('seekbackward', () => { if (this.playbackState.kind() !== 'live') this.skipSeconds(-10); });
      session.setActionHandler('seekforward', () => { if (this.playbackState.kind() !== 'live') this.skipSeconds(10); });
      session.setActionHandler('seekto', (details) => {
        if (this.playbackState.kind() !== 'live' && typeof details.seekTime === 'number') this.seekTo(details.seekTime);
      });
      this.updateMediaSessionState();
    } catch { /* media session is an optional enhancement */ }
  }

  private updateMediaSessionState(): void {
    if (typeof navigator === 'undefined' || !('mediaSession' in navigator)) return;
    try { navigator.mediaSession.playbackState = this.isPlaying() ? 'playing' : 'paused'; } catch { /* optional */ }
  }

  private clearMediaSession(): void {
    if (typeof navigator === 'undefined' || !('mediaSession' in navigator)) return;
    try {
      navigator.mediaSession.metadata = null;
      navigator.mediaSession.playbackState = 'none';
      for (const action of ['play', 'pause', 'seekbackward', 'seekforward', 'seekto'] as const) {
        try { navigator.mediaSession.setActionHandler(action, null); } catch { /* unsupported action */ }
      }
    } catch { /* optional */ }
  }

  /* ---------- preferencias de reproducción ---------- */
  private languageKey(value?: string): string {
    const raw = (value || '').trim().toLowerCase().replaceAll('_', '-');
    if (!raw) return '';
    const base = raw.split('-')[0];
    const aliases: Record<string, string> = {
      spa: 'es', es: 'es', castellano: 'es', español: 'es', espanol: 'es', spanish: 'es',
      eng: 'en', en: 'en', inglés: 'en', ingles: 'en', english: 'en',
      fra: 'fr', fre: 'fr', fr: 'fr', francés: 'fr', frances: 'fr', french: 'fr',
      deu: 'de', ger: 'de', de: 'de', alemán: 'de', aleman: 'de', german: 'de',
      ita: 'it', it: 'it', italiano: 'it', italian: 'it',
      por: 'pt', pt: 'pt', portugués: 'pt', portugues: 'pt', portuguese: 'pt',
      jpn: 'ja', ja: 'ja', japonés: 'ja', japones: 'ja', japanese: 'ja',
      kor: 'ko', ko: 'ko', coreano: 'ko', korean: 'ko',
      rus: 'ru', ru: 'ru', ruso: 'ru', russian: 'ru',
    };
    return aliases[base] || base;
  }

  private filterPreferredTrackChoices(choices: TrackChoice[], kind: 'audio' | 'subtitle'): TrackChoice[] {
    const prefs = this.activePrefs();
    if (!prefs.onlyPreferredTracks || !choices.length) return choices;
    const preferred = kind === 'audio'
      ? (prefs.audioLanguage === 'original' ? '' : prefs.audioLanguage)
      : (prefs.subtitleLanguage === 'off' ? '' : prefs.subtitleLanguage);
    if (!preferred) {
      if (kind === 'subtitle' && prefs.subtitleLanguage === 'off') return [];
      return choices;
    }
    const matched = choices.filter(choice => choice.lang === preferred);
    return matched.length ? matched : choices;
  }

  private maybeApplyAudioPreference(): void {
    if (this.audioPreferencesApplied || !this.audioChoices().length) return;
    this.audioPreferencesApplied = true;
    const prefs = this.activePrefs();
    const remembered = prefs.rememberTracks ? this.rememberedAudioLanguage : '';
    const desired = remembered || (prefs.audioLanguage === 'original' ? '' : prefs.audioLanguage);
    if (!desired) return;
    const choice = this.audioChoices().find(candidate => !candidate.disabled && candidate.lang === desired);
    if (choice) this.selectAudioChoice(choice.key, true);
  }

  private maybeApplySubtitlePreference(): void {
    if (this.subtitlePreferencesApplied) return;
    this.subtitlePreferencesApplied = true;
    if (this.selectedSubtitle().startsWith('external:') || this.selectedSubtitle().startsWith('server:')) return;
    const prefs = this.activePrefs();
    const remembered = prefs.rememberTracks ? this.rememberedSubtitleLanguage : '';
    const desired = remembered || prefs.subtitleLanguage;
    if (desired === 'off' || !desired) {
      if (desired === 'off') this.selectSubtitleChoice('off', true);
      return;
    }
    const choices = this.subtitleChoices().filter(candidate => !candidate.disabled && candidate.lang === desired);
    if (!choices.length) {
      this.selectSubtitleChoice('off', true);
      return;
    }
    const preferForced = prefs.rememberTracks && remembered ? this.rememberedSubtitleForced : prefs.forcedSubtitles;
    const choice = (preferForced ? choices.find(candidate => candidate.forced) : choices.find(candidate => !candidate.forced)) || choices[0];
    if (choice) this.selectSubtitleChoice(choice.key, true);
  }

  private selectAudioChoice(key: string, initial = false): void {
    if (!key || key.startsWith('server:')) return;
    if (key.startsWith('hls-audio:') && this.hls) {
      const index = Number(key.slice(10));
      if (!Number.isInteger(index)) return;
      this.hls.audioTrack = index;
    } else if (key.startsWith('native-audio:')) {
      const tracks = (this.videoRef?.nativeElement as (HTMLVideoElement & {audioTracks?: NativeAudioTrackList}) | undefined)?.audioTracks;
      const selected = Number(key.slice(13));
      if (tracks && Number.isInteger(selected)) {
        for (let i = 0; i < tracks.length; i++) tracks[i].enabled = i === selected;
      }
    }
    this.selectedAudio.set(key);
    if (!initial) this.syncTrackSelectValues();
  }

  private selectSubtitleChoice(key: string, initial = false): void {
    if (!key || key.startsWith('server:')) return;
    if (this.hls) {
      const index = key.startsWith('hls-subtitle:') ? Number(key.slice(13)) : -1;
      this.hls.subtitleTrack = Number.isInteger(index) ? index : -1;
      this.hls.subtitleDisplay = key !== 'off' && Number.isInteger(index) && index >= 0;
    }
    if (key === 'off') this.clearSubtitleCues();
    this.selectedSubtitle.set(key || 'off');
    if (key.startsWith('native-subtitle:') || key.startsWith('hls-subtitle:')) this.applyNativeSubtitleOffset();
    else this.applyNativeSubtitleRendering('', false);
    if (!initial) this.syncTrackSelectValues();
  }

  private rememberTrackChoice(kind: 'audio' | 'subtitle', key: string): void {
    if (!this.activePrefs().rememberTracks) return;
    if (kind === 'audio') {
      const choice = this.audioChoices().find(candidate => candidate.key === key);
      if (choice && !choice.disabled) {
        this.rememberedAudioLanguage = choice.lang || '';
        this.rememberedAudioForced = !!choice.forced;
      }
      return;
    }
    if (key === 'off') {
      this.rememberedSubtitleLanguage = 'off';
      this.rememberedSubtitleForced = false;
      return;
    }
    const choice = this.subtitleChoices().find(candidate => candidate.key === key);
    if (choice && !choice.disabled) {
      this.rememberedSubtitleLanguage = choice.lang || '';
      this.rememberedSubtitleForced = !!choice.forced;
    }
  }

  playbackRateLabel(value = this.playbackRate()): string {
    return `${String(value).replace('.', ',')}×`;
  }

  subtitleCueColor(): string {
    const color = this.activePrefs().subtitleStyle.color;
    return color === 'menta' ? '#7FE0B8' : color === 'amber' ? '#F4D58D' : '#F6F1E9';
  }
  subtitleCueBackground(): string {
    const background = this.activePrefs().subtitleStyle.background;
    return background === 'none' ? 'transparent' : background === 'soft' ? 'rgba(8, 8, 12, 0.38)' : 'rgba(8, 8, 12, 0.72)';
  }
  subtitleCueWeight(): string { return this.activePrefs().subtitleStyle.bold ? '750' : '600'; }
  subtitleCueShadow(): string { return this.activePrefs().subtitleStyle.outline ? '0 1px 2px rgba(0,0,0,.95), 0 0 8px rgba(0,0,0,.6)' : 'none'; }
  subtitleCueSize(): string { const size = this.activePrefs().subtitleStyle.size; return size === 'S' ? '0.85em' : size === 'L' ? '1.2em' : '1em'; }
  subtitleCuePosition(): 'down' | 'center' | 'up' { return this.activePrefs().subtitleStyle.position; }
  stillWatchingMessage(): string {
    const every = Math.max(2, this.activePrefs().stillWatchingEvery || 3);
    return `Llevas ${every} episodios seguidos de ${this.playbackState.title() || 'esta serie'}. Pulsa para continuar donde lo dejaste.`;
  }

  applyPlaybackRate(): void {
    const video = this.videoRef?.nativeElement;
    if (!video) return;
    const rate = this.playbackRate();
    if (!Number.isFinite(rate) || rate <= 0) return;
    try { if (video.playbackRate !== rate) video.playbackRate = rate; } catch { /* some streams clamp playbackRate */ }
  }

  cyclePlaybackRate(): void {
    const current = this.playbackRate();
    const index = PLAYBACK_RATES.indexOf(current as (typeof PLAYBACK_RATES)[number]);
    const next = PLAYBACK_RATES[(index + 1) % PLAYBACK_RATES.length];
    this.setPlaybackRate(next);
  }
  setPlaybackRate(rate: number): void {
    if (!PLAYBACK_RATES.includes(rate as (typeof PLAYBACK_RATES)[number])) return;
    this.playbackRate.set(rate);
    this.applyPlaybackRate();
    this.revealControls();
  }

  /* ---------- maratón y siguiente episodio ---------- */
  autoplayWindowVisible(): boolean {
    const prefs = this.activePrefs();
    if (!prefs.autoplayNext || this.playbackState.kind() !== 'episode' || this.failed() || this.loading() || this.stillWatchingOpen()) return false;
    if (this.nextEpisodeStatus() !== 'ready' || !this.nextEpisode()) return false;
    return prefs.nextEpisodeTrigger === 'end' ? this.naturalEndState() : this.creditOfferCardVisible();
  }

  private shouldPromptStillWatching(): boolean {
    const prefs = this.activePrefs();
    if (!prefs.stillWatching || this.playbackState.kind() !== 'episode') return false;
    const seriesId = this.playbackState.seriesId() || '';
    if (!seriesId) return false;
    const every = Math.max(2, Math.min(10, Math.trunc(prefs.stillWatchingEvery || 3)));
    return this.bingeSession.completedCount(seriesId) >= every;
  }

  confirmStillWatching(): void {
    this.stillWatchingOpen.set(false);
    this.bingeSession.resetSeries();
    this.nextEpisodeCountdownKey = '';
    void this.playNextEpisode();
  }

  cancelStillWatching(): void {
    this.stillWatchingOpen.set(false);
    void this.exit();
  }

  @HostListener('document:fullscreenchange')
  onDocumentFullscreenChange(): void {
    this.syncFullscreen();
  }

  @HostListener('document:click', ['$event'])
  closeControlPickersOnOutsideClick(event: MouseEvent): void {
    const target = event.target;
    if (target instanceof Element && target.closest('details.track-picker,details.version-picker')) return;
    if (this.playerSurfaceRef?.nativeElement.querySelector('details.track-picker[open],details.version-picker[open]')) this.closeControlPickers();
  }

  @HostListener('document:keydown.escape', ['$event'])
  exitCssFullscreenOnEscape(event: KeyboardEvent): void {
    if (this.confirmOpen() || event.defaultPrevented || this.controlSheetOpen()) return;
    const openPicker = this.playerSurfaceRef?.nativeElement.querySelector<HTMLDetailsElement>('details.track-picker[open],details.version-picker[open]');
    if (openPicker) {
      event.preventDefault();
      const summary = openPicker.querySelector<HTMLElement>('summary');
      openPicker.open = false;
      this.revealControls();
      summary?.focus();
      return;
    }
    if (!this.cssFullscreen()) return;
    event.preventDefault();
    this.cssFullscreen.set(false);
    this.syncFullscreen();
    this.revealControls();
  }

  ngOnInit(): void {
    this.playbackPreferences.load();
    window.addEventListener('offline', this.onLiveOffline);
    window.addEventListener('online', this.onLiveResume);
    window.addEventListener('pageshow', this.onLiveResume);
    document.addEventListener('visibilitychange', this.onLiveResume);
    this.pictureInPictureSupported.set(typeof document !== 'undefined' && document.pictureInPictureEnabled === true && typeof HTMLVideoElement !== 'undefined' && 'requestPictureInPicture' in HTMLVideoElement.prototype);
    this.destroyRef.onDestroy(() => {
      window.removeEventListener('offline', this.onLiveOffline);
      window.removeEventListener('online', this.onLiveResume);
      window.removeEventListener('pageshow', this.onLiveResume);
      document.removeEventListener('visibilitychange', this.onLiveResume);
    });
    const initial = this.route.snapshot;
    void this.handleRouteSelection(String(initial.data['screen'] || ''), String(initial.data['contentKind'] || ''), initial.paramMap.get('sourceId'), initial.paramMap.get('itemId'), initial.paramMap.get('episodeId'));
    this.router.events.pipe(filter((event): event is NavigationEnd => event instanceof NavigationEnd), takeUntilDestroyed(this.destroyRef)).subscribe(() => {
      const snapshot = this.route.snapshot;
      void this.handleRouteSelection(String(snapshot.data['screen'] || ''), String(snapshot.data['contentKind'] || ''), snapshot.paramMap.get('sourceId'), snapshot.paramMap.get('itemId'), snapshot.paramMap.get('episodeId'));
    });
  }

  toggleLiveChannelList(event?: Event): void {
    if (this.liveChannelListOpen()) {
      this.closeLiveChannelList(true);
      this.revealControls();
      return;
    }
    const initialTab: 'event' | 'all' = this.liveEventActive() && this.liveEventHasOtherSignals() ? 'event' : 'all';
    this.openLiveChannelPanel(initialTab, event);
  }

  openLiveEventPanel(event?: Event): void {
    if (!this.liveEventActive() || !this.liveEventHasOtherSignals()) return;
    if (this.liveChannelListOpen() && this.liveChannelPanelTab() === 'event') {
      this.closeLiveChannelList(true);
      this.revealControls();
      return;
    }
    this.openLiveChannelPanel('event', event);
  }

  selectLiveChannelPanelTab(tab: 'event' | 'all'): void {
    if (!this.liveChannelListOpen() || this.liveChannelPanelTab() === tab) return;
    this.liveChannelPanelTab.set(tab);
    this.revealControls();
    this.timers.clearTimeout('controlHide');
    if (tab === 'all') {
      if (!this.liveChannelNavigation() && !this.liveChannelNavigationLoading()) this.loadLiveChannelNavigation();
      if (!this.liveChannelItems().length) this.loadLiveChannelList();
      this.timers.setTimeout('channelFocus', () => this.liveChannelSearchInputElement()?.focus(), 0);
    } else {
      this.focusLiveEventPanel();
    }
  }

  private openLiveChannelPanel(tab: 'event' | 'all', event?: Event): void {
    this.liveTuneTrigger = event?.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    this.controlsVisible.set(true);
    this.timers.clearTimeout('controlHide');
    this.liveChannelPanelTab.set(tab);
    this.liveChannelListOpen.set(true);
    if (tab === 'all') {
      if (!this.liveChannelNavigation() && !this.liveChannelNavigationLoading()) this.loadLiveChannelNavigation();
      if (!this.liveChannelItems().length) this.loadLiveChannelList();
      this.timers.setTimeout('channelFocus', () => this.liveChannelSearchInputElement()?.focus(), 0);
    } else {
      this.focusLiveEventPanel();
    }
  }

  private focusLiveEventPanel(): void {
    this.timers.setTimeout('channelFocus', () => {
      const surface = this.playerSurfaceRef?.nativeElement;
      const target = surface?.querySelector<HTMLElement>('.live-event-signal:not(:disabled)')
        || surface?.querySelector<HTMLElement>('.live-tune-close');
      target?.focus();
    }, 0);
  }

  onLiveChannelEscape(event: Event): void {
    if (!this.liveChannelListOpen()) return;
    event.preventDefault();
    event.stopPropagation();
    this.closeLiveChannelList(true);
    this.revealControls();
  }

  setLiveChannelSearch(event: Event): void {
    this.liveChannelSearch.set((event.currentTarget as HTMLInputElement).value.slice(0, 100));
    this.timers.clearTimeout('channelSearch');
    this.timers.setTimeout('channelSearch', () => this.loadLiveChannelList(), 250);
  }

  liveChannelOptions(): CatalogItem[] {
    const query = this.liveChannelSearch().trim().toLocaleLowerCase();
    const normalize = (value: string) => value.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLocaleLowerCase().replace(/[^\p{L}\p{N}]+/gu, ' ').trim();
    const normalizedQuery = normalize(query);
    return this.liveChannelItems().filter(item => item.kind === 'live' && (!normalizedQuery || normalize(item.title).includes(normalizedQuery)));
  }

  liveEventScheduleLabel(): string {
    const event = this.liveEventActive();
    return event ? liveEventWhenLabel(event.date, event.time) : '';
  }

  liveEventChannelMark(channelName: string): string {
    const words = channelName.replace(/[^A-Za-z0-9+]+/g, ' ').trim().split(/\s+/).filter(Boolean);
    if (!words.length) return 'TV';
    if (words.length === 1) return words[0].slice(0, 3).toUpperCase();
    return words.slice(0, 2).map(word => word[0]).join('').toUpperCase();
  }

  liveEventVariantLabel(variant: CatalogItem, variants: CatalogItem[]): string {
    const label = this.displayPlaybackTitle(variant.title, 'live');
    const duplicates = variants.filter(candidate => this.displayPlaybackTitle(candidate.title, 'live') === label);
    if (duplicates.length <= 1) return label;
    const occurrence = duplicates.findIndex(candidate => candidate.id === variant.id) + 1;
    return `${label} · Opción ${occurrence}`;
  }

  liveEventQuality(variant: CatalogItem): string {
    return inferMediaQuality(variant.title) || 'Señal';
  }

  liveEventVariantMeta(variant: CatalogItem): string {
    return variant.categoryName || 'Señal del proveedor';
  }

  isCurrentLiveEventVariant(variantId: string): boolean {
    return this.liveEventActive()?.variantId === variantId;
  }

  liveEventSignalAriaLabel(channelName: string, variant: CatalogItem, variants: CatalogItem[]): string {
    const quality = this.liveEventQuality(variant);
    const title = this.liveEventVariantLabel(variant, variants);
    const current = this.isCurrentLiveEventVariant(variant.id) ? ' · En emisión' : '';
    return `${channelName} · ${quality} · ${title}${current}`;
  }

  currentLiveSourceId(): string {
    return this.liveSourceId();
  }
  currentLiveItemId(): string {
    return this.liveItemId();
  }
  formatChannelNumber(value: number): string {
    return Number.isFinite(value) && value > 0 ? Math.floor(value).toLocaleString('es-ES') : '';
  }
  liveChannelPositionLabel(): string {
    const navigation = this.liveChannelNavigation();
    if (!navigation || navigation.number <= 0 || navigation.total <= 0) return '';
    return `Canal ${this.formatChannelNumber(navigation.number)} de ${this.formatChannelNumber(navigation.total)}`;
  }
  liveZapTarget(direction: 'previous' | 'next'): CatalogItem | undefined {
    const navigation = this.liveChannelNavigation();
    return direction === 'previous' ? navigation?.previous : navigation?.next;
  }
  private liveZapNumber(direction: 'previous' | 'next'): number {
    const navigation = this.liveChannelNavigation();
    if (!navigation || navigation.number <= 0 || navigation.total <= 1) return 0;
    return direction === 'previous'
      ? (navigation.number === 1 ? navigation.total : navigation.number - 1)
      : (navigation.number === navigation.total ? 1 : navigation.number + 1);
  }
  liveZapLabel(direction: 'previous' | 'next'): string {
    const base = direction === 'previous' ? 'Canal anterior' : 'Canal siguiente';
    const target = this.liveZapTarget(direction);
    if (!target) return base;
    const number = this.liveZapNumber(direction);
    const title = this.displayPlaybackTitle(target.title, 'live');
    return number > 0 ? `${base}: ${this.formatChannelNumber(number)} · ${title}` : `${base}: ${title}`;
  }
  canZapLiveChannel(direction: 'previous' | 'next'): boolean {
    return !!this.liveZapTarget(direction) && !this.liveChannelNavigationLoading() && !this.liveChannelSelectionPending() && !this.closing;
  }
  async zapLiveChannel(direction: 'previous' | 'next'): Promise<void> {
    const target = this.liveZapTarget(direction);
    if (!target || !this.canZapLiveChannel(direction)) return;
    await this.switchLiveChannel(target);
  }
  liveChannelNumberFor(channel: CatalogItem): string {
    const number = this.liveChannelListNumbers()[channel.id];
    return number && number > 0 ? this.formatChannelNumber(number) : '';
  }
  loadMoreLiveChannels(): void {
    if (this.liveChannelListLoading() || !this.liveChannelListHasMore()) return;
    this.loadLiveChannelList(this.liveChannelListPage() + 1, true);
  }

  loadLiveChannelList(page = 1, append = false): void {
    const sourceId = this.currentLiveSourceId();
    const channelId = this.currentLiveItemId();
    if (!sourceId) return;
    const generation = ++this.liveChannelGeneration;
    this.liveChannelRequest?.unsubscribe();
    this.liveChannelListLoading.set(true);
    this.liveChannelListError.set('');
    if (!append) {
      this.liveChannelListHasMore.set(false);
      this.liveChannelListPage.set(1);
      this.liveChannelItems.set([]);
      this.liveChannelListNumbers.set({});
    }
    const isCurrent = () => generation === this.liveChannelGeneration && this.currentLiveSourceId() === sourceId && this.currentLiveItemId() === channelId && !this.closing;
    const source$ = this.liveChannelSource?.id === sourceId
      ? of(this.liveChannelSource)
      : this.api.sources().pipe(map(({ sources }) => sources.length === 1 && sources[0].id === sourceId ? sources[0] : null));
    const query = this.liveChannelSearch().trim();
    this.liveChannelRequest = source$.pipe(switchMap(source => {
      if (!source || !isCurrent()) return of(null);
      this.liveChannelSource = source;
      const active$ = !append && channelId
        ? this.api.item(sourceId, 'live', channelId).pipe(catchError(() => of(null)))
        : of(null);
      return forkJoin({ page: this.api.items(sourceId, 'live', '', '', page, query), active: active$ });
    }), takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        if (!isCurrent()) return;
        if (!result) this.liveChannelListError.set('La fuente ya no está disponible.');
        else {
          const candidates = [...(result.active ? [result.active] : []), ...result.page.items];
          if (append) {
            const existing = new Set(this.liveChannelItems().map(item => item.id));
            this.liveChannelItems.update(items => [...items, ...candidates.filter(item => !existing.has(item.id))]);
          } else this.liveChannelItems.set(candidates.filter((item, index, all) => all.findIndex(value => value.id === item.id) === index));
          const numbers = append ? { ...this.liveChannelListNumbers() } : {};
          const pageOffset = (result.page.page - 1) * result.page.pageSize;
          result.page.items.forEach((item, index) => { numbers[item.id] = pageOffset + index + 1; });
          if (result.active?.id) {
            const current = this.liveChannelNavigation();
            const activeNumber = current?.current?.id === result.active.id ? current.number : numbers[result.active.id];
            if (activeNumber) numbers[result.active.id] = activeNumber;
          }
          this.liveChannelListNumbers.set(numbers);
          this.liveChannelListPage.set(result.page.page);
          this.liveChannelListHasMore.set(result.page.page * result.page.pageSize < result.page.total);
        }
        this.liveChannelListLoading.set(false);
      },
      error: () => {
        if (!isCurrent()) return;
        this.liveChannelListError.set('No se pudo cargar la lista de canales.');
        this.liveChannelListLoading.set(false);
      },
    });
  }

  closeLiveChannelList(restoreFocus = false): void {
    const trigger = this.liveTuneTrigger;
    this.liveTuneTrigger = null;
    this.liveChannelGeneration++;
    this.liveChannelRequest?.unsubscribe();
    this.liveChannelRequest = undefined;
    this.timers.clearTimeout('channelSearch');
    this.liveChannelListOpen.set(false);
    this.liveChannelListLoading.set(false);
    this.liveChannelListHasMore.set(false);
    this.liveChannelListPage.set(1);
    this.liveChannelItems.set([]);
    this.liveChannelListNumbers.set({});
    this.liveChannelSource = undefined;
    this.liveChannelPanelTab.set('all');
    if (restoreFocus) {
      this.timers.setTimeout('channelFocus', () => {
        const target = trigger?.isConnected ? trigger : this.liveChannelToggleElement();
        target?.focus();
      }, 0);
    }
  }

  async switchLiveChannel(channel: CatalogItem): Promise<void> {
    await this.switchLivePlayback(channel);
  }

  async switchLiveEventSignal(channelName: string, variant: CatalogItem): Promise<void> {
    const current = this.liveEventContext();
    if (!current || variant.kind !== 'live' || variant.id === this.currentLiveItemId() || this.liveChannelSelectionPending()) return;
    const nextContext = selectLiveEventVariant(current, channelName, variant.id);
    if (!nextContext) return;
    await this.switchLivePlayback(variant, nextContext);
  }

  private async switchLivePlayback(channel: CatalogItem, nextEventContext?: LiveEventContext): Promise<void> {
    const sourceId = this.currentLiveSourceId();
    const currentId = this.currentLiveItemId();
    if (!sourceId || channel.kind !== 'live' || channel.id === currentId || this.liveChannelSelectionPending()) return;
    this.liveChannelSelectionPending.set(true);
    this.liveChannelRequest?.unsubscribe();
    this.liveChannelNavigationError.set('');
    const isCurrent = () => !this.closing && this.currentLiveSourceId() === sourceId && this.currentLiveItemId() === currentId;
    try {
      let source = this.liveChannelSource?.id === sourceId ? this.liveChannelSource : undefined;
      if (!source) {
        const { sources } = await firstValueFrom(this.api.sources());
        source = sources.find(item => item.id === sourceId);
      }
      if (!isCurrent()) return;
      if (!source) {
        this.liveChannelNavigationError.set('La fuente ya no está disponible.');
        if (this.liveChannelListOpen()) this.liveChannelListError.set('La fuente ya no está disponible.');
        return;
      }
      this.liveChannelSource = source;
      const destination = await this.contentRoutes.item(source, channel);
      if (!isCurrent()) return;
      const state = nextEventContext ? { ...this.returnContext(source.id), liveEvent: nextEventContext } : this.returnContext(source.id);
      const navigated = await this.router.navigateByUrl(destination, { state });
      if (!navigated && isCurrent()) throw new Error('NAVIGATION_FAILED');
    } catch {
      if (isCurrent()) {
        this.liveChannelNavigationError.set('No se pudo abrir el canal. Inténtalo de nuevo.');
        if (this.liveChannelListOpen()) this.liveChannelListError.set('No se pudo abrir el canal. Inténtalo de nuevo.');
      }
    } finally {
      if (isCurrent()) this.liveChannelSelectionPending.set(false);
    }
  }

  private resetLiveChannelNavigation(): void {
    this.liveChannelNavigationGeneration++;
    this.liveChannelNavigationRequest?.unsubscribe();
    this.liveChannelNavigationRequest = undefined;
    this.liveChannelNavigation.set(null);
    this.liveChannelNavigationLoading.set(false);
    this.liveChannelNavigationError.set('');
  }
  private clearLiveChannelContext(): void {
    this.liveSourceId.set('');
    this.liveItemId.set('');
    this.liveChannelSelectionPending.set(false);
    this.closeLiveChannelList();
    this.resetLiveChannelNavigation();
    this.clearLiveEventContext();
  }
  private clearLiveEventContext(): void {
    this.liveEventContext.set(null);
    this.liveChannelPanelTab.set('all');
    this.syncMediaSessionMetadata();
  }
  private setLiveEventContext(context: LiveEventContext | null): void {
    this.liveEventContext.set(context);
    if (!context) this.liveChannelPanelTab.set('all');
    this.syncMediaSessionMetadata();
  }
  private loadLiveChannelNavigation(): void {
    const sourceId = this.currentLiveSourceId();
    const channelId = this.currentLiveItemId();
    if (!sourceId || !channelId) return;
    const generation = ++this.liveChannelNavigationGeneration;
    this.liveChannelNavigationRequest?.unsubscribe();
    this.liveChannelNavigationLoading.set(true);
    this.liveChannelNavigationError.set('');
    const isCurrent = () => generation === this.liveChannelNavigationGeneration && this.currentLiveSourceId() === sourceId && this.currentLiveItemId() === channelId && !this.closing;
    this.liveChannelNavigationRequest = this.api.liveChannelNavigation(sourceId, channelId).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: navigation => {
        if (!isCurrent()) return;
        this.liveChannelNavigation.set(navigation);
        this.liveChannelNavigationLoading.set(false);
        if (navigation.current?.id && navigation.number > 0) {
          this.liveChannelListNumbers.update(numbers => ({ ...numbers, [navigation.current.id]: navigation.number }));
        }
      },
      error: () => {
        if (!isCurrent()) return;
        this.liveChannelNavigation.set(null);
        this.liveChannelNavigationLoading.set(false);
        this.liveChannelNavigationError.set('No se pudieron cargar los canales cercanos.');
      },
    });
  }
  private activatePlayback(playback: Playback): void {
    const prefs = this.playbackPreferences.preferences();
    this.activePrefs.set({ ...prefs, subtitleStyle: { ...prefs.subtitleStyle } });
    this.playbackRate.set(prefs.playbackSpeed);
    const incomingSeries = this.playbackState.kind() === 'episode' ? (this.playbackState.seriesId() || '') : '';
    if (!prefs.rememberTracks || incomingSeries !== this.lastEpisodeSeriesId || this.playbackState.kind() !== 'episode') {
      this.rememberedAudioLanguage = '';
      this.rememberedAudioForced = false;
      this.rememberedSubtitleLanguage = '';
      this.rememberedSubtitleForced = false;
    }
    this.lastEpisodeSeriesId = incomingSeries;
    this.bingeSession.startSeries(incomingSeries || null);
    this.audioPreferencesApplied = false;
    this.subtitlePreferencesApplied = false;
    this.autoSkippedSegments.clear();
    this.stillWatchingOpen.set(false);
    this.stopPlaybackTimers();
    this.closeLiveChannelList();
    this.liveChannelSelectionPending.set(false);
    this.closing = false;
    this.finalProgressConfirmed = false;
    this.finalSnapshot = undefined;
    this.progressSequence = 0;
    this.progressSave = Promise.resolve();
    this.heartbeatInFlight = false;
    this.heartbeatRequest?.unsubscribe(); this.heartbeatRequest = undefined;
    this.liveRecoveryBudget.reset(); this.liveRecoveryInFlight = false; this.liveMediaRecoveryUsed = false;
    this.lastLiveAdvanceAt = this.playbackState.kind() === 'live' ? Date.now() : 0;
    this.previousLivePosition = -1; this.userPausedLive = false; this.heartbeatReopenPending = false;
    this.timers.clearTimeout('stall');
    this.timers.clearTimeout('liveResume');
    this.timers.clearTimeout('liveRecoveryTimeout');
    this.timers.clearTimeout('liveRecoveryAction');
    const liveEvent = this.playbackState.kind() === 'live' ? this.liveEventContext() : null;
    const liveEventKey = liveEvent ? `${liveEvent.userId}:${liveEvent.sourceId}:${liveEvent.eventId}` : '';
    if (liveEventKey !== this.liveFallbackEventKey) {
      this.liveFallbackEventKey = liveEventKey;
      this.liveFallbackHops = 0;
      this.liveFallbackTried.clear();
    }
    this.liveStateLabel.set('Conectando');
    this.heartbeatWarning.set(false);
    this.traktSyncWarning.set('');
    this.traktScrobbleState = 'idle';
    this.automaticFallbackAttempted = false;
    this.transcodeRequested = false;
    this.transcoding.set(false); this.transcodeBusy.set(false); this.transcodeDuration.set(0); this.transcodeOffset.set(0); this.shownPosition.set(0); this.timelinePreview.set(null);
    this.audioChoices.set([]); this.subtitleChoices.set([]); this.selectedAudio.set(''); this.selectedSubtitle.set('off'); this.tracksMessage.set(''); this.tracksBusy.set(false); this.inspectedTracks = []; this.trackRevision = '';
    this.externalSearchGeneration++; this.externalSubtitle.set(null); this.externalSubtitleResults.set([]); this.externalSubtitleCues = []; this.externalSearchBusy.set(false); this.externalSearchMessage.set(''); this.externalDownloadBusy.set(false);
    this.externalSubtitleLanguages.set(this.defaultExternalSubtitleLanguages()); this.subtitleOffset.set(0); this.serverSubtitleCues = []; this.stopNativeCueMirror(); this.nativeMirrorKey = '';
    this.subtitleAutoSyncGeneration++; this.subtitleAutoSyncBusy.set(false); this.subtitleAutoSyncApplied.set(false); this.subtitleAutoSyncMessage.set(''); this.externalSubtitleBaseCues = [];
    this.transcodeSelection = {}; this.transcodeGeneration = ''; this.generationSubtitleTrackId = ''; this.autoTrackInspectionAttempted = false; this.autoTrackInspectionScheduled = false; this.autoExternalSubtitleAttempted = false; this.autoExternalSubtitleScheduled = false; this.subtitleSelectionTouched = false; this.controlsVisible.set(true);
    this.resetMediaInfo();
    this.resetPlaybackVersions();
    this.resetLiveChannelNavigation();
    this.closeControlPickers();
    this.failed.set(false); this.loading.set(true); this.needsTap.set(false); this.allowExplicitTranscode.set(false);
    this.naturalEndState.set(false); this.nextEpisode.set(null); this.nextEpisodeStatus.set(''); this.nextEpisodeBusy.set(false);
    this.naturalEndPlaybackId = ''; this.naturalEndSavedPlaybackId = ''; this.completionPlaybackId = ''; this.completionPromise = undefined; this.nextEpisodeContext = undefined;
    this.nativeDurationValue.set(0);
    this.resetEpisodeSegments();
    this.sourcePlayback = playback;
    this.setupMediaSession();
    if (this.playbackState.kind() === 'live') this.loadLiveChannelNavigation();
    if (this.playbackState.kind() === 'episode') {
      this.loadEpisodeSegments(playback);
      this.timers.setInterval('episodePrompts', () => this.tickEpisodePrompts(), EPISODE_PROMPT_TICK_MS);
    }
    void this.initializePlayback(playback);
    if (this.playbackState.kind() !== 'live') {
      this.timers.setInterval('heartbeat', () => this.sendHeartbeat(playback.id), 5_000);
      this.ensureProgressTimer();
    } else {
      this.timers.setInterval('heartbeat', () => this.sendHeartbeat(playback.id), 5_000);
      this.timers.setInterval('watchdog', () => this.superviseLiveProgress(playback.id), 2_000);
    }
  }

  private sendHeartbeat(playbackId: string): void {
    if (this.failed()) return;
    if (this.heartbeatInFlight || this.closing || this.playbackState.playback()?.id !== playbackId) return;
    if (navigator.onLine === false) {
      this.heartbeatWarning.set(true);
      if (this.playbackState.kind() === 'live') this.liveStateLabel.set('Sin conexión');
      return;
    }
    this.heartbeatInFlight = true;
    this.heartbeatRequest = this.api.heartbeatPlayback(playbackId).pipe(timeout({ first: 5_000 }), takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.heartbeatInFlight = false; this.heartbeatWarning.set(false); this.heartbeatRequest = undefined;
        if (this.playbackState.kind() === 'live' && !this.failed() && !this.loading() && this.isPlaying() && !this.userPausedLive
          && ['Reconectando', 'Recuperando sesión'].includes(this.liveStateLabel())) {
          this.liveStateLabel.set('Reproduciendo');
        }
      },
      error: error => {
        this.heartbeatInFlight = false;
        this.heartbeatRequest = undefined;
        if (this.playbackState.playback()?.id === playbackId) this.handleHeartbeatError(error);
      },
    });
  }

  private async handleRouteSelection(screen: string, rawKind: string, sourceId: string | null, itemId: string | null, episodeId: string | null, force = false): Promise<void> {
    const observedUrl = this.router.url;
    if (!force && this.routeObservedUrl === observedUrl) return;
    this.routeObservedUrl = observedUrl;
    const navigationState = window.history.state as { liveEvent?: unknown } | null;
    this.invalidLink.set(false);
    if (screen === 'legacy-player') { if (!this.legacyAdopting) await this.adoptLegacyPlayer(); return; }
    this.legacyAdopting = false;
    if (screen !== 'playback') {
      this.clearLiveEventContext();
      if (!this.playbackState.playback()) void this.router.navigateByUrl('/');
      return;
    }
    const kind = rawKind as CatalogKind;
    if (kind === 'live' || kind === 'movie' || kind === 'series') {
      this.playbackState.kind.set(kind === 'series' ? 'episode' : kind);
      if (!this.playbackState.playback()) this.playbackState.title.set('');
    }
    const legacy = this.route.snapshot.data['legacy'] === true;
    let parsedItem = legacy ? (itemId && /^[0-9]{1,32}$/.test(itemId) ? { id: itemId, slug: '' } : null)
      : this.contentRoutes.parseRef(this.route.snapshot.paramMap.get(kind === 'series' ? 'seriesRef' : 'itemRef'));
    const parsedEpisode = legacy ? null : this.contentRoutes.parseEpisodeRef(this.route.snapshot.paramMap.get('episodeRef'));
    if (!['live', 'movie', 'series'].includes(kind) || !parsedItem || kind === 'series' && !legacy && !parsedEpisode || kind === 'series' && legacy && (!episodeId || !/^[0-9]{1,32}$/.test(episodeId)) || kind !== 'series' && (parsedEpisode || episodeId)) {
      await this.rejectRouteSelection('Este enlace no es válido. Busca el título en tu catálogo para abrirlo de nuevo.');
      return;
    }
    const pendingSuffix = `:${kind}:${parsedItem.id}:${legacy ? episodeId || '' : parsedEpisode?.id || ''}`;
    if (!legacy) {
      const query = this.router.parseUrl(this.router.url).queryParamMap;
      const keys = Object.keys(this.router.parseUrl(this.router.url).queryParams);
      if (!this.contentRoutes.validOrigin(query.get('o')) || query.getAll('o').length !== 1 || keys.some(value => value !== 'o' && value !== 'temporada') || query.getAll('temporada').length > 1 || query.get('temporada') !== null && (kind !== 'series' || !/^[0-9]{1,6}$/.test(query.get('temporada') || ''))) { await this.rejectRouteSelection('El origen o los parámetros del enlace no son válidos.'); return; }
    } else {
      const query = this.router.parseUrl(this.router.url).queryParamMap;
      const keys = Object.keys(this.router.parseUrl(this.router.url).queryParams);
      if (keys.some(value => value !== 'season') || query.getAll('season').length > 1 || query.get('season') !== null && (kind !== 'series' || !/^[0-9]{1,6}$/.test(query.get('season') || ''))) { await this.rejectRouteSelection('Los parámetros del enlace antiguo no son válidos.'); return; }
    }
    if (!force && this.selectionPendingKey.endsWith(pendingSuffix)) {
      const pendingSource = this.pendingSelection?.sourceId;
      const sameOrigin = legacy ? pendingSource === sourceId
        : !!pendingSource && await this.contentRoutes.origin(pendingSource) === this.route.snapshot.queryParamMap.get('o');
      if (sameOrigin && observedUrl === this.router.url) return;
    }
    const generation = ++this.routeGeneration;
    const activeBeforeSourceCheck = this.playbackState.playback();
    if (activeBeforeSourceCheck && !await this.samePlaybackIdentity(observedUrl)) {
      if (!await this.closeActivePlayback()) return;
      if (generation !== this.routeGeneration || observedUrl !== this.router.url) return;
    }
    let sourcesResult: { sources: Source[] };
    try { sourcesResult = await firstValueFrom(this.api.sources()); }
    catch {
      if (generation !== this.routeGeneration || observedUrl !== this.router.url) return;
      this.sourceLookupFailed = true;
      this.clearLiveChannelContext();
      this.failed.set(true); this.loading.set(false); this.failureTitle.set('No se pudo consultar la fuente');
      this.failureDetail.set('Comprueba la conexión e inténtalo de nuevo.');
      return;
    }
    const retryingSourceLookup = this.sourceLookupFailed;
    this.sourceLookupFailed = false;
    if (generation !== this.routeGeneration || observedUrl !== this.router.url) return;
    const sources = sourcesResult?.sources || [];
    if (sources.length !== 1) { await this.rejectRouteSelection(sources.length ? 'La cuenta tiene más de una fuente activa y no se puede resolver este enlace.' : 'La fuente de este enlace ya no está disponible. Vuelve al catálogo para generar un enlace actual.', generation); return; }
    const source = sources[0];
    if (activeBeforeSourceCheck && this.playbackState.sourceId() !== source.id && !await this.closeActivePlayback()) return;
    if (legacy ? source.id !== sourceId : await this.contentRoutes.origin(source.id) !== this.route.snapshot.queryParamMap.get('o')) { await this.rejectRouteSelection('El origen del enlace no coincide con la fuente activa. Vuelve al catálogo para generar un enlace actual.', generation); return; }
    sourceId = source.id;
    itemId = parsedItem.id;
    episodeId = legacy ? episodeId : parsedEpisode?.id || null;
    if (kind === 'live') {
      const nextEventContext = readLiveEventContext(navigationState?.liveEvent, this.auth.user()?.id || '', source.id, itemId);
      this.setLiveEventContext(nextEventContext);
      const contextChanged = this.liveSourceId() !== source.id || this.liveItemId() !== itemId;
      this.liveSourceId.set(source.id);
      this.liveItemId.set(itemId);
      if (contextChanged) {
        this.closeLiveChannelList();
        this.resetLiveChannelNavigation();
      }
    } else {
      this.clearLiveChannelContext();
    }
    const desiredPlaybackKind: PlaybackKind = episodeId ? 'episode' : kind === 'series' ? 'episode' : kind;
    const desiredItemId = episodeId || itemId;
    const key = `${sourceId}:${kind}:${itemId}:${episodeId || ''}`;
    const active = this.playbackState.playback();
    if (this.selectionPendingKey === key) return;
    if ((!force || retryingSourceLookup) && this.routeKey === key && active && this.sourcePlayback?.id === active.id) {
      if (retryingSourceLookup) { this.failed.set(false); this.loading.set(false); this.failureTitle.set('No se pudo reproducir este contenido'); this.failureDetail.set('Comprueba tu conexión e inténtalo de nuevo.'); }
      void this.canonicalizeActiveRoute(source, kind, itemId, episodeId, generation);
      return;
    }
    if ((!force || retryingSourceLookup) && active && this.playbackState.sourceId() === sourceId && this.playbackState.kind() === desiredPlaybackKind && this.playbackState.itemId() === desiredItemId && this.playbackState.seriesId() === (episodeId ? itemId : undefined)) {
      if (retryingSourceLookup) { this.failed.set(false); this.loading.set(false); this.failureTitle.set('No se pudo reproducir este contenido'); this.failureDetail.set('Comprueba tu conexión e inténtalo de nuevo.'); }
      this.routeKey = key;
      if (this.sourcePlayback?.id !== active.id) this.activatePlayback(active);
      void this.canonicalizeActiveRoute(source, kind, itemId, episodeId, generation);
      return;
    }
    let resumeOverride: number | undefined;
    if (this.pendingVersionResume) {
      const pending = this.pendingVersionResume;
      this.pendingVersionResume = undefined;
      if (pending.key === key) resumeOverride = pending.position;
    }
    this.routeKey = key;
    this.selectionPendingKey = key;
    this.pendingSelection = { sourceId, kind, itemId, episodeId };
    this.closing = true;
    if (!await this.closeActivePlayback()) {
      this.selectionPendingKey = ''; this.pendingSelection = undefined;
      return;
    }
    const pending = this.pendingOpen;
    if (pending) await pending.catch(() => undefined);
    if (generation !== this.routeGeneration) {
      if (this.selectionPendingKey === key) { this.selectionPendingKey = ''; this.pendingSelection = undefined; }
      return;
    }
    this.closing = false;
    const task = this.openSelection(source, kind, itemId, episodeId, parsedEpisode, generation, resumeOverride);
    this.pendingOpen = task;
    try { await task; } finally {
      if (this.pendingOpen === task) this.pendingOpen = undefined;
      if (this.selectionPendingKey === key) { this.selectionPendingKey = ''; this.pendingSelection = undefined; }
    }
  }

  private async canonicalizeActiveRoute(source: Source, kind: CatalogKind, itemId: string, episodeId: string | null, generation: number): Promise<void> {
    try {
      const itemKind = kind === 'series' ? 'series' : kind;
      const item = await firstValueFrom(this.api.item(source.id, itemKind, itemId));
      if (generation !== this.routeGeneration) return;
      let destination: string;
      if (kind === 'movie') destination = await this.contentRoutes.movie(source, item, true);
      else if (kind === 'live') destination = await this.contentRoutes.item(source, item);
      else {
        const { episodes } = await firstValueFrom(this.api.episodes(source.id, itemId));
        if (generation !== this.routeGeneration) return;
        const episode = episodes.find(value => value.id === episodeId);
        if (!episode) return;
        destination = await this.contentRoutes.episode(source, item, episode, episode.season);
      }
      if (generation === this.routeGeneration && this.router.url !== destination) {
        await this.router.navigateByUrl(destination, { replaceUrl: true, state: window.history.state });
      }
    } catch { /* keep the active lease and current URL when normalization cannot be resolved */ }
  }

  private async openSelection(source: Source, kind: CatalogKind, itemId: string, episodeId: string | null, _episodeRef: { id: string; slug: string; season: number; episode: number } | null, generation: number, resumeOverride?: number): Promise<void> {
    const sourceId = source.id;
    this.activeSeason = undefined;
    this.activeEpisodeNumber = undefined;
    let itemTitle = '';
    let mediaFormat = '';
    let seriesItem: CatalogItem | undefined;
    let selectedEpisode: Episode | undefined;
    let playbackKind: PlaybackKind = kind === 'live' ? 'live' : 'movie';
    let playbackItemId = itemId;
    let seriesId: string | undefined;
    try {
      if (episodeId) {
        const series = await firstValueFrom(this.api.item(sourceId, 'series', itemId));
        if (generation !== this.routeGeneration) return;
        seriesItem = series;
        const { episodes } = await firstValueFrom(this.api.episodes(sourceId, itemId));
        if (generation !== this.routeGeneration) return;
        const episode = episodes.find(value => value.id === episodeId);
        if (!episode) { this.showUnavailable('Este episodio no pertenece a la serie solicitada.'); return; }
        selectedEpisode = episode;
        mediaFormat = episode.containerExtension;
        itemTitle = `${series.title} · T${episode.season} E${episode.episode} · ${episode.title}`;
        this.activeSeason = episode.season;
        this.activeEpisodeNumber = episode.episode;
        playbackKind = 'episode'; playbackItemId = episode.id; seriesId = itemId;
      } else {
        if (kind === 'series') { this.showUnavailable('Para reproducir una serie, elige un episodio.'); return; }
        const item = await firstValueFrom(this.api.item(sourceId, kind, itemId));
        if (generation !== this.routeGeneration) return;
        seriesItem = item;
        itemTitle = item.title;
        mediaFormat = item.containerExtension || '';
      }
      if (generation !== this.routeGeneration) return;
      const canonical = kind === 'movie' && seriesItem ? await this.contentRoutes.movie(source, seriesItem, true)
        : kind === 'live' && seriesItem ? await this.contentRoutes.item(source, seriesItem)
        : seriesItem && selectedEpisode ? await this.contentRoutes.episode(source, seriesItem, selectedEpisode, selectedEpisode.season)
        : '';
      if (!canonical) { this.showUnavailable('No se pudo construir el enlace canónico.'); return; }
      if (this.router.url !== canonical) {
        const state = window.history.state;
        await this.router.navigateByUrl(canonical, { replaceUrl: true, state });
        if (generation !== this.routeGeneration || this.closing) return;
      }
      this.playbackState.title.set(this.displayPlaybackTitle(itemTitle, playbackKind));
      this.activeMediaFormat.set(mediaFormat.trim().replace(/^\./, '').toUpperCase());
      const playback = await firstValueFrom(this.api.openPlayback(sourceId, playbackKind, playbackItemId, seriesId));
      if (generation !== this.routeGeneration || this.closing) {
        await this.cleanupPlayback(playback);
        return;
      }
      this.playbackState.set({ ...playback, title: this.displayPlaybackTitle(playback.title || itemTitle, playbackKind) }, sourceId, playbackKind, playbackItemId, seriesId, 0);
      this.progressSyncWarning.set(false);
      if (playbackKind !== 'live') {
        try {
          const { progress } = await firstValueFrom(this.api.progress());
          if (generation !== this.routeGeneration || this.playbackState.playback()?.id !== playback.id) {
            await this.cleanupPlayback(playback);
            return;
          }
          const resume = progress.find(entry => entry.contentKey === playback.contentKey || this.matchesProgressIdentity(entry.identityKeys, playback.identityKeys));
          const position = resume?.positionSeconds || 0;
          this.playbackState.resumePosition.set(position);
          this.playbackState.resumePercent.set(position > 0 ? null : (Number.isFinite(resume?.progressPercent) ? Math.max(0, Math.min(100, resume?.progressPercent || 0)) : null));
        } catch (error) {
          if (error instanceof HttpErrorResponse && error.status === 401) return;
          this.progressSyncWarning.set(true);
        }
      }
      if (resumeOverride !== undefined && resumeOverride > 0) {
        this.playbackState.resumePosition.set(resumeOverride);
        this.playbackState.resumePercent.set(null);
      }
      if (generation !== this.routeGeneration || this.playbackState.playback()?.id !== playback.id) {
        await this.cleanupPlayback(playback);
        return;
      }
      await this.playbackPreferences.ensureLoaded();
      if (generation !== this.routeGeneration || this.playbackState.playback()?.id !== playback.id) {
        await this.cleanupPlayback(playback);
        return;
      }
      this.activatePlayback(playback);
    } catch (error) {
      if (generation !== this.routeGeneration) return;
      await this.showPlaybackError(error, sourceId, generation);
    }
  }

  private async adoptLegacyPlayer(): Promise<void> {
    this.legacyAdopting = true;
    const generation = this.routeGeneration;
    const routeUrl = this.router.url;
    const playback = this.playbackState.playback();
    const sourceId = this.playbackState.sourceId();
    const kind = this.playbackState.kind();
    const itemId = this.playbackState.itemId();
    const seriesId = this.playbackState.seriesId();
    if (!playback || !sourceId || !itemId || kind === 'episode' && !seriesId) {
      if (playback) {
        await this.cleanupPlayback(playback, this.transcodeRequested);
        this.playbackState.clear();
      }
      this.noticeLegacyFallback();
      return;
    }
    let result: { sources: Source[] };
    try { result = await firstValueFrom(this.api.sources()); }
    catch {
      if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
      this.legacyAdopting = false; this.failed.set(true); this.loading.set(false);
      this.failureTitle.set('No se pudo consultar la fuente'); this.failureDetail.set('Comprueba la conexión e inténtalo de nuevo.');
      return;
    }
    if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
    const sources = result?.sources || [];
    const source = sources.length === 1 && sources[0].id === sourceId ? sources[0] : null;
    if (!source) {
      if (!await this.closeActivePlayback()) return;
      this.playbackState.clear();
      if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
      this.noticeLegacyFallback(); return;
    }
    let destination = '/';
    try {
      const catalogKind: CatalogKind = kind === 'episode' ? 'series' : kind;
      const item = await firstValueFrom(this.api.item(source.id, catalogKind, kind === 'episode' ? seriesId! : itemId));
      if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
      if (kind === 'live') destination = await this.contentRoutes.item(source, item);
      else if (kind === 'movie') destination = await this.contentRoutes.movie(source, item, true);
      else {
        const { episodes } = await firstValueFrom(this.api.episodes(source.id, seriesId!));
        if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
        const episode = episodes.find(value => value.id === itemId);
        if (!episode) throw new Error('Episode no longer exists');
        destination = await this.contentRoutes.episode(source, item, episode, episode.season);
      }
    } catch {
      if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
      if (!await this.closeActivePlayback()) return;
      this.playbackState.clear();
      if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
      this.noticeLegacyFallback(); return;
    }
    if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
    await this.router.navigateByUrl(destination, { replaceUrl: true, state: this.returnContext(sourceId) });
  }

  private noticeLegacyFallback(): void {
    this.closing = true;
    void this.router.navigateByUrl('/', { replaceUrl: true, state: { notice: 'La ruta antigua no identifica contenido. Elige un elemento del catálogo.' } });
  }

  private returnContext(sourceId: string): Record<string, unknown> {
    const state = window.history.state as { catalogContext?: { userId?: string; sourceId?: string | null }; returnToDetail?: unknown } | null;
    const context = state?.catalogContext;
    const out: Record<string, unknown> = context && context.userId === this.auth.user()?.id && context.sourceId === sourceId ? { catalogContext: context } : {};
    if (state?.returnToDetail === true) out['returnToDetail'] = true;
    return out;
  }

  private returnToDetailFromHistory(): boolean {
    return (window.history.state as { returnToDetail?: unknown } | null)?.returnToDetail === true;
  }

  private showUnavailable(detail: string): void {
    this.invalidLink.set(true);
    this.liveChannelSelectionPending.set(false);
    if (this.currentLiveSourceId() && this.currentLiveItemId()) this.loadLiveChannelNavigation();
    this.failed.set(true); this.loading.set(false); this.failureTitle.set('Este contenido no está disponible'); this.failureDetail.set(detail);
  }

  private async rejectRouteSelection(detail: string, expectedGeneration?: number): Promise<void> {
    const generation = expectedGeneration ?? ++this.routeGeneration;
    if (generation !== this.routeGeneration) return;
    this.clearLiveChannelContext();
    const pending = this.pendingOpen;
    if (this.playbackState.playback() && !await this.closeActivePlayback()) return;
    if (pending) await pending.catch(() => undefined);
    if (generation !== this.routeGeneration) return;
    this.selectionPendingKey = ''; this.pendingSelection = undefined;
    this.showUnavailable(detail);
  }

  private async showPlaybackError(error: unknown, sourceId: string, generation: number): Promise<void> {
    this.loading.set(false); this.failed.set(true);
    this.liveChannelSelectionPending.set(false);
    if (this.currentLiveSourceId() === sourceId && this.currentLiveItemId()) this.loadLiveChannelNavigation();
    if (error instanceof HttpErrorResponse && error.status === 404) {
      this.failureTitle.set('Este contenido no está disponible');
      this.failureDetail.set('La fuente, el contenido o la sesión solicitada ya no están disponibles para esta cuenta.');
    } else if (error instanceof HttpErrorResponse && error.status === 503 && error.error?.error?.code === 'CATALOG_NOT_READY') {
      this.failureTitle.set('El catálogo se está preparando'); this.failureDetail.set('Espera a que termine la preparación y vuelve a intentarlo.');
    } else if (error instanceof HttpErrorResponse && error.status === 409 && error.error?.error?.code === 'PLAYBACK_LIMIT') {
      this.failureTitle.set('La cuenta IPTV está ocupada');
      this.failureDetail.set('La cuenta ya tiene una reproducción activa. Cierra la otra reproducción y vuelve a intentarlo.');
    } else if (error instanceof HttpErrorResponse && error.status === 401) {
      this.failureTitle.set('La sesión ha caducado'); this.failureDetail.set('Inicia sesión de nuevo para continuar.');
    } else if (error instanceof HttpErrorResponse && error.status === 502) {
      this.failureTitle.set(this.playbackState.kind() === 'live' ? 'No se pudo sintonizar el canal' : 'No se pudo iniciar la reproducción');
      this.failureDetail.set('El proveedor IPTV no respondió correctamente. Comprueba la conexión e inténtalo de nuevo.');
    } else if (error instanceof HttpErrorResponse && error.status === 504) {
      this.failureTitle.set(this.playbackState.kind() === 'live' ? 'No se pudo sintonizar el canal' : 'No se pudo iniciar la reproducción');
      this.failureDetail.set('El proveedor IPTV tardó demasiado en responder. Comprueba la conexión e inténtalo de nuevo.');
    } else {
      this.failureTitle.set('No se pudo iniciar la reproducción'); this.failureDetail.set('El servicio no pudo preparar la reproducción. Comprueba la conexión e inténtalo de nuevo.');
    }
  }

  playback() { return this.playbackState.playback(); }
  isFilePlayback(): boolean { return this.playback()?.format === 'file'; }
  hasAudioChoices(): boolean { return this.visibleAudioChoices().length > 1; }
  hasTrackChoices(): boolean { return this.visibleAudioChoices().length > 0 || this.visibleSubtitleChoices().length > 0; }
  hasTrackControls(): boolean { return this.playbackState.kind() !== 'live'; }
  hasSubtitleOptions(): boolean { return this.visibleSubtitleChoices().length > 0 || !!this.externalSubtitle(); }
  trackSourcesBusy(): boolean { return this.tracksBusy() || this.externalSearchBusy() || this.externalDownloadBusy(); }
  trackRefreshLabel(): string {
    if (this.tracksBusy() && this.externalSearchBusy()) return 'Buscando pistas y subtítulos…';
    if (this.tracksBusy()) return 'Buscando pistas…';
    if (this.externalSearchBusy()) return 'Buscando subtítulos…';
    return this.isFilePlayback() && !this.transcoding() ? 'Recargar pistas y subtítulos' : 'Recargar subtítulos';
  }
  async refreshSubtitleSources(): Promise<void> {
    if (this.trackSourcesBusy() || this.closing) return;
    // An explicit refresh supersedes any scheduled automatic subtitle lookup.
    this.autoExternalSubtitleAttempted = true;
    this.autoExternalSubtitleScheduled = false;
    this.timers.clearTimeout('externalSubtitles');
    const tasks: Promise<unknown>[] = [this.searchExternalSubtitles()];
    if (this.isFilePlayback() && !this.transcoding()) tasks.push(this.inspectTracks());
    await Promise.allSettled(tasks);
  }
  externalSubtitleKey(): string { const external = this.externalSubtitle(); return external ? `external:${external.id}` : ''; }
  externalSubtitleOptionLabel(): string {
    const external = this.externalSubtitle();
    if (!external) return '';
    return `OpenSubtitles · ${this.languageDisplayName(external.language)} · ${external.label}`;
  }
  isExternalSubtitleSelected(id: string): boolean { return this.selectedSubtitle() === `external:${id}`; }
  externalCandidateLanguage(candidate: ExternalSubtitleCandidate): string {
    return this.languageDisplayName(candidate.language || '');
  }
  hasPlaybackVersions(): boolean {
    const kind = this.playbackState.kind();
    return (kind === 'movie' || kind === 'episode' && !!this.playbackState.seriesId()) && !!this.playback();
  }
  nativeDuration(): number { const duration = this.videoRef?.nativeElement.duration || 0; return Number.isFinite(duration) ? duration : 0; }
  seekDuration(): number { return this.transcoding() ? this.transcodeDuration() : this.nativeDuration(); }
  timelinePosition(): number {
    const duration = this.seekDuration();
    const preview = this.timelinePreview();
    const position = preview !== null ? preview : this.logicalPosition();
    if (duration <= 0) return Math.max(0, position);
    return Math.min(Math.max(0, position), duration);
  }
  onTimelineInput(event: Event): void {
    const input = event.target as HTMLInputElement | null;
    const target = Number(input?.value);
    if (!input || !Number.isFinite(target)) return;
    this.timelinePreview.set(Math.min(Math.max(0, target), this.seekDuration()));
    this.revealControls();
  }
  onTimelineChange(event: Event): void {
    const input = event.target as HTMLInputElement | null;
    const target = Number(input?.value);
    this.timelinePreview.set(null);
    if (!input || !Number.isFinite(target)) return;
    this.revealControls();
    this.seekTo(target);
  }
  cancelTimelineScrub(): void { this.timelinePreview.set(null); }
  seekTo(target: number): void {
    if (!Number.isFinite(target) || target < 0) return;
    if (this.transcoding()) {
      const duration = this.transcodeDuration();
      if (duration <= 0 || target >= duration || this.transcodeBusy()) return;
      this.skipPromptSegmentKey = '';
      this.skipPrompt.set(null);
      this.skipPromptHovered.set(false);
      this.skipPromptFocused.set(false);
      this.nextEpisodeCountdownKey = '';
      this.nextEpisodeHovered.set(false);
      this.nextEpisodeFocused.set(false);
      const task = this.performTranscode(target);
      this.transcodeTask = task;
      void task.finally(() => { if (this.transcodeTask === task) this.transcodeTask = undefined; });
      return;
    }
    const video = this.videoRef?.nativeElement;
    if (!video || !Number.isFinite(video.duration) || target > video.duration) return;
    let moved = false;
    try { video.currentTime = target; this.shownPosition.set(target); moved = true; } catch { /* seek range not ready */ }
    if (moved) this.resetPromptsForSeek();
  }
  seek(event: Event): void {
    const target = Number((event.target as HTMLInputElement).value);
    this.timelinePreview.set(null);
    this.seekTo(target);
  }
  private resetEpisodeSegments(): void {
    this.segmentsRequestGeneration++;
    this.episodeSegments.set(null);
    this.outroOfferPlaybackId = '';
    this.skipPromptSegmentKey = '';
    this.skipPrompt.set(null);
    this.skipPromptHovered.set(false);
    this.skipPromptFocused.set(false);
    this.nextEpisodeHovered.set(false);
    this.nextEpisodeFocused.set(false);
    this.nextEpisodeCountdownKey = '';
    this.nextEpisodeCountdownMs.set(0);
    this.resetNextEpisodeMetadata();
  }
  private validSegment(segment?: PlaybackSegment | null): PlaybackSegment | null {
    if (!segment) return null;
    const { startSeconds, endSeconds } = segment;
    if (!Number.isFinite(startSeconds) || !Number.isFinite(endSeconds) || startSeconds < 0 || endSeconds <= startSeconds) return null;
    return { startSeconds, endSeconds };
  }
  private loadEpisodeSegments(playback: Playback): void {
    const kind = this.playbackState.kind();
    const sourceId = this.playbackState.sourceId();
    const seriesId = this.playbackState.seriesId();
    const episodeId = this.playbackState.itemId();
    if (kind !== 'episode' || !sourceId || !seriesId || !episodeId) return;
    const generation = ++this.segmentsRequestGeneration;
    this.api.episodeSegments(sourceId, seriesId, episodeId).pipe(timeout({ first: 5_000 }), takeUntilDestroyed(this.destroyRef)).subscribe({
      next: segments => {
        if (generation !== this.segmentsRequestGeneration || this.playback()?.id !== playback.id || this.closing) return;
        if (!segments || segments.status !== 'ready') return;
        const recap = this.validSegment(segments.recap);
        const intro = this.validSegment(segments.intro);
        const outro = this.validSegment(segments.outro);
        if (!recap && !intro && !outro) return;
        this.episodeSegments.set({ ...segments, recap: recap ?? undefined, intro: intro ?? undefined, outro: outro ?? undefined });
        this.syncEpisodePromptState();
        this.maybeOfferNextEpisodeAtOutro();
      },
      error: () => { /* optional enhancement: keep playback untouched */ },
    });
  }
  private markerFor(segment: PlaybackSegment | null | undefined): SegmentMarkerStyle | null {
    const duration = this.timelineDuration();
    if (!segment || duration <= 0) return null;
    const start = Math.max(0, Math.min(duration, segment.startSeconds));
    const end = Math.max(start, Math.min(duration, segment.endSeconds));
    if (end <= start) return null;
    const left = Math.min(99.2, Math.max(0, (start / duration) * 100));
    const width = Math.max(0.8, Math.min(100 - left, ((end - start) / duration) * 100));
    return { leftPercent: Math.round(left * 100) / 100, widthPercent: Math.round(width * 100) / 100 };
  }
  skipPromptLabel(prompt: SkipPromptState): string { return prompt.kind === 'recap' ? 'Saltar resumen' : 'Saltar intro'; }
  skipPromptSeconds(prompt: SkipPromptState): number { return Math.max(0, Math.ceil(prompt.remainingMs / 1000)); }
  skipPromptAriaLabel(prompt: SkipPromptState): string {
    const segmentName = prompt.kind === 'recap' ? 'Resumen' : 'Intro';
    return `${this.skipPromptLabel(prompt)}. ${segmentName} de ${this.formatTime(prompt.segment.endSeconds - prompt.segment.startSeconds)}. El aviso se oculta automáticamente.`;
  }
  skipPromptRingOffset(prompt: SkipPromptState): number {
    const progress = prompt.durationMs > 0 ? Math.max(0, Math.min(1, prompt.remainingMs / prompt.durationMs)) : 0;
    return Number((SKIP_RING_CIRCUMFERENCE * (1 - progress)).toFixed(2));
  }
  setSkipPromptHovered(value: boolean): void { this.skipPromptHovered.set(value); }
  setSkipPromptFocused(value: boolean): void { this.skipPromptFocused.set(value); }
  skipIntro(segment: PlaybackSegment | null = this.activeIntroSkip()): void { this.skipSegment(segment); }
  skipSegmentPrompt(prompt: SkipPromptState | null = this.skipPrompt()): void { if (prompt) this.skipSegment(prompt.segment); }
  private skipSegment(segment: PlaybackSegment | null): void {
    if (!segment || this.transcodeBusy() || this.failed() || this.naturalEndState()) return;
    const duration = this.seekDuration();
    let target = segment.endSeconds;
    if (!Number.isFinite(target) || target <= 0) return;
    if (duration > 0) target = Math.min(target, Math.max(0, duration - 0.25));
    if (target <= this.logicalPosition() + 0.05) return;
    this.skipPrompt.set(null);
    this.skipPromptHovered.set(false);
    this.skipPromptFocused.set(false);
    this.seekTo(target);
    const current = this.segmentForPosition(this.logicalPosition());
    if (current && current.segment.startSeconds === segment.startSeconds && current.segment.endSeconds === segment.endSeconds) {
      this.skipPromptSegmentKey = this.segmentPromptKey(current.kind, current.segment);
      this.skipPrompt.set(null);
    }
    this.revealControls();
  }
  private segmentPromptKey(kind: SkipPromptKind, segment: PlaybackSegment): string {
    return `${this.playback()?.id || ''}:${kind}:${segment.startSeconds}:${segment.endSeconds}`;
  }
  private segmentForPosition(position: number): { kind: SkipPromptKind; segment: PlaybackSegment } | null {
    const recap = this.recapSegment();
    if (recap && position >= recap.startSeconds && position < recap.endSeconds) return { kind: 'recap', segment: recap };
    const intro = this.introSegment();
    if (intro && position >= intro.startSeconds && position < intro.endSeconds) return { kind: 'intro', segment: intro };
    return null;
  }
  private syncEpisodePromptState(): void {
    const playback = this.playback();
    const eligible = !!playback && this.playbackState.kind() === 'episode'
      && !this.failed() && !this.loading() && !this.needsTap() && !this.naturalEndState() && !this.closing;
    const current = eligible ? this.segmentForPosition(this.logicalPosition()) : null;
    if (!current) {
      this.skipPromptSegmentKey = '';
      if (this.skipPrompt()) this.skipPrompt.set(null);
      if (this.skipPromptHovered()) this.skipPromptHovered.set(false);
      if (this.skipPromptFocused()) this.skipPromptFocused.set(false);
      return;
    }
    const prefs = this.activePrefs();
    const autoSkip = current.kind === 'recap' ? prefs.autoSkipRecap : prefs.autoSkipIntro;
    const autoSkipKey = this.segmentPromptKey(current.kind, current.segment);
    if (autoSkip && !this.transcodeBusy() && !this.failed() && !this.autoSkippedSegments.has(autoSkipKey)) {
      this.autoSkippedSegments.add(autoSkipKey);
      this.skipPromptSegmentKey = autoSkipKey;
      this.skipPrompt.set(null);
      this.skipSegment(current.segment);
      return;
    }
    const key = this.segmentPromptKey(current.kind, current.segment);
    if (key === this.skipPromptSegmentKey) return;
    this.skipPromptSegmentKey = key;
    this.skipPromptHovered.set(false);
    this.skipPromptFocused.set(false);
    this.skipPrompt.set({
      kind: current.kind,
      segment: current.segment,
      remainingMs: SEGMENT_PROMPT_DURATION_MS,
      durationMs: SEGMENT_PROMPT_DURATION_MS,
    });
  }
  private resetPromptsForSeek(): void {
    this.skipPromptSegmentKey = '';
    this.skipPrompt.set(null);
    this.skipPromptHovered.set(false);
    this.skipPromptFocused.set(false);
    this.nextEpisodeCountdownKey = '';
    this.nextEpisodeHovered.set(false);
    this.nextEpisodeFocused.set(false);
    this.syncEpisodePromptState();
    this.syncNextEpisodeCountdownState();
  }
  nextEpisodeDisplayTitle(): string {
    const next = this.nextEpisode();
    return (this.nextEpisodeMetadata()?.name || next?.title || '').trim();
  }
  episodeNumberCode(number: number): string {
    return `E${String(Math.max(0, Math.trunc(number))).padStart(2, '0')}`;
  }
  episodeCode(episode: Pick<Episode, 'season' | 'episode'>): string {
    const season = String(Math.max(0, Math.trunc(episode.season))).padStart(2, '0');
    return `T${season} ${this.episodeNumberCode(episode.episode)}`;
  }
  nextEpisodeRuntimeText(): string {
    const runtime = this.nextEpisodeMetadata()?.runtime;
    return typeof runtime === 'number' && Number.isFinite(runtime) && runtime > 0 ? `${Math.round(runtime)} min` : '';
  }
  nextEpisodeRatingText(): string {
    const rating = this.nextEpisodeMetadata()?.rating;
    return typeof rating === 'number' && Number.isFinite(rating) && rating > 0 ? rating.toFixed(1).replace('.', ',') : '';
  }
  nextEpisodeCardAriaLabel(): string {
    const next = this.nextEpisode();
    if (!next) return 'Siguiente episodio';
    return `Siguiente episodio: ${this.episodeCode(next)}, ${this.nextEpisodeDisplayTitle()}`;
  }
  nextEpisodeCountdownLabel(): string {
    if (this.nextEpisodeBusy()) return 'Preparando…';
    if (this.stillWatchingOpen()) return 'En pausa';
    if (this.nextEpisodeHovered() || this.nextEpisodeFocused()) return 'En pausa';
    if (this.creditOfferCardVisible() && !this.isPlaying()) return 'En pausa';
    return `Empieza en ${Math.max(0, Math.ceil(this.nextEpisodeCountdownMs() / 1000))} s`;
  }
  nextEpisodeCountdownPercent(): number {
    return Math.max(0, Math.min(100, (this.nextEpisodeCountdownMs() / NEXT_EPISODE_COUNTDOWN_MS) * 100));
  }
  setNextEpisodeHovered(value: boolean): void { this.nextEpisodeHovered.set(value); }
  setNextEpisodeFocused(value: boolean): void { this.nextEpisodeFocused.set(value); }
  onNextEpisodeFocusOut(event: FocusEvent): void {
    const container = event.currentTarget as HTMLElement | null;
    const related = event.relatedTarget;
    if (container && related instanceof Node && container.contains(related)) return;
    this.nextEpisodeFocused.set(false);
  }
  hideNextEpisodeStill(event: Event): void {
    const image = event.currentTarget as HTMLImageElement | null;
    if (image) image.hidden = true;
  }
  private resetNextEpisodeMetadata(): void {
    this.nextEpisodeMetadataGeneration++;
    this.nextEpisodeMetadata.set(null);
  }
  private loadNextEpisodeMetadata(sourceId: string, seriesId: string, episode: Episode, playbackId: string): void {
    const generation = ++this.nextEpisodeMetadataGeneration;
    this.nextEpisodeMetadata.set(null);
    this.api.seasonMetadata(sourceId, seriesId, episode.season).pipe(timeout({ first: 5_000 }), takeUntilDestroyed(this.destroyRef)).subscribe({
      next: response => {
        if (generation !== this.nextEpisodeMetadataGeneration || this.playback()?.id !== playbackId || this.closing) return;
        if (!response || (response.status !== 'ready' && response.status !== 'stale')) return;
        const metadata = response.season?.episodes?.find(item => item.number === episode.episode) || null;
        if (metadata) this.nextEpisodeMetadata.set(metadata);
      },
      error: () => { /* optional metadata: keep episode title and fallback tile */ },
    });
  }
  private syncNextEpisodeCountdownState(): void {
    const playback = this.playback();
    const next = this.nextEpisode();
    const visible = this.autoplayWindowVisible();
    if (!visible) {
      this.nextEpisodeCountdownKey = '';
      if (this.nextEpisodeCountdownMs() !== 0) this.nextEpisodeCountdownMs.set(0);
      if (this.nextEpisodeHovered()) this.nextEpisodeHovered.set(false);
      if (this.nextEpisodeFocused()) this.nextEpisodeFocused.set(false);
      return;
    }
    const key = `${playback?.id || ''}:${next?.id || ''}:${next?.season || 0}:${next?.episode || 0}`;
    if (key === this.nextEpisodeCountdownKey) return;
    this.nextEpisodeCountdownKey = key;
    this.nextEpisodeCountdownMs.set(NEXT_EPISODE_COUNTDOWN_MS);
    this.nextEpisodeHovered.set(false);
    this.nextEpisodeFocused.set(false);
  }
  private tickEpisodePrompts(): void {
    if (this.playbackState.kind() !== 'episode' || this.closing) return;
    this.syncEpisodePromptState();
    const prompt = this.skipPrompt();
    if (prompt && this.isPlaying() && !this.skipPromptPaused() && !this.transcodeBusy()) {
      const remainingMs = Math.max(0, prompt.remainingMs - EPISODE_PROMPT_TICK_MS);
      if (remainingMs <= 0) {
        this.skipPrompt.set(null);
        this.skipPromptHovered.set(false);
        this.skipPromptFocused.set(false);
      } else {
        this.skipPrompt.set({ ...prompt, remainingMs });
      }
    }
    this.syncNextEpisodeCountdownState();
    if (this.autoplayWindowVisible() && !this.nextEpisodeCountdownPaused()) {
      const remainingMs = Math.max(0, this.nextEpisodeCountdownMs() - EPISODE_PROMPT_TICK_MS);
      this.nextEpisodeCountdownMs.set(remainingMs);
      if (remainingMs <= 0 && !this.nextEpisodeBusy() && this.nextEpisodeStatus() === 'ready' && this.nextEpisode()) {
        void this.playNextEpisode();
      }
    }
  }
  private maybeOfferNextEpisodeAtOutro(): void {
    const playback = this.playback();
    const outro = this.outroSegment();
    if (!playback || !outro || this.playbackState.kind() !== 'episode' || this.failed() || this.loading() || this.closing || this.naturalEndState()) return;
    if (this.outroOfferPlaybackId === playback.id) return;
    if (this.logicalPosition() < outro.startSeconds) return;
    const sourceId = this.playbackState.sourceId();
    const seriesId = this.playbackState.seriesId();
    const episodeId = this.playbackState.itemId();
    if (!sourceId || !seriesId || !episodeId) return;
    this.outroOfferPlaybackId = playback.id;
    if (this.nextEpisodeStatus()) return;
    const context: NextEpisodeContext = { playbackId: playback.id, contentKey: playback.contentKey, routeGeneration: this.routeGeneration, routeUrl: this.router.url, sourceId, seriesId, episodeId };
    this.nextEpisodeContext = context;
    void this.prefetchNextEpisodeAtOutro(context);
  }
  private async prefetchNextEpisodeAtOutro(context: NextEpisodeContext): Promise<void> {
    try {
      const result = await firstValueFrom(this.api.seriesContinuation(context.sourceId, context.seriesId, context.episodeId));
      if (!this.isCurrentNextEpisodeContext(context) || this.naturalEndState() || this.closing) return;
      if (this.nextEpisodeStatus() === 'dismissed' || this.nextEpisodeBusy()) return;
      if (result?.status === 'ready' && result.episode) {
        this.nextEpisode.set(result.episode);
        this.nextEpisodeStatus.set('ready');
        this.loadNextEpisodeMetadata(context.sourceId, context.seriesId, result.episode, context.playbackId);
        this.syncNextEpisodeCountdownState();
      } else {
        this.resetNextEpisodeMetadata();
        this.nextEpisode.set(null);
        this.nextEpisodeStatus.set('');
      }
    } catch { /* keep the natural end offer as fallback */ }
  }
  skipSeconds(delta: number): void {
    if (this.playbackState.kind() === 'live' || !Number.isFinite(delta) || this.failed() || this.naturalEndState()) return;
    if (this.transcoding()) {
      const duration = this.transcodeDuration();
      if (duration <= 0 || this.transcodeBusy()) return;
      const target = Math.max(0, Math.min(duration, this.logicalPosition() + delta));
      if (target !== this.logicalPosition()) {
        this.skipPromptSegmentKey = '';
        this.skipPrompt.set(null);
        this.nextEpisodeCountdownKey = '';
        this.startTranscode(true, target);
      }
      this.revealControls();
      return;
    }
    const video = this.videoRef?.nativeElement;
    const duration = this.nativeDuration();
    if (!video || duration <= 0) return;
    const target = Math.max(0, Math.min(duration, video.currentTime + delta));
    try { video.currentTime = target; this.shownPosition.set(target); } catch { /* the browser may not have a seekable range yet */ }
    this.resetPromptsForSeek();
    this.revealControls();
  }
  onPlayerKeydown(event: KeyboardEvent): void {
    if (this.playbackState.kind() === 'live') return;
    const target = event.target;
    const surface = this.playerSurfaceRef?.nativeElement;
    const wasHidden = !this.controlsVisible();
    this.revealControls();
    if (event.key === 'Tab' && target === surface && wasHidden) {
      event.preventDefault();
      this.timers.setTimeout('controlsFocus', () => {
        const controls = this.controlsDockElement();
        const candidates = controls ? Array.from(controls.querySelectorAll<HTMLElement>('button:not(:disabled),input:not(:disabled),summary')) : [];
        (event.shiftKey ? candidates.at(-1) : candidates[0])?.focus();
      }, 0);
      return;
    }
    if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    if (target instanceof HTMLElement && (target.isContentEditable || target.closest('button,input,select,textarea,summary,a[href],[role="button"],[role="slider"],[contenteditable="true"]'))) return;
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      event.preventDefault();
      this.skipSeconds(event.key === 'ArrowLeft' ? -10 : 10);
    } else if (event.key === ' ' || event.key === 'Spacebar') {
      event.preventDefault();
      void this.togglePlayback();
    }
  }
  revealControls(): void {
    this.controlsVisible.set(true);
    this.timers.clearTimeout('controlHide');
    if (this.isPlaying() && !this.loading() && !this.failed() && !this.liveChannelListOpen()) this.timers.setTimeout('controlHide', () => this.scheduleControlHide(), 3000);
  }
  onTrackMenuToggle(event: Event): void {
    const details = event.currentTarget as HTMLDetailsElement | null;
    if (details?.open) {
      this.closeOtherControlPickers(details);
      this.controlsVisible.set(true);
      this.timers.clearTimeout('controlHide');
      this.maybeAutoInspectTracks();
    } else this.revealControls();
  }

  private maybeAutoInspectTracks(): void {
    if (this.autoTrackInspectionAttempted || !this.isFilePlayback() || this.transcoding() || this.tracksBusy() || this.inspectedTracks.length || this.subtitleChoices().length > 0) return;
    this.autoTrackInspectionAttempted = true;
    this.autoTrackInspectionScheduled = false;
    this.timers.clearTimeout('autoTracks');
    void this.inspectTracks();
  }

  private scheduleAutoTrackInspection(): void {
    if (this.autoTrackInspectionAttempted || this.autoTrackInspectionScheduled || !this.isFilePlayback() || this.transcoding() || this.tracksBusy() || this.inspectedTracks.length || this.subtitleChoices().length > 0) return;
    this.autoTrackInspectionScheduled = true;
    this.timers.setTimeout('autoTracks', () => {
      this.autoTrackInspectionScheduled = false;
      if (this.closing || this.failed() || !this.playback() || this.transcoding() || !this.isFilePlayback()) return;
      this.maybeAutoInspectTracks();
    }, 1200);
  }
  onVersionMenuToggle(event: Event): void {
    const details = event.currentTarget as HTMLDetailsElement | null;
    if (details?.open) {
      this.closeOtherControlPickers(details);
      this.controlsVisible.set(true);
      this.timers.clearTimeout('controlHide');
      void this.loadPlaybackVersions(true);
    } else this.revealControls();
  }
  currentVersionId(): string {
    return this.playbackState.kind() === 'episode' ? this.playbackState.seriesId() || '' : this.playbackState.itemId();
  }
  private playbackVersionBaseLabel(item: CatalogItem): string {
    const raw = (item.language || '').trim().replaceAll('_', '-').toLowerCase();
    const language = !raw || raw === 'und' ? '' : this.languageDisplayName(raw);
    const resolution = this.playbackVersionResolution(item.title);
    return [language, resolution].filter(Boolean).join(' · ');
  }
  playbackVersionLabel(item: CatalogItem): string {
    const base = this.playbackVersionBaseLabel(item);
    if (base) return base;
    const unknown = this.playbackVersions()
      .filter(candidate => !this.playbackVersionBaseLabel(candidate))
      .sort((left, right) => left.id.localeCompare(right.id, 'en', { numeric: true }));
    return `Versión ${Math.max(1, unknown.findIndex(candidate => candidate.id === item.id) + 1)}`;
  }
  playbackVersionOptionLabel(item: CatalogItem): string {
    const base = this.playbackVersionBaseLabel(item);
    if (!base) return this.playbackVersionLabel(item);
    const equivalent = this.playbackVersions().filter(candidate => this.playbackVersionBaseLabel(candidate) === base);
    if (equivalent.length < 2) return base;
    const ordered = equivalent.slice().sort((left, right) => left.id.localeCompare(right.id, 'en', { numeric: true }));
    const option = ordered.findIndex(candidate => candidate.id === item.id) + 1;
    return `${base} · Opción ${option || 1}`;
  }
  private playbackVersionResolutionRank(item: CatalogItem): number {
    const resolution = this.playbackVersionResolution(item.title).toLowerCase();
    const ranks: Record<string, number> = {
      '8k': 0, '7680': 1, '4k': 2, '4320': 3, '2160': 4, '2k': 5, '1440p': 7, '1440': 7, '1080p': 8, '1080': 8,
      '720p': 9, '720': 9, '576p': 10, '576': 10, '540p': 11, '540': 11, '480p': 12, '480': 12, '360p': 13, '360': 13, '240p': 14, '240': 14,
    };
    return resolution ? ranks[resolution] ?? 50 : 99;
  }
  private playbackVersionResolution(title: string): string {
    const match = /(?:^|[^a-z0-9])(8k|4k|2k|7680|4320|2160|1440|1080|720|576|540|480|360|240)(p|i)?(?:[^a-z0-9]|$)/i.exec(title);
    if (!match) return '';
    const token = match[1].toLowerCase();
    const suffix = (match[2] || '').toLowerCase();
    return /^\d+$/.test(token) ? `${token}${suffix}`.toUpperCase() : token.toUpperCase();
  }
  private playbackVersionRank(item: CatalogItem): number {
    switch ((item.language || '').trim().replaceAll('_', '-').toLowerCase()) {
      case 'es-es': return 0;
      case 'es-419': return 1;
      case 'es': return 2;
      case 'en': return 3;
      case 'und': return 6;
      default: return 4;
    }
  }
  private orderedPlaybackVersions(items: CatalogItem[]): CatalogItem[] {
    const current = this.currentVersionId();
    return items.slice().sort((left, right) =>
      Number(right.id === current) - Number(left.id === current)
      || this.playbackVersionRank(left) - this.playbackVersionRank(right)
      || this.playbackVersionResolutionRank(left) - this.playbackVersionResolutionRank(right)
      || left.title.localeCompare(right.title, 'es'));
  }
  private resetPlaybackVersions(): void {
    this.versionsRequestGeneration++;
    this.playbackVersions.set([]);
    this.versionsLoading.set(false);
    this.versionsError.set('');
    this.versionsErrorRetryable.set(false);
    this.versionsHasMore.set(false);
    this.versionsCursorValue = '';
    this.versionSwitching.set('');
  }
  private closeControlPickers(): void {
    this.playerSurfaceRef?.nativeElement.querySelectorAll<HTMLDetailsElement>('details.track-picker[open],details.version-picker[open]').forEach(details => { details.open = false; });
  }
  closeControlPicker(kind: 'track' | 'version'): void {
    const details = this.playerSurfaceRef?.nativeElement.querySelector<HTMLDetailsElement>(kind === 'track' ? 'details.track-picker' : 'details.version-picker');
    if (!details?.open) return;
    const summary = details.querySelector<HTMLElement>('summary');
    details.open = false;
    this.revealControls();
    summary?.focus();
  }
  private closeOtherControlPickers(keep: HTMLDetailsElement | null): void {
    this.playerSurfaceRef?.nativeElement.querySelectorAll<HTMLDetailsElement>('details.track-picker[open],details.version-picker[open]').forEach(details => {
      if (details !== keep) details.open = false;
    });
  }
  async loadPlaybackVersions(reset = true): Promise<void> {
    const playback = this.playback();
    const sourceId = this.playbackState.sourceId();
    const kind = this.playbackState.kind();
    if (!playback || !sourceId || (kind !== 'movie' && kind !== 'episode') || (kind === 'episode' && !this.playbackState.seriesId())) return;
    if (this.versionsLoading()) return;
    if (reset && this.playbackVersions().length) return;
    if (!reset && (!this.versionsHasMore() || !this.versionsCursorValue)) return;
    const requestId = ++this.versionsRequestGeneration;
    const versionKind: 'movie' | 'series' = kind === 'movie' ? 'movie' : 'series';
    const versionItemId = kind === 'movie' ? this.playbackState.itemId() : this.playbackState.seriesId()!;
    const cursor = reset ? '' : this.versionsCursorValue;
    this.versionsLoading.set(true);
    this.versionsError.set('');
    this.versionsErrorRetryable.set(false);
    try {
      const page = await firstValueFrom(this.api.itemVersions(sourceId, versionKind, versionItemId, '', '', cursor));
      if (requestId !== this.versionsRequestGeneration || this.playback()?.id !== playback.id) return;
      if (page.status === 'restart_required') {
        if (reset) this.playbackVersions.set([]);
        this.versionsHasMore.set(false);
        this.versionsCursorValue = '';
        this.versionsError.set('El catálogo cambió. Vuelve a abrir el reproductor para cargar las versiones actuales.');
        return;
      }
      const existing = reset ? [] : this.playbackVersions();
      const known = new Set(existing.map(version => version.id));
      const incoming = (page.items || []).filter(version => version.id && !known.has(version.id));
      this.playbackVersions.set(this.orderedPlaybackVersions([...existing, ...incoming]));
      this.versionsCursorValue = page.hasMore ? (page.nextCursor || '') : '';
      this.versionsHasMore.set(!!page.hasMore && !!page.nextCursor);
    } catch (error) {
      if (requestId === this.versionsRequestGeneration && this.playback()?.id === playback.id) {
        this.versionsError.set(error instanceof HttpErrorResponse && error.status === 503
          ? 'El catálogo guardado no está disponible.'
          : 'No se pudieron cargar las otras versiones.');
        this.versionsErrorRetryable.set(true);
      }
    } finally {
      if (requestId === this.versionsRequestGeneration) this.versionsLoading.set(false);
    }
  }
  retryPlaybackVersions(): void {
    this.resetPlaybackVersions();
    void this.loadPlaybackVersions(true);
  }
  async selectPlaybackVersion(version: CatalogItem): Promise<void> {
    const playback = this.playback();
    const sourceId = this.playbackState.sourceId();
    const kind = this.playbackState.kind();
    if (!playback || !sourceId || (kind !== 'movie' && kind !== 'episode') || this.versionSwitching()) return;
    if (version.id === this.currentVersionId()) return;
    const season = this.activeSeason;
    const episodeNumber = this.activeEpisodeNumber;
    this.versionSwitching.set(version.id);
    this.versionsError.set('');
    this.versionsErrorRetryable.set(false);
    try {
      const { sources } = await firstValueFrom(this.api.sources());
      const source = sources.find(item => item.id === sourceId);
      if (!source) throw new Error('SOURCE_UNAVAILABLE');
      const resumeAt = this.logicalPosition();
      let destination = '';
      let targetKey = '';
      if (kind === 'movie') {
        destination = await this.contentRoutes.movie(source, version, true);
        targetKey = `${sourceId}:movie:${version.id}:`;
      } else {
        if (season === undefined || episodeNumber === undefined) throw new Error('EPISODE_UNKNOWN');
        const { episodes } = await firstValueFrom(this.api.episodes(sourceId, version.id));
        const episode = episodes.find(candidate => candidate.season === season && candidate.episode === episodeNumber);
        if (!episode) throw new Error('EPISODE_UNAVAILABLE');
        destination = await this.contentRoutes.episode(source, version, episode, episode.season);
        targetKey = `${sourceId}:series:${version.id}:${episode.id}`;
      }
      if (this.playback()?.id !== playback.id || this.closing) return;
      this.pendingVersionResume = { key: targetKey, position: Number.isFinite(resumeAt) ? Math.max(0, resumeAt) : 0 };
      const navigated = await this.router.navigateByUrl(destination, { replaceUrl: true, state: window.history.state });
      if (!navigated) throw new Error('NAVIGATION_FAILED');
    } catch (error) {
      this.pendingVersionResume = undefined;
      if (error instanceof Error && error.message === 'EPISODE_UNAVAILABLE' && season !== undefined && episodeNumber !== undefined) {
        this.versionsError.set(`Esa versión no incluye T${String(season).padStart(2, '0')} E${String(episodeNumber).padStart(2, '0')}.`);
      } else if (error instanceof Error && error.message === 'EPISODE_UNKNOWN') {
        this.versionsError.set('No se pudo identificar el episodio actual. Vuelve a abrir el reproductor.');
      } else if (error instanceof Error && error.message === 'SOURCE_UNAVAILABLE') {
        this.versionsError.set('La fuente ya no está disponible.');
      } else if (error instanceof HttpErrorResponse) {
        this.versionsError.set(error.status === 503 ? 'El catálogo guardado no está disponible.' : 'No se pudo consultar esa versión. Inténtalo de nuevo.');
      } else {
        this.versionsError.set('No se pudo abrir esa versión.');
      }
    } finally {
      this.versionSwitching.set('');
    }
  }
  onPlayerSurfaceClick(event: MouseEvent): void {
    if (this.playbackState.kind() === 'live' || this.failed()) return;
    const target = event.target;
    if (!(target instanceof Element)) return;
    const openPicker = !!this.playerSurfaceRef?.nativeElement.querySelector('details.track-picker[open],details.version-picker[open]');
    if (openPicker && !target.closest('details.track-picker,details.version-picker')) {
      this.closeControlPickers();
      this.revealControls();
      return;
    }
    if (target.closest('.vod-controls-dock,.vod-overlay-title,.next-episode-overlay-card,.video-message,.tap-to-play,button,input,select,summary,details')) return;
    if (target.closest('.video-shell')) void this.togglePlayback();
  }
  scheduleControlHide(): void {
    const surface = this.playerSurfaceRef?.nativeElement;
    const active = document.activeElement;
    const keyboardFocus = active instanceof HTMLElement && active.matches(':focus-visible') && !!surface?.contains(active);
    if (!this.isPlaying() || this.loading() || this.failed() || keyboardFocus || this.liveChannelListOpen() || this.controlSheetOpen() || surface?.querySelector('details[open]')) { this.controlsVisible.set(true); return; }
    if (active instanceof HTMLElement && active !== surface && surface?.contains(active)) {
      if (surface?.hasAttribute('tabindex')) surface.focus({ preventScroll: true });
      else active.blur();
    }
    this.controlsVisible.set(false);
  }
  onMetadata(): void {
    this.loading.set(false);
    this.applyPlaybackRate();
    this.updateMediaInfoFromVideo();
    const video = this.videoRef?.nativeElement;
    const nativeDuration = video && Number.isFinite(video.duration) && video.duration > 0 ? video.duration : 0;
    this.nativeDurationValue.set(nativeDuration);
    if (this.selectedSubtitle().startsWith('external:')) this.applySelectedExternalSubtitle();
    else if (this.selectedSubtitle().startsWith('server:') && this.serverSubtitleCues.length) this.applySubtitleCues(this.serverSubtitleCues, true);
    else if (this.selectedSubtitle().startsWith('native-subtitle:') || this.selectedSubtitle().startsWith('hls-subtitle:')) this.applyNativeSubtitleOffset();
    this.scheduleAutoTrackInspection();
    this.scheduleAutoExternalSubtitles();
    if (!video || nativeDuration <= 0) return;
    let resumeAt = this.playbackState.resumePosition();
    if (resumeAt <= 0) {
      const percent = this.playbackState.resumePercent();
      if (percent !== null && percent > 0 && percent < 100) {
        resumeAt = video.duration * percent / 100;
        this.playbackState.resumePosition.set(resumeAt);
        this.playbackState.resumePercent.set(null);
      }
    }
    if (resumeAt > 0 && resumeAt < video.duration) {
      try {
        if (video.currentTime < resumeAt - 1) video.currentTime = resumeAt;
        this.playbackState.resumePosition.set(0);
        this.playbackState.resumePercent.set(null);
      } catch { /* some HLS streams expose seekable ranges later */ }
    } else if (resumeAt > 0) {
      // A completed or stale position must never keep overriding the real
      // playback clock or be persisted again as the current position.
      this.playbackState.resumePosition.set(0);
      this.playbackState.resumePercent.set(null);
    }
  }
  private matchesProgressIdentity(progressKeys?: string[], playbackKeys?: string[]): boolean {
    if (!progressKeys?.length || !playbackKeys?.length) return false;
    const playbackSet = new Set(playbackKeys);
    return progressKeys.some(key => playbackSet.has(key));
  }
  private resetMediaInfo(): void {
    this.frameSampleToken++;
    this.frameRateSampling = false;
    this.mediaResolution.set('');
    this.mediaFrameRate.set(null);
    this.mediaVideoCodec.set('');
    this.mediaAudioCodec.set('');
  }

  updateMediaInfoFromVideo(): void {
    const video = this.videoRef?.nativeElement;
    if (!video) return;
    if (video.videoWidth > 0 && video.videoHeight > 0) this.mediaResolution.set(`${video.videoWidth}×${video.videoHeight}`);
  }

  private startFrameRateSample(): void {
    const video = this.videoRef?.nativeElement as (HTMLVideoElement & { requestVideoFrameCallback?: (callback: (now: number, metadata: { presentedFrames?: number; mediaTime?: number }) => void) => number }) | undefined;
    if (!video || typeof video.requestVideoFrameCallback !== 'function' || this.frameRateSampling) return;
    const token = ++this.frameSampleToken;
    this.frameRateSampling = true;
    let startMedia = 0;
    let startFrames = 0;
    let started = false;
    const sample = (_now: number, metadata: { presentedFrames?: number; mediaTime?: number }) => {
      if (token !== this.frameSampleToken || this.closing || !this.videoRef?.nativeElement) { this.frameRateSampling = false; return; }
      const mediaTime = typeof metadata?.mediaTime === 'number' && Number.isFinite(metadata.mediaTime) ? metadata.mediaTime : video.currentTime;
      const presentedFrames = typeof metadata?.presentedFrames === 'number' && Number.isFinite(metadata.presentedFrames) ? metadata.presentedFrames : (video.getVideoPlaybackQuality?.().totalVideoFrames ?? 0);
      if (!started) {
        started = true;
        startMedia = mediaTime;
        startFrames = presentedFrames;
      } else {
        const mediaDelta = mediaTime - startMedia;
        const frameDelta = presentedFrames - startFrames;
        if (mediaDelta >= 0.75) {
          if (frameDelta > 0) {
            const normalized = normalizeFrameRate(frameDelta / mediaDelta);
            if (normalized !== null) this.mediaFrameRate.set(normalized);
          }
          this.frameRateSampling = false;
          return;
        }
      }
      if (video.paused || video.ended) { this.frameRateSampling = false; return; }
      video.requestVideoFrameCallback?.(sample);
    };
    video.requestVideoFrameCallback?.(sample);
  }

  playing(): void {
    if (this.recoverLongPause()) return;
    this.loading.set(false); this.needsTap.set(false); this.isPlaying.set(true);
    this.updateMediaSessionState();
    this.applyPlaybackRate();
    this.updateMediaInfoFromVideo();
    this.startFrameRateSample();
    if (this.playbackState.kind() === 'live') {
      this.userPausedLive = false;
      this.liveRecoveryInFlight = false;
      this.liveStateLabel.set('Reproduciendo');
      this.lastLiveAdvanceAt = Date.now();
      this.timers.clearTimeout('stall');
      this.timers.clearTimeout('liveLoading');
      this.timers.clearTimeout('liveRecoveryTimeout');
      this.timers.clearTimeout('liveRecoveryAction');
      this.timers.clearTimeout('liveResume');
    }
    this.startSubtitlePolling();
    if (this.selectedSubtitle().startsWith('external:')) this.applySelectedExternalSubtitle();
    if (this.nativeMirrorKey) this.syncNativeSubtitleCues();
    this.scheduleAutoExternalSubtitles();
    if (this.playbackState.kind() !== 'live' && this.traktScrobbleState !== 'playing') {
      this.traktScrobbleState = 'playing';
      void this.reportTraktEvent('start');
    }
    this.revealControls();
  }
  paused(): void {
    const wasPlaying = this.isPlaying();
    this.isPlaying.set(false);
    this.updateMediaSessionState();
    if (this.playbackState.kind() === 'live' && wasPlaying && !this.loading()) this.userPausedLive = true;
    this.stopSubtitlePolling();
    this.controlsVisible.set(true);
    this.timers.clearTimeout('controlHide');
    this.timers.clearTimeout('liveLoading');
    const internalPause = this.tracksBusy() || this.transcodeBusy() || this.loading();
    if (!this.closing && !internalPause && this.playbackState.kind() !== 'live' && this.traktScrobbleState === 'playing') {
      this.traktScrobbleState = 'paused';
      void this.reportTraktEvent('pause');
    }
    if (this.transcoding() && !this.transcodeBusy() && !this.closing) {
      this.pausedPosition = this.logicalPosition();
      this.pausedAt = Date.now();
    }
  }

  private recoverLongPause(): boolean {
    if (!this.transcoding() || this.pausedAt === undefined || Date.now() - this.pausedAt < this.longPauseMs) {
      this.pausedAt = undefined;
      return false;
    }
    const offset = this.pausedPosition;
    this.pausedAt = undefined;
    this.videoRef?.nativeElement.pause();
    this.startTranscode(true, offset, undefined, true);
    return true;
  }

  async togglePlayback(): Promise<void> {
    const video = this.videoRef?.nativeElement;
    if (!video) return;
    if (video.paused) await this.play();
    else video.pause();
  }

  toggleMute(): void {
    const video = this.videoRef?.nativeElement;
    if (!video) return;
    if (video.muted || video.volume <= 0) {
      if (video.volume <= 0) video.volume = this.lastAudibleVolume() > 0 ? this.lastAudibleVolume() : 0.5;
      video.muted = false;
    } else {
      video.muted = true;
    }
    this.syncVolumeSignals(video);
    this.revealControls();
  }

  setVolume(event: Event): void {
    const video = this.videoRef?.nativeElement;
    const value = Number((event.target as HTMLInputElement).value);
    if (!video || !Number.isFinite(value)) return;
    video.volume = Math.max(0, Math.min(1, value));
    if (video.volume > 0) video.muted = false;
    this.syncVolumeSignals(video);
    this.revealControls();
  }

  stepVolume(delta: number): void {
    const video = this.videoRef?.nativeElement;
    if (!video || !Number.isFinite(delta)) return;
    const base = video.muted || video.volume <= 0 ? 0 : video.volume;
    const next = Math.max(0, Math.min(1, Math.round((base + delta) * 100) / 100));
    video.volume = next;
    if (next > 0) video.muted = false;
    this.syncVolumeSignals(video);
    this.revealControls();
  }

  syncVolume(): void {
    const video = this.videoRef?.nativeElement;
    if (video) this.syncVolumeSignals(video);
  }

  private syncVolumeSignals(video: HTMLVideoElement): void {
    this.volume.set(video.volume);
    this.muted.set(video.muted);
    if (!video.muted && video.volume > 0) this.lastAudibleVolume.set(video.volume);
  }

  async toggleFullscreen(): Promise<void> {
    const surface = this.playerSurfaceRef?.nativeElement;
    const video = this.videoRef?.nativeElement as WebkitFullscreenVideo | undefined;
    if (!surface || !video) return;
    try {
      if (document.pictureInPictureElement === video) await document.exitPictureInPicture?.();
      if (this.cssFullscreen()) this.cssFullscreen.set(false);
      else if (document.fullscreenElement) await document.exitFullscreen();
      else if (video.webkitDisplayingFullscreen) video.webkitExitFullscreen?.();
      else if (surface.requestFullscreen) await surface.requestFullscreen();
      else if (this.playbackState.kind() === 'live') this.cssFullscreen.set(true);
      else if (video.requestFullscreen) await video.requestFullscreen();
      else video.webkitEnterFullscreen?.();
      this.syncFullscreen();
      this.revealControls();
    } catch {
      if (this.playbackState.kind() === 'live') {
        this.cssFullscreen.set(true);
        this.syncFullscreen();
        this.revealControls();
      } else if (!video.webkitDisplayingFullscreen && video.webkitEnterFullscreen) {
        try { video.webkitEnterFullscreen(); } catch { /* both fullscreen APIs can be unavailable on this device */ }
        this.revealControls();
      }
    }
  }

  onPictureInPictureChange(active: boolean): void {
    this.pictureInPicture.set(active);
    this.revealControls();
  }

  async togglePictureInPicture(): Promise<void> {
    const video = this.videoRef?.nativeElement as (HTMLVideoElement & { requestPictureInPicture?: () => Promise<unknown> }) | undefined;
    if (!video || typeof document === 'undefined' || !document.pictureInPictureEnabled || typeof video.requestPictureInPicture !== 'function') return;
    try {
      if (document.pictureInPictureElement === video) await document.exitPictureInPicture?.();
      else {
        if (this.cssFullscreen()) this.cssFullscreen.set(false);
        await video.requestPictureInPicture();
        this.pictureInPicture.set(true);
      }
      this.revealControls();
    } catch {
      this.pictureInPicture.set(false);
    }
  }

  private screenOrientation(): LandscapeScreenOrientation | undefined {
    if (typeof screen === 'undefined') return undefined;
    return screen.orientation as LandscapeScreenOrientation | undefined;
  }

  private syncFullscreenOrientation(active: boolean): void {
    if (active === this.fullscreenOrientationActive) return;
    this.fullscreenOrientationActive = active;
    const request = ++this.orientationLockRequest;
    const orientation = this.screenOrientation();
    if (!active) {
      this.rotatedFullscreen.set(false);
      try { orientation?.unlock?.(); } catch { /* restore default orientation when possible */ }
      return;
    }
    this.rotatedFullscreen.set(false);
    const lock = orientation?.lock;
    if (!orientation || typeof lock !== 'function') {
      this.rotatedFullscreen.set(true);
      return;
    }
    try {
      void Promise.resolve(lock.call(orientation, 'landscape')).then(() => {
        if (request !== this.orientationLockRequest || !this.fullscreenOrientationActive) {
          try { orientation.unlock?.(); } catch { /* fullscreen already exited */ }
        }
      }, () => {
        if (request === this.orientationLockRequest && this.fullscreenOrientationActive) this.rotatedFullscreen.set(true);
      });
    } catch {
      if (request === this.orientationLockRequest && this.fullscreenOrientationActive) this.rotatedFullscreen.set(true);
    }
  }

  private async leaveFullscreen(): Promise<void> {
    const video = this.videoRef?.nativeElement as WebkitFullscreenVideo | undefined;
    if (this.cssFullscreen()) this.cssFullscreen.set(false);
    try {
      if (document.fullscreenElement) await document.exitFullscreen();
      else if (video?.webkitDisplayingFullscreen) video.webkitExitFullscreen?.();
    } catch { /* keep the completed playback and offer usable if fullscreen cannot be dismissed */ }
    this.syncFullscreen();
  }

  private focusNextOfferIfNeeded(): void {
    if (!this.shouldFocusNextOffer) return;
    this.shouldFocusNextOffer = false;
    const surface = this.playerSurfaceRef?.nativeElement;
    const active = document.activeElement;
    if (active !== document.body && !surface?.contains(active)) return;
    this.timers.setTimeout('nextOfferFocus', () => {
      const current = document.activeElement;
      if (current === document.body || surface?.contains(current)) this.nextEpisodeOfferElement()?.focus();
    }, 0);
  }

  syncFullscreen(): void {
    const surface = this.playerSurfaceRef?.nativeElement;
    const video = this.videoRef?.nativeElement as WebkitFullscreenVideo | undefined;
    const nativeVideoFullscreen = !!video && (document.fullscreenElement === video || video.webkitDisplayingFullscreen === true);
    this.nativeFullscreen.set(nativeVideoFullscreen);
    const fullscreenActive = this.cssFullscreen() || (!!surface && document.fullscreenElement === surface) || nativeVideoFullscreen;
    this.fullscreen.set(fullscreenActive);
    this.syncFullscreenOrientation(fullscreenActive);
  }

  setWebkitFullscreen(active: boolean): void {
    this.nativeFullscreen.set(active);
    const surface = this.playerSurfaceRef?.nativeElement;
    const fullscreenActive = active || this.cssFullscreen() || (!!surface && document.fullscreenElement === surface);
    this.fullscreen.set(fullscreenActive);
    this.syncFullscreenOrientation(fullscreenActive);
  }
  onMediaError(): void {
    const video = this.videoRef?.nativeElement;
    if (!video?.currentSrc) return;
    const errorCode = video.error?.code;
    if (this.playbackState.kind() === 'live') {
      this.recoverLiveStream(errorCode === MediaError.MEDIA_ERR_DECODE ? 'mediaError' : errorCode === MediaError.MEDIA_ERR_NETWORK ? 'networkError' : 'mediaError');
      return;
    }
    let detail = 'El navegador no pudo reproducir el flujo. La causa concreta todavía no está confirmada.';
    if (errorCode === MediaError.MEDIA_ERR_NETWORK) detail = 'El navegador perdió la conexión con el flujo.';
    if (errorCode === MediaError.MEDIA_ERR_DECODE) detail = 'El navegador no pudo decodificar el flujo recibido. No se ha identificado un códec concreto.';
    if (errorCode === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED) detail = 'El navegador no admite el formato recibido o el recurso no es válido.';
    if (errorCode === MediaError.MEDIA_ERR_ABORTED) detail = 'El navegador interrumpió la carga del vídeo.';
    this.failAttempt(this.mediaAttempt, 'No se pudo reproducir este archivo', detail, errorCode === MediaError.MEDIA_ERR_DECODE || errorCode === MediaError.MEDIA_ERR_SRC_NOT_SUPPORTED, errorCode === MediaError.MEDIA_ERR_NETWORK || errorCode === MediaError.MEDIA_ERR_ABORTED);
  }
  onTimeUpdate(): void {
    this.loading.set(false);
    const video = this.videoRef?.nativeElement;
    if (video && this.playbackState.kind() === 'live' && !video.paused) {
      const now = Date.now();
      if (this.previousLivePosition < 0 || video.currentTime > this.previousLivePosition + 0.03) {
        this.lastLiveAdvanceAt = now;
        this.timers.clearTimeout('stall');
        if (this.liveRecoveryInFlight) {
          this.liveRecoveryInFlight = false;
          this.timers.clearTimeout('liveRecoveryTimeout');
          this.timers.clearTimeout('liveRecoveryAction');
        }
        if (['Recuperando señal', 'Reconectando', 'Señal detenida', 'Esperando señal'].includes(this.liveStateLabel())) {
          this.liveStateLabel.set('Reproduciendo');
        }
      }
      this.liveRecoveryBudget.observeProgress(video.currentTime, now);
      this.previousLivePosition = video.currentTime;
    }
    if (!this.transcoding() && video && this.playbackState.resumePosition() > 0 && video.currentTime >= this.playbackState.resumePosition() - 1) this.playbackState.resumePosition.set(0);
    this.shownPosition.set(this.logicalPosition());
    this.syncEpisodePromptState();
    this.maybeOfferNextEpisodeAtOutro();
    this.syncNextEpisodeCountdownState();
  }

  onWaiting(): void {
    if (this.playbackState.kind() !== 'live') {
      this.loading.set(true);
      return;
    }
    this.liveStateLabel.set('Esperando señal');
    this.timers.clearTimeout('stall');
    this.timers.clearTimeout('liveLoading');
    const video = this.videoRef?.nativeElement;
    if (!this.loading()) {
      // Avoid flashing the full loading overlay for a brief live buffer gap.
      this.timers.setTimeout('liveLoading', () => {
        const current = this.videoRef?.nativeElement;
        if (!this.closing && this.liveStateLabel() === 'Esperando señal' && current && !current.paused) this.loading.set(true);
      }, 1400);
    }
    if (!video || video.paused || this.userPausedLive || navigator.onLine === false) return;
    this.timers.setTimeout('stall', () => {

      const current = this.videoRef?.nativeElement;
      if (navigator.onLine !== false && document.visibilityState !== 'hidden' && current && !current.paused && !this.userPausedLive && !this.closing) this.recoverLiveStream('networkError');
    }, 12_000);
  }

  private readonly onLiveOffline = (): void => {
    if (this.playbackState.kind() !== 'live') return;
    this.timers.clearTimeout('stall');
    this.heartbeatWarning.set(true);
    this.liveStateLabel.set('Sin conexión');
  };

  private readonly onLiveResume = (): void => {
    if (navigator.onLine === false || document.visibilityState === 'hidden' || this.playbackState.kind() !== 'live') return;
    const playback = this.playback();
    if (!playback) return;
    const startPosition = this.videoRef?.nativeElement?.currentTime ?? -1;
    this.lastLiveAdvanceAt = Date.now();
    this.liveStateLabel.set('Reconectando');
    this.sendHeartbeat(playback.id);
    this.timers.clearTimeout('liveResume');
    this.timers.setTimeout('liveResume', () => {
      if (this.playback()?.id !== playback.id || this.closing || this.failed() || this.userPausedLive || this.playbackState.kind() !== 'live') return;
      const video = this.videoRef?.nativeElement;
      if (!video || video.paused) return;
      if (Number.isFinite(startPosition) && startPosition >= 0 && video.currentTime > startPosition + 0.03) return;
      this.recoverLiveStream('resume', '');
    }, 3_000);
  };

  private superviseLiveProgress(playbackId: string): void {
    if (navigator.onLine === false || document.visibilityState === 'hidden' || this.playbackState.kind() !== 'live'
      || this.playbackState.playback()?.id !== playbackId || this.closing || this.failed() || this.userPausedLive || this.liveRecoveryInFlight) return;
    const video = this.videoRef?.nativeElement;
    if (!video || video.paused || Date.now() - this.lastLiveAdvanceAt < 12_000) return;
    this.liveStateLabel.set('Señal detenida');
    this.recoverLiveStream('networkError');
  }

  private tryLiveEventFallback(): boolean {
    const event = this.liveEventContext();
    if (!event || this.liveFallbackHops >= 2 || this.liveChannelSelectionPending()) return false;
    const currentId = this.currentLiveItemId() || event.variantId;
    this.liveFallbackTried.add(currentId);
    const selectedChannel = event.channels.find(channel => channel.name === event.channelName);
    const channels = selectedChannel ? [selectedChannel, ...event.channels.filter(channel => channel !== selectedChannel)] : event.channels;
    for (const channel of channels) {
      for (const variant of channel.variants) {
        if (variant.id === currentId || this.liveFallbackTried.has(variant.id)) continue;
        this.liveFallbackTried.add(variant.id);
        this.liveFallbackHops++;
        this.liveRecoveryInFlight = false;
        this.liveStateLabel.set('Probando otra señal');
        void this.switchLiveEventSignal(channel.name, variant).catch(() => undefined);
        return true;
      }
    }
    return false;
  }

  private recoverLiveStream(errorType: string, details = '', statusCode?: number): void {
    if (statusCode === 404 || statusCode === 410) {
      if (this.playbackState.kind() === 'live' && !this.closing && !this.failed()) void this.reopenLivePlaybackAfterLeaseLoss();
      return;
    }
    const playback = this.playback();
    if (navigator.onLine === false || this.playbackState.kind() !== 'live' || !playback || this.closing || this.failed() || this.liveRecoveryInFlight || this.userPausedLive) return;
    const attempt = this.mediaAttempt;
    const recoveryAttempt = this.liveRecoveryBudget.consumeAttempt();
    if (recoveryAttempt === null) {
      if (this.tryLiveEventFallback()) return;
      this.liveStateLabel.set('Sin señal');
      this.failAttempt(attempt, 'Se perdió la señal', 'No se pudo recuperar el canal. Reintenta o vuelve al catálogo.', false, true);
      return;
    }
    const delay = this.liveRecoveryBudget.retryDelayMs(recoveryAttempt);
    this.liveRecoveryInFlight = true;
    this.lastLiveAdvanceAt = Date.now();
    this.loading.set(true);
    this.liveStateLabel.set('Recuperando señal');
    this.heartbeatWarning.set(false);
    this.timers.clearTimeout('liveLoading');
    this.timers.clearTimeout('stall');
    this.timers.clearTimeout('liveResume');
    const hls = this.hls;
    const reloadSource = () => {
      const format = this.sourcePlayback?.format || playback.format;
      void this.loadMedia(playback.url, format, playback.id);
    };
    this.timers.setTimeout('liveRecoveryAction', () => {
      if (this.playback()?.id !== playback.id || this.closing) return;
      try {
        if (errorType === 'mediaError' && hls && this.hls === hls && !this.liveMediaRecoveryUsed) {
          this.liveMediaRecoveryUsed = true;
          hls.recoverMediaError();
        } else if (errorType === 'networkError' && hls && this.hls === hls && !/^(manifest|level)/.test(details)) {
          hls.startLoad(-1);
        } else {
          reloadSource();
        }
      } catch {
        reloadSource();
      }
    }, delay);
    this.timers.setTimeout('liveRecoveryTimeout', () => {
      if (this.playback()?.id === playback.id && this.liveRecoveryInFlight) {
        this.liveRecoveryInFlight = false;
        this.lastLiveAdvanceAt = Date.now() - 10_000;
      }
    }, 15_000);
  }
  onEnded(): void {
    const playback = this.playback();
    if (!playback || this.naturalEndPlaybackId === playback.id) return;
    const kind = this.playbackState.kind();
    if (kind === 'live') {
      // Some live streams emit ended when the upstream drops the connection.
      // Reuse the bounded recovery path and reload the stream (autoplay) so a
      // paused/ended media element actually resumes.
      this.userPausedLive = false;
      this.recoverLiveStream('ended', 'ended');
      return;
    }
    this.naturalEndPlaybackId = playback.id;
    this.naturalEndState.set(true);
    this.skipPromptSegmentKey = '';
    this.skipPrompt.set(null);
    this.skipPromptHovered.set(false);
    this.skipPromptFocused.set(false);
    this.nextEpisodeCountdownKey = '';
    this.nextEpisodeCountdownMs.set(0);
    this.nextEpisodeHovered.set(false);
    this.nextEpisodeFocused.set(false);
    this.timers.clearInterval('progress');
    this.stopSubtitlePolling();
    if (kind === 'episode') {
      const surface = this.playerSurfaceRef?.nativeElement;
      this.shouldFocusNextOffer = document.fullscreenElement === surface || this.nativeFullscreen() || !!surface?.contains(document.activeElement);
      if (document.fullscreenElement === surface || this.nativeFullscreen()) void this.leaveFullscreen();
      this.controlsVisible.set(true);
    }
    const context = {
      playbackId: playback.id,
      contentKey: playback.contentKey,
      routeGeneration: this.routeGeneration,
      routeUrl: this.router.url,
      sourceId: this.playbackState.sourceId(),
      seriesId: this.playbackState.seriesId(),
      episodeId: kind === 'episode' ? this.playbackState.itemId() : '',
    };
    if (kind === 'episode' && context.sourceId && context.seriesId && context.episodeId) {
      this.nextEpisodeContext = context as NextEpisodeContext;
      this.nextEpisodeStatus.set('loading');
    }
    void this.finishNaturally(playback, kind, context);
  }

  private async finishNaturally(playback: Playback, kind: PlaybackKind, context: { playbackId: string; contentKey: string; routeGeneration: number; routeUrl: string; sourceId: string | null; seriesId: string | undefined; episodeId: string }): Promise<void> {
    if (kind !== 'movie' && kind !== 'episode') return;
    // Persist the terminal position and Trakt stop before the viewed decision so
    // the durable action is ordered after this playback's final scrobble.
    await this.saveProgress(true);
    if (this.traktScrobbleState === 'playing' || this.traktScrobbleState === 'paused') {
      this.traktScrobbleState = 'stopped';
      await this.reportTraktEvent('stop');
    }
    let viewedSaved = false;
    try {
      const state = await firstValueFrom(this.api.setLibraryItemState(playback.contentKey, 'watched'));
      viewedSaved = true;
      this.naturalEndSavedPlaybackId = playback.id;
      if (kind === 'episode') this.bingeSession.recordCompleted(this.playbackState.seriesId());
      if (state.syncStatus === 'failed') this.traktSyncWarning.set('Marcado como visto localmente, pero Trakt no pudo sincronizarlo.');
      else this.traktSyncWarning.set('');
    } catch {
      this.traktSyncWarning.set('No se pudo guardar el estado de visto al finalizar.');
    }
    if (kind === 'episode') {
      if (!viewedSaved) {
        if (this.isCurrentNextEpisodeContext(context)) { this.nextEpisodeStatus.set('save_failed'); this.focusNextOfferIfNeeded(); }
        return;
      }
      if (context.sourceId && context.seriesId && context.episodeId) {
        const nextContext: NextEpisodeContext = {
          playbackId: context.playbackId, contentKey: context.contentKey,
          routeGeneration: context.routeGeneration, routeUrl: context.routeUrl,
          sourceId: context.sourceId, seriesId: context.seriesId, episodeId: context.episodeId,
        };
        if (this.isCurrentNextEpisodeContext(nextContext) && this.nextEpisodeContext) await this.resolveNextEpisode(this.nextEpisodeContext);
        else this.persistNextUpForEpisode(nextContext);
      }
      return;
    }
    if (this.isCurrentNaturalEnd(playback.id, context.routeGeneration, context.routeUrl)) await this.exit();
  }

  private isCurrentNaturalEnd(playbackId: string, routeGeneration: number, routeUrl: string): boolean {
    return this.playback()?.id === playbackId && this.routeGeneration === routeGeneration && this.router.url === routeUrl;
  }

  private isCurrentNextEpisodeContext(context: { playbackId: string; routeGeneration: number; routeUrl: string }): boolean {
    return this.isCurrentNaturalEnd(context.playbackId, context.routeGeneration, context.routeUrl);
  }

  private async resolveNextEpisode(context: NextEpisodeContext): Promise<void> {
    this.nextEpisodeBusy.set(true);
    this.nextEpisode.set(null);
    this.nextEpisodeStatus.set('loading');
    this.resetNextEpisodeMetadata();
    try {
      const result = await firstValueFrom(this.api.seriesContinuation(context.sourceId, context.seriesId, context.episodeId));
      this.persistNextUpFromContinuation(context.contentKey, result);
      if (!this.isCurrentNextEpisodeContext(context)) return;
      if (result.status === 'ready' && result.episode) {
        this.nextEpisode.set(result.episode);
        this.nextEpisodeStatus.set('ready');
        this.loadNextEpisodeMetadata(context.sourceId, context.seriesId, result.episode, context.playbackId);
        this.syncNextEpisodeCountdownState();
      } else if (result.status === 'finished' || result.status === 'ambiguous' || result.status === 'unavailable') {
        this.nextEpisodeStatus.set(result.status);
      } else {
        this.nextEpisodeStatus.set('error');
      }
      this.focusNextOfferIfNeeded();
    } catch {
      if (this.isCurrentNextEpisodeContext(context)) { this.nextEpisodeStatus.set('error'); this.focusNextOfferIfNeeded(); }
    } finally {
      if (this.isCurrentNextEpisodeContext(context)) this.nextEpisodeBusy.set(false);
    }
  }

  async retryNextEpisode(): Promise<void> {
    const context = this.nextEpisodeContext;
    if (!context || !this.isCurrentNextEpisodeContext(context) || this.nextEpisodeBusy()) return;
    this.nextEpisodeBusy.set(true);
    try {
      if (this.naturalEndSavedPlaybackId !== context.playbackId) {
        if (!await this.finalizeEpisodeBeforeNext(context)) return;
      }
      await this.resolveNextEpisode(context);
    } catch {
      if (this.isCurrentNextEpisodeContext(context)) this.nextEpisodeStatus.set('error');
    } finally {
      if (this.isCurrentNextEpisodeContext(context)) this.nextEpisodeBusy.set(false);
    }
  }

  dismissNextEpisodeOffer(): void {
    if (this.nextEpisodeBusy()) return;
    this.nextEpisode.set(null);
    this.nextEpisodeStatus.set('dismissed');
    this.resetNextEpisodeMetadata();
    this.nextEpisodeCountdownKey = '';
    this.nextEpisodeCountdownMs.set(0);
    this.nextEpisodeHovered.set(false);
    this.nextEpisodeFocused.set(false);
  }

  private async finalizeEpisodeBeforeNext(context: { playbackId: string; routeGeneration: number; routeUrl: string }): Promise<boolean> {
    const playback = this.playback();
    if (!playback || playback.id !== context.playbackId) return false;
    this.timers.clearInterval('progress');
    await this.saveProgress(true);
    if (this.closing || this.playback()?.id !== context.playbackId) return false;
    if (this.traktScrobbleState === 'playing' || this.traktScrobbleState === 'paused') {
      this.traktScrobbleState = 'stopped';
      await this.reportTraktEvent('stop');
    }
    if (!this.isCurrentNextEpisodeContext(context)) return false;
    try {
      const state = await firstValueFrom(this.api.setLibraryItemState(playback.contentKey, 'watched'));
      if (!this.isCurrentNextEpisodeContext(context)) return false;
      this.naturalEndSavedPlaybackId = context.playbackId;
      this.bingeSession.recordCompleted(this.playbackState.seriesId());
      if (state.syncStatus === 'failed') this.traktSyncWarning.set('Marcado como visto localmente, pero Trakt no pudo sincronizarlo.');
      else this.traktSyncWarning.set('');
      return true;
    } catch {
      this.finalProgressConfirmed = false;
      if (this.isCurrentNextEpisodeContext(context)) this.nextEpisodeStatus.set('save_failed');
      this.ensureProgressTimer();
      return false;
    }
  }

  async playNextEpisode(): Promise<void> {
    const context = this.nextEpisodeContext;
    const candidate = this.nextEpisode();
    if (!context || !candidate || this.nextEpisodeStatus() !== 'ready' || this.nextEpisodeBusy() || !this.isCurrentNextEpisodeContext(context)) return;
    if (this.shouldPromptStillWatching()) {
      this.stillWatchingOpen.set(true);
      this.nextEpisodeCountdownMs.set(0);
      return;
    }
    this.nextEpisodeBusy.set(true);
    try {
      const sourceResult = await firstValueFrom(this.api.sources());
      if (!this.isCurrentNextEpisodeContext(context)) return;
      const source = sourceResult.sources.find(value => value.id === context.sourceId);
      if (!source) throw new Error('source unavailable');
      const [series, episodeResult] = await Promise.all([
        firstValueFrom(this.api.item(source.id, 'series', context.seriesId)),
        firstValueFrom(this.api.episodes(source.id, context.seriesId)),
      ]);
      if (!this.isCurrentNextEpisodeContext(context)) return;
      const episode = episodeResult.episodes.find(value => value.id === candidate.id
        && value.season === candidate.season && value.episode === candidate.episode
        && (!candidate.contentKey || value.contentKey === candidate.contentKey));
      if (!episode) throw new Error('episode changed');
      const destination = await this.contentRoutes.episode(source, series, episode, episode.season);
      if (!this.isCurrentNextEpisodeContext(context)) return;
      if (this.naturalEndSavedPlaybackId !== context.playbackId) {
        if (!await this.finalizeEpisodeBeforeNext(context)) return;
      }
      if (this.shouldPromptStillWatching()) {
        this.stillWatchingOpen.set(true);
        this.nextEpisodeCountdownMs.set(0);
        return;
      }
      const navigated = await this.router.navigateByUrl(destination, { replaceUrl: true, state: this.returnContext(source.id) });
      if (!navigated && this.isCurrentNextEpisodeContext(context)) {
        this.traktSyncWarning.set('No se pudo cerrar la reproducción actual. Vuelve a intentarlo antes de abrir otro episodio.');
      }
    } catch {
      if (this.isCurrentNextEpisodeContext(context)) {
        this.nextEpisodeStatus.set('unavailable');
        this.traktSyncWarning.set('No se pudo validar el siguiente episodio en el catálogo actual. Vuelve a buscarlo desde la ficha.');
      }
    } finally {
      if (this.isCurrentNextEpisodeContext(context)) this.nextEpisodeBusy.set(false);
    }
  }

  async play(): Promise<void> {
    const video = this.videoRef?.nativeElement; if (!video) return;
    const playbackId = this.playback()?.id;
    if (!playbackId) return;
    if (this.naturalEndState()) {
      if (this.playbackState.kind() === 'live') return;
      // Replaying after the end is an explicit new start from 0. Clear the
      // ended state and the next-episode offer; timers resume with playback.
      this.naturalEndState.set(false);
      this.naturalEndPlaybackId = '';
      this.naturalEndSavedPlaybackId = '';
      this.completionPlaybackId = '';
      this.completionPromise = undefined;
      this.finalProgressConfirmed = false;
      this.nextEpisode.set(null);
      this.nextEpisodeStatus.set('dismissed');
      this.resetNextEpisodeMetadata();
      this.skipPromptSegmentKey = '';
      this.nextEpisodeCountdownKey = '';
      this.nextEpisodeCountdownMs.set(0);
      this.nextEpisodeHovered.set(false);
      this.nextEpisodeFocused.set(false);
      this.timelinePreview.set(null);
      this.shownPosition.set(0);
      this.playbackState.resumePosition.set(0);
      this.ensureProgressTimer();
      if (this.transcoding()) {
        this.startTranscode(true, 0, undefined, true);
        return;
      }
      if (Number.isFinite(video.duration)) {
        try { video.currentTime = 0; } catch { /* metadata may not allow seeking yet */ }
      }
    }
    if (this.recoverLongPause()) return;
    try { await video.play(); if (this.playback()?.id === playbackId) this.needsTap.set(false); }
    catch { if (this.playback()?.id === playbackId) this.needsTap.set(true); }
  }

  retry(): void {
    if (this.transcoding()) {
      this.startTranscode(true);
      return;
    }
    this.failed.set(false); this.loading.set(true); this.needsTap.set(false);
    void this.handleRouteSelection(String(this.route.snapshot.data['screen'] || ''), String(this.route.snapshot.data['contentKind'] || ''), this.route.snapshot.paramMap.get('sourceId'), this.route.snapshot.paramMap.get('itemId'), this.route.snapshot.paramMap.get('episodeId'), true);
  }

  recoverLink(search: boolean): void {
    void this.router.navigateByUrl('/', { replaceUrl: true, state: { openSearch: search } });
  }

  canOfferTranscode(): boolean {
    return this.allowExplicitTranscode() && !this.transcodeBusy() && !this.transcoding() && this.playbackState.kind() !== 'live' && this.sourcePlayback?.format === 'file';
  }

  logicalPosition(): number {
    const video = this.videoRef?.nativeElement;
    const local = video && Number.isFinite(video.currentTime) ? Math.max(0, video.currentTime) : 0;
    if (this.transcoding()) return this.transcodeOffset() + local;
    // Once real media metadata is available the video clock is authoritative;
    // a pending resume offset must not mask a user seek or a new position.
    if (video && video.readyState >= 1 && Number.isFinite(video.duration) && video.duration > 0) return local;
    return Math.max(local, this.playbackState.resumePosition());
  }

  formatTime(seconds: number): string {
    if (!Number.isFinite(seconds) || seconds < 0) return '—';
    const total = Math.floor(seconds);
    return `${Math.floor(total / 3600) ? `${Math.floor(total / 3600)}:` : ''}${String(Math.floor(total % 3600 / 60)).padStart(2, '0')}:${String(total % 60).padStart(2, '0')}`;
  }

  startTranscode(explicit: boolean, offsetSeconds = this.logicalPosition(), selection?: {trackRevision?: string; audioTrackId?: string; subtitleTrackId?: string}, resumeOverride?: boolean): void {
    if (this.transcodeBusy() || this.closing || (this.automaticFallbackAttempted && !explicit)) return;
    if (!explicit) this.automaticFallbackAttempted = true;
    const task = this.performTranscode(offsetSeconds, selection, resumeOverride);
    this.transcodeTask = task;
    void task.finally(() => { if (this.transcodeTask === task) this.transcodeTask = undefined; });
  }


  openHome(event: MouseEvent): void {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    void this.goHome();
  }

  private async goHome(): Promise<void> {
    if (this.homeNavigationPending) return;
    this.homeNavigationPending = true;
    try {
      const navigated = await this.router.navigateByUrl('/');
      if (!navigated) this.homeNavigationPending = false;
    } catch {
      this.homeNavigationPending = false;
    }
  }

  async exit(): Promise<void> {
    const snapshot = this.route.snapshot;
    const generation = this.routeGeneration;
    const routeUrl = this.router.url;
    const data = snapshot.data;
    const params = snapshot.paramMap;
    const routeKind = String(data['contentKind'] || '');
    const legacy = data['legacy'] === true;
    const kind = routeKind as CatalogKind;
    if (kind !== 'live' && this.returnToDetailFromHistory()) {
      if (this.historyExitPending) return;
      this.historyExitPending = true;
      setTimeout(() => { this.historyExitPending = false; }, 1_200);
      window.history.back();
      return;
    }
    const ref = legacy ? null : this.contentRoutes.parseRef(params.get(kind === 'series' ? 'seriesRef' : 'itemRef'));
    const episodeRef = legacy ? null : this.contentRoutes.parseEpisodeRef(params.get('episodeRef'));
    const itemId = legacy ? params.get('itemId') : ref?.id;
    const seriesId = kind === 'series' ? itemId : undefined;
    const episodeId = legacy ? params.get('episodeId') : episodeRef?.id;
    const rawSourceId = legacy ? params.get('sourceId') : this.playbackState.sourceId();
    const sourcesResult = await firstValueFrom(this.api.sources()).catch(() => null);
    if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
    const sources = sourcesResult?.sources || [];
    const query = this.router.parseUrl(routeUrl).queryParamMap;
    const queryKeys = Object.keys(this.router.parseUrl(routeUrl).queryParams);
    const queryValid = legacy
      ? queryKeys.every(key => key === 'season') && query.getAll('season').length <= 1 && (query.get('season') === null || kind === 'series' && /^[0-9]{1,6}$/.test(query.get('season') || ''))
      : this.contentRoutes.validOrigin(query.get('o')) && query.getAll('o').length === 1 && queryKeys.every(key => key === 'o' || key === 'temporada') && query.getAll('temporada').length <= 1 && (query.get('temporada') === null || kind === 'series' && /^[0-9]{1,6}$/.test(query.get('temporada') || ''));
    const source = queryValid && sources.length === 1 && (!legacy || sources[0].id === rawSourceId)
      && (legacy || await this.contentRoutes.origin(sources[0].id) === query.get('o')) ? sources[0] : null;
    let destination = '/';
    let returnState: Record<string, unknown> = {};
    if (source) {
      returnState = this.returnContext(source.id);
      const origin = await this.contentRoutes.origin(source.id);
      try {
        if (kind === 'live') {
          const context = (returnState as { catalogContext?: { section?: string; search?: string; languageId?: string; categoryId?: string; page?: number; liveView?: 'all' | 'favorites' | 'recent' } }).catalogContext;
          if (context?.section === 'events' && !legacy) destination = '/eventos';
          else {
            const languageId = context?.languageId || '';
            destination = this.contentRoutes.catalogUrl({
              section: 'live', search: context?.search || '', languageId, languageAll: context?.section === 'live' && !languageId, categoryId: context?.categoryId || '',
              page: Number.isInteger(context?.page) && (context?.page || 0) > 0 ? context!.page! : 1,
              otherContent: false, discoveryMode: false, discoveryGenre: '', discoverySearch: '', liveView: context?.liveView || 'all',
            }, origin);
          }
        } else if (kind === 'movie' && itemId) {
          const item = await firstValueFrom(this.api.item(source.id, 'movie', itemId));
          destination = await this.contentRoutes.movie(source, item);
        } else if (kind === 'series' && seriesId) {
          let season = this.activeSeason;
          const rawSeason = snapshot.queryParamMap.get(legacy ? 'season' : 'temporada');
          try {
            const series = await firstValueFrom(this.api.item(source.id, 'series', seriesId));
            if (episodeId) {
              try {
                const { episodes } = await firstValueFrom(this.api.episodes(source.id, seriesId));
                season = episodes.find(value => value.id === episodeId)?.season;
              } catch { /* use a season already captured from this requested URL */ }
            }
            if (season === undefined && rawSeason !== null && /^[0-9]{1,6}$/.test(rawSeason)) season = Number(rawSeason);
            destination = await this.contentRoutes.series(source, series, season);
          } catch {
            const seriesRef = legacy ? null : this.contentRoutes.parseRef(params.get('seriesRef'));
            if (seriesRef) destination = this.contentRoutes.seriesRef(seriesRef, origin, rawSeason !== null && /^[0-9]{1,6}$/.test(rawSeason) ? Number(rawSeason) : undefined);
          }
        }
      } catch {
        if (kind === 'movie' && !legacy && ref) destination = this.contentRoutes.movieRef(ref, origin);
      }
    }
    if (generation !== this.routeGeneration || routeUrl !== this.router.url) return;
    await this.router.navigateByUrl(destination, { replaceUrl: true, state: returnState });
  }

  async closeForNavigation(): Promise<boolean> {
    const previousGeneration = this.routeGeneration;
    const navigationGeneration = ++this.routeGeneration;
    if (!await this.closeActivePlayback()) {
      if (this.routeGeneration === navigationGeneration) {
        this.routeGeneration = previousGeneration;
        if (this.nextEpisodeContext) this.nextEpisodeContext.routeGeneration = previousGeneration;
      }
      return false;
    }
    const pending = this.pendingOpen;
    if (pending) await pending.catch(() => undefined);
    return true;
  }

  async prepareForRoute(nextUrl: string): Promise<boolean> {
    if (await this.samePlaybackIdentity(nextUrl) || await this.samePendingIdentity(nextUrl)) return true;
    if (!this.isPlaybackRouteUrl(nextUrl)) {
      // Leaving the player must not trap the user when the API cannot confirm
      // the close. Keep blocking only transitions to another playback.
      this.bingeSession.clear();
      if (await this.closeForNavigation()) return true;
      this.abandonLocalPlayback();
      return true;
    }
    return this.closeForNavigation();
  }

  private isPlaybackRouteUrl(url: string): boolean {
    try {
      const parts = this.router.parseUrl(url).root.children['primary']?.segments.map(segment => segment.path) || [];
      if (parts[0] === 'player') return true;
      if (parts[0] === 'directo' && parts.length === 2) return true;
      if (parts[0] === 'peliculas' && parts.length === 3 && parts[2] === 'ver') return true;
      if (parts[0] === 'series' && parts.length === 4 && parts[2] === 'episodios') return true;
      if (parts[0] === 'sources') {
        if (parts[2] === 'live' && parts.length === 4) return true;
        if (parts[2] === 'movies' && parts.length === 5 && parts[4] === 'watch') return true;
        if (parts[2] === 'series' && parts.length === 6 && parts[4] === 'episodes') return true;
      }
    } catch { return false; }
    return false;
  }

  private abandonLocalPlayback(): void {
    this.closing = true;
    const playback = this.playback();
    if (playback && this.transcodeRequested) void firstValueFrom(this.api.cancelTranscode(playback.id)).catch(() => undefined);
    this.stopPlaybackTimers();
    this.detachMedia();
    this.finalSnapshot = undefined;
    this.playbackState.clear();
    this.sourcePlayback = undefined;
    this.activeSeason = undefined;
    this.activeEpisodeNumber = undefined;
    this.resetEpisodeSegments();
    this.nativeDurationValue.set(0);
    this.transcoding.set(false); this.transcodeBusy.set(false); this.transcodeRequested = false;
    this.activeManifest = undefined; this.transcodeGeneration = ''; this.pausedAt = undefined; this.transcodeTask = undefined;
    this.failed.set(false); this.loading.set(false); this.closing = false;
  }

  private async samePendingIdentity(url: string): Promise<boolean> {
    const pending = this.pendingSelection;
    if (!pending) return false;
    const parsed = this.router.parseUrl(url);
    const parts = parsed.root.children['primary']?.segments.map(segment => segment.path) || [];
    let sourceMatches = false, kind: CatalogKind | null = null, itemId = '', episodeId: string | null = null;
    try {
      if (parts[0] === 'directo' && parts.length === 2) {
        sourceMatches = await this.contentRoutes.origin(pending.sourceId) === parsed.queryParamMap.get('o');
        kind = 'live'; itemId = this.contentRoutes.parseRef(parts[1])?.id || '';
      } else if (parts[0] === 'peliculas' && parts.length === 3 && parts[2] === 'ver') {
        sourceMatches = await this.contentRoutes.origin(pending.sourceId) === parsed.queryParamMap.get('o');
        kind = 'movie'; itemId = this.contentRoutes.parseRef(parts[1])?.id || '';
      } else if (parts[0] === 'series' && parts.length === 4 && parts[2] === 'episodios') {
        sourceMatches = await this.contentRoutes.origin(pending.sourceId) === parsed.queryParamMap.get('o');
        kind = 'series'; itemId = this.contentRoutes.parseRef(parts[1])?.id || ''; episodeId = this.contentRoutes.parseEpisodeRef(parts[3])?.id || null;
      } else if (parts[0] === 'sources') {
        sourceMatches = parts[1] === pending.sourceId;
        if (parts[2] === 'live' && parts.length === 4) { kind = 'live'; itemId = parts[3]; }
        else if (parts[2] === 'movies' && parts.length === 5 && parts[4] === 'watch') { kind = 'movie'; itemId = parts[3]; }
        else if (parts[2] === 'series' && parts.length === 6 && parts[4] === 'episodes') { kind = 'series'; itemId = parts[3]; episodeId = parts[5]; }
      }
    } catch { return false; }
    return sourceMatches && kind === pending.kind && itemId === pending.itemId && episodeId === pending.episodeId;
  }

  private async samePlaybackIdentity(url: string): Promise<boolean> {
    const sourceId = this.playbackState.sourceId();
    const currentKind = this.playbackState.kind();
    const currentItemId = this.playbackState.itemId();
    const currentSeriesId = this.playbackState.seriesId();
    if (!sourceId || !currentItemId || !this.playbackState.playback()) return false;
    const parsed = this.router.parseUrl(url);
    const parts = parsed.root.children['primary']?.segments.map(segment => segment.path) || [];
    let sourceMatches = false, kind: PlaybackKind | null = null, itemId = '', seriesId: string | undefined;
    try {
      if (parts[0] === 'directo' && parts.length === 2) {
        const ref = this.contentRoutes.parseRef(parts[1]);
        sourceMatches = await this.contentRoutes.origin(sourceId) === parsed.queryParamMap.get('o');
        kind = 'live'; itemId = ref?.id || '';
      } else if (parts[0] === 'peliculas' && parts.length === 3 && parts[2] === 'ver') {
        const ref = this.contentRoutes.parseRef(parts[1]);
        sourceMatches = await this.contentRoutes.origin(sourceId) === parsed.queryParamMap.get('o');
        kind = 'movie'; itemId = ref?.id || '';
      } else if (parts[0] === 'series' && parts.length === 4 && parts[2] === 'episodios') {
        const series = this.contentRoutes.parseRef(parts[1]);
        const episode = this.contentRoutes.parseEpisodeRef(parts[3]);
        sourceMatches = await this.contentRoutes.origin(sourceId) === parsed.queryParamMap.get('o');
        kind = 'episode'; itemId = episode?.id || ''; seriesId = series?.id;
      } else if (parts[0] === 'sources') {
        sourceMatches = parts[1] === sourceId;
        if (parts[2] === 'live' && parts.length === 4) { kind = 'live'; itemId = parts[3]; }
        else if (parts[2] === 'movies' && parts.length === 5 && parts[4] === 'watch') { kind = 'movie'; itemId = parts[3]; }
        else if (parts[2] === 'series' && parts.length === 6 && parts[4] === 'episodes') { kind = 'episode'; seriesId = parts[3]; itemId = parts[5]; }
      }
    } catch { return false; }
    return sourceMatches && kind === currentKind && itemId === currentItemId && seriesId === currentSeriesId;
  }

  private async closeActivePlayback(): Promise<boolean> {
    if (this.closeOperation) return this.closeOperation;
    const task = (async () => {
      this.closing = true;
      const playback = this.playback();
      this.stopPlaybackTimers();
      const shouldCancelTranscode = this.transcodeRequested;
      const transcode = this.transcodeTask;
      const firstTranscodeCancel = playback && shouldCancelTranscode
        ? firstValueFrom(this.api.cancelTranscode(playback.id)).catch(() => undefined)
        : Promise.resolve(undefined);
      const finalWrites: Promise<unknown>[] = [];
      const closingKind = this.playbackState.kind();
      if (playback && closingKind !== 'live') {
        // Capture the terminal position before detaching the video element so
        // a retry after a failed close can still persist the same values.
        if (!this.finalSnapshot) {
          const snapshot = this.playbackProgressPosition();
          if (snapshot) this.finalSnapshot = snapshot;
        }
        const progressWrite = this.saveProgress(true);
        finalWrites.push(progressWrite);
        let stopWrite: Promise<unknown> = Promise.resolve();
        if (this.traktScrobbleState === 'playing' || this.traktScrobbleState === 'paused') {
          const previousState = this.traktScrobbleState;
          this.traktScrobbleState = 'stopped';
          stopWrite = this.reportTraktEvent('stop').then(ok => {
            if (!ok) this.traktScrobbleState = previousState;
          });
          finalWrites.push(stopWrite);
        }
        const completionContext = this.completionContextFor(playback, closingKind);
        const snapshot = this.finalSnapshot;
        if (completionContext && snapshot && this.canCompleteOnExit(playback.id, closingKind, snapshot)) {
          finalWrites.push(Promise.allSettled([progressWrite, stopWrite]).then(() => this.completePlaybackOnExit(completionContext)));
        }
      }
      // Stop local playback before waiting on any provider or API request.
      this.detachMedia();
      if (finalWrites.length) {
        // The API validates the playback lease, so let the final progress/scrobble
        // requests commit before confirming the close. Keep navigation responsive.
        await Promise.race([Promise.allSettled(finalWrites), new Promise(resolve => setTimeout(resolve, 1500))]);
      }
      const background: Promise<unknown>[] = [firstTranscodeCancel];
      if (transcode) background.push(transcode.catch(() => undefined));
      const closeConfirmed = playback ? await this.cleanupPlayback(playback, false) : true;
      if (!closeConfirmed) {
        this.closing = false;
        this.failed.set(true); this.loading.set(false);
        this.failureTitle.set('No se pudo cerrar la reproducción');
        this.failureDetail.set('La API no confirmó el cierre. No se abrirá otro medio; vuelve a intentarlo.');
        return false;
      }
      if (playback && this.playbackState.playback()?.id === playback.id) this.playbackState.clear();
      this.finalSnapshot = undefined;
      this.sourcePlayback = undefined;
      this.activeSeason = undefined;
      this.activeEpisodeNumber = undefined;
      this.transcoding.set(false); this.transcodeBusy.set(false); this.transcodeRequested = false;
      this.activeManifest = undefined; this.transcodeGeneration = ''; this.pausedAt = undefined; this.transcodeTask = undefined;
      await Promise.race([Promise.allSettled(background), new Promise(resolve => setTimeout(resolve, 650))]);
      return true;
    })();
    this.closeOperation = task;
    try { return await task; } finally { if (this.closeOperation === task) this.closeOperation = undefined; }
  }

  private completionContextFor(playback: Playback, kind: PlaybackKind): PlaybackCompletionContext | null {
    if (kind !== 'movie' && kind !== 'episode') return null;
    return {
      playbackId: playback.id,
      contentKey: playback.contentKey,
      kind,
      sourceId: this.playbackState.sourceId() || null,
      seriesId: kind === 'episode' ? this.playbackState.seriesId() : undefined,
      episodeId: kind === 'episode' ? this.playbackState.itemId() : '',
    };
  }

  private canCompleteOnExit(playbackId: string, kind: PlaybackKind, snapshot: { position: number; duration: number }): boolean {
    if (kind === 'live' || this.failed()) return false;
    if (this.naturalEndPlaybackId === playbackId || this.naturalEndSavedPlaybackId === playbackId || this.completionPlaybackId === playbackId) return false;
    if (progressCompleted(snapshot.position, snapshot.duration)) return true;
    if (kind === 'episode') {
      const outro = this.outroSegment();
      if (outro && snapshot.duration > 0 && outro.startSeconds >= snapshot.duration * 0.5 && snapshot.position >= outro.startSeconds) return true;
    }
    return false;
  }

  private completePlaybackOnExit(context: PlaybackCompletionContext): Promise<void> {
    if (this.completionPlaybackId === context.playbackId && this.completionPromise) return this.completionPromise;
    this.completionPlaybackId = context.playbackId;
    const task = (async () => {
      try {
        const continuationPromise = context.kind === 'episode' && context.sourceId && context.seriesId && context.episodeId
          ? firstValueFrom(this.api.seriesContinuation(context.sourceId, context.seriesId, context.episodeId)).catch(() => null)
          : Promise.resolve(null);
        const [, continuation] = await Promise.all([
          firstValueFrom(this.api.setLibraryItemState(context.contentKey, 'watched')),
          continuationPromise,
        ]);
        if (continuation?.status === 'ready' && continuation.episode?.contentKey) {
          await firstValueFrom(this.api.saveNextUp(context.contentKey, continuation.episode)).catch(() => undefined);
        }
      } catch {
        // Leaving the player is independent of network failures. The final
        // progress snapshot remains saved if the completion request fails.
      }
    })();
    this.completionPromise = task;
    return task;
  }

  private persistNextUpFromContinuation(previousContentKey: string, result: SeriesContinuation | null | undefined): void {
    if (!previousContentKey || result?.status !== 'ready' || !result.episode?.contentKey) return;
    void firstValueFrom(this.api.saveNextUp(previousContentKey, result.episode)).catch(() => undefined);
  }

  private persistNextUpForEpisode(context: NextEpisodeContext): void {
    void firstValueFrom(this.api.seriesContinuation(context.sourceId, context.seriesId, context.episodeId))
      .then(result => this.persistNextUpFromContinuation(context.contentKey, result))
      .catch(() => undefined);
  }

  private async cleanupPlayback(playback: Playback, cancelTranscode = false): Promise<boolean> {
    const existing = this.closeOperations.get(playback.id);
    if (existing) return existing;
    const close = firstValueFrom(this.api.closePlayback(playback.id)).then(() => true, () => false);
    if (cancelTranscode) void firstValueFrom(this.api.cancelTranscode(playback.id)).catch(() => undefined);
    const operation = close;
    this.closeOperations.set(playback.id, operation);
    void operation.then(confirmed => { if (!confirmed && this.closeOperations.get(playback.id) === operation) this.closeOperations.delete(playback.id); });
    return operation;
  }

  private async loadMedia(url: string, format: 'hls'|'file', playbackId: string, autoplay = true): Promise<void> {
    if (this.closing || this.playbackState.playback()?.id !== playbackId) return;
    const attempt = ++this.mediaAttempt;
    const video = this.videoRef?.nativeElement;
    if (!video) { queueMicrotask(() => { if (attempt === this.mediaAttempt && !this.closing && this.playbackState.playback()?.id === playbackId) void this.loadMedia(url, format, playbackId); }); return; }
    this.hls?.destroy(); this.hls = undefined; video.pause(); video.removeAttribute('src'); video.load();
    this.resetMediaInfo();
    this.failed.set(false); this.loading.set(true);
    if (format === 'hls') {
      try {
        const { default: Hls } = await import('hls.js');
        if (attempt !== this.mediaAttempt || this.closing || this.playbackState.playback()?.id !== playbackId) return;
        if (Hls.isSupported()) {
          const liveConfig = this.playbackState.kind() === 'live' ? liveHlsConfig() : {};
          const hls = new Hls({ enableWorker: true, lowLatencyMode: true, ...liveConfig });
          this.hls = hls;
          const updateLevelMediaInfo = () => {
            const index = hls.currentLevel >= 0 ? hls.currentLevel : (hls.levels?.length ? 0 : -1);
            const level = index >= 0 ? hls.levels[index] as { width?: number; height?: number; videoCodec?: string; audioCodec?: string; frameRate?: number; attrs?: Record<string, string> } | undefined : undefined;
            if (!level) return;
            if (Number.isFinite(level.width) && level.width && Number.isFinite(level.height) && level.height) this.mediaResolution.set(`${level.width}×${level.height}`);
            if (typeof level.videoCodec === 'string' && level.videoCodec.trim()) this.mediaVideoCodec.set(level.videoCodec.trim());
            if (typeof level.audioCodec === 'string' && level.audioCodec.trim()) this.mediaAudioCodec.set(level.audioCodec.trim());
            const rawRate = typeof level.frameRate === 'number' ? level.frameRate : Number(level.attrs?.['FRAME-RATE']);
            const normalized = normalizeFrameRate(rawRate);
            if (normalized !== null) this.mediaFrameRate.set(normalized);
          };
          hls.on(Hls.Events.MANIFEST_PARSED, updateLevelMediaInfo);
          hls.on(Hls.Events.LEVEL_SWITCHED, updateLevelMediaInfo);
          hls.on(Hls.Events.ERROR, (_event, raw) => {
            const data = raw as { fatal?: boolean; type?: string; details?: string; response?: { code?: number } };
            if (data?.fatal) {
              if (this.playbackState.kind() === 'live') {
                this.recoverLiveStream(data.type || 'networkError', data.details || '', data.response?.code);
                return;
              }
              const detail = data.type === 'mediaError'
                ? 'El navegador no pudo decodificar el flujo HLS. El códec concreto no está confirmado.'
                : 'Falló la carga del flujo HLS. Consultando el diagnóstico de transporte disponible.';
              this.failAttempt(attempt, 'No se pudo reproducir el flujo HLS', detail, data.type === 'mediaError', data.type !== 'mediaError');
            }
          });
          const updateAudio = () => {
            if (this.transcoding() && this.trackRevision) {
              this.audioChoices.set(this.serverAudioChoices());
              this.ensureServerAudioSelection();
              return;
            }
            const choices: TrackChoice[] = hls.audioTracks.map((track, index) => ({
              key: `hls-audio:${index}`,
              label: this.trackLabel(track.lang, track.name, index),
              lang: this.languageKey(track.lang || track.name),
            }));
            this.audioChoices.set(choices);
            this.maybeApplyAudioPreference();
            if (!choices.some(choice => choice.key === this.selectedAudio())) {
              const selected = hls.audioTrack;
              this.selectedAudio.set(selected >= 0 ? `hls-audio:${selected}` : '');
            }
          };
          const updateSubtitles = () => {
            if (this.transcoding() && this.trackRevision) {
              this.subtitleChoices.set(this.serverSubtitleChoices());
              return;
            }
            const choices: TrackChoice[] = hls.subtitleTracks.map((track, index) => ({
              key: `hls-subtitle:${index}`,
              label: this.trackLabel(track.lang, track.name, index),
              lang: this.languageKey(track.lang || track.name),
              forced: /forzad|forced/i.test(track.name || ''),
            }));
            this.subtitleChoices.set(choices);
            this.maybeApplySubtitlePreference();
            if (this.selectedSubtitle() !== 'off' && !choices.some(choice => choice.key === this.selectedSubtitle())) {
              const selected = hls.subtitleTrack;
              this.selectedSubtitle.set(selected >= 0 ? `hls-subtitle:${selected}` : 'off');
            }
          };
          hls.on(Hls.Events.AUDIO_TRACKS_UPDATED, updateAudio);
          hls.on(Hls.Events.AUDIO_TRACK_SWITCHED, updateAudio);
          hls.on(Hls.Events.SUBTITLE_TRACKS_UPDATED, updateSubtitles);
          hls.on(Hls.Events.SUBTITLE_TRACK_SWITCH, updateSubtitles);
          hls.loadSource(url); hls.attachMedia(video);
          hls.on(Hls.Events.MANIFEST_PARSED, () => {
            if (attempt === this.mediaAttempt && !this.closing) { if (autoplay) void this.play(); else this.loading.set(false); }
          });
          return;
        }
        if (video.canPlayType('application/vnd.apple.mpegurl')) {
          video.src = url;
          video.addEventListener('loadedmetadata', this.nativeTrackChange);
          video.addEventListener('loadeddata', this.nativeTrackChange);
          this.refreshNativeTracks();
          if (autoplay) void this.play();
          return;
        }
        this.failureTitle.set('Este navegador no admite HLS');
        this.failureDetail.set('Prueba Safari en iPhone o iPad, que incluye soporte HLS nativo.');
        this.failed.set(true); this.loading.set(false);
      } catch {
        if (attempt !== this.mediaAttempt || this.closing || this.playbackState.playback()?.id !== playbackId) return;
        this.failureTitle.set('No se pudo preparar el reproductor HLS');
        this.failureDetail.set('Recarga la página o prueba otro navegador.');
        this.failed.set(true); this.loading.set(false);
      }
    } else {
      video.src = url;
      video.addEventListener('loadedmetadata', this.nativeTrackChange);
      video.addEventListener('loadeddata', this.nativeTrackChange);
      this.refreshNativeTracks();
      if (autoplay) void this.play();
    }
  }

  private trackLabel(language: string | undefined, name: string | undefined, index: number): string {
    const label = (name || language || '').replace(/[\u0000-\u001f\u007f]/g, '').trim().slice(0, 96);
    return label || `Pista ${index + 1}`;
  }

  private languageDisplayName(code: string): string {
    const raw = code.trim();
    if (!raw) return '';
    const normalized = raw.replaceAll('_', '-').toLowerCase();
    const names: Record<string, string> = {
      spa: 'Español', es: 'Español', 'es-es': 'Castellano', 'es-419': 'Español (Latinoamérica)', 'es-mx': 'Español (México)', castellano: 'Castellano', español: 'Español',
      eng: 'Inglés', en: 'Inglés', english: 'Inglés', inglés: 'Inglés',
      fra: 'Francés', fre: 'Francés', fr: 'Francés', french: 'Francés', francés: 'Francés',
      deu: 'Alemán', ger: 'Alemán', de: 'Alemán', german: 'Alemán', alemán: 'Alemán',
      ita: 'Italiano', it: 'Italiano', italian: 'Italiano', italiano: 'Italiano',
      por: 'Portugués', pt: 'Portugués', 'pt-br': 'Portugués (Brasil)', 'pt-pt': 'Portugués (Portugal)', portuguese: 'Portugués', portugués: 'Portugués',
      rus: 'Ruso', ru: 'Ruso', russian: 'Ruso', ruso: 'Ruso',
      jpn: 'Japonés', ja: 'Japonés', japanese: 'Japonés', japonés: 'Japonés',
      kor: 'Coreano', ko: 'Coreano', korean: 'Coreano', coreano: 'Coreano',
      zho: 'Chino', chi: 'Chino', zh: 'Chino', 'zh-cn': 'Chino (simplificado)', 'zh-tw': 'Chino (tradicional)', chinese: 'Chino', chino: 'Chino',
      ara: 'Árabe', ar: 'Árabe', arabic: 'Árabe', árabe: 'Árabe',
      hin: 'Hindi', hi: 'Hindi', tur: 'Turco', tr: 'Turco', pol: 'Polaco', pl: 'Polaco',
      nld: 'Neerlandés', dut: 'Neerlandés', nl: 'Neerlandés', swe: 'Sueco', sv: 'Sueco',
      nor: 'Noruego', no: 'Noruego', dan: 'Danés', da: 'Danés', fin: 'Finés', fi: 'Finés',
      ces: 'Checo', cze: 'Checo', cs: 'Checo', ell: 'Griego', gre: 'Griego', el: 'Griego',
      heb: 'Hebreo', he: 'Hebreo', tha: 'Tailandés', th: 'Tailandés', vie: 'Vietnamita', vi: 'Vietnamita',
      ind: 'Indonesio', id: 'Indonesio', ukr: 'Ucraniano', uk: 'Ucraniano', ron: 'Rumano', rum: 'Rumano',
      hun: 'Húngaro', hu: 'Húngaro', bul: 'Búlgaro', bg: 'Búlgaro', cat: 'Catalán', ca: 'Catalán',
      glg: 'Gallego', gl: 'Gallego', eus: 'Vasco', baq: 'Vasco', eu: 'Vasco',
      und: 'Idioma no especificado', mul: 'Varios idiomas', unknown: 'Idioma no especificado',
    };
    if (names[normalized]) return names[normalized];
    try {
      const name = new Intl.DisplayNames(['es'], { type: 'language' }).of(normalized);
      if (name && name.toLowerCase() !== normalized) return name.charAt(0).toLocaleUpperCase('es') + name.slice(1);
    } catch { /* Unknown provider language tag. */ }
    return raw;
  }

  private serverTrackLabel(track: VodTrack): string {
    const raw = (track.label || '').replace(/[\u0000-\u001f\u007f]/g, '').trim().slice(0, 96);
    const languageCode = (track.language || '').trim();
    const language = this.languageDisplayName(languageCode);
    const name = !raw || raw.toLowerCase() === languageCode.toLowerCase() ? language || raw : raw;
    const codec = (track.codec || '').toUpperCase();
    return [name || 'Pista', codec].filter(Boolean).join(' · ');
  }

  private withUniqueTrackNames<T extends {key: string; label: string; disabled?: boolean}>(choices: T[]): T[] {
    const counts = new Map<string, number>();
    for (const choice of choices) counts.set(choice.label, (counts.get(choice.label) || 0) + 1);
    const seen = new Map<string, number>();
    return choices.map(choice => {
      if ((counts.get(choice.label) || 0) <= 1) return choice;
      const number = (seen.get(choice.label) || 0) + 1;
      seen.set(choice.label, number);
      return { ...choice, label: `${choice.label} · Opción ${number}` };
    });
  }

  private serverAudioChoices(): TrackChoice[] {
    return this.withUniqueTrackNames(this.inspectedTracks.filter(track => track.type === 'audio').map(track => ({
      key: `server:${track.id}`,
      label: `${this.serverTrackLabel(track)}${track.selectable ? '' : track.unavailable === 'audio_codec_unavailable' ? ' · Códec no compatible' : ' · No disponible'}`,
      disabled: !track.selectable,
      lang: this.languageKey(track.language || track.label),
      forced: false,
    })));
  }

  private serverSubtitleChoices(): TrackChoice[] {
    return this.withUniqueTrackNames(this.inspectedTracks.filter(track => track.type === 'subtitle').map(track => {
      const base = this.serverTrackLabel(track);
      const forced = !!track.forced || /forzad|forced/i.test(track.label || '');
      return {
        key: `server:${track.id}`,
        label: `${base}${forced && !/forzad|forced/i.test(base) ? ' · Forzados' : ''}${track.selectable ? '' : track.unavailable === 'subtitle_not_text' ? ' · Formato de imagen' : ' · No disponible'}`,
        disabled: !track.selectable,
        lang: this.languageKey(track.language || track.label),
        forced,
      };
    }));
  }

  private ensureServerAudioSelection(): void {
    const choices = this.serverAudioChoices();
    if (!choices.length) return;
    const current = this.selectedAudio();
    if (choices.some(choice => choice.key === current && !choice.disabled)) return;
    this.selectedAudio.set((choices.find(choice => !choice.disabled) || choices[0]).key);
  }

  private refreshNativeTracks(): void {
    const video = this.videoRef?.nativeElement as (HTMLVideoElement & { audioTracks?: NativeAudioTrackList }) | undefined;
    if (!video || this.hls) return;
    const audios = video.audioTracks;
    if (audios !== this.nativeAudioList) {
      this.nativeAudioList?.removeEventListener('change', this.nativeTrackChange);
      this.nativeAudioList = audios;
      this.nativeAudioList?.addEventListener('change', this.nativeTrackChange);
    }
    const audioChoices: TrackChoice[] = audios ? Array.from({length: audios.length}, (_, index) => ({
      key: `native-audio:${index}`,
      label: this.trackLabel(audios[index]?.language, audios[index]?.label, index),
      lang: this.languageKey(audios[index]?.language || audios[index]?.label),
    })) : [];
    const selectedAudio = audios ? Array.from({length: audios.length}, (_, index) => index).find(index => audios[index]?.enabled) : undefined;
    const texts = video.textTracks;
    if (texts !== this.nativeTextList) {
      this.nativeTextList?.removeEventListener('change', this.nativeTrackChange);
      this.nativeTextList = texts;
      this.nativeTextList.addEventListener('change', this.nativeTrackChange);
      this.nativeTextList.addEventListener('addtrack', this.nativeTrackChange);
      this.nativeTextList.addEventListener('removetrack', this.nativeTrackChange);
    }
    const available: TrackChoice[] = [];
    let currentCueTrack: TextTrack | undefined;
    for (let i = 0; i < texts.length; i++) {
      if (texts[i].label === VOD_CUE_TRACK_LABEL) {
        currentCueTrack = texts[i];
        break;
      }
    }
    const cueTrackChanged = !!currentCueTrack && currentCueTrack !== this.cueTrack;
    this.cueTrack = currentCueTrack;
    for (let i = 0; i < texts.length; i++) {
      const track = texts[i];
      if (track.label === VOD_CUE_TRACK_LABEL) continue;
      if (track.kind !== 'subtitles' && track.kind !== 'captions') continue;
      available.push({
        key: `native-subtitle:${i}`,
        label: this.trackLabel(track.language, track.label, available.length),
        lang: this.languageKey(track.language || track.label),
        forced: /forzad|forced/i.test(track.label || ''),
      });
    }
    const selected = Array.from({length: texts.length}, (_, index) => index).find(index => {
      const track = texts[index];
      if (track.label === VOD_CUE_TRACK_LABEL || (track.kind !== 'subtitles' && track.kind !== 'captions')) return false;
      if (track.mode === 'showing') return true;
      // While a subtitle offset is active the native track is kept hidden so
      // the mirrored cues on the synthetic track can be shifted safely.
      return this.subtitleOffset() !== 0 && this.selectedSubtitle() === `native-subtitle:${index}` && track.mode === 'hidden';
    });
    const serverAudios = this.serverAudioChoices();
    const serverSubtitles = this.serverSubtitleChoices();
    const externalSelected = this.selectedSubtitle().startsWith('external:');
    if (this.transcoding() && this.trackRevision) {
      this.audioChoices.set(serverAudios);
      this.subtitleChoices.set(serverSubtitles);
      this.ensureServerAudioSelection();
      if (this.selectedSubtitle().startsWith('server:') && !serverSubtitles.some(track => track.key === this.selectedSubtitle() && !track.disabled)) {
        this.selectedSubtitle.set('off');
        this.clearSubtitleCues();
      }
      if (cueTrackChanged && this.selectedSubtitle().startsWith('server:') && this.isPlaying()) void this.fetchSubtitleCues();
      if (cueTrackChanged && externalSelected) this.applySelectedExternalSubtitle();
      return;
    }
    const useNativeAudio = audioChoices.length > 1;
    const useNativeSubtitles = available.length > 0;
    this.audioChoices.set(useNativeAudio || serverAudios.length === 0 ? audioChoices : serverAudios);
    this.subtitleChoices.set(useNativeSubtitles || serverSubtitles.length === 0 ? available : serverSubtitles);
    if (useNativeAudio) this.selectedAudio.set(selectedAudio === undefined ? '' : `native-audio:${selectedAudio}`);
    else if (serverAudios.length) {
      if (!serverAudios.some(track => track.key === this.selectedAudio() && !track.disabled)) this.ensureServerAudioSelection();
    } else if (!audioChoices.length) this.selectedAudio.set('');
    if (externalSelected) {
      if (cueTrackChanged) this.applySelectedExternalSubtitle();
    } else if (useNativeSubtitles) this.selectedSubtitle.set(selected === undefined ? 'off' : `native-subtitle:${selected}`);
    else if (serverSubtitles.length && !this.selectedSubtitle().startsWith('server:')) this.selectedSubtitle.set('off');
    else if (serverSubtitles.length === 0) this.selectedSubtitle.set(selected === undefined ? 'off' : `native-subtitle:${selected}`);
    this.maybeApplyAudioPreference();
    this.maybeApplySubtitlePreference();
  }

  async inspectTracks(): Promise<void> {
    const playback = this.playback();
    if (!playback || this.tracksBusy()) return;
    const video = this.videoRef?.nativeElement;
    const wasPlaying = !!video && !video.paused;
    const position = this.logicalPosition();
    if (wasPlaying) video?.pause();
    this.tracksBusy.set(true);
    this.tracksMessage.set('Inspeccionando el archivo con límites de lectura.');
    let response: VodTracks | undefined;
    try {
      for (let attempt = 0; ; attempt++) {
        try {
          response = await firstValueFrom(this.api.playbackTracks(playback.id));
          break;
        } catch (error) {
          const code = error instanceof HttpErrorResponse && error.status === 409 ? error.error?.error?.code : '';
          if (attempt >= 7 || (code !== 'MEDIA_CLOSING' && code !== 'TRACKS_BUSY')) throw error;
          await new Promise(resolve => setTimeout(resolve, 350));
          if (this.closing || this.playback()?.id !== playback.id) return;
        }
      }
      if (!response || this.closing || this.playback()?.id !== playback.id) return;
      this.inspectedTracks = response.tracks.filter(track => /^[A-Za-z0-9_-]{20,40}$/.test(track.id));
      this.trackRevision = response.revision || '';
      this.applyInspectedMediaTech(response);
      this.audioChoices.set(this.serverAudioChoices());
      this.subtitleChoices.set(this.serverSubtitleChoices());
      this.ensureServerAudioSelection();
      this.normalizeTrackSelections();
      this.syncTrackSelectValues();
      const audioCount = this.inspectedTracks.filter(track => track.type === 'audio').length;
      const subtitleCount = this.inspectedTracks.filter(track => track.type === 'subtitle').length;
      if (response.status === 'complete') {
        this.tracksMessage.set(audioCount + subtitleCount
          ? `Audio: ${audioCount} · Subtítulos: ${subtitleCount}. Al elegir una pista se preparará una versión compatible de hasta 720p.`
          : 'No se encontraron pistas de audio o subtítulos en el archivo.');
      } else if (response.status === 'partial' && audioCount + subtitleCount > 0) {
        this.tracksMessage.set(`Inspección parcial · Audio: ${audioCount} · Subtítulos: ${subtitleCount}. Vuelve a intentarlo si faltan pistas.`);
      } else if (response.status === 'partial') {
        this.tracksMessage.set('No se pudieron leer las pistas del archivo. Vuelve a intentarlo desde el menú de pistas.');
      } else {
        this.tracksMessage.set('La inspección de pistas no está disponible para este archivo.');
      }
      this.syncTrackSelectValuesSoon();
    } catch (error) {
      this.tracksMessage.set(error instanceof HttpErrorResponse && error.status === 503 ? 'La inspección está desactivada en esta instalación.' : 'No se pudo inspeccionar el archivo. La reproducción sigue disponible.');
    } finally {
      if (this.closing || this.playback()?.id !== playback.id || this.sourcePlayback?.id !== playback.id) return;
      this.tracksBusy.set(false);
      const directFormat = this.sourcePlayback?.format;
      if (directFormat === 'file' && response?.status !== 'unavailable') {
        // The API drains the current upstream read before ffprobe. Reattach the
        // media URL so an interrupted range request cannot leave the player in
        // a network-error state, then let onMetadata restore the saved offset.
        this.playbackState.resumePosition.set(position);
        await this.loadMedia(playback.url, directFormat, playback.id, false);
        if (response) this.applyInspectedMediaTech(response);
        if (this.selectedSubtitle().startsWith('external:')) this.applySelectedExternalSubtitle();
        if (wasPlaying && !this.closing && this.playback()?.id === playback.id) await this.play();
      }
      this.syncTrackSelectValues();
    }
  }

  private applyInspectedMediaTech(response: VodTracks): void {
    if (response.video) {
      if (response.video.codec) this.mediaVideoCodec.set(response.video.codec);
      if (response.video.width && response.video.height) this.mediaResolution.set(`${response.video.width}×${response.video.height}`);
      const normalized = normalizeFrameRate(response.video.frameRate || 0);
      if (normalized !== null) this.mediaFrameRate.set(normalized);
    }
    const audioCodec = response.tracks.find(track => track.type === 'audio' && track.codec)?.codec;
    if (audioCodec) this.mediaAudioCodec.set(audioCodec);
  }

  async chooseAudio(event: Event): Promise<void> {
    const select = event.target as HTMLSelectElement;
    const key = select.value;
    if (key.startsWith('server:')) {
      // The select changes natively before the async preparation finishes;
      // keep it on the confirmed track until the new playback actually starts.
      select.value = this.selectedAudio();
      if (!(await this.requestConfirmation('Preparar una versión compatible de hasta 720p para usar esta pista de audio?'))) {
        this.refreshTrackSelection();
        this.syncTrackSelectValues();
        return;
      }
      const track = this.inspectedTracks.find(value => `server:${value.id}` === key);
      if (track) {
        const currentSub = this.selectedSubtitle().startsWith('server:') ? this.selectedSubtitle().slice(7) : undefined;
        this.startTranscode(true, this.logicalPosition(), {trackRevision: this.trackRevision, audioTrackId: track.id, ...(currentSub ? {subtitleTrackId: currentSub} : {})});
      }
      this.syncTrackSelectValues();
      return;
    }
    if (key.startsWith('hls-audio:') && this.hls) {
      this.rememberTrackChoice('audio', key);
      this.selectedAudio.set(key);
      this.hls.audioTrack = Number(key.slice(10));
      this.syncTrackSelectValues();
      return;
    }
    else if (key.startsWith('native-audio:')) {
      const tracks = (this.videoRef?.nativeElement as (HTMLVideoElement & {audioTracks?: NativeAudioTrackList}) | undefined)?.audioTracks;
      const selected = Number(key.slice(13));
      if (tracks) for (let i = 0; i < tracks.length; i++) tracks[i].enabled = i === selected;
    }
    this.rememberTrackChoice('audio', key);
    this.refreshTrackSelection();
    this.syncTrackSelectValues();
  }

  async chooseSubtitle(event: Event): Promise<void> {
    this.subtitleSelectionTouched = true;
    const select = event.target as HTMLSelectElement;
    const key = select.value;
    const changingSource = key !== this.selectedSubtitle();
    if (key.startsWith('external:')) {
      const external = this.externalSubtitle();
      if (!external || key !== `external:${external.id}`) {
        this.refreshTrackSelection();
        this.syncTrackSelectValues();
        return;
      }
      if (changingSource) this.resetSubtitleSyncForSourceChange();
      this.transcodeSelection = { ...this.transcodeSelection, subtitleTrackId: undefined };
      this.clearSubtitleCues();
      this.selectedSubtitle.set(key);
      this.rememberExternalSubtitleChoice(external);
      this.applyNativeSubtitleRendering('', false);
      this.applySelectedExternalSubtitle();
      this.externalSearchMessage.set(`Subtítulos activos: ${this.languageDisplayName(external.language)} · ${external.label}`);
      this.syncTrackSelectValues();
      return;
    }
    if (key.startsWith('server:')) {
      select.value = this.selectedSubtitle();
      const track = this.inspectedTracks.find(value => `server:${value.id}` === key);
      if (!track || !track.selectable) {
        this.refreshTrackSelection();
        this.syncTrackSelectValues();
        return;
      }
      if (this.transcoding() && this.generationSubtitleTrackId === track.id && !this.transcodeBusy()) {
        if (changingSource) this.resetSubtitleSyncForSourceChange();
        const currentAudio = this.selectedAudio().startsWith('server:') ? this.selectedAudio().slice(7) : undefined;
        this.transcodeSelection = { trackRevision: this.trackRevision, subtitleTrackId: track.id, ...(currentAudio ? { audioTrackId: currentAudio } : {}) };
        this.clearSubtitleCues();
        this.selectedSubtitle.set(key);
        this.applyNativeSubtitleRendering('', false);
        this.startSubtitlePolling();
        void this.fetchSubtitleCues(true);
        this.rememberTrackChoice('subtitle', key);
        this.syncTrackSelectValues();
        return;
      }
      if (!(await this.requestConfirmation('Preparar una versión compatible de hasta 720p para mostrar esta pista de subtítulos?'))) {
        this.refreshTrackSelection();
        this.syncTrackSelectValues();
        return;
      }
      if (changingSource) this.resetSubtitleSyncForSourceChange();
      const currentAudio = this.selectedAudio().startsWith('server:') ? this.selectedAudio().slice(7) : undefined;
      this.applyNativeSubtitleRendering('', false);
      this.startTranscode(true, this.logicalPosition(), {trackRevision: this.trackRevision, subtitleTrackId: track.id, ...(currentAudio ? {audioTrackId: currentAudio} : {})});
      this.syncTrackSelectValues();
      return;
    }
    if (key === 'off' && (this.selectedSubtitle().startsWith('server:') || this.selectedSubtitle().startsWith('external:'))) {
      if (changingSource) this.resetSubtitleSyncForSourceChange();
      if (this.selectedSubtitle().startsWith('server:')) this.transcodeSelection = {...this.transcodeSelection, subtitleTrackId: undefined};
      if (this.selectedSubtitle().startsWith('external:')) this.externalSearchMessage.set('Subtítulos externos desactivados.');
      this.rememberTrackChoice('subtitle', 'off');
      this.selectedSubtitle.set('off');
      this.clearSubtitleCues();
      this.applyNativeSubtitleRendering('', false);
      this.syncTrackSelectValues();
      return;
    }
    if (changingSource) this.resetSubtitleSyncForSourceChange();
    this.rememberTrackChoice('subtitle', key);
    if (this.hls) {
      this.hls.subtitleTrack = key.startsWith('hls-subtitle:') ? Number(key.slice(13)) : -1;
      this.hls.subtitleDisplay = key !== 'off';
    }
    if (key === 'off') this.clearSubtitleCues();
    this.selectedSubtitle.set(key || 'off');
    if (key.startsWith('native-subtitle:') || key.startsWith('hls-subtitle:')) this.applyNativeSubtitleOffset();
    else this.applyNativeSubtitleRendering('', false);
    this.syncTrackSelectValues();
  }

  private normalizeTrackSelections(): void {
    const audio = this.audioChoices();
    if (audio.length && !audio.some(choice => choice.key === this.selectedAudio() && !choice.disabled)) {
      this.selectedAudio.set((audio.find(choice => !choice.disabled) || audio[0]).key);
    }
    const subtitles = this.subtitleChoices();
    const external = this.externalSubtitle();
    const externalSelected = !!external && this.selectedSubtitle() === `external:${external.id}`;
    if (this.selectedSubtitle() !== 'off' && !externalSelected && !subtitles.some(choice => choice.key === this.selectedSubtitle() && !choice.disabled)) {
      this.selectedSubtitle.set('off');
      this.clearSubtitleCues();
    }
  }

  private syncTrackSelectValues(): void {
    const root = this.playerSurfaceRef?.nativeElement;
    if (!root) return;
    root.querySelectorAll<HTMLSelectElement>('select[aria-label="Pista de audio"]').forEach(select => { select.value = this.selectedAudio(); });
    root.querySelectorAll<HTMLSelectElement>('select[aria-label="Pista de subtítulos"]').forEach(select => { select.value = this.selectedSubtitle(); });
  }

  private syncTrackSelectValuesSoon(): void {
    this.timers.setTimeout('trackSelect', () => {
      if (this.closing || this.playback()?.id !== this.sourcePlayback?.id) return;
      this.syncTrackSelectValues();
    }, 0);
  }

  private refreshTrackSelection(): void {
    if (this.transcoding() && this.trackRevision) {
      this.audioChoices.set(this.serverAudioChoices());
      this.subtitleChoices.set(this.serverSubtitleChoices());
      this.ensureServerAudioSelection();
      this.normalizeTrackSelections();
      this.syncTrackSelectValues();
      return;
    }
    if (this.hls) {
      this.selectedAudio.set(this.hls.audioTrack >= 0 ? `hls-audio:${this.hls.audioTrack}` : '');
      if (!this.selectedSubtitle().startsWith('external:') && !(this.transcoding() && this.trackRevision)) {
        this.selectedSubtitle.set(this.hls.subtitleTrack >= 0 ? `hls-subtitle:${this.hls.subtitleTrack}` : 'off');
      }
    } else this.refreshNativeTracks();
    this.syncTrackSelectValues();
  }

  private defaultExternalSubtitleLanguages(): string[] {
    const preferred = this.activePrefs().subtitleLanguage;
    const languages = ['es', 'en'];
    if (preferred && preferred !== 'off' && preferred !== 'es' && preferred !== 'en' && EXTERNAL_SUBTITLE_LANGUAGE_OPTIONS.some(option => option.code === preferred)) {
      languages.unshift(preferred);
    }
    return languages;
  }

  isExternalLanguageSelected(code: string): boolean {
    return this.externalSubtitleLanguages().includes(code);
  }

  toggleExternalLanguage(code: string): void {
    if (this.externalSearchBusy() || this.externalDownloadBusy()) return;
    if (!EXTERNAL_SUBTITLE_LANGUAGE_OPTIONS.some(option => option.code === code)) return;
    const current = this.externalSubtitleLanguages();
    if (current.includes(code)) {
      if (current.length <= 1) return;
      this.externalSubtitleLanguages.set(current.filter(language => language !== code));
    } else {
      if (current.length >= 12) return;
      this.externalSubtitleLanguages.set([...current, code]);
    }
    this.externalSearchGeneration++;
    this.externalSubtitleResults.set([]);
    this.externalSearchMessage.set('');
    this.externalSearchBusy.set(false);
    this.externalDownloadBusy.set(false);
  }

  private validExternalSubtitleResults(results: ExternalSubtitleCandidate[] | undefined): ExternalSubtitleCandidate[] {
    return (results || []).filter(candidate => typeof candidate.id === 'string' && /^[A-Za-z0-9_-]{20,40}$/.test(candidate.id) && typeof candidate.label === 'string' && candidate.label.trim());
  }

  async searchExternalSubtitles(): Promise<void> {
    const playback = this.playback();
    if (!playback || this.playbackState.kind() === 'live' || this.externalSearchBusy() || this.closing) return;
    const languages = this.externalSubtitleLanguages();
    if (!languages.length) return;
    const generation = ++this.externalSearchGeneration;
    this.externalSearchBusy.set(true);
    this.externalSearchMessage.set('Buscando subtítulos en OpenSubtitles…');
    this.externalSubtitleResults.set([]);
    try {
      const result = await firstValueFrom(this.api.searchExternalSubtitles(playback.id, languages));
      if (generation !== this.externalSearchGeneration || this.closing || this.playback()?.id !== playback.id) return;
      const results = this.validExternalSubtitleResults(result?.results);
      this.externalSubtitleResults.set(results);
      this.externalSearchMessage.set(result?.status === 'empty' || !results.length
        ? 'No se encontraron subtítulos en OpenSubtitles para este título.'
        : `${results.length} subtítulos encontrados. Elige uno para mostrarlo.`);
    } catch (error) {
      if (generation !== this.externalSearchGeneration || this.closing || this.playback()?.id !== playback.id) return;
      const code = error instanceof HttpErrorResponse ? error.error?.error?.code : '';
      if (code === 'SUBTITLES_DISABLED' || (error instanceof HttpErrorResponse && error.status === 503)) this.externalSearchMessage.set('OpenSubtitles no está configurado en esta instalación.');
      else if (code === 'OPENSUBTITLES_NOT_CONNECTED' || code === 'OPENSUBTITLES_REAUTH' || code === 'OPENSUBTITLES_KEY_REQUIRED') this.externalSearchMessage.set('Conecta tu cuenta de OpenSubtitles en Ajustes → Cuenta.');
      else if (code === 'SUBTITLES_QUOTA') this.externalSearchMessage.set('OpenSubtitles ha limitado las consultas. Inténtalo de nuevo más tarde.');
      else this.externalSearchMessage.set('No se pudo consultar OpenSubtitles. Inténtalo de nuevo más tarde.');
    } finally {
      if (generation === this.externalSearchGeneration) this.externalSearchBusy.set(false);
    }
  }

  async selectExternalSubtitle(candidate: ExternalSubtitleCandidate): Promise<void> {
    const playback = this.playback();
    if (!playback || this.externalDownloadBusy() || this.closing || !candidate?.id) return;
    const generation = this.externalSearchGeneration;
    this.externalDownloadBusy.set(true);
    this.externalSearchMessage.set(`Descargando subtítulos en ${this.languageDisplayName(candidate.language)}…`);
    try {
      const result: ExternalSubtitleDownload = await firstValueFrom(this.api.downloadExternalSubtitle(playback.id, candidate.id));
      if (generation !== this.externalSearchGeneration || this.closing || this.playback()?.id !== playback.id) return;
      if (!result || typeof result.vtt !== 'string' || !result.vtt.replace(/^\uFEFF/, '').startsWith('WEBVTT')) throw new Error('INVALID_SUBTITLE');
      const cues = this.parseSubtitleCues(result.vtt);
      if (!cues.length) throw new Error('EMPTY_SUBTITLE');
      const external: ExternalSubtitleState = {
        id: String(result.id),
        label: (result.label || candidate.label || 'Subtítulo').slice(0, 128),
        language: (result.language || candidate.language || '').slice(0, 16),
      };
      this.externalSubtitleCues = cues;
      this.externalSubtitleBaseCues = cues.map(cue => ({ ...cue }));
      this.resetSubtitleSyncForSourceChange();
      this.externalSubtitle.set(external);
      this.transcodeSelection = { ...this.transcodeSelection, subtitleTrackId: undefined };
      this.clearSubtitleCues();
      this.selectedSubtitle.set(`external:${external.id}`);
      this.applyNativeSubtitleRendering('', false);
      this.rememberExternalSubtitleChoice(external);
      this.applySelectedExternalSubtitle();
      this.externalSearchMessage.set(`Subtítulos activos: ${this.languageDisplayName(external.language)} · ${external.label}`);
      this.syncTrackSelectValues();
      this.syncTrackSelectValuesSoon();
    } catch (error) {
      if (generation !== this.externalSearchGeneration || this.closing || this.playback()?.id !== playback.id) return;
      const code = error instanceof HttpErrorResponse ? error.error?.error?.code : '';
      if (code === 'SUBTITLES_QUOTA') this.externalSearchMessage.set('OpenSubtitles ha agotado la cuota de descargas diaria. Inténtalo de nuevo más tarde.');
      else if (code === 'SUBTITLES_DISABLED') this.externalSearchMessage.set('OpenSubtitles no está configurado en esta instalación.');
      else if (code === 'OPENSUBTITLES_NOT_CONNECTED' || code === 'OPENSUBTITLES_REAUTH' || code === 'OPENSUBTITLES_KEY_REQUIRED') this.externalSearchMessage.set('Conecta tu cuenta de OpenSubtitles en Ajustes → Cuenta.');
      else if (code === 'SUBTITLE_CANDIDATE_EXPIRED') this.externalSearchMessage.set('La búsqueda ha caducado. Vuelve a buscar subtítulos.');
      else this.externalSearchMessage.set('No se pudieron descargar los subtítulos. Prueba con otro resultado.');
    } finally {
      if (generation === this.externalSearchGeneration) this.externalDownloadBusy.set(false);
    }
  }

  private rememberExternalSubtitleChoice(external: ExternalSubtitleState): void {
    if (!this.activePrefs().rememberTracks) return;
    this.rememberedSubtitleLanguage = this.languageKey(external.language);
    this.rememberedSubtitleForced = false;
  }

  private startSubtitlePolling(): void {
    if (!this.transcoding() || !this.isPlaying() || !this.transcodeGeneration || !this.selectedSubtitle().startsWith('server:')) return;
    if (this.timers.hasInterval('subtitle')) return;
    void this.fetchSubtitleCues();
    this.timers.setInterval('subtitle', () => void this.fetchSubtitleCues(), 2000);
  }

  private stopSubtitlePolling(): void {
    this.timers.clearInterval('subtitle');
  }

  private currentCueTrack(video: HTMLVideoElement): TextTrack | undefined {
    for (let i = 0; i < video.textTracks.length; i++) {
      const track = video.textTracks[i];
      if (track.label === VOD_CUE_TRACK_LABEL && (track.kind === 'subtitles' || track.kind === 'captions')) return track;
    }
    return undefined;
  }

  private ensureCueTrack(video: HTMLVideoElement): TextTrack {
    const current = this.currentCueTrack(video);
    if (current) {
      this.cueTrack = current;
      return current;
    }
    if (this.cueTrack) {
      for (let i = 0; i < video.textTracks.length; i++) {
        if (video.textTracks[i] === this.cueTrack) return this.cueTrack;
      }
    }
    const created = video.addTextTrack('subtitles', VOD_CUE_TRACK_LABEL);
    try { created.mode = 'disabled'; } catch { /* the browser may ignore mode changes until metadata is ready */ }
    this.cueTrack = created;
    return created;
  }

  private clearCueTrack(): void {
    const video = this.videoRef?.nativeElement;
    const track = (video ? this.currentCueTrack(video) : undefined) ?? this.cueTrack;
    if (track) {
      for (const cue of Array.from(track.cues ?? [])) {
        try { track.removeCue(cue); } catch { /* the track may have been replaced by the browser */ }
      }
      try { track.mode = 'disabled'; } catch { /* ignore stale track */ }
    }
    this.cueTrack = undefined;
  }

  private clearSubtitleCues(): void {
    this.cueAttempt++;
    this.cueFetchToken++;
    this.cueAbort?.abort();
    this.cueAbort = undefined;
    this.clearCueTrack();
    this.serverSubtitleCues = [];
    this.stopSubtitlePolling();
    this.stopNativeCueMirror();
    this.timers.clearTimeout('subtitleOffsetApply');
    this.timers.clearTimeout('subtitleOffsetFetch');
  }

  private async fetchSubtitleCues(force = false): Promise<void> {
    const playback = this.playback();
    const generation = this.transcodeGeneration;
    if (!playback || !generation || !this.selectedSubtitle().startsWith('server:')) return;
    if (!this.isPlaying() && !force) return;
    const attempt = this.cueAttempt;
    const token = ++this.cueFetchToken;
    this.cueAbort?.abort();
    const controller = new AbortController();
    this.cueAbort = controller;
    // Server cues stay on the absolute movie timeline. Adjust the requested
    // window by the user offset so delayed or advanced cues remain covered.
    const position = Math.max(0, this.logicalPosition() - this.subtitleOffset());
    const endpoint = `/api/v1/playbacks/${encodeURIComponent(playback.id)}/transcode/${encodeURIComponent(generation)}/subtitles.vtt?at=${encodeURIComponent(String(position))}`;
    try {
      const response = await fetch(endpoint, {credentials: 'same-origin', cache: 'no-store', headers: {'Accept': 'text/vtt'}, signal: controller.signal});
      if (!response.ok) return;
      const vtt = await response.text();
      if (attempt !== this.cueAttempt || token !== this.cueFetchToken || this.closing || this.playback()?.id !== playback.id || generation !== this.transcodeGeneration || !this.selectedSubtitle().startsWith('server:') || (!this.isPlaying() && !force)) return;
      const cues = this.parseSubtitleCues(vtt);
      this.serverSubtitleCues = cues;
      this.applySubtitleCues(cues, true);
    } catch (error) {
      if ((error as { name?: string } | null)?.name === 'AbortError') return;
      /* a missed polling window is retried on the next tick */
    } finally {
      if (this.cueAbort === controller) this.cueAbort = undefined;
    }
  }

  private parseSubtitleCues(vtt: string): SubtitleCue[] {
    const normalized = vtt.replace(/^\uFEFF/, '');
    if (!normalized.startsWith('WEBVTT') || normalized.length > 2 * 1024 * 1024) return [];
    const cues: SubtitleCue[] = [];
    const blocks = normalized.split(/\r?\n\s*\r?\n/).slice(1);
    let bytes = 0;
    for (const block of blocks) {
      if (cues.length >= 8192) break;
      const lines = block.split(/\r?\n/);
      const timeIndex = lines.findIndex(line => line.includes('-->'));
      if (timeIndex < 0) continue;
      const [startText, endTextRaw] = lines[timeIndex].split('-->');
      if (!startText || !endTextRaw) continue;
      const start = this.parseCueTime(startText);
      const end = this.parseCueTime(endTextRaw.trim().split(/\s+/)[0] || '');
      if (!Number.isFinite(start) || !Number.isFinite(end) || start < 0 || end <= start) continue;
      const text = lines.slice(timeIndex + 1).join('\n').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&amp;/g, '&').replace(/\n+$/, '');
      if (!text || text.length > 16 * 1024) continue;
      bytes += text.length;
      if (bytes > 2 * 1024 * 1024) break;
      cues.push({ start, end, text });
    }
    return cues;
  }

  canAutoSyncSubtitles(): boolean {
    return this.selectedSubtitle().startsWith('external:') && this.externalSubtitleCues.length > 0;
  }

  subtitleSyncSummary(): string {
    if (this.subtitleOffset() !== 0) return this.subtitleOffsetLabel();
    if (this.subtitleAutoSyncApplied()) return 'Alineación automática';
    return this.subtitleOffsetLabel();
  }

  subtitleSyncHeadline(): string {
    if (this.subtitleOffset() !== 0) return this.subtitleOffsetDirection();
    if (this.subtitleAutoSyncApplied()) return 'Alineación automática';
    return 'Sincronizados';
  }

  private normalizeSyncCues(cues: SubtitleCue[]): SubtitleCue[] {
    return cues
      .filter(cue => Number.isFinite(cue.start) && Number.isFinite(cue.end) && cue.end > cue.start && cue.start >= 0 && !!cue.text)
      .sort((left, right) => left.start - right.start || left.end - right.end);
  }

  private async collectReferenceSubtitleCues(playbackId: string, generation: string): Promise<SubtitleCue[]> {
    const video = this.videoRef?.nativeElement;
    let nativeCues: SubtitleCue[] = [];
    if (video) {
      for (let index = 0; index < video.textTracks.length; index++) {
        const track = video.textTracks[index];
        if (track.label === VOD_CUE_TRACK_LABEL || (track.kind !== 'subtitles' && track.kind !== 'captions')) continue;
        const cues: SubtitleCue[] = [];
        try {
          for (const raw of Array.from(track.cues ?? [])) {
            const cue = raw as VTTCue;
            if (!cue?.text || !Number.isFinite(cue.startTime) || !Number.isFinite(cue.endTime) || cue.endTime <= cue.startTime) continue;
            cues.push({ start: cue.startTime, end: cue.endTime, text: cue.text });
            if (cues.length >= 2048) break;
          }
        } catch { continue; }
        if (cues.length > nativeCues.length) nativeCues = cues;
      }
    }
    if (nativeCues.length >= 3) return this.normalizeSyncCues(nativeCues);
    if (!this.transcoding() || !generation || this.playback()?.id !== playbackId) return [];
    try {
      const endpoint = `/api/v1/playbacks/${encodeURIComponent(playbackId)}/transcode/${encodeURIComponent(generation)}/reference-subtitles.vtt`;
      const response = await fetch(endpoint, { credentials: 'same-origin', cache: 'no-store', headers: { 'Accept': 'text/vtt' } });
      if (!response.ok) return [];
      return this.normalizeSyncCues(this.parseSubtitleCues(await response.text()));
    } catch {
      return [];
    }
  }

  private resetSubtitleAutoSync(restoreCues = true): void {
    this.subtitleAutoSyncGeneration++;
    this.subtitleAutoSyncBusy.set(false);
    this.subtitleAutoSyncApplied.set(false);
    this.subtitleAutoSyncMessage.set('');
    if (restoreCues && this.externalSubtitleBaseCues.length) {
      this.externalSubtitleCues = this.externalSubtitleBaseCues.map(cue => ({ ...cue }));
    }
  }

  private resetSubtitleSyncForSourceChange(): void {
    this.timers.clearTimeout('subtitleOffsetApply');
    this.subtitleOffset.set(0);
    this.resetSubtitleAutoSync(true);
  }

  async autoSyncSubtitles(): Promise<void> {
    if (!this.canAutoSyncSubtitles() || this.subtitleAutoSyncBusy() || this.closing) return;
    const playback = this.playback();
    if (!playback) return;
    const generation = ++this.subtitleAutoSyncGeneration;
    const playbackId = playback.id;
    const selectedKey = this.selectedSubtitle();
    const transcodeGeneration = this.transcodeGeneration;
    this.subtitleAutoSyncBusy.set(true);
    this.subtitleAutoSyncMessage.set('Analizando pistas incrustadas…');
    try {
      const reference = await this.collectReferenceSubtitleCues(playbackId, transcodeGeneration);
      if (generation !== this.subtitleAutoSyncGeneration || this.closing || this.playback()?.id !== playbackId || this.selectedSubtitle() !== selectedKey || !this.canAutoSyncSubtitles()) return;
      const base = this.externalSubtitleBaseCues.length
        ? this.externalSubtitleBaseCues
        : this.externalSubtitleCues.map(cue => ({ ...cue }));
      const aligned = alignExternalSubtitleCues(reference, base);
      if (!aligned) {
        this.subtitleAutoSyncMessage.set(reference.length
          ? 'No se pudo calcular una alineación fiable. Ajusta la barra manualmente.'
          : 'No hay suficientes subtítulos incrustados para alinear.');
        return;
      }
      this.timers.clearTimeout('subtitleOffsetApply');
      this.subtitleOffset.set(0);
      this.externalSubtitleCues = aligned.changed ? aligned.cues : base.map(cue => ({ ...cue }));
      this.subtitleAutoSyncApplied.set(aligned.changed);
      this.subtitleAutoSyncMessage.set(aligned.message);
      this.applySelectedExternalSubtitle();
    } catch {
      if (generation === this.subtitleAutoSyncGeneration) {
        this.subtitleAutoSyncMessage.set('No se pudo analizar la sincronización. Inténtalo de nuevo.');
      }
    } finally {
      if (generation === this.subtitleAutoSyncGeneration) this.subtitleAutoSyncBusy.set(false);
    }
  }

  subtitleOffsetValueLabel(): string {
    const value = this.subtitleOffset();
    if (Math.abs(value) < 0.05) return '0,0 s';
    return `${value > 0 ? '+' : '−'}${Math.abs(value).toFixed(1).replace('.', ',')} s`;
  }

  subtitleOffsetDirection(): string {
    const value = this.subtitleOffset();
    if (Math.abs(value) < 0.05) return 'Sincronizados';
    return value > 0 ? 'Retrasados' : 'Adelantados';
  }

  subtitleOffsetLabel(): string {
    const direction = this.subtitleOffsetDirection();
    if (direction === 'Sincronizados') return direction;
    return `${direction} ${Math.abs(this.subtitleOffset()).toFixed(1).replace('.', ',')} s`;
  }

  subtitleOffsetEffectHint(): string {
    const value = this.subtitleOffset();
    if (Math.abs(value) < 0.05) {
      return this.subtitleAutoSyncApplied()
        ? 'Alineados con las pistas incrustadas del vídeo.'
        : 'Alineados con la pista original.';
    }
    return value > 0
      ? 'Los subtítulos aparecen más tarde que la voz.'
      : 'Los subtítulos aparecen antes que la voz.';
  }

  subtitleOffsetFillStart(): string {
    const position = ((this.subtitleOffset() + SUBTITLE_OFFSET_LIMIT) / (SUBTITLE_OFFSET_LIMIT * 2)) * 100;
    return `${Math.min(Math.max(position, 0), 50).toFixed(2)}%`;
  }

  subtitleOffsetFillEnd(): string {
    const position = ((this.subtitleOffset() + SUBTITLE_OFFSET_LIMIT) / (SUBTITLE_OFFSET_LIMIT * 2)) * 100;
    return `${Math.max(Math.min(position, 100), 50).toFixed(2)}%`;
  }

  private cancelPendingAutoSync(): void {
    if (!this.subtitleAutoSyncBusy()) return;
    this.subtitleAutoSyncGeneration++;
    this.subtitleAutoSyncBusy.set(false);
  }

  setSubtitleOffset(event: Event): void {
    const input = event.target as HTMLInputElement | null;
    const raw = Number(input?.value);
    if (!Number.isFinite(raw)) return;
    const next = Math.round(Math.min(SUBTITLE_OFFSET_LIMIT, Math.max(-SUBTITLE_OFFSET_LIMIT, raw)) * 10) / 10;
    if (next === this.subtitleOffset()) return;
    this.cancelPendingAutoSync();
    this.subtitleAutoSyncMessage.set('');
    this.subtitleOffset.set(next);
    // Coalesce rapid drag events so cue rebuilds do not run on every pointer move.
    this.timers.setTimeout('subtitleOffsetApply', () => {
      if (!this.closing) this.applySubtitleOffsetChange();
    }, 16);
  }

  adjustSubtitleOffset(delta: number): void {
    if (!Number.isFinite(delta) || delta === 0) return;
    const next = Math.round(Math.min(SUBTITLE_OFFSET_LIMIT, Math.max(-SUBTITLE_OFFSET_LIMIT, this.subtitleOffset() + delta)) * 10) / 10;
    if (next === this.subtitleOffset()) return;
    this.cancelPendingAutoSync();
    this.subtitleAutoSyncMessage.set('');
    this.timers.clearTimeout('subtitleOffsetApply');
    this.subtitleOffset.set(next);
    this.applySubtitleOffsetChange();
    this.revealControls();
  }

  resetSubtitleOffset(): void {
    if (this.subtitleOffset() === 0 && !this.subtitleAutoSyncApplied()) return;
    this.timers.clearTimeout('subtitleOffsetApply');
    this.subtitleOffset.set(0);
    if (this.subtitleAutoSyncApplied()) {
      const external = this.externalSubtitle();
      this.resetSubtitleAutoSync(true);
      if (external && this.selectedSubtitle() === `external:${external.id}` && this.externalSubtitleBaseCues.length) {
        this.applySelectedExternalSubtitle();
        this.revealControls();
        return;
      }
    }
    this.applySubtitleOffsetChange();
    this.revealControls();
  }

  private applySubtitleOffsetChange(): void {
    const key = this.selectedSubtitle();
    if (key.startsWith('external:')) {
      this.stopNativeCueMirror();
      this.applySelectedExternalSubtitle();
      return;
    }
    if (key.startsWith('server:')) {
      this.stopNativeCueMirror();
      if (this.serverSubtitleCues.length) this.applySubtitleCues(this.serverSubtitleCues, true);
      else this.clearCueTrack();
      if (this.transcoding() && this.transcodeGeneration) {
        this.timers.clearTimeout('subtitleOffsetFetch');
        this.timers.setTimeout('subtitleOffsetFetch', () => {
          if (!this.closing && this.selectedSubtitle().startsWith('server:')) void this.fetchSubtitleCues(true);
        }, 180);
      }
      return;
    }
    if (key.startsWith('native-subtitle:') || key.startsWith('hls-subtitle:')) {
      this.applyNativeSubtitleOffset();
    }
  }

  private applyNativeSubtitleOffset(): void {
    const key = this.selectedSubtitle();
    if (key.startsWith('native-subtitle:') || key.startsWith('hls-subtitle:')) {
      if (Math.abs(this.subtitleOffset()) < 0.05) {
        this.stopNativeCueMirror();
        this.clearCueTrack();
        this.applyNativeSubtitleRendering(key, false);
      } else {
        this.startNativeCueMirror(key);
      }
      return;
    }
    this.stopNativeCueMirror();
    this.clearCueTrack();
    this.applyNativeSubtitleRendering('', false);
  }

  private applyNativeSubtitleRendering(selectedKey: string, mirror: boolean): void {
    const video = this.videoRef?.nativeElement;
    if (selectedKey.startsWith('hls-subtitle:') && this.hls) {
      const index = Number(selectedKey.slice(13));
      if (Number.isInteger(index) && index >= 0) this.hls.subtitleTrack = index;
      this.hls.subtitleDisplay = !mirror;
    } else if (this.hls) {
      this.hls.subtitleDisplay = false;
    }
    if (!video) return;
    const texts = video.textTracks;
    for (let i = 0; i < texts.length; i++) {
      const track = texts[i];
      if (track.label === VOD_CUE_TRACK_LABEL || (track.kind !== 'subtitles' && track.kind !== 'captions')) continue;
      if (this.hls && !selectedKey.startsWith('native-subtitle:')) continue;
      try {
        const targetMode: TextTrackMode = selectedKey === `native-subtitle:${i}` ? (mirror ? 'hidden' : 'showing') : 'disabled';
        if (track.mode !== targetMode) track.mode = targetMode;
      } catch { /* ignore stale native track */ }
    }
  }

  private startNativeCueMirror(key: string): void {
    this.nativeMirrorKey = key;
    this.applyNativeSubtitleRendering(key, true);
    this.timers.setInterval('nativeCues', () => this.syncNativeSubtitleCues(), 500);
    this.syncNativeSubtitleCues();
  }

  private stopNativeCueMirror(): void {
    this.nativeMirrorKey = '';
    this.timers.clearInterval('nativeCues');
  }

  private nativeSubtitleTrack(): TextTrack | undefined {
    const video = this.videoRef?.nativeElement;
    if (!video) return undefined;
    const key = this.selectedSubtitle();
    if (key.startsWith('native-subtitle:')) {
      const index = Number(key.slice(16));
      const track = Number.isInteger(index) ? video.textTracks[index] : undefined;
      return track && track.label !== VOD_CUE_TRACK_LABEL && (track.kind === 'subtitles' || track.kind === 'captions') ? track : undefined;
    }
    if (key.startsWith('hls-subtitle:')) {
      const index = Number(key.slice(13));
      if (!Number.isInteger(index) || index < 0) return undefined;
      const candidates = Array.from(video.textTracks).filter(track => track.label !== VOD_CUE_TRACK_LABEL && (track.kind === 'subtitles' || track.kind === 'captions'));
      const meta = this.hls?.subtitleTracks?.[index] as { name?: string; lang?: string } | undefined;
      const name = (meta?.name || '').trim();
      const lang = (meta?.lang || '').trim();
      return (name ? candidates.find(track => track.label === name) : undefined)
        || (lang ? candidates.find(track => track.language === lang) : undefined)
        || candidates[index];
    }
    return undefined;
  }

  private syncNativeSubtitleCues(): void {
    const key = this.nativeMirrorKey;
    if (!key || Math.abs(this.subtitleOffset()) < 0.05 || key !== this.selectedSubtitle()) {
      if (key && key !== this.selectedSubtitle()) this.stopNativeCueMirror();
      return;
    }
    const track = this.nativeSubtitleTrack();
    if (!track) return;
    if (track.mode === 'disabled') {
      try { track.mode = 'hidden'; } catch { /* ignore */ }
    }
    const cues: SubtitleCue[] = [];
    try {
      for (const raw of Array.from(track.cues ?? [])) {
        const cue = raw as VTTCue;
        const start = Number(cue?.startTime);
        const end = Number(cue?.endTime);
        if (!cue?.text || !Number.isFinite(start) || !Number.isFinite(end) || end <= start) continue;
        cues.push({ start, end, text: cue.text });
        if (cues.length >= 8192) break;
      }
    } catch { return; }
    this.applySubtitleCues(cues, true, 0);
  }

  private cueSignature(start: number, end: number, text: string): string {
    return `${Math.round(start * 1000)}|${Math.round(end * 1000)}|${text}`;
  }

  private applySubtitleCues(cues: SubtitleCue[], active: boolean, baseOffset = this.transcoding() ? this.transcodeOffset() : 0): void {
    const video = this.videoRef?.nativeElement;
    if (!video) return;
    const userOffset = this.subtitleOffset();
    const desired: Array<{ start: number; end: number; text: string; signature: string }> = [];
    for (const cue of cues) {
      const start = Math.max(0, cue.start - baseOffset + userOffset);
      const end = cue.end - baseOffset + userOffset;
      if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start || end <= 0 || !cue.text) continue;
      desired.push({ start, end, text: cue.text, signature: this.cueSignature(start, end, cue.text) });
    }
    const track = this.ensureCueTrack(video);
    const existing = new Map<string, VTTCue[]>();
    for (const rawCue of Array.from(track.cues ?? [])) {
      const cue = rawCue as VTTCue;
      const signature = this.cueSignature(cue.startTime, cue.endTime, cue.text);
      const list = existing.get(signature) || [];
      list.push(cue);
      existing.set(signature, list);
    }
    for (const item of desired) {
      const list = existing.get(item.signature);
      if (list && list.length) {
        list.shift();
        continue;
      }
      try { track.addCue(new VTTCue(item.start, item.end, item.text)); } catch { /* skip malformed cue */ }
    }
    for (const list of existing.values()) {
      for (const cue of list) {
        try { track.removeCue(cue); } catch { /* ignore stale cue */ }
      }
    }
    try { track.mode = active ? 'showing' : 'disabled'; } catch { /* ignore stale track */ }
  }

  private applySelectedExternalSubtitle(): void {
    const external = this.externalSubtitle();
    if (!external || this.selectedSubtitle() !== `external:${external.id}` || !this.externalSubtitleCues.length) return;
    this.stopNativeCueMirror();
    this.applySubtitleCues(this.externalSubtitleCues, true);
  }

  private restoreActiveSubtitleCues(): void {
    if (this.selectedSubtitle().startsWith('external:')) this.applySelectedExternalSubtitle();
    else if (this.selectedSubtitle().startsWith('server:') && this.isPlaying()) this.startSubtitlePolling();
  }

  private scheduleAutoExternalSubtitles(): void {
    if (this.autoExternalSubtitleScheduled || this.autoExternalSubtitleAttempted || this.closing || this.failed() || this.playbackState.kind() === 'live') return;
    if (this.subtitleSelectionTouched || this.selectedSubtitle() !== 'off' || this.externalSubtitle()) return;
    if (this.activePrefs().subtitleLanguage === 'off') return;
    const playback = this.playback();
    if (!playback) return;
    this.autoExternalSubtitleScheduled = true;
    this.timers.setTimeout('externalSubtitles', () => {
      if (this.closing || this.playback()?.id !== playback.id || this.failed() || this.playbackState.kind() === 'live') return;
      void this.maybeAutoFetchExternalSubtitles();
    }, 600);
  }

  private async maybeAutoFetchExternalSubtitles(): Promise<void> {
    const playback = this.playback();
    if (!playback || this.autoExternalSubtitleAttempted || this.closing || this.failed() || this.playbackState.kind() === 'live') return;
    if (this.subtitleSelectionTouched || this.selectedSubtitle() !== 'off' || this.externalSubtitle()) return;
    if (this.activePrefs().subtitleLanguage === 'off') return;
    this.autoExternalSubtitleAttempted = true;
    const generation = this.externalSearchGeneration;
    try {
      const result = await firstValueFrom(this.api.autoExternalSubtitles(playback.id, this.externalSubtitleLanguages()));
      if (this.closing || this.playback()?.id !== playback.id || generation !== this.externalSearchGeneration) return;
      if (this.subtitleSelectionTouched || this.selectedSubtitle() !== 'off' || this.externalSubtitle()) return;
      const results = this.validExternalSubtitleResults(result?.results);
      if (!result || result.status !== 'ready' || typeof result.vtt !== 'string' || !result.vtt.startsWith('WEBVTT')) {
        if (result?.status === 'empty' && results.length) {
          this.externalSubtitleResults.set(results);
          this.externalSearchMessage.set(`${results.length} subtítulos detectados. Elige uno para mostrarlo.`);
        }
        return;
      }
      if (results.length) this.externalSubtitleResults.set(results);
      const cues = this.parseSubtitleCues(result.vtt);
      if (!cues.length) return;
      const id = (result.id || '').trim();
      if (!id) return;
      const external: ExternalSubtitleState = {
        id,
        label: (result.label || 'Subtítulo').replace(/[\u0000-\u001f\u007f]/g, '').trim().slice(0, 128) || 'Subtítulo',
        language: (result.language || '').replace(/[\u0000-\u001f\u007f]/g, '').trim().slice(0, 16),
      };
      this.externalSubtitleCues = cues;
      this.externalSubtitleBaseCues = cues.map(cue => ({ ...cue }));
      this.resetSubtitleSyncForSourceChange();
      this.externalSubtitle.set(external);
      this.selectedSubtitle.set(`external:${external.id}`);
      this.applyNativeSubtitleRendering('', false);
      this.applySelectedExternalSubtitle();
      this.externalSearchMessage.set(results.length > 1
        ? `${results.length} subtítulos detectados. Activo: ${this.languageDisplayName(external.language)} · ${external.label}`
        : `Subtítulos automáticos: ${this.languageDisplayName(external.language)} · ${external.label}`);
      this.syncTrackSelectValues();
      this.syncTrackSelectValuesSoon();
    } catch {
      /* La integración puede no estar conectada; el menú de pistas permite reintentar manualmente. */
    }
  }

  private parseCueTime(value: string): number {
    const match = /^(?:(\d{2,}):)?(\d{2}):(\d{2})\.(\d{3})$/.exec(value.trim());
    if (!match) return NaN;
    return Number(match[1] || 0) * 3600 + Number(match[2]) * 60 + Number(match[3]) + Number(match[4]) / 1000;
  }

  private async performTranscode(offsetSeconds: number, selection?: {trackRevision?: string; audioTrackId?: string; subtitleTrackId?: string}, resumeOverride?: boolean): Promise<void> {
    const playback = this.playback();
    if (!playback || this.transcodeBusy() || this.closing || this.playbackState.kind() === 'live' || !Number.isFinite(offsetSeconds) || offsetSeconds < 0) return;
    const requestedOffset = Math.floor(offsetSeconds);
    const replacingTranscode = this.transcoding();
    this.timelinePreview.set(null);
    const durationHint = replacingTranscode ? this.transcodeDuration() : this.nativeDuration();
    this.transcodeResumeAfterStart = resumeOverride ?? !this.videoRef?.nativeElement.paused;
    this.clearSubtitleCues();
    if (selection) {
      this.transcodeSelection = selection;
    }
    const requestSelection = durationHint > 0 && Number.isFinite(durationHint)
      ? { ...this.transcodeSelection, durationSeconds: Math.round(durationHint) }
      : this.transcodeSelection;
    this.pausedAt = undefined;
    this.transcodeBusy.set(true);
    this.failed.set(false);
    this.needsTap.set(false);
    this.allowExplicitTranscode.set(false);
    this.loading.set(true);
    this.failureTitle.set('No se pudo preparar la versión compatible');
    this.failureDetail.set('Prueba de nuevo más tarde o selecciona otra versión.');
    if (!this.transcoding()) {
      this.transcodeOffset.set(requestedOffset);
      this.transcodeDuration.set(0);
    } else {
      this.transcodeOffset.set(requestedOffset);
    }
    this.playbackState.resumePosition.set(requestedOffset);
    this.transcodeRequested = true;
    this.activeManifest = undefined;
    this.shownPosition.set(requestedOffset);
    this.detachMedia();
    try {
      let result: TranscodePlayback | undefined;
      for (let attempt = 0; ; attempt++) {
        try {
          result = await firstValueFrom(this.api.transcodePlayback(playback.id, requestedOffset, requestSelection));
          break;
        } catch (error) {
          const code = error instanceof HttpErrorResponse && error.status === 409 ? error.error?.error?.code : '';
          if (attempt >= 7 || code !== 'MEDIA_CLOSING') throw error;
          await new Promise(resolve => setTimeout(resolve, 350));
          if (this.closing || this.playbackState.playback()?.id !== playback.id) return;
        }
      }
      if (!result || this.closing || this.playbackState.playback()?.id !== playback.id) return;
      if (result.playbackId !== playback.id || typeof result.generation !== 'string' || !result.generation.trim() || !Number.isFinite(result.offsetSeconds) || result.offsetSeconds < 0 || !Number.isFinite(result.durationSeconds) || result.durationSeconds < 0 || typeof result.manifestUrl !== 'string') {
        throw new Error('Respuesta de conversión no válida');
      }
      const manifest = new URL(result.manifestUrl, window.location.origin);
      if (manifest.origin !== window.location.origin) throw new Error('El manifiesto debe proceder de la API local');
      this.transcodeOffset.set(result.offsetSeconds);
      const fallbackDuration = durationHint > 0 && Number.isFinite(durationHint) ? durationHint : this.transcodeDuration();
      this.transcodeDuration.set(result.durationSeconds > 0 ? result.durationSeconds : fallbackDuration);
      this.transcodeGeneration = result.generation;
      this.generationSubtitleTrackId = result.subtitleTrackId || '';
      this.audioChoices.set(this.serverAudioChoices());
      this.subtitleChoices.set(this.serverSubtitleChoices());
      if (result.audioTrackId) this.selectedAudio.set(`server:${result.audioTrackId}`);
      else if (this.serverAudioChoices().length) this.ensureServerAudioSelection();
      else if (this.selectedAudio().startsWith('server:')) this.selectedAudio.set('');
      const externalActive = this.selectedSubtitle().startsWith('external:');
      if (result.subtitleTrackId) this.selectedSubtitle.set(`server:${result.subtitleTrackId}`);
      else if (!externalActive) this.selectedSubtitle.set('off');
      this.normalizeTrackSelections();
      this.syncTrackSelectValues();
      this.syncTrackSelectValuesSoon();
      this.shownPosition.set(result.offsetSeconds);
      this.playbackState.resumePosition.set(0);
      this.activeManifest = manifest.href;
      this.transcoding.set(true);
      this.resetPromptsForSeek();
      await this.loadMedia(manifest.href, 'hls', playback.id, this.transcodeResumeAfterStart);
      if (this.selectedSubtitle().startsWith('server:')) {
        this.startSubtitlePolling();
        if (!this.isPlaying()) void this.fetchSubtitleCues(true);
      } else if (this.selectedSubtitle().startsWith('external:')) this.applySelectedExternalSubtitle();
      else if (this.selectedSubtitle().startsWith('native-subtitle:') || this.selectedSubtitle().startsWith('hls-subtitle:')) this.applyNativeSubtitleOffset();
      else this.scheduleAutoExternalSubtitles();
    } catch (error) {
      if (this.closing) return;
      let vodDiagnostic: { cause: string; upstreamStatus?: number } | undefined;
      if (error instanceof HttpErrorResponse && error.error?.error?.code === 'TRANSCODER_FAILED') {
        try { vodDiagnostic = await firstValueFrom(this.api.playbackDiagnostic(playback.id)); } catch { /* keep the conversion error generic if diagnostics are unavailable */ }
        if (this.closing) return;
      }
      if (this.transcodeRequested) {
        try { await firstValueFrom(this.api.cancelTranscode(playback.id)); } catch { /* failed startup may already have released the generation */ }
      }
      if (this.closing) return;
      this.failed.set(true);
      this.loading.set(false);
      this.transcoding.set(false);
      this.failureTitle.set('No se pudo preparar la versión compatible');
      if (error instanceof HttpErrorResponse && error.status === 409) {
        const code = error.error?.error?.code;
        this.failureDetail.set(code === 'PLAYBACK_LIMIT'
          ? 'La cuenta IPTV ya está usando su conexión. Cierra la otra reproducción e inténtalo de nuevo.'
          : 'El conversor ya está ocupado o esta reproducción no puede convertirse ahora. Prueba otra versión.');
      } else if (error instanceof HttpErrorResponse && (error.status === 401 || error.status === 403)) {
        this.failureDetail.set('La sesión de reproducción ha caducado. Vuelve al catálogo e inicia el contenido otra vez.');
      } else if (error instanceof HttpErrorResponse && (error.status === 404 || error.status === 501)) {
        this.failureDetail.set('La conversión no está disponible en esta instalación. Prueba una versión MP4 o H.264.');
      } else if (error instanceof HttpErrorResponse && error.status === 503 && error.error?.error?.code === 'TRANSCODING_DISABLED') {
        this.failureDetail.set('La conversión de vídeo está desactivada en esta instalación. Prueba una versión MP4 o H.264.');
      } else if (error instanceof HttpErrorResponse && error.error?.error?.code === 'TRANSCODER_FAILED') {
        this.failureDetail.set(this.vodTranscodeDiagnosticMessage(vodDiagnostic) ?? 'No se pudo completar la conversión del flujo. El problema puede estar en el origen o en la conversión. Prueba otra versión.');
      } else {
        this.playbackState.resumePosition.set(requestedOffset);
        this.failureDetail.set('El conversor no pudo preparar este archivo. Prueba otra versión o inténtalo más tarde.');
      }
      const disabled = error instanceof HttpErrorResponse && error.status === 503 && error.error?.error?.code === 'TRANSCODING_DISABLED';
      if (replacingTranscode && !disabled && !(error instanceof HttpErrorResponse && [401, 403, 404, 409, 501].includes(error.status))) this.allowExplicitTranscode.set(true);
    } finally {
      this.transcodeBusy.set(false);
    }
  }

  private detachMedia(): void {
    this.mediaAttempt++;
    this.clearSubtitleCues();
    this.nativeAudioList?.removeEventListener('change', this.nativeTrackChange);
    this.nativeAudioList = undefined;
    this.nativeTextList?.removeEventListener('change', this.nativeTrackChange);
    this.nativeTextList?.removeEventListener('addtrack', this.nativeTrackChange);
    this.nativeTextList?.removeEventListener('removetrack', this.nativeTrackChange);
    this.nativeTextList = undefined;
    this.hls?.destroy(); this.hls = undefined;
    const video = this.videoRef?.nativeElement;
    if (video) { video.removeEventListener('loadedmetadata', this.nativeTrackChange); video.removeEventListener('loadeddata', this.nativeTrackChange); video.pause(); video.removeAttribute('src'); video.load(); }
  }

  private async initializePlayback(playback: Playback): Promise<void> {
    if (!this.closing && this.playbackState.playback()?.id === playback.id) await this.loadMedia(playback.url, playback.format, playback.id);
  }

  private playbackProgressPosition(): { position: number; duration: number } | null {
    const playback = this.playback(), video = this.videoRef?.nativeElement;
    if (!playback || !video || this.playbackState.kind() === 'live' || !Number.isFinite(video.currentTime)) return null;
    if (this.transcoding()) return { position: this.logicalPosition(), duration: this.transcodeDuration() };
    if (Number.isFinite(video.duration) && video.duration > 0) {
      return { position: Math.max(0, video.currentTime), duration: video.duration };
    }
    const resume = this.playbackState.resumePosition();
    return resume > 0 ? { position: resume, duration: 0 } : null;
  }

  private saveProgress(final = false): Promise<void> {
    const playback = this.playback();
    if (!playback || this.playbackState.kind() === 'live') return Promise.resolve();
    if (final && this.finalProgressConfirmed) return Promise.resolve();
    const progress = final && this.finalSnapshot ? this.finalSnapshot : this.playbackProgressPosition();
    if (!progress) return Promise.resolve();
    const { position, duration } = progress;
    const sequence = ++this.progressSequence;
    const kind = this.playbackState.kind();
    const persist = () => firstValueFrom(this.api.saveProgress(playback.contentKey, playback.title, kind, position, duration, playback.id, sequence)).then(
      result => {
        if (final) this.finalProgressConfirmed = true;
        this.applyProgressSyncStatus(result?.syncStatus, playback.id, sequence);
      },
      () => { this.applyProgressSyncFailure(playback.id, sequence, 'progress'); },
    );
    const next = this.progressSave.then(persist, persist);
    this.progressSave = next;
    return next;
  }

  private reportTraktEvent(event: 'start'|'pause'|'stop'): Promise<boolean> {
    const playback = this.playback(), video = this.videoRef?.nativeElement;
    if (!playback || this.playbackState.kind() === 'live') return Promise.resolve(false);
    const snapshot = event === 'stop' ? this.finalSnapshot : undefined;
    const duration = snapshot ? snapshot.duration : this.transcoding() ? this.transcodeDuration() : (video && Number.isFinite(video.duration) ? video.duration : 0);
    if (!Number.isFinite(duration) || duration <= 0) return Promise.resolve(false);
    const rawPosition = snapshot ? snapshot.position : this.logicalPosition();
    if (!Number.isFinite(rawPosition)) return Promise.resolve(false);
    const position = Math.min(Math.max(0, rawPosition), duration);
    const sequence = ++this.progressSequence;
    return firstValueFrom(this.api.scrobble(playback.id, event, position, duration, sequence)).then(result => {
      if (result) this.applyProgressSyncStatus(result.syncStatus, playback.id, sequence);
      else this.applyProgressSyncStatus('skipped', playback.id, sequence);
      return true;
    }, () => { this.applyProgressSyncFailure(playback.id, sequence, 'trakt'); return false; });
  }

  private applyProgressSyncStatus(status: 'pending'|'sent'|'skipped'|'local'|'failed'|'stale'|undefined, playbackId: string, sequence: number): void {
    if (this.closing || this.playback()?.id !== playbackId || this.progressSequence !== sequence) return;
    if (status === 'failed') this.traktSyncWarning.set('El progreso local se guardó, pero no pudo ponerse en cola para Trakt. Vuelve a intentarlo más tarde.');
    else if (status === 'pending' || status === 'sent' || status === 'local' || status === 'skipped' || status === 'stale') this.traktSyncWarning.set('');
  }

  private applyProgressSyncFailure(playbackId: string, sequence: number, target: 'progress' | 'trakt'): void {
    if (this.closing || this.playback()?.id !== playbackId || this.progressSequence !== sequence) return;
    this.traktSyncWarning.set(target === 'trakt'
      ? 'No se pudo confirmar la sincronización con Trakt. El último progreso guardado en local se conserva.'
      : 'No se pudo confirmar el guardado del progreso en el servidor local. Se reintentará en la próxima actualización.');
  }

  private failSession(): void {
    this.failureTitle.set('La sesión de reproducción ha caducado');
    this.failureDetail.set('Vuelve al catálogo para iniciar el contenido otra vez.');
    this.failed.set(true); this.loading.set(false); this.releaseMedia();
  }
  private failAttempt(attempt: number, title: string, fallback: string, formatFailure = false, transportFailure = false): void {
    if (attempt !== this.mediaAttempt || this.failed() || this.closing) return;
    this.failureTitle.set(title);
    this.failureDetail.set(fallback);
    this.allowExplicitTranscode.set(false);
    if (this.playbackState.kind() === 'live') this.liveStateLabel.set('Sin señal');
    this.failed.set(true); this.loading.set(false);
    const playback = this.playback();
    if (!playback || this.diagnosticRequestedAttempt === attempt) return;
    this.diagnosticRequestedAttempt = attempt;
    this.api.playbackDiagnostic(playback.id).subscribe({
      next: diagnostic => {
        if (attempt !== this.mediaAttempt || this.closing || !this.failed()) return;
        const message = this.diagnosticMessage(diagnostic.cause, diagnostic.upstreamStatus);
        const previous = diagnostic.lastFailure;
        const previousMessage = previous ? this.diagnosticMessage(previous.cause, previous.upstreamStatus) : undefined;
        const cause = diagnostic.cause.trim().toLowerCase().replace(/[\s-]+/g, '_');
        if (previousMessage && previous) {
          const happened = Number.isFinite(Date.parse(previous.occurredAt)) ? new Date(previous.occurredAt).toLocaleString() : 'fecha no disponible';
          this.failureDetail.set(`Fallo anterior (${happened}; ${Math.max(1, previous.failureCount)} ${previous.failureCount === 1 ? 'incidencia' : 'incidencias'}): ${previousMessage}`);
        } else if (message) this.failureDetail.set(message);
        if (cause === 'none' && formatFailure && !transportFailure && this.playbackState.kind() !== 'live' && playback.format === 'file' && !this.automaticFallbackAttempted) {
          this.startTranscode(false);
          return;
        }
        if (!message && !transportFailure && this.playbackState.kind() !== 'live' && playback.format === 'file') {
          this.allowExplicitTranscode.set(true);
          this.failureDetail.set('No se pudo confirmar si el problema es de formato. Puedes probar una versión compatible de hasta 720p.');
        }
      },
      error: error => {
        if (attempt !== this.mediaAttempt || this.closing || !this.failed()) return;
        if (error instanceof HttpErrorResponse && (error.status === 401 || error.status === 403)) {
          this.failureTitle.set('La sesión de reproducción ha caducado');
          this.failureDetail.set('Vuelve al catálogo e inicia el contenido otra vez.');
        } else if (error instanceof HttpErrorResponse && error.status === 409) {
          this.failureTitle.set('La cuenta IPTV está ocupada');
          this.failureDetail.set('La cuenta ya tiene una reproducción activa. Cierra la otra reproducción antes de continuar.');
        } else if (!transportFailure && this.playbackState.kind() !== 'live' && playback.format === 'file') {
          this.allowExplicitTranscode.set(true);
          this.failureDetail.set('No se pudo confirmar la causa del fallo. Puedes probar una versión compatible de hasta 720p.');
        }
      },
    });
  }
  private handleHeartbeatError(error: unknown): void {
    if (this.isPlaybackLimit(error)) {
      this.showPlaybackLimit();
      return;
    }
    if (error instanceof HttpErrorResponse && (error.status === 401 || error.status === 403)) { this.failSession(); return; }
    if (error instanceof HttpErrorResponse && (error.status === 404 || error.status === 410) && this.playbackState.kind() === 'live') {
      void this.reopenLivePlaybackAfterLeaseLoss();
      return;
    }
    if (this.isDefinitiveHeartbeatFailure(error)) { this.failSession(); return; }
    this.heartbeatWarning.set(true);
    if (this.playbackState.kind() === 'live') this.liveStateLabel.set('Reconectando');
  }

  private async reopenLivePlaybackAfterLeaseLoss(): Promise<void> {
    const playback = this.playback();
    if (!playback || this.heartbeatReopenPending || this.closing || this.playbackState.kind() !== 'live') return;
    this.heartbeatReopenPending = true;
    this.failed.set(false); this.loading.set(true); this.liveStateLabel.set('Recuperando sesión');
    try {
      await this.handleRouteSelection(
        String(this.route.snapshot.data['screen'] || ''),
        String(this.route.snapshot.data['contentKind'] || ''),
        this.route.snapshot.paramMap.get('sourceId'),
        this.route.snapshot.paramMap.get('itemId'),
        this.route.snapshot.paramMap.get('episodeId'),
        true,
      );
    } finally {
      this.heartbeatReopenPending = false;
    }
  }
  private isDefinitiveHeartbeatFailure(error: unknown): boolean {
    return error instanceof HttpErrorResponse && (error.status === 401 || error.status === 403 || error.status === 404 || error.status === 409 || error.status === 410);
  }
  private isPlaybackLimit(error: unknown): boolean {
    return error instanceof HttpErrorResponse && error.status === 409 && error.error?.error?.code === 'PLAYBACK_LIMIT';
  }
  private showPlaybackLimit(): void {
    this.failureTitle.set('La cuenta IPTV está ocupada');
    this.failureDetail.set('La cuenta ya tiene una reproducción activa. Espera a que termine antes de volver a intentarlo.');
    this.failed.set(true); this.loading.set(false); this.releaseMedia();
  }
  private diagnosticMessage(cause: string, status?: number): string | undefined {
    const normalized = cause.toLowerCase().replace(/[\s-]+/g, '_');
    if (!normalized || normalized === 'none' || normalized === 'unknown') return undefined;
    if (normalized.includes('upstream') || normalized.includes('status')) {
      if (status === 511) return 'Un proxy o gateway intermedio solicita autenticación de red (HTTP 511). Revisa la salida a Internet del servidor de la API o su proxy.';
      if (status === 401 || status === 403) return `El servidor del contenido rechazó la solicitud (HTTP ${status}). Comprueba que el enlace siga vigente y que tu cuenta IPTV permita reproducirlo.`;
      if (status === 404 || status === 410) return `El servidor no encontró el archivo o el enlace ha caducado (HTTP ${status}). Prueba otra versión del contenido.`;
      if (status !== undefined) return `El servidor del contenido respondió con HTTP ${status}. Prueba otra versión o inténtalo más tarde.`;
      return 'El servidor del contenido rechazó o no pudo atender la solicitud. Prueba otra versión.';
    }
    if (normalized.includes('timeout')) return 'El servidor tardó demasiado en responder. Comprueba tu conexión e inténtalo de nuevo.';
    if (normalized.includes('dns')) return 'No se pudo localizar el servidor o establecer una conexión con él. Puede ser un problema temporal de red o del enlace.';
    if (normalized.includes('connection') || normalized.includes('connect')) return 'No se pudo conectar con el servidor del contenido. Comprueba tu conexión o prueba otra versión.';
    if (normalized.includes('tls') || normalized.includes('certificate')) return 'No se pudo establecer una conexión segura con el servidor del contenido.';
    if (normalized.includes('destination') || normalized.includes('port') || normalized.includes('blocked') || normalized.includes('policy')) return 'El servidor usa un destino o puerto que la aplicación no puede abrir.';
    if (normalized.includes('redirect')) return 'El enlace redirigió demasiadas veces o a un destino no disponible.';
    if (normalized.includes('invalid_response') || normalized.includes('invalid')) return 'El servidor devolvió una respuesta de vídeo no válida o incompleta.';
    return undefined;
  }
  private vodTranscodeDiagnosticMessage(diagnostic?: { cause: string; upstreamStatus?: number }): string | undefined {
    if (!diagnostic) return undefined;
    const transportMessage = this.diagnosticMessage(diagnostic.cause, diagnostic.upstreamStatus);
    if (transportMessage) return transportMessage;
    const normalized = diagnostic.cause.toLowerCase().replace(/[\s-]+/g, '_');
    if (normalized === 'transcoder_failed' || normalized === 'unknown' || normalized === 'none' || !normalized) {
      return 'No se pudo completar la conversión del flujo. El problema puede estar en el origen o en la conversión. Prueba otra versión.';
    }
    return undefined;
  }
  private releaseMedia(): void {
    this.stopPlaybackTimers();
    this.detachMedia();
  }
  private ensureProgressTimer(): void {
    if (this.playbackState.kind() === 'live' || this.timers.hasInterval('progress')) return;
    this.timers.setInterval('progress', () => { void this.saveProgress(); }, 15_000);
  }
  private stopPlaybackTimers(): void {
    this.timers.clearAll();
    this.heartbeatRequest?.unsubscribe();
    this.heartbeatRequest = undefined;
    this.heartbeatInFlight = false;
  }

  requestConfirmation(message: string): Promise<boolean> {
    this.confirmResolver?.(false);
    this.confirmMessage.set(message);
    this.confirmOpen.set(true);
    return new Promise<boolean>(resolve => { this.confirmResolver = resolve; });
  }

  resolveConfirmation(confirmed: boolean): void {
    this.confirmOpen.set(false);
    const resolve = this.confirmResolver;
    this.confirmResolver = undefined;
    resolve?.(confirmed);
  }

  private controlsDockElement(): HTMLElement | null {
    return this.playerSurfaceRef?.nativeElement.querySelector<HTMLElement>('.vod-controls-dock') ?? null;
  }

  private nextEpisodeOfferElement(): HTMLElement | null {
    return typeof document === 'undefined' ? null : document.querySelector<HTMLElement>('.next-episode-offer');
  }

  private liveChannelToggleElement(): HTMLButtonElement | null {
    return this.playerSurfaceRef?.nativeElement.querySelector<HTMLButtonElement>('.live-tune-toggle') ?? null;
  }

  private liveChannelSearchInputElement(): HTMLInputElement | null {
    return this.playerSurfaceRef?.nativeElement.querySelector<HTMLInputElement>('.live-tune-search input') ?? null;
  }

  ngOnDestroy(): void {
    this.bingeSession.clear();
    this.clearMediaSession();
    this.routeGeneration++;
    this.resolveConfirmation(false);
    this.syncFullscreenOrientation(false);
    this.timers.clearAll();
    this.clearSubtitleCues();
    if (!this.closing) {
      const playback = this.playback();
      const kind = this.playbackState.kind();
      if (playback && (kind === 'movie' || kind === 'episode')) {
        if (!this.finalSnapshot) {
          const snapshot = this.playbackProgressPosition();
          if (snapshot) this.finalSnapshot = snapshot;
        }
        const progressWrite = this.saveProgress(true);
        const context = this.completionContextFor(playback, kind);
        const snapshot = this.finalSnapshot;
        if (context && snapshot && this.canCompleteOnExit(playback.id, kind, snapshot)) {
          void progressWrite.then(() => this.completePlaybackOnExit(context));
        }
      } else {
        void this.saveProgress(true);
      }
      this.releaseMedia();
    }
  }
}
