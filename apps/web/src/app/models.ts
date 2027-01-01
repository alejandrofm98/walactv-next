export type CatalogKind = 'live' | 'movie' | 'series';
export type PlaybackKind = 'live' | 'movie' | 'episode';
export type LibraryKind = PlaybackKind;
export type ListKind = LibraryKind | 'series';
export interface UserListItem {
  id: string;
  contentKey: string;
  title: string;
  kind: ListKind;
  addedAt?: string;
  sourceId?: string;
  itemId?: string;
  seriesId?: string;
  season?: number;
  episode?: number;
  posterUrl?: string;
  backdropUrl?: string;
  imageUrl?: string;
}
export interface UserList {
  id: string;
  title: string;
  note: string;
  createdAt?: string;
  updatedAt?: string;
  items: UserListItem[];
}
export interface AppNotification {
  id: string;
  type: 'series' | 'event' | 'release';
  title: string;
  body: string;
  actionLabel: string;
  targetKind: string;
  targetKey: string;
  read: boolean;
  createdAt: string;
}
export interface Reminder { kind: 'series' | 'event'; key: string; title: string; detail: string; }
export type LibrarySection = CatalogKind | 'home' | 'events' | 'favorites' | 'settings';

export interface User { id: string; username: string; role: string; }
export interface AdminUser { id: string; username: string; createdAt: string; }
export interface Session { user: User; csrfToken: string; }
export interface AccountSession {
  id: string;
  kind: 'web' | 'device';
  deviceName?: string;
  createdAt: string;
  expiresAt: string;
  current: boolean;
}
export interface AccountLanguageOption { code: string; name: string; catalogLanguage: string; }
export interface AccountPreferences { language: string; languages: AccountLanguageOption[]; progressSource: 'trakt'|'local'; }
export type PlaybackAudioLanguage = 'es' | 'en' | 'original';
export type PlaybackSubtitleLanguage = 'es' | 'en' | 'off';
export interface SubtitleStyle {
  size: 'S' | 'M' | 'L';
  color: 'white' | 'menta' | 'amber';
  background: 'dark' | 'soft' | 'none';
  bold: boolean;
  outline: boolean;
  position: 'down' | 'center' | 'up';
}
export interface PlaybackPreferences {
  audioLanguage: PlaybackAudioLanguage;
  subtitleLanguage: PlaybackSubtitleLanguage;
  forcedSubtitles: boolean;
  onlyPreferredTracks: boolean;
  subtitleStyle: SubtitleStyle;
  playbackSpeed: 0.5 | 0.75 | 1 | 1.25 | 1.5 | 1.75 | 2;
  rememberTracks: boolean;
  autoSkipIntro: boolean;
  autoSkipRecap: boolean;
  autoplayNext: boolean;
  nextEpisodeTrigger: 'credits' | 'end';
  stillWatching: boolean;
  stillWatchingEvery: number;
  blurUnwatched: boolean;
}
export interface Source { id: string; label: string; kind: 'xtream' | 'm3u'; accountKey: string; maxConnections: number; expiresAt: string; saved?: boolean; }
export interface Category { id: string; name: string; count?: number; }
export interface CatalogItem { id: string; title: string; kind: CatalogKind; containerExtension?: string; contentKey?: string; categoryId: string; categoryName?: string; language: string; imageUrl?: string; fallbackImageUrl?: string; rating?: number; genres?: string[]; variantCount?: number; variants?: CatalogItem[]; health?: 'degraded'; }
export interface CatalogCardStatus { state: 'watched' | 'inprogress' | 'next'; percent: number; label: string; description: string; }
export interface LiveGuideProgram { title: string; startsAt: string; endsAt: string; description?: string; }
export interface LiveGuide { status: 'ready' | 'empty' | 'unsupported' | 'unavailable'; current?: LiveGuideProgram; next?: LiveGuideProgram; programs?: LiveGuideProgram[]; }
export interface LiveChannelNavigation { current: CatalogItem; previous?: CatalogItem; next?: CatalogItem; number: number; total: number; }
export interface SportsEventChannel { source: string; name: string; provider?: CatalogItem; variants?: CatalogItem[]; }
export interface SportsEvent { id: string; date: string; time: string; sport: string; competition?: string; competitionStage?: string; teams: string; channels: SportsEventChannel[]; }
export interface SportsEventDay { date: string; events: SportsEvent[]; }
export interface SportsEventsResponse { source: string; fetchedAt: string; expiresAt: string; stale?: boolean; days: SportsEventDay[]; }
export interface CatalogPage { items: CatalogItem[]; total: number; page: number; pageSize: number; hasMore?: boolean; grouped?: boolean; }
export interface DiscoveryItem extends CatalogItem { externalId: string; }
export interface DiscoveryPage { items: DiscoveryItem[]; cursor?: string; nextCursor?: string; hasMore: boolean; partial: boolean; status: 'ready' | 'unavailable' | 'restart_required'; coverage: 'imdb-only'; }
export interface ItemVersionsPage { items: CatalogItem[]; nextCursor?: string; hasMore: boolean; partial: boolean; status: 'ready' | 'restart_required'; }
export interface CatalogLanguage { id: string; name: string; }
export interface CatalogStatus { status: 'empty' | 'syncing' | 'ready' | 'error'; updatedAt?: string; lastSucceededAt?: string; nextSyncAt?: string; errorCode?: string; counts: Record<CatalogKind, number>; }
export interface Episode { id: string; title: string; season: number; episode: number; containerExtension: string; contentKey?: string; externalId?: string; }
export interface EpisodeListResponse { episodes: Episode[]; states?: Record<string, LibraryItemState>; }
export interface Playback { id: string; url: string; format: 'hls' | 'file'; title: string; contentKey: string; identityKeys?: string[]; expiresAt: string; }
export interface PlaybackSegment { startSeconds: number; endSeconds: number; }
export interface EpisodeSegments { status: 'ready' | 'empty' | 'unavailable'; intro?: PlaybackSegment; recap?: PlaybackSegment; outro?: PlaybackSegment; postCredits?: PlaybackSegment; }
export interface VodTrack { id: string; type: 'audio' | 'subtitle'; language?: string; label: string; codec?: string; selectable: boolean; unavailable?: string; forced?: boolean; default?: boolean; }
export interface VodTrackVideoInfo { codec?: string; width?: number; height?: number; frameRate?: number; }
export interface VodTracks { status: 'complete' | 'partial' | 'unavailable'; revision?: string; tracks: VodTrack[]; video?: VodTrackVideoInfo; reason?: string; }
export interface TranscodePlayback { playbackId: string; generation: string; manifestUrl: string; offsetSeconds: number; durationSeconds: number; audioTrackId?: string; subtitleTrackId?: string; }
export interface ExternalSubtitleCandidate { id: string; label: string; language: string; downloadCount?: number; forced?: boolean; hearingImpaired?: boolean; }
export interface ExternalSubtitleSearch { status: 'ready' | 'empty'; results: ExternalSubtitleCandidate[]; }
export interface ExternalSubtitleDownload { id: string; label: string; language: string; cueCount: number; vtt: string; }
export interface PlaybackFailureDiagnostic {
  cause: string;
  upstreamStatus?: number;
  resourceType?: string;
  occurredAt: string;
  failureCount: number;
}
export interface PlaybackDiagnostic { cause: string; upstreamStatus?: number; lastFailure?: PlaybackFailureDiagnostic; }
export type TraktProgressIntegrationStatus = 'healthy'|'degraded'|'not_configured';
export interface ProgressResponse {
  progress: Progress[];
  source?: 'trakt'|'local';
  unmatchedCount?: number;
  integrationStatus?: TraktProgressIntegrationStatus;
  integrationErrorCode?: string;
}
export interface RuntimeVersion { contractVersion: number; capabilities: string[]; }
export interface Favorite { id: string; contentKey: string; title: string; kind: LibraryKind; sourceId?: string; itemId?: string; seriesId?: string; season?: number; episode?: number; posterUrl?: string; backdropUrl?: string; imageUrl?: string; }
export type SeriesFollowAvailability = 'available'|'source_unavailable'|'catalog_unavailable'|'series_unavailable';
export interface SeriesFollow { id: string; sourceId: string; sourceLabel: string; seriesId: string; contentKey: string; title: string; availability: SeriesFollowAvailability; posterUrl?: string; backdropUrl?: string; imageUrl?: string; createdAt: string; updatedAt: string; }
export interface SeriesContinuation { status: 'ready'|'finished'|'unavailable'|'ambiguous'; reason?: string; episode?: Episode; }
export interface ProgressDestination { sourceId: string; itemId: string; seriesId?: string; season?: number; episode?: number; }
export type LibrarySyncStatus = 'not_applicable' | 'pending' | 'synced' | 'failed';
export type LibraryItemAction = 'watched' | 'unwatched' | 'hidden' | 'restart';
export interface LibraryItemState { contentKey: string; kind: 'movie'|'episode'|'series'; action: LibraryItemAction | null; watched: boolean; hidden: boolean; sequence: number; updatedAt: string | null; syncStatus: LibrarySyncStatus; syncErrorCode?: string; }
export interface LibraryBulkStateResponse { action: 'watched'; contentKeys: string[]; updatedAt: string; states: LibraryItemState[]; }
export interface Progress { progressId?: string; contentKey: string; title: string; catalogTitle?: string; kind: LibraryKind; positionSeconds: number; durationSeconds: number; progressPercent?: number; identityKeys?: string[]; posterUrl?: string; backdropUrl?: string; imageUrl?: string; updatedAt: string; syncStatus?: 'pending'|'sent'|'skipped'|'local'|'failed'|'stale'; resolutionStatus?: 'exact'|'ambiguous'|'unavailable'; destination?: ProgressDestination; watched?: boolean; hidden?: boolean; nextUp?: boolean; librarySyncStatus?: LibrarySyncStatus; librarySyncErrorCode?: string; libraryActionSequence?: number; libraryUpdatedAt?: string; }
export type TraktIntegrationState = 'not_configured' | 'configuration_required' | 'disconnected' | 'authorization_in_progress' | 'connected' | 'sync_pending' | 'degraded' | 'reauthorization_required';
export type TraktHealthState = 'unknown' | 'healthy' | 'degraded' | 'reauthorization_required';
export type TraktSyncState = 'idle' | 'pending' | 'failed';
export interface TraktStatus {
  configured: boolean;
  connected: boolean;
  state: TraktIntegrationState;
  health: TraktHealthState;
  healthCause: string;
  healthObservedAt?: string | null;
  healthExpiresAt?: string | null;
  syncState: TraktSyncState;
}
export interface OpenSubtitlesStatus { connected: boolean; state: 'disconnected' | 'connected'; }
export interface ExternalSubtitleAuto { status: 'ready' | 'empty' | 'disabled'; id?: string; label?: string; language?: string; cueCount?: number; vtt?: string; results?: ExternalSubtitleCandidate[]; }
export interface TraktDeviceAuthorization { userCode: string; verificationUrl: string; expiresIn: number; interval: number; }
export interface TraktDevicePoll { status: 'pending' | 'connected' | 'expired' | 'denied' | 'none'; retryAfterSeconds?: number; }
export interface ApiErrorBody { error?: { code?: string; message?: string; }; }
export type MetadataStatus = 'loading' | 'ready' | 'stale' | 'unresolved' | 'ambiguous' | 'disabled' | 'unavailable';
export interface MetadataPerson { name: string; character?: string; job?: string; }
export interface MetadataGenre { id: number; name: string; }
export interface ContentFeedback { contentKey: string; liked: boolean; disliked: boolean; seen: boolean; dismissed: boolean; }
export interface HomeRowPreference { id: string; visible: boolean; }
export interface MetadataNextEpisode { season: number; episode: number; name?: string; airDate?: string; }
export interface MetadataSimilar { tmdbId: number; kind: 'movie' | 'series'; title: string; year?: number; posterUrl?: string; }
export interface SpanishMetadata { id: number; kind: 'movie' | 'series'; title?: string; originalTitle?: string; overview?: string; releaseDate?: string; year?: number; genres?: MetadataGenre[]; runtime?: number; rating?: number; ratingSource?: string; posterUrl?: string; backdropUrl?: string; credits?: MetadataPerson[]; trailerKey?: string; nextEpisode?: MetadataNextEpisode; similar?: MetadataSimilar[]; }
export interface MetadataEpisode { number: number; name?: string; overview?: string; stillUrl?: string; airDate?: string; runtime?: number; rating?: number; }
export interface SpanishMetadataSeason { number: number; name?: string; overview?: string; episodes: MetadataEpisode[]; }
export interface MetadataResponse { status: MetadataStatus; language?: string; source?: string; metadata?: SpanishMetadata; season?: SpanishMetadataSeason; }
