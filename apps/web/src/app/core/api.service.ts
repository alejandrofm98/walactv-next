import { HttpClient, HttpHeaders, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { Observable } from 'rxjs';
import { AccountPreferences, AccountSession, AdminUser, AppNotification, CatalogKind, CatalogLanguage, CatalogPage, CatalogStatus, Category, ContentFeedback, DiscoveryPage, Episode, EpisodeListResponse, EpisodeSegments, ExternalSubtitleAuto, ExternalSubtitleDownload, ExternalSubtitleSearch, Favorite, HomeRowPreference, ItemVersionsPage, LibraryBulkStateResponse, LibraryItemAction, LibraryItemState, ListKind, LiveChannelNavigation, LiveGuide, MetadataResponse, OpenSubtitlesStatus, Playback, PlaybackDiagnostic, PlaybackKind, PlaybackPreferences, Progress, ProgressResponse, Reminder, RuntimeVersion, SeriesContinuation, SeriesFollow, Session, Source, SportsEventsResponse, TraktDeviceAuthorization, TraktDevicePoll, TraktStatus, TranscodePlayback, UserList, UserListItem, VodTracks } from '../models';

const BASE = '/api/v1';

@Injectable({ providedIn: 'root' })
export class ApiService {
  private readonly http = inject(HttpClient);
  private csrf = '';

  setCsrf(token: string): void { this.csrf = token; }
  clearCsrf(): void { this.csrf = ''; }
  private get writeHeaders(): HttpHeaders { return new HttpHeaders({ 'X-CSRF-Token': this.csrf }); }
  runtimeVersion(): Observable<RuntimeVersion> { return this.http.get<RuntimeVersion>(`${BASE}/version`); }

  login(username: string, password: string): Observable<Session> {
    return this.http.post<Session>(`${BASE}/auth/login`, { username, password });
  }
  me(): Observable<Session> { return this.http.get<Session>(`${BASE}/auth/me`); }
  logout(): Observable<void> { return this.http.post<void>(`${BASE}/auth/logout`, {}, { headers: this.writeHeaders }); }
  accountSessions(): Observable<{ sessions: AccountSession[] }> { return this.http.get<{ sessions: AccountSession[] }>(`${BASE}/account/sessions`); }
  revokeAccountSession(id: string): Observable<void> { return this.http.delete<void>(`${BASE}/account/sessions/${encodeURIComponent(id)}`, { headers: this.writeHeaders }); }
  adminUsers(): Observable<{ users: AdminUser[] }> { return this.http.get<{ users: AdminUser[] }>(`${BASE}/admin/users`); }
  resetAdminUserPassword(userId: string, password: string, passwordConfirm: string): Observable<void> {
    return this.http.put<void>(`${BASE}/admin/users/${encodeURIComponent(userId)}/password`, { password, passwordConfirm }, { headers: this.writeHeaders });
  }
  accountPreferences(): Observable<AccountPreferences> { return this.http.get<AccountPreferences>(`${BASE}/account/preferences`); }
  saveAccountLanguage(language: string): Observable<{ language: string }> {
    return this.http.put<{ language: string }>(`${BASE}/account/preferences`, { language }, { headers: this.writeHeaders });
  }
  saveProgressSource(progressSource: 'trakt'|'local'): Observable<{ progressSource: 'trakt'|'local' }> {
    return this.http.put<{ progressSource: 'trakt'|'local' }>(`${BASE}/account/preferences`, { progressSource }, { headers: this.writeHeaders });
  }
  playbackPreferences(): Observable<PlaybackPreferences> { return this.http.get<PlaybackPreferences>(`${BASE}/account/playback-preferences`); }
  savePlaybackPreferences(preferences: PlaybackPreferences): Observable<PlaybackPreferences> {
    return this.http.put<PlaybackPreferences>(`${BASE}/account/playback-preferences`, preferences, { headers: this.writeHeaders });
  }
  homePreferences(): Observable<{ rows: HomeRowPreference[] }> { return this.http.get<{ rows: HomeRowPreference[] }>(`${BASE}/account/home-preferences`); }
  saveHomePreferences(rows: HomeRowPreference[]): Observable<{ rows: HomeRowPreference[] }> {
    return this.http.put<{ rows: HomeRowPreference[] }>(`${BASE}/account/home-preferences`, { rows }, { headers: this.writeHeaders });
  }
  contentFeedback(): Observable<{ feedback: ContentFeedback[] }> { return this.http.get<{ feedback: ContentFeedback[] }>(`${BASE}/content-feedback`); }
  saveContentFeedback(contentKey: string, patch: Partial<Pick<ContentFeedback, 'liked' | 'disliked' | 'seen' | 'dismissed'>>): Observable<ContentFeedback> {
    return this.http.put<ContentFeedback>(`${BASE}/content-feedback/${encodeURIComponent(contentKey)}`, patch, { headers: this.writeHeaders });
  }
  notifications(): Observable<{ notifications: AppNotification[]; unread: number }> { return this.http.get<{ notifications: AppNotification[]; unread: number }>(`${BASE}/notifications`); }
  markNotificationRead(id: string): Observable<void> {
    return this.http.post<void>(`${BASE}/notifications/${encodeURIComponent(id)}/read`, {}, { headers: this.writeHeaders });
  }
  markAllNotificationsRead(): Observable<void> {
    return this.http.post<void>(`${BASE}/notifications/read-all`, {}, { headers: this.writeHeaders });
  }
  reminders(): Observable<{ reminders: Reminder[] }> { return this.http.get<{ reminders: Reminder[] }>(`${BASE}/reminders`); }
  putReminder(kind: 'series' | 'event', key: string, title: string, detail: string): Observable<Reminder> {
    return this.http.put<Reminder>(`${BASE}/reminders/${kind}/${encodeURIComponent(key)}`, { title, detail }, { headers: this.writeHeaders });
  }
  removeReminder(kind: 'series' | 'event', key: string): Observable<void> {
    return this.http.delete<void>(`${BASE}/reminders/${kind}/${encodeURIComponent(key)}`, { headers: this.writeHeaders });
  }

  sources(): Observable<{ sources: Source[] }> { return this.http.get<{ sources: Source[] }>(`${BASE}/sources`); }
  connect(payload: { sourceType: 'xtream'; serverUrl: string; username: string; password: string } | { sourceType: 'm3u'; playlistUrl: string; maxConnections?: number }): Observable<Source> {
    return this.http.post<Source>(`${BASE}/sources`, payload, { headers: this.writeHeaders });
  }
  updateSourceMaxConnections(id: string, maxConnections: number): Observable<Source> {
    return this.http.put<Source>(`${BASE}/sources/${encodeURIComponent(id)}/max-connections`, { maxConnections }, { headers: this.writeHeaders });
  }
  removeSource(id: string): Observable<void> {
    return this.http.delete<void>(`${BASE}/sources/${encodeURIComponent(id)}`, { headers: this.writeHeaders });
  }
  categories(sourceId: string, type: CatalogKind, language = ''): Observable<{ categories: Category[] }> {
    let params = new HttpParams().set('type', type);
    if (language) params = params.set('language', language);
    return this.http.get<{ categories: Category[] }>(`${BASE}/sources/${encodeURIComponent(sourceId)}/categories`, { params });
  }
  catalogStatus(sourceId: string): Observable<CatalogStatus> {
    return this.http.get<CatalogStatus>(`${BASE}/sources/${encodeURIComponent(sourceId)}/catalog`);
  }
  liveGuide(sourceId: string, channelId: string): Observable<LiveGuide> {
    return this.http.get<LiveGuide>(`${BASE}/sources/${encodeURIComponent(sourceId)}/live/${encodeURIComponent(channelId)}/guide`);
  }
  liveGuides(sourceId: string, ids: string[]): Observable<{ guides: Record<string, LiveGuide> }> {
    return this.http.get<{ guides: Record<string, LiveGuide> }>(`${BASE}/sources/${encodeURIComponent(sourceId)}/live/guides`, { params: new HttpParams().set('ids', ids.join(',')) });
  }
  sportsEvents(sourceId: string): Observable<SportsEventsResponse> {
    return this.http.get<SportsEventsResponse>(`${BASE}/sources/${encodeURIComponent(sourceId)}/events`);
  }
  liveChannelNavigation(sourceId: string, channelId: string): Observable<LiveChannelNavigation> {
    return this.http.get<LiveChannelNavigation>(`${BASE}/sources/${encodeURIComponent(sourceId)}/live/${encodeURIComponent(channelId)}/neighbors`);
  }
  refreshCatalog(sourceId: string): Observable<CatalogStatus> {
    return this.http.post<CatalogStatus>(`${BASE}/sources/${encodeURIComponent(sourceId)}/catalog/refresh`, {}, { headers: this.writeHeaders });
  }
  languages(sourceId: string, type: CatalogKind): Observable<{ languages: CatalogLanguage[] }> {
    return this.http.get<{ languages: CatalogLanguage[] }>(`${BASE}/sources/${encodeURIComponent(sourceId)}/languages`, { params: { type } });
  }
  items(sourceId: string, type: CatalogKind, categoryId: string, language: string, page: number, search: string, unified = false, genre = '', unidentified = false, year = 0, guideOnly = false, guideGrouped = false, includeHidden = false): Observable<CatalogPage> {
    let params = new HttpParams().set('type', type).set('page', page).set('pageSize', 40);
    if (categoryId) params = params.set('categoryId', categoryId);
    if (language) params = params.set('language', language);
    if (search.trim()) params = params.set('search', search.trim());
    if (unified) params = params.set('unified', '1');
    if (genre) params = params.set('genre', genre);
    if (unidentified) params = params.set('unidentified', '1');
    if (year > 0) params = params.set('year', String(year));
    if (guideOnly) params = params.set('guide', '1');
    if (guideGrouped) params = params.set('grouped', '1');
    if (includeHidden) params = params.set('includeHidden', '1');
    return this.http.get<CatalogPage>(`${BASE}/sources/${encodeURIComponent(sourceId)}/items`, { params });
  }
  discovery(sourceId: string, type: 'movie'|'series', genre: string, categoryId: string, language: string, search: string, cursor = ''): Observable<DiscoveryPage> {
    let params = new HttpParams().set('type', type);
    if (genre) params = params.set('genre', genre);
    if (categoryId) params = params.set('categoryId', categoryId);
    if (language) params = params.set('language', language);
    if (search.trim()) params = params.set('search', search.trim());
    if (cursor) params = params.set('cursor', cursor);
    return this.http.get<DiscoveryPage>(`${BASE}/sources/${encodeURIComponent(sourceId)}/discovery`, { params });
  }
  item(sourceId: string, kind: CatalogKind, itemId: string): Observable<import('../models').CatalogItem> {
    return this.http.get<import('../models').CatalogItem>(`${BASE}/sources/${encodeURIComponent(sourceId)}/items/${kind}/${encodeURIComponent(itemId)}`);
  }
  itemVersions(sourceId: string, kind: 'movie'|'series', itemId: string, categoryId = '', language = '', cursor = ''): Observable<ItemVersionsPage> {
    let params = new HttpParams();
    if (categoryId) params = params.set('categoryId', categoryId);
    if (language) params = params.set('language', language);
    if (cursor) params = params.set('cursor', cursor);
    return this.http.get<ItemVersionsPage>(`${BASE}/sources/${encodeURIComponent(sourceId)}/items/${kind}/${encodeURIComponent(itemId)}/versions`, { params });
  }
  episodes(sourceId: string, seriesId: string): Observable<EpisodeListResponse> {
    return this.http.get<EpisodeListResponse>(`${BASE}/sources/${encodeURIComponent(sourceId)}/series/${encodeURIComponent(seriesId)}/episodes`);
  }
  episodeSegments(sourceId: string, seriesId: string, episodeId: string): Observable<EpisodeSegments> {
    return this.http.get<EpisodeSegments>(`${BASE}/sources/${encodeURIComponent(sourceId)}/series/${encodeURIComponent(seriesId)}/episodes/${encodeURIComponent(episodeId)}/segments`);
  }
  metadata(sourceId: string, kind: 'movie'|'series', itemId: string): Observable<MetadataResponse> {
    return this.http.get<MetadataResponse>(`${BASE}/sources/${encodeURIComponent(sourceId)}/items/${kind}/${encodeURIComponent(itemId)}/metadata`);
  }
  recommendationMetadata(sourceId: string, kind: 'movie'|'series', itemId: string): Observable<MetadataResponse> {
    return this.http.get<MetadataResponse>(`${BASE}/sources/${encodeURIComponent(sourceId)}/items/${kind}/${encodeURIComponent(itemId)}/metadata/recommendation`);
  }
  seasonMetadata(sourceId: string, itemId: string, season: number): Observable<MetadataResponse> {
    return this.http.get<MetadataResponse>(`${BASE}/sources/${encodeURIComponent(sourceId)}/items/series/${encodeURIComponent(itemId)}/seasons/${season}/metadata`);
  }
  openPlayback(sourceId: string, kind: PlaybackKind, itemId: string, seriesId?: string): Observable<Playback> {
    return this.http.post<Playback>(`${BASE}/playbacks`, { sourceId, kind, itemId, ...(seriesId ? { seriesId } : {}) }, { headers: this.writeHeaders });
  }
  heartbeatPlayback(id: string): Observable<void> {
    return this.http.post<void>(`${BASE}/playbacks/${encodeURIComponent(id)}/heartbeat`, {}, { headers: this.writeHeaders });
  }
  playbackDiagnostic(id: string): Observable<PlaybackDiagnostic> {
    return this.http.get<PlaybackDiagnostic>(`${BASE}/playbacks/${encodeURIComponent(id)}/diagnostic`);
  }
  playbackTracks(id: string): Observable<VodTracks> {
    return this.http.post<VodTracks>(`${BASE}/playbacks/${encodeURIComponent(id)}/tracks`, {}, { headers: this.writeHeaders });
  }
  searchExternalSubtitles(id: string, languages: string[]): Observable<ExternalSubtitleSearch> {
    return this.http.post<ExternalSubtitleSearch>(`${BASE}/playbacks/${encodeURIComponent(id)}/subtitles/search`, { languages }, { headers: this.writeHeaders });
  }
  downloadExternalSubtitle(id: string, candidateId: string): Observable<ExternalSubtitleDownload> {
    return this.http.post<ExternalSubtitleDownload>(`${BASE}/playbacks/${encodeURIComponent(id)}/subtitles/download`, { candidateId }, { headers: this.writeHeaders });
  }
  autoExternalSubtitles(id: string, languages?: string[]): Observable<ExternalSubtitleAuto> {
    return this.http.post<ExternalSubtitleAuto>(`${BASE}/playbacks/${encodeURIComponent(id)}/subtitles/auto`, languages?.length ? { languages } : {}, { headers: this.writeHeaders });
  }
  opensubtitlesStatus(): Observable<OpenSubtitlesStatus> { return this.http.get<OpenSubtitlesStatus>(`${BASE}/integrations/opensubtitles`); }
  connectOpenSubtitles(apiKey: string): Observable<OpenSubtitlesStatus> {
    return this.http.post<OpenSubtitlesStatus>(`${BASE}/integrations/opensubtitles`, { apiKey }, { headers: this.writeHeaders });
  }
  disconnectOpenSubtitles(): Observable<void> { return this.http.delete<void>(`${BASE}/integrations/opensubtitles`, { headers: this.writeHeaders }); }
  transcodePlayback(id: string, offsetSeconds: number, selection?: { trackRevision?: string; audioTrackId?: string; subtitleTrackId?: string; durationSeconds?: number }): Observable<TranscodePlayback> {
    return this.http.post<TranscodePlayback>(`${BASE}/playbacks/${encodeURIComponent(id)}/transcode`, { offsetSeconds, ...selection }, { headers: this.writeHeaders });
  }
  cancelTranscode(id: string): Observable<void> {
    return this.http.delete<void>(`${BASE}/playbacks/${encodeURIComponent(id)}/transcode`, { headers: this.writeHeaders });
  }
  closePlayback(id: string): Observable<void> {
    return this.http.delete<void>(`${BASE}/playbacks/${encodeURIComponent(id)}`, { headers: this.writeHeaders });
  }
  favorites(): Observable<{ favorites: Favorite[] }> { return this.http.get<{ favorites: Favorite[] }>(`${BASE}/favorites`); }
  addFavorite(contentKey: string, title: string, kind: PlaybackKind): Observable<Favorite> {
    return this.http.post<Favorite>(`${BASE}/favorites`, { contentKey, title, kind }, { headers: this.writeHeaders });
  }
  removeFavorite(id: string): Observable<void> { return this.http.delete<void>(`${BASE}/favorites/${encodeURIComponent(id)}`, { headers: this.writeHeaders }); }
  lists(): Observable<{ lists: UserList[] }> { return this.http.get<{ lists: UserList[] }>(`${BASE}/lists`); }
  createList(title: string, note: string): Observable<UserList> {
    return this.http.post<UserList>(`${BASE}/lists`, { title, note }, { headers: this.writeHeaders });
  }
  updateList(id: string, title: string, note: string): Observable<UserList> {
    return this.http.put<UserList>(`${BASE}/lists/${encodeURIComponent(id)}`, { title, note }, { headers: this.writeHeaders });
  }
  deleteList(id: string): Observable<void> { return this.http.delete<void>(`${BASE}/lists/${encodeURIComponent(id)}`, { headers: this.writeHeaders }); }
  addListItem(listId: string, contentKey: string, title: string, kind: ListKind): Observable<UserListItem> {
    return this.http.post<UserListItem>(`${BASE}/lists/${encodeURIComponent(listId)}/items`, { contentKey, title, kind }, { headers: this.writeHeaders });
  }
  removeListItem(listId: string, itemId: string): Observable<void> {
    return this.http.delete<void>(`${BASE}/lists/${encodeURIComponent(listId)}/items/${encodeURIComponent(itemId)}`, { headers: this.writeHeaders });
  }
  progress(): Observable<ProgressResponse> { return this.http.get<ProgressResponse>(`${BASE}/progress`); }
  saveProgress(contentKey: string, title: string, kind: PlaybackKind, positionSeconds: number, durationSeconds: number, playbackId?: string, sequence?: number): Observable<Progress> {
    return this.http.put<Progress>(`${BASE}/progress`, { contentKey, title, kind, positionSeconds, durationSeconds, ...(playbackId ? { playbackId } : {}), ...(sequence !== undefined ? { sequence } : {}) }, { headers: this.writeHeaders });
  }
  setLibraryItemState(contentKey: string, action: LibraryItemAction, confirmHistoryRemoval = false): Observable<LibraryItemState> {
    return this.http.put<LibraryItemState>(`${BASE}/library/items/${encodeURIComponent(contentKey)}/state`, { action, ...(confirmHistoryRemoval ? { confirmHistoryRemoval: true } : {}) }, { headers: this.writeHeaders });
  }
  setLibraryItemsState(contentKeys: string[], action: 'watched' = 'watched'): Observable<LibraryBulkStateResponse> {
    return this.http.put<LibraryBulkStateResponse>(`${BASE}/library/items/bulk-state`, { action, contentKeys }, { headers: this.writeHeaders });
  }
  libraryItemState(contentKey: string): Observable<LibraryItemState> {
    return this.http.get<LibraryItemState>(`${BASE}/library/items/${encodeURIComponent(contentKey)}/state`);
  }
  libraryWatched(kind: 'movie' | 'episode' | 'series' = 'movie'): Observable<{ kind: 'movie' | 'episode' | 'series'; contentKeys: string[] }> {
    return this.http.get<{ kind: 'movie' | 'episode' | 'series'; contentKeys: string[] }>(`${BASE}/library/watched`, { params: { kind } });
  }
  saveNextUp(previousContentKey: string, episode: Episode): Observable<{ contentKey: string }> {
    if (!episode.contentKey) return new Observable(subscriber => { subscriber.error(new Error('NEXT_UP_CONTENT_KEY_REQUIRED')); });
    return this.http.put<{ contentKey: string }>(`${BASE}/library/items/${encodeURIComponent(previousContentKey)}/next-up`, {
      contentKey: episode.contentKey, title: episode.title, season: episode.season, episode: episode.episode,
    }, { headers: this.writeHeaders });
  }
  seriesFollows(): Observable<{ follows: SeriesFollow[] }> { return this.http.get<{ follows: SeriesFollow[] }>(`${BASE}/series-follows`); }
  followSeries(sourceId: string, seriesId: string): Observable<SeriesFollow> {
    return this.http.post<SeriesFollow>(`${BASE}/series-follows`, { sourceId, seriesId }, { headers: this.writeHeaders });
  }
  unfollowSeries(id: string): Observable<void> {
    return this.http.delete<void>(`${BASE}/series-follows/${encodeURIComponent(id)}`, { headers: this.writeHeaders });
  }
  seriesContinuation(sourceId: string, seriesId: string, afterEpisodeId?: string): Observable<SeriesContinuation> {
    const params = afterEpisodeId ? { afterEpisodeId } : undefined;
    return this.http.get<SeriesContinuation>(`${BASE}/sources/${encodeURIComponent(sourceId)}/series/${encodeURIComponent(seriesId)}/continuation`, { params });
  }
  traktStatus(refresh = false): Observable<TraktStatus> { return this.http.get<TraktStatus>(`${BASE}/integrations/trakt`, { params: refresh ? { refresh: 'true' } : {} }); }
  startTraktDeviceAuthorization(): Observable<TraktDeviceAuthorization> {
    return this.http.post<TraktDeviceAuthorization>(`${BASE}/integrations/trakt/device`, {}, { headers: this.writeHeaders });
  }
  cancelTraktDeviceAuthorization(): Observable<void> {
    return this.http.delete<void>(`${BASE}/integrations/trakt/device`, { headers: this.writeHeaders });
  }
  pollTraktDeviceAuthorization(now = false): Observable<TraktDevicePoll> {
    return this.http.post<TraktDevicePoll>(`${BASE}/integrations/trakt/device/poll`, {}, { headers: this.writeHeaders, params: now ? { now: 'true' } : {} });
  }
  disconnectTrakt(): Observable<void> { return this.http.delete<void>(`${BASE}/integrations/trakt`, { headers: this.writeHeaders }); }
  scrobble(playbackId: string, event: 'start'|'pause'|'stop', positionSeconds: number, durationSeconds: number, sequence?: number): Observable<{ syncStatus?: 'sent'|'skipped'|'pending'|'failed'|'stale' } | null> {
    return this.http.post<{ syncStatus?: 'sent'|'skipped'|'pending'|'failed'|'stale' } | null>(`${BASE}/playbacks/${encodeURIComponent(playbackId)}/scrobble`, { event, positionSeconds, durationSeconds, ...(sequence !== undefined ? { sequence } : {}) }, { headers: this.writeHeaders });
  }
}
