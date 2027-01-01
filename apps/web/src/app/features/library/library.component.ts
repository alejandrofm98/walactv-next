import { Component, DestroyRef, ElementRef, HostListener, Injector, OnInit, ViewChild, afterNextRender, computed, effect, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, NavigationEnd, Router, RouterLink, UrlTree } from '@angular/router';
import { EMPTY, Observable, Subscription, catchError, concat, expand, filter, firstValueFrom, forkJoin, map, of, retry, switchMap, takeWhile, throwError, timer, toArray } from 'rxjs';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ApiService } from '../../core/api.service';
import { apiErrorMessage } from '../../core/api-error';
import { AuthService } from '../../core/auth.service';
import { CatalogNavigationContext, CatalogViewStateService } from '../../core/catalog-view-state.service';
import { ContentRoutes } from '../../core/content-routes';
import { LocalStorageService } from '../../core/local-storage.service';
import { TraktDeviceAuthService } from '../../core/trakt-device-auth.service';
import { PlaybackPreferencesService } from '../../core/playback-preferences.service';
import { LibraryHomeComponent } from './library-home.component';
import { LibraryFavoritesComponent } from './library-favorites.component';
import { LibrarySettingsComponent } from './library-settings.component';
import { LibraryCatalogComponent } from './library-catalog.component';
import { LibraryEventsComponent } from './library-events.component';
import { LibraryDetailComponent } from './library-detail.component';
import { LibrarySearchComponent } from './library-search.component';
import { LibraryCategoriesComponent } from './library-categories.component';
import { LibraryHomeLanguagesComponent } from './library-home-languages.component';
import { LibraryNotificationsComponent } from './library-notifications.component';
import { displayMediaTitle, inferMediaQuality } from '../../core/media-info';
import { AccountLanguageOption, AccountSession, AdminUser, AppNotification, CatalogCardStatus, CatalogItem, CatalogKind, CatalogLanguage, CatalogPage, CatalogStatus, Category, ContentFeedback, DiscoveryPage, Episode, Favorite, HomeRowPreference, LibraryItemAction, LibraryItemState, LibrarySection, ListKind, LiveGuide, LiveGuideProgram, MetadataEpisode, MetadataResponse, OpenSubtitlesStatus, PlaybackKind, Progress, ProgressResponse, Reminder, RuntimeVersion, SeriesContinuation, SeriesFollow, Source, SpanishMetadata, TraktStatus, UserList, UserListItem } from '../../models';
import { WATCHED_PROGRESS_PERCENT } from '../../core/progress';
import { PendingTask } from '../../core/pending-task';
import { GuideBatch } from './guide-batch';

const SECTIONS: { id: LibrarySection; label: string; shortLabel?: string; glyph: string; group: string }[] = [
  { id: 'home', label: 'Inicio', glyph: 'home', group: 'Explorar' },
  { id: 'live', label: 'En directo', shortLabel: 'Directo', glyph: 'live', group: 'Explorar' },
  { id: 'events', label: 'Eventos', glyph: 'calendar', group: 'Explorar' },
  { id: 'movie', label: 'Películas', glyph: 'movie', group: 'Explorar' },
  { id: 'series', label: 'Series', glyph: 'series', group: 'Explorar' },
  { id: 'favorites', label: 'Mi lista', glyph: 'heart', group: 'Explorar' },
  { id: 'settings', label: 'Ajustes', glyph: 'settings', group: 'Cuenta' },
];

interface HomeRecommendationRow { id: string; kicker: string; title: string; items: CatalogItem[]; }
interface VersionPreference { language: string; resolution: string | null; }
interface PreviousTraktStatus { status: TraktStatus; checkedAt: string; }
interface PendingLibraryAction { contentKey: string; title: string; action: 'unwatched' | 'restart'; }
type StartSection = 'home' | 'live' | 'movie' | 'series';
type CatalogSort = 'default' | 'az' | 'za';
const MAX_RESTORED_CATALOG_PAGES = 20;

const HOME_GENRE_NAMES: Record<string, string> = {
  'action': 'Acción', 'adventure': 'Aventura', 'animation': 'Animación', 'comedy': 'Comedia',
  'crime': 'Crimen', 'documentary': 'Documental', 'drama': 'Drama', 'family': 'Familia',
  'fantasy': 'Fantasía', 'history': 'Historia', 'horror': 'Terror', 'music': 'Música',
  'mystery': 'Misterio', 'romance': 'Romance', 'science fiction': 'Ciencia ficción',
  'sci-fi & fantasy': 'Ciencia ficción y fantasía', 'action & adventure': 'Acción y aventura',
  'tv movie': 'Película de TV', 'thriller': 'Suspense', 'war': 'Bélica', 'war & politics': 'Bélica y política',
  'western': 'Western', 'reality': 'Reality show', 'talk': 'Talk show',
};

const HOME_COPY: Record<string, Record<string, string>> = {
  'es-ES': {
    catalog: 'Mi catálogo', home: 'Inicio', exploreCatalog: 'Descubrir catálogo', movies: 'Películas', series: 'Series',
    progressUnavailable: 'No se pudo sincronizar el progreso de Trakt.', retryProgress: 'Reintentar progreso', availableInIptv: 'Disponible en tu IPTV',
    movie: 'Película', seriesSingular: 'Serie',
    viewOptions: 'Ver ficha', explore: 'Descubrir', moviesLower: 'películas', seriesLower: 'series', traktProgress: 'Progreso de Trakt',
    resumePlayback: 'Progreso', continueWatching: 'Seguir viendo', nextEpisode: 'Siguiente episodio', search: 'Buscar', inCatalogToContinue: 'en el catálogo para continuar',
    searchInCatalog: 'Buscar en el catálogo', continueExact: 'Continuar reproducción', chooseVersion: 'Buscar y elegir versión', openingProgress: 'Abriendo…', viewDetails: 'Ver detalles', loadingRecommendations: 'Cargando recomendaciones', updatingRecommendations: 'Actualizando recomendaciones…',
    viewingActions: 'Acciones', markWatched: 'Marcar visto', markUnwatched: 'Marcar como no visto', hideContinue: 'Quitar de Seguir viendo', restartPlayback: 'Empezar desde cero', loadingLibraryState: 'Cargando estado…', retryLibraryState: 'Reintentar', refreshTraktState: 'Actualizar Trakt', stateWatched: 'Visto', stateUnwatched: 'No visto', stateHidden: 'Oculto de Seguir viendo', stateVisible: 'Visible en Seguir viendo', localOnly: 'Solo local; Trakt no está actualizado.', noActions: 'Sin acciones de visionado guardadas.', syncPending: 'Pendiente de envío a Trakt.', syncComplete: 'Sincronizado con Trakt.', syncFailed: 'Falló Trakt; guardado local.',
    someRecommendationsFailed: 'No se cargaron algunas recomendaciones.', updating: 'Actualizando…', retry: 'Reintentar', viewCatalog: 'Ver mi catálogo',
    scrollForMore: 'desplázate horizontalmente para ver más títulos', recommendationsUnavailable: 'No se pudieron cargar las recomendaciones',
    titleInformation: 'Información del título', carousel: 'carrusel', timeOf: 'de', seen: 'visto',
    noRecommendations: 'Sin recomendaciones', noMoreRecommendations: 'Sin más recomendaciones', tryAgain: 'Reintentar',
    cinemetaAvailable: 'En tu IPTV', providerCategory: 'Categoría del proveedor', yearReleases: 'Estrenos del año',
    popularMovies: 'Películas populares', popularSeries: 'Series populares', trending: 'Tendencias',
    spanishSpain: 'Español (España)', latinSpanish: 'Español latino', english: 'Inglés',
  },
  'es-MX': {
    catalog: 'Mi catálogo', home: 'Inicio', exploreCatalog: 'Descubrir catálogo', movies: 'Películas', series: 'Series',
    progressUnavailable: 'No se pudo sincronizar el progreso de Trakt.', retryProgress: 'Reintentar progreso', availableInIptv: 'Disponible en tu IPTV',
    movie: 'Película', seriesSingular: 'Serie',
    viewOptions: 'Ver ficha', explore: 'Descubrir', moviesLower: 'películas', seriesLower: 'series', traktProgress: 'Progreso de Trakt',
    resumePlayback: 'Progreso', continueWatching: 'Continuar viendo', nextEpisode: 'Siguiente episodio', search: 'Buscar', inCatalogToContinue: 'en el catálogo para continuar',
    searchInCatalog: 'Buscar en el catálogo', continueExact: 'Continuar reproducción', chooseVersion: 'Buscar y elegir versión', openingProgress: 'Abriendo…', viewDetails: 'Ver detalles', loadingRecommendations: 'Actualizando recomendaciones…',
    viewingActions: 'Acciones', markWatched: 'Marcar visto', markUnwatched: 'Marcar como no visto', hideContinue: 'Quitar de Continuar viendo', restartPlayback: 'Empezar desde cero', loadingLibraryState: 'Cargando estado…', retryLibraryState: 'Reintentar', refreshTraktState: 'Actualizar Trakt', stateWatched: 'Visto', stateUnwatched: 'No visto', stateHidden: 'Oculto de Continuar viendo', stateVisible: 'Visible en Continuar viendo', localOnly: 'Solo local; Trakt no está actualizado.', noActions: 'Sin acciones de visionado guardadas.', syncPending: 'Pendiente de envío a Trakt.', syncComplete: 'Sincronizado con Trakt.', syncFailed: 'Falló Trakt; guardado local.',
    someRecommendationsFailed: 'No se cargaron algunas recomendaciones.', updating: 'Actualizando…', retry: 'Reintentar', viewCatalog: 'Ver mi catálogo',
    scrollForMore: 'desplázate horizontalmente para ver más títulos', recommendationsUnavailable: 'No se pudieron cargar las recomendaciones',
    titleInformation: 'Información del título', carousel: 'carrusel', timeOf: 'de', seen: 'visto',
    noRecommendations: 'Sin recomendaciones', noMoreRecommendations: 'Sin más recomendaciones', tryAgain: 'Reintentar',
    cinemetaAvailable: 'En tu IPTV', providerCategory: 'Categoría del proveedor', yearReleases: 'Estrenos del año',
    popularMovies: 'Películas populares', popularSeries: 'Series populares', trending: 'Tendencias',
    spanishSpain: 'Español de España', latinSpanish: 'Español latino', english: 'Inglés',
  },
  'en-US': {
    catalog: 'My catalog', home: 'Home', exploreCatalog: 'Discover catalog', movies: 'Movies', series: 'Series',
    progressUnavailable: 'Could not sync Trakt progress.', retryProgress: 'Retry progress', availableInIptv: 'Available on your IPTV',
    movie: 'Movie', seriesSingular: 'Series',
    viewOptions: 'View details', explore: 'Discover', moviesLower: 'movies', seriesLower: 'series', traktProgress: 'Trakt progress',
    resumePlayback: 'Progress', continueWatching: 'Continue watching', nextEpisode: 'Next episode', search: 'Search', inCatalogToContinue: 'in the catalog to continue',
    searchInCatalog: 'Find in catalog', continueExact: 'Continue playback', chooseVersion: 'Find and choose a version', openingProgress: 'Opening…', viewDetails: 'View details', loadingRecommendations: 'Loading recommendations', updatingRecommendations: 'Updating recommendations…',
    viewingActions: 'Actions', markWatched: 'Mark watched', markUnwatched: 'Mark as unwatched', hideContinue: 'Remove from Continue watching', restartPlayback: 'Start over', loadingLibraryState: 'Loading state…', retryLibraryState: 'Retry', refreshTraktState: 'Refresh Trakt', stateWatched: 'Watched', stateUnwatched: 'Not watched', stateHidden: 'Hidden from Continue watching', stateVisible: 'Visible in Continue watching', localOnly: 'Local only; Trakt is not up to date.', noActions: 'No viewing actions saved yet.', syncPending: 'Waiting to sync with Trakt.', syncComplete: 'Synced with Trakt.', syncFailed: 'Trakt sync failed; saved locally.',
    someRecommendationsFailed: 'Some recommendations failed to load.', updating: 'Updating…', retry: 'Retry', viewCatalog: 'View my catalog',
    scrollForMore: 'scroll horizontally to see more titles', recommendationsUnavailable: 'Recommendations could not be loaded',
    titleInformation: 'Title information', carousel: 'carousel', timeOf: 'of', seen: 'watched',
    noRecommendations: 'No recommendations', noMoreRecommendations: 'No more recommendations', tryAgain: 'Retry',
    cinemetaAvailable: 'On your IPTV', providerCategory: 'Provider category', yearReleases: 'New this year',
    popularMovies: 'Popular movies', popularSeries: 'Popular series', trending: 'Trending',
    spanishSpain: 'Spanish (Spain)', latinSpanish: 'Latin American Spanish', english: 'English',
  },
};

@Component({
  selector: 'wtv-library',
  standalone: true,
  imports: [FormsModule, RouterLink, LibraryHomeComponent, LibraryFavoritesComponent, LibrarySettingsComponent, LibraryCatalogComponent, LibraryEventsComponent, LibraryDetailComponent, LibrarySearchComponent, LibraryCategoriesComponent, LibraryHomeLanguagesComponent, LibraryNotificationsComponent],
  templateUrl: './library.component.html',
  styleUrl: './library.component.css',
})
export class LibraryComponent implements OnInit {
  readonly self = this;
  @ViewChild('mainContent') private mainContent?: ElementRef<HTMLElement>;
  @ViewChild('deleteDialog') private deleteDialog?: ElementRef<HTMLElement>;
  @ViewChild('cancelDelete') private cancelDelete?: ElementRef<HTMLButtonElement>;
  @ViewChild('libraryConfirmDialog') private libraryConfirmDialog?: ElementRef<HTMLElement>;
  @ViewChild('cancelLibraryActionButton') private cancelLibraryActionButton?: ElementRef<HTMLButtonElement>;
  readonly auth = inject(AuthService);
  private readonly api = inject(ApiService);
  private readonly router = inject(Router);
  readonly route = inject(ActivatedRoute);
  readonly contentRoutes = inject(ContentRoutes);
  private readonly injector = inject(Injector);
  private readonly storage = inject(LocalStorageService);
  readonly playbackPrefs = inject(PlaybackPreferencesService);
  readonly viewState = inject(CatalogViewStateService);
  private readonly destroyRef = inject(DestroyRef);
  readonly sections = SECTIONS;
  readonly mobileSections = SECTIONS.filter(section => section.id !== 'settings');
  readonly searchShortcut = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/i.test(navigator.platform || '') ? '⌘K' : 'Ctrl K';
  readonly searchOpen = signal(false);
  readonly categoryBrowserOpen = signal(false);
  readonly liveLayout = signal<'grid' | 'list' | 'guide'>('grid');
  readonly startSection = signal<StartSection>('home');
  readonly catalogSort = signal<Record<CatalogKind, CatalogSort>>({ live: 'default', movie: 'default', series: 'default' });
  private initialRootPending = false;
  private readonly guideBatch = new GuideBatch(this.api,
    () => this.section() === 'live' && this.runtimeSupports('live-guide-batch') ? this.source()?.id : undefined,
    () => this.liveGuideGrouped());
  readonly liveGuides = this.guideBatch.guides;
  readonly liveGuidesLoading = this.guideBatch.loading;
  readonly liveGuideGrouped = this.viewState.liveGuideGrouped;
  readonly liveGuideCooldownUntil = this.guideBatch.cooldownUntil;
  readonly liveClock = signal(Date.now());
  readonly homeLanguagePickerOpen = signal(false);
  readonly homeLanguages = signal<CatalogLanguage[]>([]);
  readonly homeLanguagesLoading = signal(false);
  readonly homeLanguagesError = signal('');
  readonly homeLanguageSelection = signal<string[]>([]);
  private homeLanguageTrigger: HTMLElement | null = null;
  private homeLanguagesLoadedSourceId = '';
  private static readonly liveGuideClientTtlMs = 180_000;
  private readonly liveGuideFetchedAt = this.guideBatch.fetchedAt;
  private searchTriggerElement: HTMLElement | null = null;
  private categoryBrowserTrigger: HTMLElement | null = null;
  private readonly liveGuidePending = this.guideBatch.pending;
  private readonly liveGuideInFlight = this.guideBatch.inFlight;
  private readonly liveGuideFailedAt = this.guideBatch.failedAt;
  readonly groups = computed(() => {
    const primarySections = SECTIONS;
    return [...new Set(primarySections.map(section => section.group))].map(name => ({ name, items: primarySections.filter(section => section.group === name) }));
  });
  readonly section = this.viewState.section;
  readonly accountLanguage = signal('es-ES');
  readonly languageDraft = signal('es-ES');
  readonly accountLanguages = signal<AccountLanguageOption[]>([
    { code: 'es-ES', name: 'Español (España)', catalogLanguage: 'es-es' },
    { code: 'es-MX', name: 'Español latino', catalogLanguage: 'es-419' },
    { code: 'en-US', name: 'English', catalogLanguage: 'en' },
  ]);
  readonly languageLoading = signal(true);
  readonly languageSaving = signal(false);
  readonly languageError = signal('');
  readonly languageNotice = signal('');
  readonly discoveryGenres = [
    { id: 'Action', label: 'Acción' }, { id: 'Adventure', label: 'Aventura' }, { id: 'Animation', label: 'Animación' }, { id: 'Biography', label: 'Biografía' },
    { id: 'Comedy', label: 'Comedia' }, { id: 'Crime', label: 'Crimen' }, { id: 'Documentary', label: 'Documental' },
    { id: 'Drama', label: 'Drama' }, { id: 'Family', label: 'Familiar' }, { id: 'Fantasy', label: 'Fantasía' },
    { id: 'History', label: 'Historia' }, { id: 'Horror', label: 'Terror' }, { id: 'Sport', label: 'Deportes' },
    { id: 'Mystery', label: 'Misterio' }, { id: 'Romance', label: 'Romance' }, { id: 'Sci-Fi', label: 'Ciencia ficción' },
    { id: 'Thriller', label: 'Suspense' }, { id: 'War', label: 'Bélica' }, { id: 'Western', label: 'Western' },
    { id: 'Reality-TV', label: 'Reality' }, { id: 'Talk-Show', label: 'Debate' }, { id: 'Game-Show', label: 'Concursos' },
  ];
  discoveryGenresForSection(): typeof this.discoveryGenres {
    const supported = ['Action', 'Adventure', 'Animation', 'Comedy', 'Crime', 'Documentary', 'Drama', 'Family', 'Fantasy', 'History', 'Horror', 'Mystery', 'Romance', 'Sci-Fi', 'Thriller', 'War', 'Western'];
    return this.discoveryGenres.filter(genre => supported.includes(genre.id) || (this.section() === 'series' && ['Reality-TV', 'Talk-Show'].includes(genre.id)));
  }
  readonly sectionLabel = computed(() => SECTIONS.find(s => s.id === this.section())?.label || 'Inicio');
  readonly source = signal<Source | null>(null);
  readonly sources = signal<Source[]>([]);
  readonly sourcesLoading = signal(false);
  readonly sourcesFailed = signal(false);
  readonly sourcesLoaded = signal(false);
  readonly contentUrls = signal<Record<string, string>>({});
  providerSourceType: 'xtream' | 'm3u' = 'xtream';
  providerServerUrl = '';
  providerUsername = '';
  providerPassword = '';
  providerPlaylistUrl = '';
  providerMaxConnections = 1;
  readonly sourceMaxConnectionsBusy = signal(false);
  readonly sourceMaxConnectionsError = signal('');
  readonly sourceMaxConnectionsNotice = signal('');
  readonly busy = signal(false);
  readonly loadingMore = signal(false);
  readonly loadMoreError = signal('');
  readonly error = signal('');
  readonly notice = signal('');
  readonly runtimeCapabilities = signal<string[]>([]);
  readonly runtimeCompatibilityError = signal('');
  readonly runtimeVersionChecked = signal(false);
  readonly catalogNavigationNotice = signal('');
  readonly catalogRecoveryAvailable = signal(false);
  readonly confirmDeleteSource = signal(false);
  readonly categories = this.viewState.categories;
  readonly categoryId = this.viewState.categoryId;
  readonly languages = this.viewState.languages;
  readonly liveView = signal<'all' | 'favorites' | 'recent'>('all');
  readonly liveIncludeHidden = signal(false);
  readonly liveSavedVisibleCount = this.viewState.liveSavedVisibleCount;
  readonly categoriesLoading = signal(false);
  readonly languageId = this.viewState.languageId;
  readonly catalogStatus = signal<CatalogStatus | null>(null);
  readonly catalogStatusLabel = computed(() => {
    const status = this.catalogStatus();
    if (!status || status.status === 'empty') return 'Sin sincronizar';
    if (status.status === 'syncing') return 'Actualizando catálogo';
    if (status.status === 'error') return 'No se pudo actualizar';
    return 'Catálogo guardado';
  });
  readonly catalogStatusDetail = computed(() => {
    const status = this.catalogStatus();
    if (!status) return '';
    if (status.status === 'empty') return 'Sin sincronizar.';
    const count = `${this.statusCount(status).toLocaleString('es-ES')} entradas`;
    const last = status.lastSucceededAt || status.updatedAt;
    const lastLabel = last ? `Última: ${this.formatCatalogDate(last)}` : '';
    if (status.status === 'syncing') return [count, lastLabel, 'Actualizando ahora…'].filter(Boolean).join(' · ');
    if (status.status === 'error') return ['Se conserva la última copia.', lastLabel].filter(Boolean).join(' · ');
    return '';
  });
  readonly catalogSyncStatusLabel = computed(() => {
    const status = this.catalogStatus();
    if (!status) return '';
    if (status.status === 'syncing') return 'Actualizando catálogo…';
    if (status.status === 'error') return 'No se pudo actualizar';
    return '';
  });
  readonly catalogUpdatedLabel = computed(() => {
    const status = this.catalogStatus();
    if (!status) return '';
    if (status.status === 'empty') return 'Sin sincronizar';
    const last = status.lastSucceededAt || status.updatedAt;
    return last ? this.formatCatalogDate(last) : 'Sin sincronización correcta';
  });
  readonly catalogNextSyncLabel = computed(() => {
    const status = this.catalogStatus();
    if (!status || status.status === 'empty' || status.status === 'syncing' || !status.nextSyncAt) return '';
    return this.formatCatalogDate(status.nextSyncAt);
  });
  readonly items = this.viewState.items;
  readonly liveGuideSelection = signal<{ sourceId: string; channelId: string } | null>(null);
  readonly liveGuideData = signal<LiveGuide | null>(null);
  readonly liveGuideLoading = signal(false);
  readonly liveGuideError = signal('');
  readonly homeRecommendations = signal<HomeRecommendationRow[]>([]);
  readonly homeWatchedMovieKeys = computed<Set<string>>(() => {
    const keys = new Set(this.watchedMovieKeys());
    for (const entry of this.progress()) {
      if (entry.kind !== 'movie' || entry.nextUp || !entry.contentKey) continue;
      if (this.watchedFromLibraryAndProgress(this.libraryStateFor(entry.contentKey), entry)) keys.add(entry.contentKey);
      else keys.delete(entry.contentKey);
    }
    return keys;
  });
  readonly homeVisibleRecommendations = computed<HomeRecommendationRow[]>(() => {
    const watched = this.homeWatchedMovieKeys();
    if (!watched.size) return this.homeRecommendations();
    return this.homeRecommendations()
      .map(row => ({
        ...row,
        items: row.items.filter(item => !(item.kind === 'movie' && item.contentKey && watched.has(item.contentKey))),
      }))
      .filter(row => row.items.length > 0);
  });
  readonly homeFeaturedPool = computed<CatalogItem[]>(() => {
    const rows = this.homeVisibleRecommendations();
    const pool: CatalogItem[] = [];
    if (!rows.length) return pool;
    const seen = new Set<string>();
    const rowLimit = Math.min(rows.length, 6);
    for (let rank = 0; rank < 12 && pool.length < 8; rank++) {
      for (let rowIndex = 0; rowIndex < rowLimit && pool.length < 8; rowIndex++) {
        const item = rows[rowIndex].items[rank];
        if (!item) continue;
        const key = item.kind + ':' + item.id;
        if (seen.has(key)) continue;
        seen.add(key);
        pool.push(item);
      }
    }
    return pool;
  });
  readonly homeFeaturedIndex = signal(0);
  readonly homeFeatured = computed(() => {
    const pool = this.homeFeaturedPool();
    if (!pool.length) return null;
    return pool[this.homeFeaturedActiveIndex()] || pool[0];
  });
  readonly homeFeaturedItems = computed<CatalogItem[]>(() => {
    const featured = this.homeFeatured();
    return featured ? [featured] : [];
  });
  readonly homeLoading = signal(false);
  readonly homeFeaturedMetadata = signal<SpanishMetadata | null>(null);
  readonly homeFeaturedBackdropFailed = signal(false);
  readonly homeLoadError = signal('');
  readonly homeLoadWarning = signal('');
  readonly total = this.viewState.total;
  readonly page = this.viewState.page;
  readonly pageSize = 40;
  readonly pageCount = computed(() => Math.max(1, Math.ceil(this.total() / this.pageSize)));
  readonly search = this.viewState.search;
  readonly searchDraft = signal('');
  readonly catalogResultLabel = computed(() => {
    if (this.busy()) return 'Cargando…';
    if (this.error()) return 'No disponible';
    const pageCount = this.items().length;
    if (this.viewState.discoveryMode()) return `${pageCount.toLocaleString('es-ES')} ${pageCount === 1 ? 'título' : 'títulos'}`;
    if (this.total() < 0) return `${pageCount.toLocaleString('es-ES')} ${pageCount === 1 ? 'entrada' : 'entradas'}`;
    const count = this.total(), noun = this.section() === 'live' ? (count === 1 ? 'canal' : 'canales') : (count === 1 ? 'título' : 'títulos');
    return `${count.toLocaleString('es-ES')} ${noun}`;
  });
  readonly otherContent = this.viewState.otherContent;
  readonly otherHasMore = this.viewState.otherHasMore;
  readonly favorites = signal<Favorite[]>([]);
  readonly favoritesLoading = signal(false);
  readonly favoritesError = signal('');
  readonly favoriteActionError = signal('');
  readonly favoriteOpening = signal('');
  readonly favoriteBusyKeys = signal<Record<string, boolean>>({});
  readonly lists = signal<UserList[]>([]);
  readonly listsLoading = signal(false);
  readonly listsLoaded = signal(false);
  readonly listsError = signal('');
  readonly listActionError = signal('');
  readonly listActionNotice = signal('');
  readonly listBusy = signal(false);
  readonly homeRowPrefs = signal<HomeRowPreference[]>([]);
  readonly contentFeedback = signal<Record<string, ContentFeedback>>({});
  readonly contentFeedbackError = signal('');
  readonly notifications = signal<AppNotification[]>([]);
  readonly notificationsOpen = signal(false);
  readonly notificationsLoading = signal(false);
  readonly notificationsError = signal('');
  readonly reminders = signal<Reminder[]>([]);
  readonly notificationBusy = signal('');
  readonly unreadNotifications = computed(() => this.notifications().filter(item => !item.read).length);
  readonly seriesFollows = signal<SeriesFollow[]>([]);
  readonly seriesFollowsLoading = signal(false);
  readonly seriesFollowsLoaded = signal(false);
  readonly seriesFollowsError = signal('');
  readonly seriesFollowBusyKeys = signal<Record<string, boolean>>({});
  readonly seriesFollowActionErrors = signal<Record<string, string>>({});
  readonly seriesWatchBusyKeys = signal<Record<string, boolean>>({});
  readonly seriesWatchErrors = signal<Record<string, string>>({});
  readonly seriesOpeningKeys = signal<Record<string, boolean>>({});
  readonly seriesContinuations = signal<Record<string, SeriesContinuation>>({});
  readonly seriesContinuationLoadingKeys = signal<Record<string, boolean>>({});
  readonly seriesContinuationErrors = signal<Record<string, string>>({});
  readonly progress = signal<Progress[]>([]);
  readonly pendingHide = signal<Progress | null>(null);
  private readonly hideTask = new PendingTask();
  readonly savingHide = signal('');
  readonly continueWatchingProgress = computed(() => {
    const excluded = this.pendingHide()?.contentKey || this.savingHide();
    const active = this.progress().filter(entry => (!excluded || entry.contentKey !== excluded)
      && (entry.nextUp === true || this.progressPercent(entry) < WATCHED_PROGRESS_PERCENT));
    return this.oneContinueCardPerSeries(active);
  });
  private readonly catalogMovieProgressEntries = computed<Record<string, Progress>>(() => {
    const excluded = this.pendingHide()?.contentKey || this.savingHide();
    const entries: Record<string, Progress> = {};
    for (const entry of this.progress()) {
      if (entry.kind !== 'movie' || entry.hidden || entry.nextUp || !entry.contentKey) continue;
      if (excluded && entry.contentKey === excluded) continue;
      const percent = this.progressPercent(entry);
      if (!(percent > 0 && percent < WATCHED_PROGRESS_PERCENT)) continue;
      const current = entries[entry.contentKey];
      if (!current || this.compareCatalogProgress(entry, current) > 0) entries[entry.contentKey] = entry;
    }
    return entries;
  });
  private readonly catalogSeriesProgressEntries = computed<Record<string, Progress>>(() => {
    const source = this.source();
    const excluded = this.pendingHide()?.contentKey || this.savingHide();
    const entries: Record<string, Progress> = {};
    if (!source) return entries;
    for (const entry of this.progress()) {
      if (entry.kind !== 'episode' || entry.hidden) continue;
      if (excluded && entry.contentKey === excluded) continue;
      const destination = entry.destination;
      if (!destination || destination.sourceId !== source.id || !destination.seriesId) continue;
      const percent = this.progressPercent(entry);
      if (!entry.nextUp && !(percent > 0 && percent < WATCHED_PROGRESS_PERCENT)) continue;
      const current = entries[destination.seriesId];
      if (!current || this.compareCatalogProgress(entry, current) > 0) entries[destination.seriesId] = entry;
    }
    return entries;
  });
  private compareCatalogProgress(left: Progress, right: Progress): number {
    if (!!left.nextUp !== !!right.nextUp) return left.nextUp ? -1 : 1;
    const leftAt = left.updatedAt || '', rightAt = right.updatedAt || '';
    if (leftAt !== rightAt) return leftAt > rightAt ? 1 : -1;
    return this.progressPercent(left) - this.progressPercent(right);
  }
  private oneContinueCardPerSeries(entries: Progress[]): Progress[] {
    if (entries.length < 2) return entries;
    const parent = entries.map((_, index) => index);
    const find = (index: number): number => {
      let current = index;
      while (parent[current] !== current) {
        parent[current] = parent[parent[current]];
        current = parent[current];
      }
      return current;
    };
    const union = (left: number, right: number): void => {
      const a = find(left), b = find(right);
      if (a !== b) parent[Math.max(a, b)] = Math.min(a, b);
    };
    const owners = new Map<string, number>();
    entries.forEach((entry, index) => {
      if (entry.kind !== 'episode') return;
      for (const key of this.progressSeriesKeys(entry)) {
        const owner = owners.get(key);
        if (owner === undefined) owners.set(key, index);
        else union(owner, index);
      }
    });
    const winners = new Map<number, { entry: Progress; index: number }>();
    entries.forEach((entry, index) => {
      if (entry.kind !== 'episode') return;
      const root = find(index);
      const current = winners.get(root);
      if (!current || this.compareContinueWatching(entry, index, current.entry, current.index) > 0) {
        winners.set(root, { entry, index });
      }
    });
    return entries.filter((entry, index) => entry.kind !== 'episode' || winners.get(find(index))?.index === index);
  }

  private progressSeriesKeys(entry: Progress): string[] {
    const keys = new Set<string>();
    for (const raw of entry.identityKeys || []) {
      const work = raw.trim().toLowerCase().replace(/:s\d{1,3}e\d{1,4}$/i, '');
      if (/^(?:imdb:tt\d+|tmdb:\d+)$/.test(work)) keys.add(`id:${work}`);
    }
    const progressId = (entry.progressId || '').trim().toLowerCase();
    const idMatch = /^(?:episode:)?((?:imdb:tt\d+|tmdb:\d+))(?::s\d{1,3}e\d{1,4})?$/.exec(progressId);
    if (idMatch) keys.add(`id:${idMatch[1]}`);
    const destination = entry.destination;
    if (destination?.seriesId) keys.add(`series:${destination.sourceId || ''}:${destination.seriesId}`);
    const seriesTitle = this.progressSeriesTitle(entry);
    if (seriesTitle) keys.add(`title:${seriesTitle}`);
    if (!keys.size) keys.add(`entry:${this.progressKey(entry)}`);
    return [...keys];
  }

  private progressSeriesTitle(entry: Progress): string {
    let value = (entry.catalogTitle || entry.title || '').trim();
    if (!value) return '';
    value = value.replace(/\s*[·\-–—:|]\s*[TS]\s*\d{1,3}\s*[.\- ]?\s*E\s*\d{1,4}.*$/i, '').trim();
    value = value.replace(/^(?:[A-Za-z]{2,3}(?:[/\-][A-Za-z]{2,3})?)\s*[-–—]\s*/, '').trim();
    value = value.replace(/\s*\(\d{4}\)\s*$/, '').trim();
    return value.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, ' ').trim();
  }

  private progressEpisodeCoordinates(entry: Progress): { season: number; episode: number } | null {
    const destination = entry.destination;
    if (Number.isInteger(destination?.season) && Number.isInteger(destination?.episode)) {
      return { season: destination!.season!, episode: destination!.episode! };
    }
    for (const raw of [entry.progressId || '', ...(entry.identityKeys || [])]) {
      const match = /:s(\d{1,3})e(\d{1,4})$/i.exec(raw.trim());
      if (match) return { season: Number(match[1]), episode: Number(match[2]) };
    }
    for (const raw of [entry.title || '', entry.catalogTitle || '']) {
      const marker = /\b[TS]\s*(\d{1,3})\s*[.\- ]?\s*E\s*(\d{1,4})\b/i.exec(raw);
      if (marker) return { season: Number(marker[1]), episode: Number(marker[2]) };
    }
    return null;
  }

  private compareContinueWatching(left: Progress, leftIndex: number, right: Progress, rightIndex: number): number {
    const leftTime = Date.parse(left.updatedAt || '');
    const rightTime = Date.parse(right.updatedAt || '');
    const leftStamp = Number.isFinite(leftTime) ? leftTime : Number.NEGATIVE_INFINITY;
    const rightStamp = Number.isFinite(rightTime) ? rightTime : Number.NEGATIVE_INFINITY;
    if (leftStamp !== rightStamp) return leftStamp > rightStamp ? 1 : -1;
    const leftCoords = this.progressEpisodeCoordinates(left);
    const rightCoords = this.progressEpisodeCoordinates(right);
    const leftSeason = leftCoords?.season ?? -1, rightSeason = rightCoords?.season ?? -1;
    if (leftSeason !== rightSeason) return leftSeason > rightSeason ? 1 : -1;
    const leftEpisode = leftCoords?.episode ?? -1, rightEpisode = rightCoords?.episode ?? -1;
    if (leftEpisode !== rightEpisode) return leftEpisode > rightEpisode ? 1 : -1;
    if (left.nextUp !== right.nextUp) return left.nextUp ? -1 : 1;
    return leftIndex < rightIndex ? 1 : leftIndex > rightIndex ? -1 : 0;
  }

  readonly featuredProgress = computed(() => {
    const item = this.homeFeatured();
    const sourceId = this.source()?.id;
    if (!item || !sourceId) return null;
    return this.continueWatchingProgress().find(entry => this.progressCanResumeExact(entry)
      && entry.destination?.sourceId === sourceId
      && (item.kind === 'movie' ? entry.kind === 'movie' && entry.destination.itemId === item.id
        : item.kind === 'series' && entry.kind === 'episode' && entry.destination.seriesId === item.id)) ?? null;
  });
  readonly progressOpening = signal('');
  readonly progressActionError = signal('');
  readonly libraryStates = signal<Record<string, LibraryItemState>>({});
  readonly libraryStateLoadingKeys = signal<Record<string, boolean>>({});
  readonly libraryStateErrors = signal<Record<string, string>>({});
  readonly libraryActionBusyKeys = signal<Record<string, boolean>>({});
  readonly libraryActionErrors = signal<Record<string, string>>({});
  readonly pendingLibraryAction = signal<PendingLibraryAction | null>(null);
  readonly detailBulkBusy = signal<'' | 'season' | 'previous'>('');
  readonly detailBulkError = signal('');
  readonly detailBulkNotice = signal('');
  readonly watchedMovieKeys = signal<Set<string>>(new Set());
  readonly watchedSeriesKeys = signal<Set<string>>(new Set());
  readonly progressPreference = signal<'trakt'|'local'|null>(null);
  readonly progressPreferenceDraft = signal<'trakt'|'local'|null>(null);
  readonly progressSourceSaving = signal(false);
  readonly progressSourceError = signal('');
  readonly progressSourceNotice = signal('');
  readonly progressIntegrationStatus = signal<'healthy'|'degraded'|'not_configured'|null>(null);
  readonly progressIntegrationErrorCode = signal('');
  readonly progressError = signal('');
  readonly progressLoading = signal(false);
  readonly traktStatus = signal<TraktStatus | null>(null);
  readonly traktStatusPrevious = signal<PreviousTraktStatus | null>(null);
  readonly traktStatusCheckedAt = signal<string | null>(null);
  readonly traktStatusLoading = signal(true);
  readonly traktStatusUnavailable = signal(false);
  private readonly traktDeviceAuth = inject(TraktDeviceAuthService);
  readonly traktDevice = this.traktDeviceAuth.device;
  readonly traktBusy = signal(false);
  readonly traktChecking = this.traktDeviceAuth.checking;
  readonly traktError = this.traktDeviceAuth.error;
  readonly opensubtitlesStatus = signal<OpenSubtitlesStatus | null>(null);
  readonly opensubtitlesLoading = signal(false);
  readonly opensubtitlesUnavailable = signal(false);
  readonly opensubtitlesBusy = signal(false);
  readonly opensubtitlesError = signal('');
  readonly opensubtitlesNotice = signal('');
  readonly opensubtitlesApiKey = signal('');
  readonly adminUsers = signal<AdminUser[]>([]);
  readonly adminUsersLoading = signal(false);
  readonly adminUsersLoaded = signal(false);
  readonly adminUsersError = signal('');
  readonly adminUserId = signal('');
  readonly adminPassword = signal('');
  readonly adminPasswordConfirm = signal('');
  readonly adminBusy = signal(false);
  readonly adminError = signal('');
  readonly adminNotice = signal('');
  readonly adminConfirmOpen = signal(false);
  readonly adminValidationError = computed(() => {
    const password = this.adminPassword();
    const confirmation = this.adminPasswordConfirm();
    if (!password && !confirmation) return '';
    const bytes = new TextEncoder().encode(password).length;
    if (password && bytes < 12) return 'La contraseña debe tener al menos 12 caracteres (12 bytes).';
    if (bytes > 72) return 'La contraseña no puede superar 72 bytes.';
    if (confirmation && password !== confirmation) return 'Las contraseñas no coinciden.';
    return '';
  });
  readonly adminCanSubmit = computed(() => {
    const password = this.adminPassword();
    if (!this.adminUserId() || !password || password !== this.adminPasswordConfirm() || this.adminBusy()) return false;
    const bytes = new TextEncoder().encode(password).length;
    return bytes >= 12 && bytes <= 72;
  });
  readonly accountSessions = signal<AccountSession[]>([]);
  readonly accountSessionsLoading = signal(false);
  readonly accountSessionsLoaded = signal(false);
  readonly accountSessionsError = signal('');
  readonly accountSessionsNotice = signal('');
  readonly accountSessionBusyId = signal('');
  readonly accountSessionConfirm = signal<AccountSession | null>(null);
  readonly detailFor = signal<CatalogItem | null>(null);
  readonly detailVersions = signal<CatalogItem[]>([]);
  readonly versionPreference = signal<VersionPreference | null>(null);
  readonly versionsLoading = signal(false);
  readonly versionsDisclosureOpen = signal(false);
  readonly versionsHasMore = signal(false);
  readonly versionsPartial = signal(false);
  readonly versionsError = signal('');
  readonly metadata = signal<MetadataResponse | null>(null);
  readonly metadataSeason = signal<MetadataResponse | null>(null);
  readonly episodesFor = signal<CatalogItem | null>(null);
  readonly episodes = signal<Episode[]>([]);
  readonly episodesLoading = signal(false);
  readonly episodesError = signal('');
  readonly selectedSeason = signal<number | null>(null);
  readonly seasons = computed(() => [...new Set(this.episodes().map(episode => episode.season))].sort((a, b) => a - b));
  readonly filteredEpisodes = computed(() => this.episodes().filter(episode => episode.season === this.selectedSeason()));
  readonly detailSeasonWatchedTargets = computed<Episode[]>(() => {
    if (this.detailFor()?.kind !== 'series' || this.selectedSeason() === null) return [];
    return this.filteredEpisodes().filter(episode => !!episode.contentKey && !this.detailEpisodeWatched(episode));
  });
  readonly detailPreviousWatchedTargets = computed<Episode[]>(() => {
    if (this.detailFor()?.kind !== 'series') return [];
    const primary = this.detailPrimaryEpisode();
    if (!primary) return [];
    return this.episodes().filter(episode => episode.season > 0 && !!episode.contentKey
      && (episode.season < primary.season || episode.season === primary.season && episode.episode < primary.episode)
      && !this.detailEpisodeWatched(episode));
  });
  private readonly searchTask = new PendingTask();
  private progressArtworkRetryTimer?: ReturnType<typeof setTimeout>;
  private progressArtworkRetried = false;
  private categoryRequest?: Subscription;
  private favoritesRequest?: Subscription;
  private listsRequest?: Subscription;
  private facetGeneration = 0;
  private preferencesRequest?: Subscription;
  private traktStatusRequest?: Subscription;
  private opensubtitlesStatusRequest?: Subscription;
  private homeRequest?: Subscription;
  private homeCategoryRequest?: Subscription;
  private homeFeaturedRequest?: Subscription;
  private watchedMovieKeysRequest?: Subscription;
  private watchedSeriesKeysRequest?: Subscription;
  private progressRequest?: Subscription;
  private readonly homeFeaturedMetadataCache = new Map<string, SpanishMetadata>();
  private runtimeVersionRequest?: Subscription;
  private liveSavedRequest?: Subscription;
  private liveRequestGeneration = 0;
  private homeRequestGeneration = 0;
  private homeLoadingSourceId: string | null = null;
  private homeLoadedSourceId: string | null = null;
  private homeLoadedAt = 0;
  private homeLoadedLanguage = '';
  private homeLoadedCatalogVersion = '';
  private itemsRequest?: Subscription;
  private liveGuideRequest?: Subscription;
  private liveGuideGeneration = 0;
  private episodesRequest?: Subscription;
  private detailBulkRequest?: Subscription;
  private versionsRequest?: Subscription;
  private versionSelectionGeneration = 0;
  private metadataRequest?: Subscription;
  private metadataSeasonRequest?: Subscription;
  private catalogWatch?: Subscription;
  private catalogStatusRefreshing = false;
  private routeResolveGeneration = 0;
  private resolvedRouteKey = '';
  private detailTrigger: HTMLElement | null = null;
  private detailScrollStyles: { body: string; root: string } | null = null;
  private catalogLinkScrollY: number | null = null;
  private detailReturnScrollY: number | null = null;
  private keepDetailScrollOnNavigate = false;
  private pendingCatalogScrollY: number | null = null;
  private libraryConfirmTrigger: HTMLElement | null = null;
  private deleteTrigger: HTMLElement | null = null;
  private pendingFocusKey: string | null = null;
  private pendingCatalogUrl: string | null = null;
  private pendingCatalogNeedsLoad = false;
  private catalogNavigationGeneration = 0;
  private lastAppliedCatalogRoute = '';
  private loadedCatalogSection = '';
  private loadedCatalogSourceId = '';
  private destroyed = false;
  private verifiedCatalogOriginRoute = '';
  private checkingCatalogOriginRoute = '';
  private catalogLinkRejected = false;
  private catalogLanguageAuto = false;

  constructor() {
    this.destroyRef.onDestroy(() => {
      this.destroyed = true;
      this.detailScrollRestoreCleanup?.();
      this.hideTask.cancel();
      this.restoreDetailScroll();
      this.searchTask.cancel();
      this.guideBatch.cancel();
      clearTimeout(this.progressArtworkRetryTimer);
      this.traktStatusRequest?.unsubscribe();
      this.opensubtitlesStatusRequest?.unsubscribe();
      this.versionsRequest?.unsubscribe();
      this.liveGuideRequest?.unsubscribe();
    });
    effect(() => {
      const outcome = this.traktDeviceAuth.outcome();
      if (!outcome) return;
      this.traktDeviceAuth.clearOutcome(outcome.at);
      if (outcome.status === 'connected') {
        this.notice.set('Cuenta Trakt conectada.');
        this.setTraktConnectedStatus();
        this.loadTraktStatus(false);
        if (this.traktDeviceAuth.hasPreferenceRequest()) {
          this.traktDeviceAuth.clearPreferenceRequest();
          this.saveProgressSource('trakt');
        }
      } else {
        this.cancelTraktPreference();
      }
    });
    effect(() => {
      const source = this.source();
      const featured = this.homeFeatured();
      if (!source || !featured || this.section() !== 'home') return;
      this.loadHomeFeaturedMetadata(source, featured, this.homeRequestGeneration);
    });
  }

  private focusAfterRender(focus: () => void): void {
    if (this.destroyed) return;
    try { afterNextRender(focus, { injector: this.injector }); } catch { /* The route replaced this view before the hook registered. */ }
  }

  private restoreFocus(trigger: HTMLElement | null): void {
    this.focusAfterRender(() => {
      if (trigger?.isConnected && !(trigger instanceof HTMLButtonElement && trigger.disabled)) trigger.focus();
      else this.mainContent?.nativeElement.focus();
    });
  }

  private restoreDetailFocus(trigger: HTMLElement | null, focusKey?: string): void {
    this.focusAfterRender(() => {
      const target = trigger?.isConnected && !(trigger instanceof HTMLButtonElement && trigger.disabled)
        ? trigger
        : this.focusTargetForKey(focusKey);
      if (target?.isConnected) {
        target.focus({ preventScroll: true });
        if (document.activeElement === target) { this.pendingFocusKey = null; return; }
      }
      if (focusKey) {
        this.restoreFocusKey(focusKey);
        this.tryRestorePendingFocus();
      } else this.mainContent?.nativeElement.focus({ preventScroll: true });
    });
  }

  private focusTargetForKey(key?: string): HTMLElement | null {
    if (!key) return null;
    return Array.from(document.querySelectorAll<HTMLElement>('[data-content-key]')).find(element => element.dataset['contentKey'] === key) || null;
  }

  openDeleteConfirmation(event: MouseEvent): void {
    this.deleteTrigger = event.currentTarget as HTMLElement;
    this.confirmDeleteSource.set(true);
    this.focusAfterRender(() => this.cancelDelete?.nativeElement.focus());
  }

  closeDeleteConfirmation(): void {
    if (this.busy() || !this.confirmDeleteSource()) return;
    this.confirmDeleteSource.set(false);
    const trigger = this.deleteTrigger;
    this.deleteTrigger = null;
    this.restoreFocus(trigger);
  }

  ngOnInit(): void {
    this.playbackPrefs.load();
    this.loadHomePersonalization();
    this.restoreLiveLayoutPreference();
    this.restoreStartSectionPreference();
    this.restoreCatalogSortPreference();
    this.restoreHomeLanguagePreference();
    this.initialRootPending = this.route.snapshot.data['screen'] === 'home' && this.router.url.split('?')[0] === '/';
    const legacyNotice = (window.history.state as { notice?: unknown })?.notice;
    if (typeof legacyNotice === 'string') this.notice.set(legacyNotice);
    // A single route handler replaces the separate paramMap and queryParamMap
    // subscriptions, so a navigation that changes both runs the route
    // resolution once instead of twice. It also covers the initial route even
    // if NavigationEnd was emitted before this component's ngOnInit ran.
    const applyRoute = () => {
      this.handleContentRoute();
      this.syncSeasonFromRoute();
      if (this.section() !== 'live') this.clearLiveGuide();
    };
    let skipInitialNavigationEndUrl: string | null = this.router.url;
    applyRoute();
    setTimeout(() => { skipInitialNavigationEndUrl = null; }, 0);
    this.router.events.pipe(
      filter((event): event is NavigationEnd => event instanceof NavigationEnd),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(event => {
      if (skipInitialNavigationEndUrl !== null && event.urlAfterRedirects === skipInitialNavigationEndUrl) {
        skipInitialNavigationEndUrl = null;
        return;
      }
      skipInitialNavigationEndUrl = null;
      applyRoute();
    });
    timer(30_000, 30_000).pipe(takeUntilDestroyed(this.destroyRef)).subscribe(() => {
      this.refreshLiveGuideClock();
      this.pollCatalogStatus();
    });
    this.runtimeVersionRequest = this.api.runtimeVersion().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: version => {
        this.runtimeVersionChecked.set(true);
        if (!Number.isInteger(version?.contractVersion) || !Array.isArray(version?.capabilities) || !version.capabilities.every(value => typeof value === 'string')) {
          this.runtimeCompatibilityError.set('La respuesta de versión de la API no es válida. Actualiza la API para usar las funciones nuevas.');
          this.loadLibrary();
          this.loadAccountPreferences(() => this.loadSources());
          return;
        }
        this.runtimeCapabilities.set(version.capabilities);
        this.loadWatchedMovieKeys();
        if (version.contractVersion < 1) {
          this.runtimeCompatibilityError.set('La API usa un contrato antiguo. Actualiza API y web como una unidad para habilitar las funciones nuevas.');
          this.loadLibrary();
          this.loadAccountPreferences(() => this.loadSources());
          return;
        }
        this.loadLibrary();
        this.loadTraktStatus();
        this.loadOpenSubtitlesStatus();
        this.loadAccountPreferences(() => this.loadSources());
        if (this.section() === 'settings') { this.loadAdminUsers(); this.loadAccountSessions(); }
      },
      error: () => {
        this.runtimeVersionChecked.set(true);
        this.runtimeCapabilities.set([]);
        this.runtimeCompatibilityError.set('La API no expone la versión de contrato requerida. Actualízala para usar funciones nuevas; los errores de compatibilidad no se mostrarán como listas vacías.');
        this.loadLibrary();
        this.loadAccountPreferences(() => this.loadSources());
      },
    });
  }

  runtimeSupports(capability: string): boolean { return this.runtimeVersionChecked() && this.runtimeCapabilities().includes(capability); }

  runtimeCompatibilityNotice(): string {
    const error = this.runtimeCompatibilityError();
    if (error) return error;
    if (!this.runtimeVersionChecked()) return '';
    const required = ['admin-users', 'cinemeta-discovery', 'library-item-state', 'live-playback-diagnostics', 'series-follows', 'unified-vod-catalog'];
    const missing = required.filter(capability => !this.runtimeSupports(capability));
    if (!missing.length) return '';
    const labels: Record<string, string> = {
      'admin-users': 'administración', 'cinemeta-discovery': 'Descubrir Cinemeta', 'library-item-state': 'estado del catálogo',
      'live-playback-diagnostics': 'diagnóstico de reproducción', 'series-follows': 'seguimiento de series', 'unified-vod-catalog': 'catálogo unificado',
    };
    return `La API necesita actualizarse para habilitar: ${missing.map(capability => labels[capability] || capability).join(', ')}.`;
  }

  private loadAccountPreferences(onReady: () => void): void {
    this.preferencesRequest?.unsubscribe();
    this.languageLoading.set(true);
    this.preferencesRequest = this.api.accountPreferences().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: preferences => {
        this.accountLanguages.set(preferences.languages);
        this.accountLanguage.set(preferences.language);
        this.languageDraft.set(preferences.language);
        this.progressPreference.set(preferences.progressSource ?? null);
        this.progressPreferenceDraft.set(preferences.progressSource ?? null);
        this.languageError.set('');
        this.languageLoading.set(false);
        onReady();
      },
      error: () => {
        this.accountLanguage.set('es-ES');
        this.languageDraft.set('es-ES');
        this.progressPreference.set(null);
        this.progressPreferenceDraft.set(null);
        this.progressSourceError.set('No se pudieron cargar las preferencias de progreso. Elige una opción para guardarla.');
        this.languageError.set('No se pudo cargar el idioma. Se usa Español (España).');
        this.languageLoading.set(false);
        onReady();
      },
    });
  }

  chooseAccountLanguage(language: string): void {
    this.languageDraft.set(language);
    this.languageError.set('');
    this.languageNotice.set('');
  }

  saveAccountLanguage(): void {
    const nextLanguage = this.languageDraft();
    if (this.languageSaving() || nextLanguage === this.accountLanguage()) return;
    this.languageSaving.set(true);
    this.languageError.set('');
    this.languageNotice.set('');
    this.api.saveAccountLanguage(nextLanguage).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        const changed = result.language !== this.accountLanguage();
        this.accountLanguage.set(result.language);
        this.languageDraft.set(result.language);
        this.languageSaving.set(false);
        this.languageNotice.set('Idioma guardado.');
        if (changed) {
          this.resetHomeForSource();
          if (this.source() && this.section() === 'home') this.loadHome(false, false);
        }
      },
      error: () => {
        this.languageSaving.set(false);
        this.languageError.set('No se pudo guardar el idioma.');
      },
    });
  }

  chooseProgressSource(value: 'trakt'|'local'): void {
    if (this.progressSourceSaving()) return;
    this.progressSourceError.set('');
    this.progressSourceNotice.set('');
    this.progressPreferenceDraft.set(value);
    if (value === 'trakt' && !this.traktStatus()?.connected) {
      this.traktDeviceAuth.requestPreferenceAfterAuthorization();
      this.connectTrakt();
      return;
    }
    if (value === 'local') this.traktDeviceAuth.clearPreferenceRequest();
    this.saveProgressSource(value);
  }

  private saveProgressSource(value: 'trakt'|'local'): void {
    if (this.progressSourceSaving() || value === this.progressPreference()) return;
    this.progressSourceSaving.set(true);
    this.progressSourceError.set('');
    this.progressSourceNotice.set('');
    this.api.saveProgressSource(value).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        this.progressPreference.set(result.progressSource || value);
        this.progressPreferenceDraft.set(result.progressSource || value);
        this.progressSourceSaving.set(false);
        this.progressSourceNotice.set(value === 'trakt' ? 'Progreso sincronizado con Trakt.' : 'Progreso guardado en WalacTV.');
        this.loadProgress(true);
      },
      error: () => {
        this.progressPreferenceDraft.set(this.progressPreference());
        this.progressSourceSaving.set(false);
        this.progressSourceError.set('No se pudo guardar el proveedor de progreso.');
      },
    });
  }

  homeText(key: string): string { return HOME_COPY[this.accountLanguage()]?.[key] || HOME_COPY['es-ES'][key] || key; }

  private homeCatalogLanguage(): string {
    return this.accountLanguages().find(option => option.code === this.accountLanguage())?.catalogLanguage || 'es-es';
  }

  homeAccountLanguageLabel(): string {
    return this.accountLanguages().find(option => option.code === this.accountLanguage())?.name || this.languageName(this.homeCatalogLanguage());
  }

  activeHomeLanguages(): string[] {
    const selected = this.homeLanguageSelection();
    if (selected.length) return selected;
    const base = this.homeCatalogLanguage();
    return base === 'es-es' || base === 'es-419' ? [base, 'es'] : [base];
  }

  private catalogLanguageFallbacks(): string[] {
    const active = this.activeHomeLanguages().map(language => language.trim().toLowerCase()).filter(Boolean);
    const fallbacks = [...active];
    for (const language of active) {
      if ((language === 'es-es' || language === 'es-419') && !fallbacks.includes('es')) fallbacks.push('es');
    }
    return fallbacks;
  }

  private defaultCatalogLanguage(): string {
    return (this.activeHomeLanguages()[0] || this.homeCatalogLanguage() || 'es-es').trim().toLowerCase();
  }

  private applyDefaultCatalogLanguage(): void {
    this.languageId.set(this.defaultCatalogLanguage());
    this.catalogLanguageAuto = true;
  }

  homeLanguageFilterLabel(): string {
    const selected = this.homeLanguageSelection();
    if (!selected.length) return `Ajustes: ${this.homeAccountLanguageLabel()}`;
    if (selected.length === 1) return this.languageName(selected[0]);
    return `${selected.length} idiomas`;
  }

  private homeLanguageStorageKey(userId: string): string | null { return this.storage.key('home-languages', userId); }

  private normalizeHomeLanguages(value: unknown): string[] | null {
    if (!Array.isArray(value)) return null;
    const valid = value
      .filter((item): item is string => typeof item === 'string')
      .map(item => item.trim().toLowerCase())
      .filter(item => item.length <= 35 && /^(?:[a-z]{2,3}(?:-[a-z0-9]{2,8})*|und)$/.test(item));
    return [...new Set(valid)].slice(0, 12);
  }

  private restoreHomeLanguagePreference(): void {
    const userId = this.auth.user()?.id;
    if (!userId) { this.homeLanguageSelection.set([]); return; }
    const stored = this.storage.readJson(this.homeLanguageStorageKey(userId), raw => this.normalizeHomeLanguages(raw));
    this.homeLanguageSelection.set(stored || []);
  }

  openHomeLanguagePicker(trigger?: EventTarget | null): void {
    this.homeLanguageTrigger = trigger instanceof HTMLElement
      ? trigger
      : document.activeElement instanceof HTMLElement ? document.activeElement : null;
    this.homeLanguagePickerOpen.set(true);
    const source = this.source();
    if (source && this.homeLanguagesLoadedSourceId !== source.id) this.loadHomeLanguages(source.id);
  }

  closeHomeLanguagePicker(restoreFocus = true): void {
    if (!this.homeLanguagePickerOpen()) return;
    this.homeLanguagePickerOpen.set(false);
    const trigger = this.homeLanguageTrigger;
    this.homeLanguageTrigger = null;
    if (restoreFocus) this.restoreFocus(trigger);
  }

  retryHomeLanguages(): void {
    const source = this.source();
    if (source) this.loadHomeLanguages(source.id);
  }

  applyHomeLanguages(selection: string[]): void {
    const normalized = this.normalizeHomeLanguages(selection) || [];
    const unchanged = normalized.length === this.homeLanguageSelection().length
      && normalized.every((value, index) => value === this.homeLanguageSelection()[index]);
    this.homeLanguageSelection.set(normalized);
    const userId = this.auth.user()?.id;
    if (userId) this.storage.writeJson(this.homeLanguageStorageKey(userId), normalized);
    this.closeHomeLanguagePicker(true);
    if (!unchanged && this.section() === 'home' && this.source()) this.loadHome(true, false);
  }

  private loadHomeLanguages(sourceId: string): void {
    this.homeLanguagesLoading.set(true);
    this.homeLanguagesError.set('');
    this.homeLanguages.set([]);
    forkJoin({
      movie: this.api.languages(sourceId, 'movie').pipe(catchError(() => of(null))),
      series: this.api.languages(sourceId, 'series').pipe(catchError(() => of(null))),
    }).pipe(takeUntilDestroyed(this.destroyRef)).subscribe(({ movie, series }) => {
      if (this.source()?.id !== sourceId) return;
      this.homeLanguagesLoading.set(false);
      if (!movie && !series) {
        this.homeLanguagesError.set('No se pudieron cargar los idiomas.');
        return;
      }
      const merged = new Map<string, CatalogLanguage>();
      for (const language of [...(movie?.languages || []), ...(series?.languages || [])]) {
        const id = language.id.trim().toLowerCase();
        if (!id || merged.has(id)) continue;
        merged.set(id, { id, name: language.name || this.languageName(id) });
      }
      const values = [...merged.values()].sort((first, second) => this.languageSortRank(first.id) - this.languageSortRank(second.id) || first.name.localeCompare(second.name, 'es'));
      this.homeLanguages.set(values);
      this.homeLanguagesLoadedSourceId = sourceId;
      if (!values.length) this.homeLanguagesError.set('Esta fuente no tiene idiomas de catálogo.');
    });
  }

  homeKindName(kind: PlaybackKind): string {
    if (kind === 'episode') return this.homeText('seriesSingular');
    return this.homeText(kind === 'movie' ? 'movie' : 'seriesSingular');
  }

  private loadWatchedMovieKeys(): void {
    if (!this.runtimeSupports('home-watched-filter')) {
      this.watchedMovieKeys.set(new Set());
      return;
    }
    this.watchedMovieKeysRequest?.unsubscribe();
    this.watchedMovieKeysRequest = this.api.libraryWatched('movie').pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => this.watchedMovieKeys.set(new Set(Array.isArray(result.contentKeys) ? result.contentKeys : [])),
      error: () => undefined,
    });
  }
  private loadWatchedSeriesKeys(): void {
    if (!this.runtimeSupports('home-watched-filter')) {
      this.watchedSeriesKeys.set(new Set());
      return;
    }
    this.watchedSeriesKeysRequest?.unsubscribe();
    this.watchedSeriesKeysRequest = this.api.libraryWatched('series').pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => this.watchedSeriesKeys.set(new Set(Array.isArray(result.contentKeys) ? result.contentKeys : [])),
      error: () => undefined,
    });
  }
  private progressEpisodeShortCode(entry: Progress): string {
    const season = entry.destination?.season, episode = entry.destination?.episode;
    if (Number.isInteger(season) && Number.isInteger(episode)) {
      return `T${String(season).padStart(2, '0')} E${String(episode).padStart(2, '0')}`;
    }
    const match = /^(T\d{2}\s+E\d{2})/.exec(this.progressEpisodeContext(entry));
    return match ? match[1] : '';
  }
  private catalogStatusPercent(value: number): number {
    return Math.min(99, Math.max(1, Math.round(value)));
  }
  catalogCardStatus(item: CatalogItem): CatalogCardStatus | null {
    if (item.kind === 'movie') {
      const watched = !!item.contentKey && (this.homeWatchedMovieKeys().has(item.contentKey) || this.libraryStateFor(item.contentKey)?.watched === true);
      if (watched) return { state: 'watched', percent: 100, label: 'Visto', description: 'Visto' };
      const entry = item.contentKey ? this.catalogMovieProgressEntries()[item.contentKey] : undefined;
      if (entry) {
        const percent = this.catalogStatusPercent(this.progressPercent(entry));
        return { state: 'inprogress', percent, label: `Continuar · ${percent}%`, description: `En curso, ${percent}%` };
      }
      return null;
    }
    if (item.kind === 'series') {
      const entry = this.catalogSeriesProgressEntries()[item.id];
      if (entry) {
        const code = this.progressEpisodeShortCode(entry);
        if (entry.nextUp) {
          return {
            state: 'next',
            percent: 0,
            label: code ? `Siguiente · ${code}` : 'Siguiente capítulo',
            description: code ? `Siguiente episodio, ${code}` : 'Siguiente episodio',
          };
        }
        const percent = this.catalogStatusPercent(this.progressPercent(entry));
        return {
          state: 'inprogress',
          percent,
          label: code ? `${code} · ${percent}%` : `Continuar · ${percent}%`,
          description: code ? `En curso, ${code}, ${percent}%` : `En curso, ${percent}%`,
        };
      }
      if (item.contentKey && this.watchedSeriesKeys().has(item.contentKey)) {
        return { state: 'watched', percent: 100, label: 'Visto', description: 'Visto' };
      }
      return null;
    }
    return null;
  }
  homeFeaturedActiveIndex(): number {
    const length = this.homeFeaturedPool().length;
    if (!length) return 0;
    return ((this.homeFeaturedIndex() % length) + length) % length;
  }
  advanceHomeFeatured(delta: number): void {
    const length = this.homeFeaturedPool().length;
    if (length < 2) return;
    this.homeFeaturedIndex.set((this.homeFeaturedActiveIndex() + delta + length) % length);
  }
  selectHomeFeatured(index: number): void {
    if (index < 0 || index >= this.homeFeaturedPool().length) return;
    this.homeFeaturedIndex.set(index);
  }

  homeRecommendationTitle(row: HomeRecommendationRow): string {
    if (row.id === 'cinemeta-movies') return this.homeText('popularMovies');
    if (row.id === 'cinemeta-series') return this.homeText('popularSeries');
    if (row.id === 'trending') return this.homeText('trending');
    return row.title;
  }

  homeItemCategory(item: CatalogItem): string {
    const genre = (item.genres || []).map(value => value.replace(/\s+/g, ' ').trim()).find(Boolean);
    if (genre) return HOME_GENRE_NAMES[genre.toLocaleLowerCase()] || genre;
    const category = (item.categoryName || this.categories().find(value => value.id === item.categoryId)?.name || '')
      .replace(/\s*\[[A-Za-z0-9-]{2,8}\]\s*$/, '')
      .replace(/\s*\|\s*/g, ' · ')
      .replace(/\s+/g, ' ')
      .trim();
    const generic = /^(spain|españa|latino|latinoam[eé]rica|english(?:\s+us)?|spanish|pel[ií]culas?|series?|movies?|tv\s*shows?)$/i.test(category);
    if (category && !generic) return category;
    if (item.kind === 'movie') return this.homeText('movie');
    if (item.kind === 'series') return this.homeText('seriesSingular');
    return this.homeText('providerCategory');
  }
  homeItemRating(item: CatalogItem): string { return this.ratingText(item.rating); }
  homeFeaturedRating(): string { return this.ratingText(this.homeFeaturedMetadata()?.rating); }
  homeRecommendationAria(item: CatalogItem): string {
    const kind = item.kind === 'series' ? this.homeText('seriesSingular') : this.homeText('movie');
    const category = this.homeItemCategory(item);
    const parts = [this.displayTitle(item.title, item.kind), kind];
    if (category && category.toLocaleLowerCase() !== kind.toLocaleLowerCase()) parts.push(category);
    const rating = this.homeItemRating(item);
    if (rating) parts.push(`${rating} sobre 10`);
    return parts.join(', ');
  }

  loadSources(): void {
    if (this.sourcesLoading()) return;
    this.cancelSavedLiveChannels();
    this.sourcesLoading.set(true); this.sourcesFailed.set(false); this.error.set('');
    this.api.sources().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({ next: async ({ sources }) => {
      const requestUrl = this.router.url;
      this.sourcesLoading.set(false); this.sourcesFailed.set(false); this.sourcesLoaded.set(true);
      const routeSourceId = this.route.snapshot.paramMap.get('sourceId');
      const routeScreen = this.route.snapshot.data['screen'];
      const legacy = this.route.snapshot.data['legacy'] === true;
      const requestedOrigin = this.route.snapshot.queryParamMap.get('o');
      const requestedSourceId = legacy ? routeSourceId : null;
      const catalogRoute = this.contentRoutes.parseCatalogRoute(requestUrl);
      const isCatalogRoute = !!catalogRoute && ['live', 'movie', 'series'].includes(catalogRoute.section);
      let nextSource: Source | null = null;
      if (routeScreen === 'detail') {
        if (sources.length !== 1) {
        this.error.set(sources.length ? 'El enlace no identifica una de tus fuentes.' : 'La fuente del enlace ya no está disponible.');
        } else if (legacy) {
          nextSource = sources[0].id === requestedSourceId ? sources[0] : null;
        } else if (this.contentRoutes.validOrigin(requestedOrigin) && await this.contentRoutes.origin(sources[0].id) === requestedOrigin) {
          nextSource = sources[0];
        }
      if (!nextSource && !this.error()) this.error.set('El enlace no coincide con la fuente activa.');
      } else if (isCatalogRoute && catalogRoute) {
        if (catalogRoute.invalidOrigin) this.error.set('El enlace no es válido.');
        else if (catalogRoute.origin) {
          const matched = await Promise.all(sources.map(async source => ({ source, origin: await this.contentRoutes.origin(source.id) })));
          nextSource = matched.find(entry => entry.origin === catalogRoute.origin)?.source || null;
          if (!nextSource) this.error.set('El enlace no coincide con tus fuentes.');
        } else if (sources.length === 1) nextSource = sources[0];
        else if (sources.length > 1) this.error.set('El enlace necesita una fuente concreta.');
      } else nextSource = sources.length === 1 ? sources[0] : null;
      if (requestUrl !== this.router.url) return;
      const historyContext = (window.history.state as { catalogContext?: { sourceId?: unknown; userId?: unknown } })?.catalogContext;
      const contextSourceId = !!historyContext && historyContext.userId === this.auth.user()?.id && typeof historyContext.sourceId === 'string' ? historyContext.sourceId : null;
      if (routeScreen !== 'detail' && !isCatalogRoute && contextSourceId) nextSource = sources.find(source => source.id === contextSourceId) || nextSource;
      const sourceChanged = this.source()?.id !== nextSource?.id;
      if (sourceChanged) this.cancelSavedLiveChannels();
      if (this.viewState.setSourceId(nextSource?.id ?? null)) {
        this.languages.set([]); this.catalogStatus.set(null); this.contentUrls.set({}); this.resetHomeForSource();
      }
      this.sources.set(sources); this.source.set(nextSource);
      if (nextSource && window.history.state?.openSearch === true) {
        this.initialRootPending = false;
        window.history.replaceState({ ...window.history.state, openSearch: false }, '');
        this.openGlobalSearch();
      }
      if (nextSource) this.pollCatalogStatus();
      if (this.initialRootPending) {
        this.initialRootPending = false;
        const preferred = this.startSection();
        if (preferred !== 'home' && nextSource && sources.length === 1) { this.selectSection(preferred); return; }
      }
      this.handleContentRoute();
    }, error: () => {
      this.cancelSavedLiveChannels();
      this.sourcesLoading.set(false); this.sourcesFailed.set(true); this.sourcesLoaded.set(true); this.source.set(null); this.sources.set([]); this.resetHomeForSource();
    } });
  }

  private isContentDetailRoute(): boolean { return this.route.snapshot.data['screen'] === 'detail'; }

  private handleContentRoute(): void {
    this.searchTask.cancel();
    const screen = this.route.snapshot.data['screen'];
    const legacy = this.route.snapshot.data['legacy'] === true;
    const sourceId = this.source()?.id;
    const userId = this.auth.user()?.id;
    let restoredContext = false;
    if (screen === 'detail') {
      if (!this.sourcesLoaded() || this.sourcesFailed()) return;
      const active = this.sources().length === 1 ? this.sources()[0] : null;
      const requestedOrigin = this.route.snapshot.queryParamMap.get('o');
      if (!active || this.sources().length !== 1 || legacy && this.route.snapshot.paramMap.get('sourceId') !== active.id || !legacy && !this.contentRoutes.validOrigin(requestedOrigin)) {
        const reason = this.sources().length > 1
          ? 'El enlace requiere una fuente concreta.'
          : this.sources().length === 0
            ? 'La fuente del enlace ya no está disponible.'
            : 'El enlace no coincide con la fuente activa.';
        this.invalidateContentRoute(reason); return;
      }
      if (legacy ? !this.validLegacyQuery() : !this.validCanonicalQuery()) { this.invalidateContentRoute('La URL de contenido no es válida.'); return; }
      const routeUrl = this.router.url;
      const sourceCheck = async () => {
        const currentOrigin = await this.contentRoutes.origin(active.id);
        if (legacy || currentOrigin === requestedOrigin) return true;
        return false;
      };
      void sourceCheck().then(valid => {
        if (this.router.url !== routeUrl) return;
        if (!valid) this.invalidateContentRoute('El enlace no coincide con la fuente activa.');
        else {
          if (this.source()?.id !== active.id) {
            this.cancelSavedLiveChannels();
            this.source.set(active); this.viewState.setSourceId(active.id); this.resetHomeForSource(); this.catalogStatus.set(null); this.languages.set([]); this.contentUrls.set({});
          }
          this.resolveDetailRoute(active.id, legacy, userId);
        }
      });
      return;
    }
    this.resolvedRouteKey = '';
    this.routeResolveGeneration++;
    this.clearDetail();
    const navState = window.history.state as { catalogContext?: unknown };
    const activeSourceId = this.source()?.id;
    if (userId && activeSourceId) restoredContext = this.viewState.restoreContext(navState?.catalogContext, userId, activeSourceId);
    const restoredScroll = (navState?.catalogContext as { scrollY?: unknown } | undefined)?.scrollY;
    const rememberedScroll = this.viewState.catalogReturnScrollY();
    if (typeof restoredScroll === 'number' && Number.isFinite(restoredScroll) && restoredScroll > 0) {
      this.pendingCatalogScrollY = Math.round(restoredScroll);
    } else if (rememberedScroll !== null && rememberedScroll > 0) {
      this.pendingCatalogScrollY = rememberedScroll;
    }
    this.viewState.catalogReturnScrollY.set(null);
    const catalogRoute = this.contentRoutes.parseCatalogRoute(this.router.url);
    const context = navState?.catalogContext as Partial<CatalogNavigationContext> | undefined;
    let routeSection = this.route.snapshot.data['librarySection'] as LibrarySection | undefined;
    if (catalogRoute?.invalidOrigin) {
      this.catalogLinkRejected = true;
      this.error.set('El enlace no es válido.');
      this.items.set([]); this.total.set(0); this.busy.set(false);
      return;
    }
    const activeSource = this.source();
    if (catalogRoute?.origin && activeSource) {
      this.section.set(catalogRoute.section);
      const keepsSnapshot = this.viewState.catalogCacheKey() === this.catalogSnapshotKey();
      if (!keepsSnapshot) { this.items.set([]); this.total.set(0); this.busy.set(false); }
      const routeKey = `${this.router.url}|${activeSource.id}|${catalogRoute.origin}`;
      if (routeKey !== this.verifiedCatalogOriginRoute) {
        if (routeKey !== this.checkingCatalogOriginRoute) {
          this.checkingCatalogOriginRoute = routeKey;
          const requestedUrl = this.router.url;
          void this.contentRoutes.origin(activeSource.id).then(origin => {
            if (this.router.url !== requestedUrl || this.checkingCatalogOriginRoute !== routeKey) return;
            this.checkingCatalogOriginRoute = '';
            if (origin !== catalogRoute.origin) {
              this.catalogLinkRejected = true;
              this.viewState.catalogCacheKey.set('');
              this.error.set('El enlace no coincide con la fuente activa.');
              this.items.set([]); this.total.set(0); this.busy.set(false);
              return;
            }
            this.catalogLinkRejected = false;
            this.verifiedCatalogOriginRoute = routeKey;
            this.handleContentRoute();
          }).catch(() => {
            if (this.router.url !== requestedUrl || this.checkingCatalogOriginRoute !== routeKey) return;
            this.checkingCatalogOriginRoute = '';
            this.viewState.catalogCacheKey.set('');
            this.catalogLinkRejected = true;
            this.error.set('No se pudo validar el enlace.');
          });
        }
        return;
      }
    }
    if (catalogRoute) {
      this.catalogLinkRejected = false;
      let discoveryPageReset = false;
      const canonicalizingCatalogUrl = this.pendingCatalogUrl === this.router.url;
      const catalogSection = catalogRoute.section === 'live' || catalogRoute.section === 'movie' || catalogRoute.section === 'series';
      const automaticLanguage = catalogSection && !catalogRoute.languageAll && !catalogRoute.languageId;
      const effectiveLanguage = catalogSection
        ? catalogRoute.languageAll ? '' : catalogRoute.languageId || this.defaultCatalogLanguage()
        : '';
      const preserveAutoLanguage = canonicalizingCatalogUrl && this.catalogLanguageAuto && this.languageId() === effectiveLanguage;
      const contextMatches = restoredContext && context?.section === catalogRoute.section && context.search === catalogRoute.search
        && context.languageId === effectiveLanguage && context.categoryId === catalogRoute.categoryId && context.page === catalogRoute.page
        && context.otherContent === catalogRoute.otherContent && context.discoveryGenre === catalogRoute.discoveryGenre
        && context.discoverySearch === catalogRoute.discoverySearch;
      if (!contextMatches) {
        this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false);
        this.viewState.discoveryPartial.set(false); this.viewState.discoveryStatus.set('ready');
      }
      this.section.set(catalogRoute.section);
      this.search.set(catalogRoute.search);
      this.searchDraft.set(catalogRoute.search);
      this.languageId.set(effectiveLanguage);
      this.catalogLanguageAuto = preserveAutoLanguage || automaticLanguage;
      this.categoryId.set(catalogRoute.categoryId);
      this.otherContent.set(catalogRoute.otherContent);
      this.liveView.set(contextMatches && context?.liveView ? context.liveView : catalogRoute.liveView);
      this.viewState.discoveryGenre.set(catalogRoute.discoveryGenre);
      this.viewState.discoverySearch.set(catalogRoute.discoverySearch);
      this.viewState.discoverySearchDraft.set(catalogRoute.discoverySearch);
      // Cinemeta is opt-in in the URL. Emptying a local search must never change catalogs.
      const discovery = (catalogRoute.section === 'movie' || catalogRoute.section === 'series') && catalogRoute.discoveryMode && !catalogRoute.otherContent;
      this.viewState.discoveryMode.set(discovery);
      this.page.set(catalogRoute.page);
      if (catalogRoute.invalidParameters) this.catalogNavigationNotice.set('Se omitieron parámetros no válidos.');
      else if (!canonicalizingCatalogUrl) this.catalogNavigationNotice.set('');
      if (discovery && catalogRoute.page > 1 && (!contextMatches || !this.viewState.discoveryCursors()[catalogRoute.page - 1])) {
        this.page.set(1);
        discoveryPageReset = true;
        this.catalogNavigationNotice.set('No se pudo recuperar la página. Se reinició desde la primera; filtros conservados.');
      }
      routeSection = catalogRoute.section;
      if ((catalogRoute.invalidParameters || discoveryPageReset) && !this.sourcesFailed()) void this.navigateCatalogRoute(true);
    } else if (screen === 'home') {
      this.section.set('home'); this.search.set(''); this.searchDraft.set(''); this.categoryId.set(''); this.languageId.set(''); this.catalogLanguageAuto = false; this.page.set(1); this.otherContent.set(false);
      this.viewState.discoveryMode.set(false); this.viewState.discoveryGenre.set(''); this.viewState.discoverySearch.set(''); this.viewState.discoverySearchDraft.set('');
      this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); this.viewState.discoveryPartial.set(false);
      routeSection = 'home';
    }
    this.restoreFocusKey((navState?.catalogContext as { focusKey?: string } | undefined)?.focusKey);
    const routeKey = `${this.router.url}|${this.source()?.id || ''}`;
    const isPendingNavigation = this.pendingCatalogUrl === this.router.url;
    const pendingNeedsLoad = isPendingNavigation && this.pendingCatalogNeedsLoad;
    if (isPendingNavigation) { this.pendingCatalogUrl = null; this.pendingCatalogNeedsLoad = false; }
    if (routeKey === this.lastAppliedCatalogRoute) return;
    this.lastAppliedCatalogRoute = routeKey;
    if (isPendingNavigation && !pendingNeedsLoad) return;
    if (routeSection === 'settings') {
      this.loadTraktStatus();
      this.loadOpenSubtitlesStatus();
      this.loadAdminUsers();
      this.loadAccountSessions();
    }
    if (this.source() && routeSection === 'home') this.loadHome();
    else if (this.source() && routeSection && ['live', 'movie', 'series'].includes(routeSection)) {
      if (!this.restoreCatalogSnapshot()) this.loadCatalog();
    }
    else if (routeSection === 'favorites') { this.loadFavorites(); this.loadProgress(); this.loadLists(); }
    if (this.source() && (routeSection === 'settings' || routeSection === 'favorites')) this.pollCatalogStatus();
  }

  private invalidateContentRoute(message: string): void {
    this.resolvedRouteKey = ''; this.error.set(message); this.clearDetail();
    this.source.set(null); this.viewState.setSourceId(null); this.resetHomeForSource(); this.catalogStatus.set(null); this.languages.set([]); this.items.set([]); this.total.set(0);
  }

  private routeRef(): { kind: CatalogKind; id: string } | null {
    const kind = this.route.snapshot.data['contentKind'] as CatalogKind;
    if (this.route.snapshot.data['legacy'] === true) {
      const id = this.route.snapshot.paramMap.get('itemId');
      return id && /^[0-9]{1,32}$/.test(id) && ['live', 'movie', 'series'].includes(kind) ? { kind, id } : null;
    }
    const key = kind === 'series' ? 'seriesRef' : 'itemRef';
    const parsed = this.contentRoutes.parseRef(this.route.snapshot.paramMap.get(key));
    return parsed && ['movie', 'series'].includes(kind) ? { kind, id: parsed.id } : null;
  }

  private validCanonicalQuery(): boolean {
    const query = this.router.parseUrl(this.router.url).queryParamMap;
    const keys = Object.keys(this.router.parseUrl(this.router.url).queryParams);
    if (query.getAll('o').length !== 1 || keys.some(key => key !== 'o' && key !== 'temporada')) return false;
    const seasons = query.getAll('temporada');
    return seasons.length <= 1 && (!seasons.length || this.route.snapshot.data['contentKind'] === 'series' && /^[0-9]{1,6}$/.test(seasons[0]));
  }

  private validLegacyQuery(): boolean {
    const parsed = this.router.parseUrl(this.router.url);
    const keys = Object.keys(parsed.queryParams);
    const seasons = parsed.queryParamMap.getAll('season');
    return keys.every(key => key === 'season') && seasons.length <= 1
      && (!seasons.length || this.route.snapshot.data['contentKind'] === 'series' && /^[0-9]{1,6}$/.test(seasons[0]));
  }

  private resolveDetailRoute(sourceId: string, legacy: boolean, userId: string | undefined): void {
    const ref = this.routeRef();
    if (!ref) { this.invalidateContentRoute('La ruta de contenido no es válida.'); return; }
    const context = window.history.state as { catalogContext?: unknown };
    const restored = !!userId && this.viewState.restoreContext(context?.catalogContext, userId, sourceId);
    if (restored) this.searchDraft.set(this.search());
    if (!restored) {
      this.viewState.section.set(ref.kind);
      this.categoryId.set('');
      if (ref.kind === 'movie' || ref.kind === 'series') this.applyDefaultCatalogLanguage();
      else { this.languageId.set(''); this.catalogLanguageAuto = false; }
      this.search.set(''); this.searchDraft.set(''); this.page.set(1);
      this.viewState.discoveryMode.set(false); this.viewState.discoveryGenre.set(''); this.viewState.discoverySearch.set(''); this.viewState.discoverySearchDraft.set('');
      this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); this.viewState.discoveryPartial.set(false); this.viewState.discoveryStatus.set('ready');
      this.viewState.categories.set([]); this.items.set([]); this.total.set(0);
    }
    this.resolveRouteSelection(sourceId, ref.kind, ref.id, legacy);
  }

  contentNavigationState(focusKey?: string): Record<string, unknown> {
    const existing = window.history.state as { catalogContext?: { focusKey?: string } };
    const userId = this.auth.user()?.id;
    const current = existing?.catalogContext as { userId?: string; sourceId?: string | null; focusKey?: string } | undefined;
    const reusableFocus = !!current && current.userId === userId && current.sourceId === this.source()?.id ? current.focusKey : undefined;
    const context = userId ? this.viewState.captureContext(userId, focusKey ?? reusableFocus) : null;
    if (context) context.liveView = this.liveView();
    return context ? { catalogContext: context } : {};
  }

  detailPlaybackNavigationState(): Record<string, unknown> {
    return { ...this.contentNavigationState(), returnToDetail: true };
  }
  rememberDetailScrollForPlayback(): void {
    if (typeof window === 'undefined') return;
    try {
      sessionStorage.setItem('wtv-detail-scroll', JSON.stringify({ path: window.location.pathname, y: Math.round(window.scrollY), at: Date.now() }));
    } catch { /* sessionStorage may be unavailable */ }
  }
  private detailScrollRestoreCleanup: (() => void) | null = null;
  private restoreDetailScrollWhenReady(top: number): void {
    if (typeof window === 'undefined' || top <= 0) return;
    this.detailScrollRestoreCleanup?.();
    let attempts = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const stop = () => cleanup();
    const cleanup = () => {
      if (timer !== undefined) { clearTimeout(timer); timer = undefined; }
      window.removeEventListener('wheel', stop);
      window.removeEventListener('touchstart', stop);
      window.removeEventListener('keydown', stop);
      if (this.detailScrollRestoreCleanup === cleanup) this.detailScrollRestoreCleanup = null;
    };
    const apply = () => {
      if (this.destroyed || !this.detailFor()) { cleanup(); return; }
      window.scrollTo({ top, left: 0, behavior: 'auto' });
      attempts++;
      if (Math.abs(window.scrollY - top) <= 2 || attempts >= 14) { cleanup(); return; }
      timer = setTimeout(apply, 120);
    };
    window.addEventListener('wheel', stop, { passive: true });
    window.addEventListener('touchstart', stop, { passive: true });
    window.addEventListener('keydown', stop);
    this.detailScrollRestoreCleanup = cleanup;
    apply();
  }
  private takeDetailScrollRestore(): number | null {
    if (typeof window === 'undefined') return null;
    try {
      const raw = sessionStorage.getItem('wtv-detail-scroll');
      if (!raw) return null;
      sessionStorage.removeItem('wtv-detail-scroll');
      const parsed = JSON.parse(raw) as { path?: unknown; y?: unknown; at?: unknown };
      if (typeof parsed.path !== 'string' || typeof parsed.y !== 'number' || typeof parsed.at !== 'number') return null;
      if (parsed.path !== window.location.pathname || Date.now() - parsed.at > 30 * 60 * 1000) return null;
      return parsed.y > 0 ? parsed.y : null;
    } catch { return null; }
  }

  private rememberCatalogNavigationContext(focusKey: string): Record<string, unknown> {
    this.catalogLinkScrollY = window.scrollY;
    this.viewState.catalogReturnScrollY.set(Math.round(window.scrollY));
    const state = this.contentNavigationState(focusKey);
    const context = state['catalogContext'] as CatalogNavigationContext | undefined;
    if (context) context.scrollY = Math.round(window.scrollY);
    window.history.replaceState({ ...window.history.state, ...state }, '', window.location.href);
    return state;
  }

  rememberCatalogContext(event: MouseEvent, focusKey: string): void {
    const target = event.currentTarget as HTMLAnchorElement;
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || !target?.href) return;
    this.rememberCatalogNavigationContext(focusKey);
  }

  private restorePendingCatalogScroll(): void {
    const top = this.pendingCatalogScrollY;
    if (top === null) return;
    this.pendingCatalogScrollY = null;
    this.focusAfterRender(() => {
      if (!this.destroyed) window.scrollTo({ top, left: 0, behavior: 'auto' });
    });
  }

  private restoreFocusKey(key?: string): void {
    this.pendingFocusKey = key || null;
  }

  private tryRestorePendingFocus(): void {
    const key = this.pendingFocusKey;
    if (!key) return;
    let attempts = 0;
    const restore = () => {
      if (this.pendingFocusKey !== key) return;
      const target = this.focusTargetForKey(key);
      if (!target?.isConnected) return;
      if (document.activeElement !== target) target.focus();
      requestAnimationFrame(() => {
        if (this.pendingFocusKey !== key) return;
        const currentTarget = this.focusTargetForKey(key);
        if (currentTarget?.isConnected && document.activeElement === currentTarget) {
          this.pendingFocusKey = null;
          return;
        }
        if (++attempts < 6) restore();
      });
    };
    this.focusAfterRender(() => requestAnimationFrame(() => requestAnimationFrame(restore)));
  }

  private resolveRouteSelection(sourceId: string, kind: CatalogKind, itemId: string, legacy = false): void {
    const key = `${sourceId}:${kind}:${itemId}:${this.router.url.split('?')[0]}`;
    if (key === this.resolvedRouteKey) return;
    this.resolvedRouteKey = key;
    this.versionSelectionGeneration++;
    const generation = ++this.routeResolveGeneration;
    this.itemsRequest?.unsubscribe();
    this.episodesRequest?.unsubscribe(); this.metadataRequest?.unsubscribe(); this.metadataSeasonRequest?.unsubscribe(); this.versionsRequest?.unsubscribe();
    this.detailFor.set(null); this.episodesFor.set(null); this.episodes.set([]); this.versionsCursorValue = '';
    this.api.item(sourceId, kind, itemId).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: item => {
        if (generation !== this.routeResolveGeneration || this.source()?.id !== sourceId || this.routeRef()?.id !== item.id) return;
        this.presentDetail(item);
        void this.canonicalizeDetailUrl(item, legacy, generation);
      },
      error: err => {
        if (generation !== this.routeResolveGeneration || this.source()?.id !== sourceId) return;
        if (err instanceof HttpErrorResponse && err.status === 503 && err.error?.error?.code === 'CATALOG_NOT_READY') {
          this.error.set('El catálogo se está preparando.');
          return;
        }
        if (err instanceof HttpErrorResponse && err.status === 404) this.error.set('Este contenido o la fuente solicitada ya no están disponibles.');
        else this.error.set('No se pudo cargar el contenido.');
      },
    });
  }

  private async canonicalizeDetailUrl(item: CatalogItem, legacy: boolean, generation: number): Promise<void> {
    const source = this.source();
    if (!source) return;
    const origin = await this.contentRoutes.origin(source.id);
    if (generation !== this.routeResolveGeneration || this.source()?.id !== source.id) return;
    const season = this.route.snapshot.queryParamMap.get(legacy ? 'season' : 'temporada');
    const base = await this.contentRoutes.item(source, item);
    const target = item.kind === 'series' && season !== null && /^[0-9]{1,6}$/.test(season)
      ? `${base}&temporada=${encodeURIComponent(season)}` : base;
    const current = this.router.url;
    const expectedOrigin = `o=${origin}`;
    if (legacy || !current.startsWith(target.split('?')[0]) || !current.includes(expectedOrigin) || current !== target) {
      await this.router.navigateByUrl(target, { replaceUrl: true, state: this.contentNavigationState() });
    }
  }

  retryContent(): void {
    if (this.isContentDetailRoute()) {
      this.resolvedRouteKey = '';
      this.handleContentRoute();
    } else if (this.catalogLinkRejected) {
      this.catalogLinkRejected = false;
      this.lastAppliedCatalogRoute = '';
      this.handleContentRoute();
    } else this.loadItems();
  }

  initials(): string { return (this.auth.user()?.username || 'W').slice(0, 2).toUpperCase(); }
  displayTitle(title: string, kind: CatalogKind | PlaybackKind): string {
    return displayMediaTitle(title, kind);
  }

  qualityLabel(item: CatalogItem): string { return inferMediaQuality(item.title); }

  private liveLayoutStorageKey(userId: string): string | null { return this.storage.key('live-layout', userId); }

  private restoreLiveLayoutPreference(): void {
    const userId = this.auth.user()?.id;
    if (!userId) return;
    const value = this.storage.readJson(this.liveLayoutStorageKey(userId), (raw): 'grid' | 'list' | 'guide' | null => raw === 'grid' || raw === 'list' || raw === 'guide' ? raw : null);
    if (value) this.liveLayout.set(value);
  }

  private saveLiveLayoutPreference(): void {
    const userId = this.auth.user()?.id;
    if (userId) this.storage.writeJson(this.liveLayoutStorageKey(userId), this.liveLayout());
  }

  private startSectionStorageKey(userId: string): string | null { return this.storage.key('start-section', userId); }

  private restoreStartSectionPreference(): void {
    const userId = this.auth.user()?.id;
    if (!userId) return;
    const value = this.storage.readJson(this.startSectionStorageKey(userId), (raw): StartSection | null =>
      raw === 'home' || raw === 'live' || raw === 'movie' || raw === 'series' ? raw : null);
    if (value) this.startSection.set(value);
  }

  chooseStartSection(section: StartSection): void {
    this.startSection.set(section);
    const userId = this.auth.user()?.id;
    if (userId) this.storage.writeJson(this.startSectionStorageKey(userId), section);
  }

  private catalogSortStorageKey(userId: string): string | null { return this.storage.key('catalog-sort', userId); }

  private restoreCatalogSortPreference(): void {
    const userId = this.auth.user()?.id;
    if (!userId) return;
    const stored = this.storage.readJson(this.catalogSortStorageKey(userId), (raw): Record<CatalogKind, CatalogSort> | null => {
      if (!raw || typeof raw !== 'object') return null;
      const value = raw as Record<string, unknown>;
      const valid = (item: unknown): item is CatalogSort => item === 'default' || item === 'az' || item === 'za';
      if (!valid(value['live']) || !valid(value['movie']) || !valid(value['series'])) return null;
      return { live: value['live'], movie: value['movie'], series: value['series'] };
    });
    if (stored) this.catalogSort.set(stored);
  }

  catalogSortLabel(): string {
    const section = this.section();
    const value = section === 'live' || section === 'movie' || section === 'series' ? this.catalogSort()[section] : 'default';
    return value === 'az' ? 'A-Z' : value === 'za' ? 'Z-A' : 'Orden';
  }

  catalogSortFullLabel(): string {
    const label = this.catalogSortLabel();
    return label === 'Orden' ? 'orden predeterminado' : `orden ${label}`;
  }

  cycleCatalogSort(): void {
    const section = this.section();
    if (section !== 'live' && section !== 'movie' && section !== 'series') return;
    const current = this.catalogSort()[section];
    const next: CatalogSort = current === 'default' ? 'az' : current === 'az' ? 'za' : 'default';
    this.catalogSort.update(values => ({ ...values, [section]: next }));
    const userId = this.auth.user()?.id;
    if (userId) this.storage.writeJson(this.catalogSortStorageKey(userId), this.catalogSort());
  }

  toggleLiveLayout(layout: 'grid' | 'list' | 'guide'): void {
    const wasGuide = this.liveLayout() === 'guide';
    this.liveLayout.set(layout);
    this.saveLiveLayoutPreference();
    const isGuide = layout === 'guide';
    if (this.section() === 'live' && this.liveView() === 'all' && wasGuide !== isGuide) {
      this.page.set(1);
      void this.navigateCatalogRoute(false, true);
      return;
    }
    if (isGuide && this.section() === 'live') this.loadMoreLiveGuides();
  }

  currentCategoryLabel(): string {
    if (this.categoryId()) return this.categoryName(this.categoryId());
    return this.categoriesLoading() ? 'Cargando…' : this.section() === 'live' ? 'Todos los grupos' : 'Todas las categorías';
  }

  openCategoryBrowser(trigger?: EventTarget | null): void {
    if (this.categoryBrowserOpen()) return;
    this.categoryBrowserTrigger = trigger instanceof HTMLElement
      ? trigger
      : document.activeElement instanceof HTMLElement ? document.activeElement : null;
    this.categoryBrowserOpen.set(true);
  }

  closeCategoryBrowser(restoreFocus = true): void {
    if (!this.categoryBrowserOpen()) return;
    this.categoryBrowserOpen.set(false);
    const trigger = this.categoryBrowserTrigger;
    this.categoryBrowserTrigger = null;
    if (restoreFocus) this.restoreFocus(trigger);
  }

  chooseCategoryFromBrowser(id: string): void {
    const current = this.categoryId();
    const trigger = this.categoryBrowserTrigger;
    this.categoryBrowserOpen.set(false);
    this.categoryBrowserTrigger = null;
    if (id !== current) this.chooseCategory(id);
    if (trigger) this.restoreFocus(trigger);
  }

  @HostListener('document:keydown', ['$event'])
  handleGlobalSearchShortcut(event: KeyboardEvent): void {
    if (!this.source() || this.isContentDetailRoute() || this.confirmDeleteSource() || this.pendingLibraryAction() || this.categoryBrowserOpen()) return;
    const target = event.target as HTMLElement | null;
    const typing = !!target && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));
    const key = event.key.toLowerCase();
    if ((event.ctrlKey || event.metaKey) && !event.altKey && key === 'k') {
      event.preventDefault();
      if (this.searchOpen()) this.closeGlobalSearch();
      else this.openGlobalSearch();
      return;
    }
    if (event.key === '/' && !typing && !event.ctrlKey && !event.metaKey && !event.altKey) {
      event.preventDefault();
      this.openGlobalSearch();
    }
  }

  openGlobalSearch(trigger?: EventTarget | null): void {
    if (!this.source() || this.searchOpen()) return;
    this.searchTriggerElement = trigger instanceof HTMLElement
      ? trigger
      : document.activeElement instanceof HTMLElement ? document.activeElement : null;
    this.searchOpen.set(true);
  }

  closeGlobalSearch(restoreFocus = true): void {
    if (!this.searchOpen()) return;
    this.searchOpen.set(false);
    const trigger = this.searchTriggerElement;
    this.searchTriggerElement = null;
    if (restoreFocus) this.restoreFocus(trigger);
  }

  async openSearchResult(item: CatalogItem): Promise<void> {
    const source = this.source();
    if (!source) return;
    this.catalogLinkScrollY = window.scrollY;
    this.closeGlobalSearch(false);
    if (item.kind === 'live') this.rememberLiveRecent(item);
    try {
      const target = await this.contentRoutes.item(source, item);
      await this.router.navigateByUrl(target, { state: this.contentNavigationState(item.kind + ':' + item.id) });
    } catch {
      this.error.set('No se pudo abrir el resultado.');
    }
  }

  async openCatalogDetail(item: CatalogItem): Promise<void> {
    const source = this.source();
    if (!source) return;
    const state = this.rememberCatalogNavigationContext(item.kind + ':' + item.id);
    try {
      const target = await this.contentRoutes.item(source, item);
      await this.router.navigateByUrl(target, { state });
    } catch {
      this.error.set('No se pudo abrir la ficha del título.');
    }
  }

  openCatalogSearch(section: 'live' | 'movie' | 'series', query: string): void {
    const text = query.trim().slice(0, 150);
    this.closeGlobalSearch(false);
    this.clearLiveGuide();
    this.searchTask.cancel();
    this.cancelSavedLiveChannels();
    this.facetGeneration++;
    this.categoryRequest?.unsubscribe();
    this.itemsRequest?.unsubscribe();
    this.catalogWatch?.unsubscribe();
    this.categoriesLoading.set(false);
    if (this.busy() && ['live', 'movie', 'series'].includes(this.section())) this.busy.set(false);
    this.resetLoadMoreState();
    this.viewState.catalogCacheKey.set('');
    this.otherContent.set(false);
    this.viewState.discoveryMode.set(false);
    this.viewState.discoveryGenre.set('');
    this.viewState.discoverySearch.set('');
    this.viewState.discoverySearchDraft.set('');
    this.viewState.discoveryCursors.set([]);
    this.viewState.discoveryNextCursor.set('');
    this.viewState.discoveryHasMore.set(false);
    this.viewState.discoveryPartial.set(false);
    this.section.set(section);
    this.search.set(text);
    this.searchDraft.set(text);
    this.categoryId.set('');
    this.languageId.set('');
    this.catalogLanguageAuto = false;
    this.liveView.set('all');
    this.page.set(1);
    this.error.set('');
    this.catalogNavigationNotice.set('');
    this.catalogRecoveryAvailable.set(false);
    this.items.set([]);
    this.total.set(0);
    void this.navigateCatalogRoute(false, true);
  }

  openHome(event: MouseEvent): void {
    if (event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    this.selectSection('home');
  }

  private async currentCatalogUrl(section = this.section()): Promise<string> {
    const state = {
      section,
      search: this.search(),
      languageId: this.languageId(),
      languageAll: !this.languageId(),
      categoryId: this.categoryId(),
      page: this.page(),
      otherContent: this.otherContent(),
      discoveryMode: this.viewState.discoveryMode(),
      discoveryGenre: this.viewState.discoveryGenre(),
      discoverySearch: this.viewState.discoverySearch(),
      liveView: this.liveView(),
    };
    const source = this.source();
    const origin = source && ['live', 'movie', 'series'].includes(section) ? await this.contentRoutes.origin(source.id) : null;
    return this.contentRoutes.catalogUrl(state, origin);
  }

  private async navigateCatalogRoute(replaceUrl = false, loadAfterNavigation = false): Promise<boolean> {
    const generation = ++this.catalogNavigationGeneration;
    const target = await this.currentCatalogUrl();
    if (generation !== this.catalogNavigationGeneration) return false;
    if (target === this.router.url) {
      if (loadAfterNavigation) this.loadSelectedSection();
      return false;
    }
    this.pendingCatalogUrl = target;
    this.pendingCatalogNeedsLoad = loadAfterNavigation;
    const navigated = await this.router.navigateByUrl(target, { replaceUrl, state: this.catalogHistoryState() });
    if (!navigated && this.pendingCatalogUrl === target) { this.pendingCatalogUrl = null; this.pendingCatalogNeedsLoad = false; }
    return navigated;
  }

  private catalogHistoryState(): Record<string, unknown> {
    const userId = this.auth.user()?.id;
    const context = userId ? this.viewState.captureContext(userId) : null;
    if (context) context.liveView = this.liveView();
    return context ? { catalogContext: context } : {};
  }

  private loadSelectedSection(): void {
    const section = this.section();
    if (section === 'settings') { this.loadTraktStatus(); this.loadOpenSubtitlesStatus(); this.loadAdminUsers(); this.loadAccountSessions(); }
    if (section === 'home' && this.source()) this.loadHome();
    else if (['live', 'movie', 'series'].includes(section) && this.source()) this.loadCatalog();
    else if (section === 'favorites') { this.loadFavorites(); this.loadProgress(); this.loadLists(); }
    if (this.source() && (section === 'settings' || section === 'favorites')) this.pollCatalogStatus();
  }

  selectSection(section: LibrarySection): void {
    this.favoriteActionError.set('');
    this.clearLiveGuide();
    this.guideBatch.cancel();
    this.searchTask.cancel();
    if (section !== this.section()) {
      this.cancelSavedLiveChannels();
      this.facetGeneration++;
      this.categoryRequest?.unsubscribe();
      this.itemsRequest?.unsubscribe();
      this.catalogWatch?.unsubscribe();
      this.categoriesLoading.set(false);
      if (this.busy() && ['live', 'movie', 'series'].includes(this.section())) this.busy.set(false);
      this.resetLoadMoreState();
      this.viewState.catalogCacheKey.set('');
      this.otherContent.set(false);
      const wasDiscoveryType = this.section() === 'movie' || this.section() === 'series';
      const isDiscoveryType = section === 'movie' || section === 'series';
      this.search.set(''); this.searchDraft.set(''); this.categoryId.set(''); this.languageId.set(''); this.page.set(1);
      this.catalogLanguageAuto = false;
      if (section === 'live' || section === 'movie' || section === 'series') this.applyDefaultCatalogLanguage();
      if (wasDiscoveryType && isDiscoveryType) {
        this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); this.viewState.discoveryPartial.set(false); this.items.set([]);
      }
    }
    if (section !== 'movie' && section !== 'series') {
      this.viewState.discoveryMode.set(false); this.viewState.discoveryGenre.set(''); this.viewState.discoverySearch.set(''); this.viewState.discoverySearchDraft.set(''); this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); this.viewState.discoveryPartial.set(false);
    }
    this.section.set(section); this.error.set('');
    this.catalogNavigationNotice.set('');
    this.catalogRecoveryAvailable.set(false);
    void this.navigateCatalogRoute(false, true);
  }

  loadAdminUsers(force = false): void {
    if (this.auth.user()?.role !== 'admin' || !this.runtimeSupports('admin-users')) return;
    if (this.adminUsersLoading() || (!force && this.adminUsersLoaded())) return;
    this.adminUsersLoading.set(true);
    this.adminUsersError.set('');
    this.api.adminUsers().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ users }) => {
        this.adminUsers.set(users);
        this.adminUsersLoaded.set(true);
        this.adminUsersLoading.set(false);
        if (this.adminUserId() && !users.some(user => user.id === this.adminUserId())) this.adminUserId.set('');
      },
      error: err => {
        this.adminUsersLoading.set(false);
        this.adminUsersError.set(this.safeMessage(err, 'No se pudieron cargar las cuentas.'));
      },
    });
  }

  chooseAdminUser(id: string): void { this.adminUserId.set(id); this.adminError.set(''); this.adminNotice.set(''); }
  setAdminPassword(value: string): void { this.adminPassword.set(value); this.adminError.set(''); this.adminNotice.set(''); }
  setAdminPasswordConfirm(value: string): void { this.adminPasswordConfirm.set(value); this.adminError.set(''); this.adminNotice.set(''); }

  adminResetMessage(): string {
    const user = this.adminUsers().find(candidate => candidate.id === this.adminUserId());
    if (!user) return '';
    return user.id === this.auth.user()?.id
      ? `Se restablecerá la contraseña de «${user.username}» y se cerrarán todas sus sesiones, incluida la actual. Tendrás que iniciar sesión de nuevo.`
      : `Se restablecerá la contraseña de «${user.username}» y se cerrarán todas sus sesiones abiertas.`;
  }

  askAdminReset(): void {
    if (!this.adminCanSubmit()) return;
    this.adminConfirmOpen.set(true);
  }

  cancelAdminReset(): void { this.adminConfirmOpen.set(false); }

  confirmAdminReset(): void {
    const target = this.adminUsers().find(candidate => candidate.id === this.adminUserId());
    const password = this.adminPassword(), confirmation = this.adminPasswordConfirm();
    this.adminConfirmOpen.set(false);
    if (!target || !this.adminCanSubmit()) return;
    this.adminBusy.set(true); this.adminError.set(''); this.adminNotice.set('');
    this.api.resetAdminUserPassword(target.id, password, confirmation).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.adminBusy.set(false);
        this.adminPassword.set(''); this.adminPasswordConfirm.set('');
        if (target.id === this.auth.user()?.id) {
          this.auth.expire();
          void this.router.navigateByUrl('/login', { state: { loginNotice: 'Contraseña actualizada. Inicia sesión con la nueva contraseña.' } });
          return;
        }
        this.adminNotice.set(`Contraseña de «${target.username}» actualizada. Se cerraron sus sesiones.`);
      },
      error: err => {
        this.adminBusy.set(false);
        this.adminError.set(this.safeMessage(err, 'No se pudo restablecer la contraseña.'));
      },
    });
  }

  loadAccountSessions(force = false): void {
    if (!this.runtimeSupports('device-sessions')) return;
    if (this.accountSessionsLoading() || (!force && this.accountSessionsLoaded())) return;
    this.accountSessionsLoading.set(true);
    this.accountSessionsError.set('');
    this.api.accountSessions().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ sessions }) => {
        this.accountSessions.set(sessions);
        this.accountSessionsLoaded.set(true);
        this.accountSessionsLoading.set(false);
        const pending = this.accountSessionConfirm();
        if (pending && !sessions.some(session => session.id === pending.id)) this.accountSessionConfirm.set(null);
      },
      error: err => {
        this.accountSessionsLoading.set(false);
        this.accountSessionsError.set(this.safeMessage(err, 'No se pudieron cargar las sesiones.'));
      },
    });
  }

  accountSessionLabel(session: AccountSession): string {
    if (session.kind === 'device') return session.deviceName || 'Dispositivo';
    return 'Navegador';
  }

  accountSessionDateLabel(value: string): string {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return '';
    return new Intl.DateTimeFormat('es-ES', { day: 'numeric', month: 'short', year: 'numeric' }).format(date);
  }

  revokeAccountSessionMessage(): string {
    const target = this.accountSessionConfirm();
    if (!target) return '';
    if (target.current) return 'Se cerrará tu sesión actual y volverás al inicio de sesión.';
    if (target.kind === 'device') return `Se cerrará la sesión de «${this.accountSessionLabel(target)}». El dispositivo tendrá que iniciar sesión de nuevo.`;
    return 'Se cerrará esa sesión de navegador.';
  }

  requestRevokeAccountSession(session: AccountSession): void {
    if (this.accountSessionBusyId()) return;
    this.accountSessionConfirm.set(session);
  }

  cancelRevokeAccountSession(): void { this.accountSessionConfirm.set(null); }

  confirmRevokeAccountSession(): void {
    const target = this.accountSessionConfirm();
    this.accountSessionConfirm.set(null);
    if (!target || this.accountSessionBusyId()) return;
    this.accountSessionBusyId.set(target.id);
    this.accountSessionsError.set('');
    this.accountSessionsNotice.set('');
    this.api.revokeAccountSession(target.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.accountSessionBusyId.set('');
        if (target.current) {
          this.auth.expire();
          void this.router.navigateByUrl('/login', { state: { loginNotice: 'La sesión se ha cerrado.' } });
          return;
        }
        this.accountSessions.update(sessions => sessions.filter(session => session.id !== target.id));
        this.accountSessionsNotice.set(`Sesión cerrada: ${this.accountSessionLabel(target)}.`);
      },
      error: err => {
        this.accountSessionBusyId.set('');
        this.accountSessionsError.set(this.safeMessage(err, 'No se pudo cerrar la sesión.'));
      },
    });
  }

  loadTraktStatus(refresh = false): void {
    const current = this.traktStatus();
    if (current) this.traktStatusPrevious.set({ status: current, checkedAt: this.traktStatusCheckedAt() || new Date().toISOString() });
    // Keep the last known status on screen while a refresh is in flight so the
    // settings card does not collapse and then redraw after connecting.
    if (!current) this.traktStatusUnavailable.set(false);
    this.traktStatusLoading.set(true);
    this.traktStatusRequest?.unsubscribe();
    this.traktStatusRequest = this.api.traktStatus(refresh).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: status => {
        this.traktStatus.set(status);
        this.traktStatusCheckedAt.set(new Date().toISOString());
        this.traktStatusUnavailable.set(false);
        this.traktStatusLoading.set(false);
        if (this.traktError().startsWith('No se pudo comprobar Trakt')) this.traktError.set('');
      },
      error: () => {
        this.traktStatusUnavailable.set(!this.traktStatus());
        this.traktStatusLoading.set(false);
        if (this.traktStatus() && refresh) this.traktError.set('No se pudo comprobar Trakt; se muestra el último estado conocido.');
      },
    });
  }

  loadOpenSubtitlesStatus(): void {
    const hadStatus = !!this.opensubtitlesStatus();
    this.opensubtitlesLoading.set(true);
    this.opensubtitlesStatusRequest?.unsubscribe();
    this.opensubtitlesStatusRequest = this.api.opensubtitlesStatus().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: status => {
        this.opensubtitlesStatus.set(status);
        this.opensubtitlesLoading.set(false);
        this.opensubtitlesUnavailable.set(false);
        if (this.opensubtitlesError().startsWith('No se pudo comprobar')) this.opensubtitlesError.set('');
      },
      error: () => {
        this.opensubtitlesUnavailable.set(!hadStatus);
        this.opensubtitlesLoading.set(false);
        if (hadStatus) this.opensubtitlesError.set('No se pudo comprobar OpenSubtitles; se muestra el último estado conocido.');
      },
    });
  }

  openSubtitlesStateLabel(status: OpenSubtitlesStatus): string {
    return status.connected ? 'Conectado' : 'Sin conectar';
  }

  openSubtitlesDescription(status: OpenSubtitlesStatus): string {
    if (status.connected) return 'Los subtítulos se buscarán y cargarán automáticamente para el episodio o película actual según tu idioma preferido.';
    return 'Introduce tu clave API de OpenSubtitles. Se guardará cifrada solo en tu cuenta y se usará la cuota de descargas asociada a la clave.';
  }

  setOpenSubtitlesApiKey(value: string): void {
    this.opensubtitlesApiKey.set(value);
    this.opensubtitlesError.set('');
  }

  canConnectOpenSubtitles(): boolean {
    return !!this.opensubtitlesStatus() && !this.opensubtitlesBusy() && !!this.opensubtitlesApiKey().trim();
  }

  connectOpenSubtitles(): void {
    if (!this.canConnectOpenSubtitles()) return;
    const apiKey = this.opensubtitlesApiKey().trim();
    this.opensubtitlesBusy.set(true);
    this.opensubtitlesError.set('');
    this.opensubtitlesNotice.set('');
    this.api.connectOpenSubtitles(apiKey).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: status => {
        this.opensubtitlesStatus.set(status);
        this.opensubtitlesApiKey.set('');
        this.opensubtitlesUnavailable.set(false);
        this.opensubtitlesNotice.set('OpenSubtitles conectado.');
        this.opensubtitlesBusy.set(false);
      },
      error: err => {
        this.opensubtitlesBusy.set(false);
        this.opensubtitlesError.set(this.safeMessage(err, 'No se pudo conectar OpenSubtitles. Revisa usuario y contraseña.'));
      },
    });
  }

  disconnectOpenSubtitles(): void {
    if (this.opensubtitlesBusy()) return;
    this.opensubtitlesBusy.set(true);
    this.opensubtitlesError.set('');
    this.opensubtitlesNotice.set('');
    this.api.disconnectOpenSubtitles().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.opensubtitlesStatus.set({ connected: false, state: 'disconnected' });
        this.opensubtitlesApiKey.set('');
        this.opensubtitlesNotice.set('OpenSubtitles desconectado.');
        this.opensubtitlesBusy.set(false);
      },
      error: err => {
        this.opensubtitlesBusy.set(false);
        this.opensubtitlesError.set(this.safeMessage(err, 'No se pudo desconectar OpenSubtitles.'));
      },
    });
  }

  traktStateLabel(status: TraktStatus): string {
    switch (status.state) {
      case 'not_configured': return 'No configurado';
      case 'configuration_required': return 'Configuración pendiente';
      case 'disconnected': return 'Sin vincular';
      case 'authorization_in_progress': return 'Autorización pendiente';
      case 'connected': return 'Vinculado';
      case 'sync_pending': return 'Sincronización pendiente';
      case 'degraded': return 'Error de sincronización';
      case 'reauthorization_required': return 'Nueva autorización';
      default: return 'Estado no disponible';
    }
  }

  traktHealthDescription(status: TraktStatus): string {
    if (status.state === 'not_configured') return 'Configura Trakt para sincronizar el progreso.';
    if (status.state === 'configuration_required') return 'Falta configuración; el progreso local se conserva.';
    if (status.state === 'disconnected') return 'Conecta Trakt para sincronizar el progreso.';
    if (status.state === 'authorization_in_progress') return 'Introduce el código en Trakt.';
    if (status.health === 'reauthorization_required') return 'Vuelve a vincular Trakt. El progreso local se conserva.';
    if (status.health === 'degraded') return `Trakt: ${this.traktHealthCauseLabel(status.healthCause)}. Progreso guardado.`;
    if (status.syncState === 'pending') return 'Progreso pendiente de envío; se conserva localmente.';
    if (status.syncState === 'failed') return 'Falló el envío. El progreso se conserva localmente.';
    if (status.health === 'healthy') return '';
    return 'Sin comprobación reciente.';
  }

  private traktHealthCauseLabel(cause: string): string {
    switch (cause) {
      case 'network_error': return 'error de red';
      case 'rate_limited': return 'límite de solicitudes';
      case 'remote_unavailable': return 'servicio remoto no disponible';
      case 'authorization_required': return 'autorización requerida';
      case 'remote_rejected': return 'rechazo remoto';
      case 'invalid_response': return 'respuesta no válida';
      case 'token_unavailable': return 'token no disponible';
      case 'storage_unavailable': return 'almacenamiento temporal no disponible';
      case 'none': return 'sin errores conocidos';
      default: return 'sin observación disponible';
    }
  }

  private setTraktDisconnectedStatus(): void {
    const status = this.traktStatus() || this.traktStatusPrevious()?.status;
    if (!status) return;
    const disconnected: TraktStatus = {
      ...status,
      connected: false,
      state: status.configured ? 'disconnected' : 'not_configured',
      health: 'unknown',
      healthCause: 'unknown',
      healthObservedAt: null,
      healthExpiresAt: null,
      syncState: 'idle',
    };
    this.traktStatus.set(disconnected);
    this.traktStatusCheckedAt.set(new Date().toISOString());
    this.traktStatusUnavailable.set(false);
  }

  connectTrakt(): void {
    if (this.traktBusy() || !this.traktStatus()?.configured) return;
    this.traktBusy.set(true);
    void this.traktDeviceAuth.start().then(ok => {
      this.traktBusy.set(false);
      if (!ok) this.cancelTraktPreference();
    });
  }

  cancelTraktConnect(): void {
    if (this.traktBusy()) return;
    this.traktBusy.set(true);
    void this.traktDeviceAuth.cancel().then(ok => {
      this.traktBusy.set(false);
      if (ok) { this.cancelTraktPreference(); this.loadTraktStatus(true); }
    });
  }

  disconnectTrakt(): void {
    if (this.traktBusy()) return;
    this.traktBusy.set(true); this.traktError.set('');
    this.api.disconnectTrakt().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => { this.traktDeviceAuth.reset(); this.setTraktDisconnectedStatus(); this.traktBusy.set(false); this.cancelTraktPreference(); this.progressPreference.set('local'); this.progressPreferenceDraft.set('local'); this.progressSourceNotice.set('Progreso guardado en WalacTV.'); this.loadProgress(true); },
      error: () => { this.traktBusy.set(false); this.traktError.set('No se pudo desconectar Trakt.'); },
    });
  }

  private cancelTraktPreference(): void {
    if (!this.traktDeviceAuth.hasPreferenceRequest()) return;
    this.traktDeviceAuth.clearPreferenceRequest();
    this.progressPreferenceDraft.set(this.progressPreference());
  }

  checkTraktNow(): void {
    if (!this.traktDevice() || this.traktChecking() || this.traktBusy()) return;
    this.traktDeviceAuth.checkNow();
  }

  private setTraktConnectedStatus(): void {
    const current = this.traktStatus() || this.traktStatusPrevious()?.status;
    const degraded = current?.health === 'degraded';
    this.traktStatus.set({
      configured: current?.configured ?? true,
      connected: true,
      state: 'connected',
      health: degraded ? 'degraded' : 'unknown',
      healthCause: degraded ? current!.healthCause : 'unknown',
      healthObservedAt: null,
      healthExpiresAt: null,
      syncState: 'idle',
    });
    this.traktStatusCheckedAt.set(new Date().toISOString());
    this.traktStatusUnavailable.set(false);
    this.traktStatusLoading.set(false);
  }

  chooseProviderSourceType(type: 'xtream' | 'm3u'): void {
    if (this.busy() || this.providerSourceType === type) return;
    this.providerSourceType = type;
    this.error.set('');
  }

  canConnect(): boolean {
    if (this.busy()) return false;
    if (this.providerSourceType === 'm3u') return !!this.providerPlaylistUrl.trim() && Number.isInteger(this.providerMaxConnections) && this.providerMaxConnections >= 1 && this.providerMaxConnections <= 64;
    return !!this.providerServerUrl.trim() && !!this.providerUsername && !!this.providerPassword;
  }

  connect(): void {
    if (!this.canConnect()) return;
    const payload = this.providerSourceType === 'm3u'
      ? { sourceType: 'm3u' as const, playlistUrl: this.providerPlaylistUrl.trim(), maxConnections: this.providerMaxConnections }
      : { sourceType: 'xtream' as const, serverUrl: this.providerServerUrl.trim(), username: this.providerUsername, password: this.providerPassword };
    this.busy.set(true); this.error.set('');
    this.api.connect(payload).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: source => { this.cancelSavedLiveChannels(); this.providerSourceType = 'xtream'; this.providerServerUrl = ''; this.providerUsername = ''; this.providerPassword = ''; this.providerPlaylistUrl = ''; this.providerMaxConnections = 1; this.sourceMaxConnectionsError.set(''); this.sourceMaxConnectionsNotice.set(''); this.viewState.setSourceId(source.id); this.resetHomeForSource(); this.languages.set([]); this.catalogStatus.set(null); this.contentUrls.set({}); this.favorites.set([]); this.progress.set([]); this.libraryStates.set({}); this.watchedMovieKeys.set(new Set()); this.watchedSeriesKeys.set(new Set()); this.seriesFollows.set([]); this.seriesFollowsLoaded.set(false); this.seriesWatchBusyKeys.set({}); this.seriesWatchErrors.set({}); this.source.set(source); this.sources.set([source]); this.notice.set(source.label === 'Lista M3U' ? 'Lista M3U conectada.' : 'Cuenta conectada.'); const section = this.section(); if (section === 'home') { this.loadProgress(true); this.loadHome(); this.loadFavorites(); } else { if (section === 'live' || section === 'movie' || section === 'series') this.applyDefaultCatalogLanguage(); else this.catalogLanguageAuto = false; this.loadCatalog(); this.loadLibrary(true); } this.pollCatalogStatus(); },
      error: err => { this.providerPassword = ''; this.error.set(this.safeMessage(err, payload.sourceType === 'm3u' ? 'No se pudo conectar. Revisa la URL de la lista.' : 'No se pudo conectar. Revisa el servidor y las credenciales.')); this.busy.set(false); },
      complete: () => this.busy.set(false),
    });
  }

  saveSourceMaxConnections(rawValue: string | number): void {
    const source = this.source();
    if (!source || source.kind !== 'm3u' || this.sourceMaxConnectionsBusy()) return;
    const maxConnections = Number(rawValue);
    this.sourceMaxConnectionsNotice.set('');
    if (!Number.isInteger(maxConnections) || maxConnections < 1 || maxConnections > 64) {
      this.sourceMaxConnectionsError.set('Usa un número entero entre 1 y 64.');
      return;
    }
    this.sourceMaxConnectionsError.set('');
    this.sourceMaxConnectionsBusy.set(true);
    this.api.updateSourceMaxConnections(source.id, maxConnections).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: updated => {
        this.source.set(updated);
        this.sources.update(list => list.map(item => item.id === updated.id ? updated : item));
        this.sourceMaxConnectionsBusy.set(false);
        this.sourceMaxConnectionsNotice.set(`Conexiones simultáneas actualizadas a ${updated.maxConnections || maxConnections}.`);
      },
      error: err => {
        this.sourceMaxConnectionsBusy.set(false);
        this.sourceMaxConnectionsError.set(this.safeMessage(err, 'No se pudieron actualizar las conexiones simultáneas.'));
      },
    });
  }

  disconnect(): void {
    const source = this.source(); if (!source || this.busy()) return;
    this.busy.set(true); this.api.removeSource(source.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.confirmDeleteSource.set(false); this.deleteTrigger = null; this.focusAfterRender(() => this.mainContent?.nativeElement.focus()); this.error.set('');
        const removedFollowIDs = this.seriesFollows().filter(follow => follow.sourceId === source.id).map(follow => follow.id);
        this.seriesFollows.update(follows => follows.filter(follow => follow.sourceId !== source.id));
        this.seriesContinuations.update(values => { const next = { ...values }; for (const id of removedFollowIDs) delete next[id]; return next; });
        this.cancelSavedLiveChannels(); this.source.set(null); this.sources.set([]); this.viewState.setSourceId(null); this.resetHomeForSource(); this.languages.set([]); this.catalogStatus.set(null); this.sourceMaxConnectionsError.set(''); this.sourceMaxConnectionsNotice.set('');
        this.favorites.set([]); this.progress.set([]); this.libraryStates.set({}); this.watchedMovieKeys.set(new Set()); this.watchedSeriesKeys.set(new Set()); this.libraryActionErrors.set({}); this.libraryStateErrors.set({}); this.seriesFollows.set([]); this.seriesFollowsLoaded.set(false); this.seriesWatchBusyKeys.set({}); this.seriesWatchErrors.set({}); this.contentUrls.set({});
        this.notice.set('Fuente guardada eliminada.');
      },
      error: err => { this.error.set(this.safeMessage(err, 'No se pudo eliminar la fuente.')); this.busy.set(false); },
      complete: () => this.busy.set(false),
    });
  }

  isLiveGuideOpen(item: CatalogItem): boolean {
    const selection = this.liveGuideSelection();
    return !!selection && selection.sourceId === this.source()?.id && selection.channelId === item.id;
  }

  private liveGuideKey(sourceId: string, channelId: string): string { return `${sourceId}:${channelId}`; }

  liveGuideFor(item: CatalogItem): LiveGuide | null {
    this.liveClock();
    const source = this.source();
    if (!source || item.kind !== 'live') return null;
    const key = this.liveGuideKey(source.id, item.id);
    const guide = this.liveGuides()[key];
    if (!guide) return null;
    const fetchedAt = this.liveGuideFetchedAt.get(key);
    if (fetchedAt !== undefined && Date.now() - fetchedAt > LibraryComponent.liveGuideClientTtlMs) return null;
    return guide;
  }

  private liveGuideFailedRecently(key: string, now = Date.now()): boolean {
    const failedAt = this.liveGuideFailedAt.get(key);
    return failedAt !== undefined && now - failedAt < 60_000;
  }

  liveGuideNeedsLoad(item: CatalogItem): boolean {
    const source = this.source();
    if (!source || item.kind !== 'live' || this.liveGuideFor(item)) return false;
    return !this.liveGuideFailedRecently(this.liveGuideKey(source.id, item.id));
  }

  liveGuideCurrent(guide: LiveGuide): LiveGuideProgram | null {
    this.liveClock();
    const now = Date.now();
    const active = (program: LiveGuideProgram): boolean => {
      const starts = Date.parse(program.startsAt), ends = Date.parse(program.endsAt);
      return Number.isFinite(starts) && Number.isFinite(ends) && starts <= now && ends > now;
    };
    if (guide.current && active(guide.current)) return guide.current;
    if (guide.next && active(guide.next)) return guide.next;
    return null;
  }

  liveGuideProgress(program: LiveGuideProgram): number {
    const starts = Date.parse(program.startsAt), ends = Date.parse(program.endsAt);
    if (!Number.isFinite(starts) || !Number.isFinite(ends) || ends <= starts) return 0;
    return Math.min(100, Math.max(0, Math.round((Date.now() - starts) * 100 / (ends - starts))));
  }

  private storeLiveGuide(sourceId: string, channelId: string, guide: LiveGuide): void {
    const key = this.liveGuideKey(sourceId, channelId);
    this.liveGuideFetchedAt.set(key, Date.now());
    this.liveGuides.update(values => ({ ...values, [key]: guide }));
  }

  private refreshLiveGuideClock(): void {
    const now = Date.now();
    this.liveClock.set(now);
    const source = this.source();
    if (now < this.liveGuideCooldownUntil()) return;
    if (!source || this.section() !== 'live' || this.liveView() !== 'all' || this.search().trim() || !this.runtimeSupports('live-guide-batch')) return;
    const stale: string[] = [];
    for (const item of this.visibleCatalogItems()) {
      if (item.kind !== 'live') continue;
      const key = this.liveGuideKey(source.id, item.id);
      const fetchedAt = this.liveGuideFetchedAt.get(key);
      if (fetchedAt !== undefined && now - fetchedAt > LibraryComponent.liveGuideClientTtlMs
        && !this.liveGuideInFlight.has(key) && !this.liveGuidePending.has(key)) stale.push(item.id);
      if (stale.length >= 4) break;
    }
    if (stale.length) this.queueLiveGuides(stale, false);
  }

  prefetchVisibleLiveGuides(items: CatalogItem[]): void {
    if (this.section() !== 'live' || this.liveView() !== 'all' || !this.runtimeSupports('live-guide-batch')) return;
    if (this.liveLayout() !== 'guide' && this.search().trim()) return;
    const live = items.filter(item => item.kind === 'live');
    const selected = this.liveGuideGrouped() ? live : live.slice(0, 8);
    this.queueLiveGuides(selected.map(item => item.id), true);
  }

  prefetchLiveGuide(item: CatalogItem): void {
    if (this.section() !== 'live' || item.kind !== 'live' || !this.runtimeSupports('live-guide-batch')) return;
    this.queueLiveGuides([item.id], false);
  }

  private queueLiveGuides(ids: string[], immediate: boolean): void {
    const source = this.source();
    if (!source) return;
    const now = Date.now();
    if (!immediate && now < this.liveGuideCooldownUntil()) return;
    for (const id of ids) {
      const key = this.liveGuideKey(source.id, id);
      const cached = this.liveGuides()[key];
      const fetchedAt = this.liveGuideFetchedAt.get(key);
      const fresh = cached && (fetchedAt === undefined || now - fetchedAt <= LibraryComponent.liveGuideClientTtlMs);
      if (fresh || this.liveGuideInFlight.has(key)) continue;
      if (this.liveGuideFailedRecently(key, now)) continue;
      this.liveGuidePending.add(key);
    }
    this.guideBatch.schedule(immediate ? 0 : 260);
  }

  loadMoreLiveGuides(): void {
    const source = this.source();
    if (!source || this.section() !== 'live' || this.liveGuidesLoading() || !this.runtimeSupports('live-guide-batch')) return;
    const now = Date.now();
    if (now < this.liveGuideCooldownUntil()) return;
    const untried: string[] = [];
    const retries: string[] = [];
    const batchLimit = this.liveGuideGrouped() ? 24 : 8;
    for (const item of this.visibleCatalogItems()) {
      if (item.kind !== 'live' || this.liveGuideFor(item)) continue;
      const key = this.liveGuideKey(source.id, item.id);
      if (this.liveGuideInFlight.has(key) || this.liveGuidePending.has(key)) continue;
      const failedAt = this.liveGuideFailedAt.get(key);
      if (failedAt !== undefined && now - failedAt < 60_000) continue;
      if (failedAt === undefined) untried.push(key); else retries.push(key);
      if (untried.length >= batchLimit) break;
    }
    const chosen = [...untried, ...retries].slice(0, batchLimit);
    if (!chosen.length) return;
    for (const key of chosen) this.liveGuidePending.add(key);
    this.guideBatch.flush();
  }

  toggleLiveGuide(item: CatalogItem): void {
    if (this.isLiveGuideOpen(item)) {
      this.clearLiveGuide();
      return;
    }
    const source = this.source();
    if (!source || this.section() !== 'live') return;
    this.clearLiveGuide();
    this.liveGuideSelection.set({ sourceId: source.id, channelId: item.id });
    this.loadLiveGuide(item);
  }

  loadLiveGuide(item: CatalogItem): void {
    const source = this.source();
    if (!source || this.section() !== 'live' || this.liveGuideLoading()) return;
    if (!this.isLiveGuideOpen(item)) this.liveGuideSelection.set({ sourceId: source.id, channelId: item.id });
    const cached = this.liveGuideFor(item);
    if (cached) {
      this.liveGuideData.set(cached);
      this.liveGuideError.set('');
      this.liveGuideLoading.set(false);
      return;
    }
    const generation = this.liveGuideGeneration;
    this.liveGuideData.set(null);
    this.liveGuideError.set('');
    this.liveGuideLoading.set(true);
    this.liveGuideRequest = this.api.liveGuide(source.id, item.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: guide => {
        if (generation !== this.liveGuideGeneration || this.source()?.id !== source.id || this.section() !== 'live' || !this.items().some(candidate => candidate.id === item.id)) return;
        this.liveGuideData.set(guide);
        this.storeLiveGuide(source.id, item.id, guide);
        this.liveGuideLoading.set(false);
      },
      error: err => {
        if (generation !== this.liveGuideGeneration || this.source()?.id !== source.id || this.section() !== 'live') return;
        const code = err instanceof HttpErrorResponse ? err.error?.error?.code : '';
        this.liveGuideError.set(err instanceof HttpErrorResponse && err.status === 429
          ? code === 'GUIDE_BUSY' ? 'La guía ya se está consultando.' : 'Límite de consultas alcanzado. Reintenta en un minuto.'
          : err instanceof HttpErrorResponse && err.status === 404 ? 'Este canal ya no está disponible en la fuente actual.'
            : 'No se pudo consultar la guía.');
        this.liveGuideLoading.set(false);
      },
    });
  }

  private readonly guideTime = computed(() => new Intl.DateTimeFormat(this.accountLanguage() || undefined, { timeStyle: 'short' }));
  private readonly guideDateTime = computed(() => new Intl.DateTimeFormat(this.accountLanguage() || undefined, { dateStyle: 'medium', timeStyle: 'short' }));
  liveGuideNext(guide: LiveGuide): LiveGuideProgram | null {
    this.liveClock();
    return guide.next && Date.parse(guide.next.startsAt) > Date.now() ? guide.next : null;
  }
  guideStartTime(program: LiveGuideProgram): string {
    return this.guideTime().format(Date.parse(program.startsAt));
  }
  liveGuideTime(program: LiveGuideProgram): string {
    const format = (value: string) => Number.isFinite(Date.parse(value)) ? this.guideDateTime().format(Date.parse(value)) : '—';
    return `${format(program.startsAt)} – ${format(program.endsAt)}`;
  }

  private clearLiveGuide(): void {
    this.liveGuideGeneration++;
    this.liveGuideRequest?.unsubscribe();
    this.liveGuideRequest = undefined;
    this.liveGuideSelection.set(null);
    this.liveGuideData.set(null);
    this.liveGuideError.set('');
    this.liveGuideLoading.set(false);
  }

  loadCatalog(): void {
    const source = this.source(), section = this.section();
    if (!source || !['live','movie','series'].includes(section)) return;
    this.resetLoadMoreState();
    this.viewState.catalogCacheKey.set('');
    if (this.loadedCatalogSourceId !== source.id || this.loadedCatalogSection !== section) {
      // Never paint entries from the previous section/source under a new
      // heading while the catalog status and facets are loading.
      this.loadedCatalogSourceId = source.id;
      this.loadedCatalogSection = section;
      this.items.set([]); this.total.set(0); this.categories.set([]);
      this.busy.set(true);
    }
    this.error.set('');
    this.categoryRequest?.unsubscribe(); this.itemsRequest?.unsubscribe(); this.catalogWatch?.unsubscribe(); this.categoriesLoading.set(false);
    this.catalogWatch = this.api.catalogStatus(source.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: status => {
        this.catalogStatus.set(status);
        if (status.status === 'empty') this.beginCatalogRefresh(source.id);
        else if (status.status === 'syncing') { this.loadCatalogFacets(source.id, section as CatalogKind); this.watchCatalog(source.id); }
        else if (status.status === 'ready' || status.status === 'error') {
          if (status.status === 'error') this.error.set('Falló la sincronización. Se conserva la última copia.');
          this.loadCatalogFacets(source.id, section as CatalogKind);
        }
      }, error: err => { this.busy.set(false); this.error.set(this.safeMessage(err, 'No se pudo consultar el estado del catálogo.')); },
    });
  }

  refreshCatalog(): void {
    const source = this.source(); if (!source) return;
    this.error.set('');
    this.viewState.catalogCacheKey.set('');
    this.resetLoadMoreState();
    this.catalogWatch?.unsubscribe();
    this.beginCatalogRefresh(source.id);
  }

  private beginCatalogRefresh(sourceId: string): void {
    this.viewState.catalogCacheKey.set('');
    this.resetLoadMoreState();
    this.catalogStatus.update(status => status ? { ...status, status: 'syncing' } : null);
    this.api.refreshCatalog(sourceId).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: status => { this.catalogStatus.set(status); this.watchCatalog(sourceId); },
      error: err => {
        this.catalogStatus.update(status => status ? { ...status, status: 'error' } : null);
        const message = this.safeMessage(err, 'No se pudo iniciar la sincronización.');
        this.error.set(message);
      },
    });
  }

  private watchCatalog(sourceId: string): void {
    this.catalogWatch?.unsubscribe();
    this.catalogWatch = timer(1200, 1800).pipe(
      switchMap(() => this.api.catalogStatus(sourceId)),
      takeWhile(status => status.status === 'syncing', true),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe({
      next: status => {
        this.catalogStatus.set(status);
        if (status.status === 'ready') {
          const section = this.section();
          if (section === 'home') this.loadHome(true);
          else if (['live', 'movie', 'series'].includes(section)) this.loadCatalogFacets(sourceId, section as CatalogKind);
        } else if (status.status === 'error') this.error.set('Falló la sincronización. Se conserva la última copia.');
      }, error: err => {
        this.catalogStatus.update(status => status ? { ...status, status: 'error', errorCode: 'sync_unreachable' } : status);
        const message = this.safeMessage(err, 'Se perdió la conexión durante la sincronización.');
        this.error.set(message);
      },
    });
  }

  private loadCatalogFacets(sourceId: string, type: CatalogKind): void {
    const generation = ++this.facetGeneration;
    const language = this.languageId();
    this.resetLoadMoreState();
    this.viewState.catalogCacheKey.set('');
    this.busy.set(true);
    this.categoriesLoading.set(true);
    this.categoryRequest?.unsubscribe();
    this.categoryRequest = forkJoin({
      categories: this.api.categories(sourceId, type, language),
      languages: this.api.languages(sourceId, type),
    }).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ categories, languages }) => {
        if (generation !== this.facetGeneration || this.source()?.id !== sourceId || this.section() !== type || this.languageId() !== language) return;
        this.categoriesLoading.set(false);
        this.languages.set(languages.languages);
        const selectedLanguage = this.languageId();
        if (selectedLanguage && !languages.languages.some(language => language.id === selectedLanguage)) {
          const automatic = this.catalogLanguageAuto;
          const fallback = automatic
            ? this.catalogLanguageFallbacks()
              .map(candidate => languages.languages.find(language => language.id.toLowerCase() === candidate))
              .find((language): language is CatalogLanguage => !!language)
            : undefined;
          this.languageId.set(fallback?.id || '');
          this.catalogLanguageAuto = automatic && !!fallback;
          this.categoryId.set('');
          this.categories.set([]);
          if (!automatic) this.catalogNavigationNotice.set('Idioma no disponible; se omitió. Filtros conservados.');
          // Let the canonical URL navigation trigger the single reload of
          // status/facets/items for the corrected filter.
          void this.navigateCatalogRoute(true, true);
          return;
        }
        this.categories.set(categories.categories);
        if (this.categoryId() && !categories.categories.some(category => category.id === this.categoryId())) {
          this.categoryId.set('');
          this.catalogNavigationNotice.set('Categoría no disponible; se omitió. Filtros conservados.');
          void this.navigateCatalogRoute(true);
        }
        this.loadItems();
      }, error: err => {
        if (generation !== this.facetGeneration || this.source()?.id !== sourceId || this.section() !== type) return;
        this.categoriesLoading.set(false); this.items.set([]); this.total.set(0);
        this.error.set(this.safeMessage(err, 'No se pudieron cargar los filtros.')); this.busy.set(false);
      },
    });
  }

  loadItems(): void {
    const source = this.source(), section = this.section();
    if (!source || !['live','movie','series'].includes(section)) return;
    this.clearLiveGuide();
    this.itemsRequest?.unsubscribe();
    this.resetLoadMoreState();
    this.viewState.catalogCacheKey.set('');
    const vod = section === 'movie' || section === 'series';
    if (!vod || this.otherContent()) this.viewState.discoveryMode.set(false);
    if (vod && !this.runtimeSupports('unified-vod-catalog')) {
      this.items.set([]); this.total.set(0); this.busy.set(false);
      this.error.set('La API no ofrece el catálogo unificado requerido. Actualiza la API; no se puede interpretar este error como un catálogo vacío.');
      return;
    }
    if (section === 'live' && this.liveView() !== 'all') {
      this.loadSavedLiveChannels(source.id, false);
      return;
    }
    this.liveSavedRequest?.unsubscribe(); this.liveSavedRequest = undefined; this.liveRequestGeneration++;
    if (this.viewState.discoveryMode() && (section === 'movie' || section === 'series')) { this.loadDiscovery(this.viewState.discoveryCursors()[this.page()-1] || ''); return; }
    this.loadCatalogPages(source.id, section as CatalogKind);
  }

  private resetLoadMoreState(): void {
    this.loadingMore.set(false);
    this.loadMoreError.set('');
  }

  private catalogTrackKey(item: CatalogItem): string {
    return `${item.kind}:${item.id}:${item.categoryId}`;
  }

  private mergeCatalogItems(items: CatalogItem[]): CatalogItem[] {
    const seen = new Set<string>(), merged: CatalogItem[] = [];
    for (const item of items) {
      const key = this.catalogTrackKey(item);
      if (seen.has(key)) continue;
      seen.add(key);
      merged.push(item);
    }
    return merged;
  }

  private catalogFilterSignature(): string {
    return [
      this.source()?.id || '', this.section(), this.categoryId(), this.languageId(), this.search(),
      this.otherContent() ? '1' : '0', this.viewState.discoveryMode() ? '1' : '0',
      this.viewState.discoveryGenre(), this.viewState.discoverySearch(),
      this.liveView(), this.liveView() === 'all' ? '' : String(this.liveSavedVisibleCount()),
      this.section() === 'live' && this.liveIncludeHidden() ? 'problematic' : '',
      this.section() === 'live' && this.liveLayout() === 'guide' ? 'guide' : '',
    ].join('\u0001');
  }

  private catalogSnapshotKey(): string {
    return `${this.catalogFilterSignature()}\u0002${this.page()}`;
  }

  private rememberCatalogSnapshot(): void {
    this.viewState.catalogCacheKey.set(this.catalogSnapshotKey());
  }

  private restoreCatalogSnapshot(): boolean {
    const source = this.source(), section = this.section();
    if (!source || !['live', 'movie', 'series'].includes(section)) return false;
    if (this.viewState.catalogCacheKey() !== this.catalogSnapshotKey()) return false;
    this.loadedCatalogSourceId = source.id;
    this.loadedCatalogSection = section;
    this.resetLoadMoreState();
    this.busy.set(false);
    this.error.set('');
    this.catalogLinkRejected = false;
    this.catalogRecoveryAvailable.set(false);
    if (section === 'live') this.prefetchVisibleLiveGuides(this.items());
    this.cacheCatalogContentUrls(this.items());
    this.tryRestorePendingFocus();
    this.restorePendingCatalogScroll();
    return true;
  }

  private cacheCatalogContentUrls(items: CatalogItem[]): void {
    const resolvedSource = this.source();
    if (!resolvedSource || !items.length) return;
    const contentItems = items.flatMap(item => item.variants?.length ? item.variants : [item]);
    void Promise.all(contentItems.map(async item => [item.kind + ':' + item.id, await this.contentRoutes.item(resolvedSource, item)] as const)).then(entries => {
      if (this.source()?.id === resolvedSource.id) this.contentUrls.update(urls => ({ ...urls, ...Object.fromEntries(entries) }));
    }).catch(() => undefined);
  }

  private syncCatalogPageUrl(): void {
    if (typeof window === 'undefined') return;
    const source = this.source(), section = this.section();
    if (!source || !['live', 'movie', 'series'].includes(section) || this.isContentDetailRoute()) return;
    const path = this.contentRoutes.sectionPath(section);
    if (window.location.pathname !== path) return;
    try {
      const url = new URL(window.location.href);
      if (this.page() > 1) url.searchParams.set('pagina', String(Math.min(100000, Math.floor(this.page()))));
      else url.searchParams.delete('pagina');
      const target = `${url.pathname}${url.search}`;
      const current = `${window.location.pathname}${window.location.search}`;
      const state = { ...window.history.state, ...this.catalogHistoryState() };
      const context = state['catalogContext'] as CatalogNavigationContext | undefined;
      if (context) context.scrollY = Math.round(window.scrollY);
      if (target !== current || window.history.state?.catalogContext) window.history.replaceState(state, '', target);
      this.lastAppliedCatalogRoute = '';
    } catch { /* Ignore browser history limitations. */ }
  }

  private loadCatalogPages(sourceId: string, section: CatalogKind): void {
    const vod = section === 'movie' || section === 'series';
    let expectedPage = Math.max(1, Math.floor(this.page()));
    if (expectedPage > MAX_RESTORED_CATALOG_PAGES) {
      expectedPage = 1;
      this.page.set(1);
      this.catalogNavigationNotice.set('La vista anterior es demasiado larga; se reinició desde el inicio conservando los filtros.');
      this.syncCatalogPageUrl();
    }
    const expectedFilter = this.catalogFilterSignature();
    const guideOnly = section === 'live' && this.liveLayout() === 'guide' && this.liveView() === 'all' && this.runtimeSupports('external-epg');
    const guideGrouped = guideOnly && this.runtimeSupports('live-guide-groups');
    this.busy.set(true); this.error.set('');
    this.liveGuideGrouped.set(false);
    const includeHidden = section === 'live' && this.liveIncludeHidden();
    const requestPage = (page: number): Observable<CatalogPage> => this.api.items(
      sourceId, section, this.categoryId(), this.languageId(), page, this.search(), vod,
      vod ? this.viewState.discoveryGenre() : '', vod && this.otherContent(), 0, guideOnly, guideGrouped, includeHidden,
    );
    this.itemsRequest = requestPage(1).pipe(
      expand((result, index) => {
        const nextPage = index + 2;
        if (nextPage > expectedPage) return EMPTY;
        if (result.total >= 0 && nextPage > Math.max(1, Math.ceil(result.total / this.pageSize))) return EMPTY;
        if (!result.items.length) return EMPTY;
        return requestPage(nextPage);
      }),
      toArray(),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe({
      next: pages => {
        if (this.source()?.id !== sourceId || this.section() !== section || this.catalogFilterSignature() !== expectedFilter || !pages.length) return;
        const last = pages[pages.length - 1];
        const merged = this.mergeCatalogItems(pages.flatMap(result => result.items));
        this.liveGuideGrouped.set(pages.some(result => result.grouped === true));
        this.items.set(merged);
        this.total.set(last.total);
        this.otherHasMore.set(last.hasMore === true);
        this.page.set(Math.max(1, Math.min(expectedPage, pages.length)));
        this.busy.set(false);
        this.catalogRecoveryAvailable.set(false);
        if (section === 'live') this.prefetchVisibleLiveGuides(merged);
        this.tryRestorePendingFocus();
        this.restorePendingCatalogScroll();
        this.cacheCatalogContentUrls(merged);
        this.rememberCatalogSnapshot();
        this.syncCatalogPageUrl();
      },
      error: err => {
        if (this.source()?.id !== sourceId || this.section() !== section || this.catalogFilterSignature() !== expectedFilter) return;
        this.pendingCatalogScrollY = null; this.items.set([]); this.total.set(0); this.liveGuideGrouped.set(false);
        this.error.set(this.safeMessage(err, 'No se pudo cargar el catálogo.')); this.busy.set(false);
      },
    });
  }

  private loadCatalogNextPage(): void {
    const source = this.source(), section = this.section();
    if (!source || !['live', 'movie', 'series'].includes(section) || this.busy() || this.loadingMore() || !this.hasNextCatalogPage()) return;
    const expectedSource = source.id, expectedSection = section as CatalogKind;
    const expectedPage = this.page(), nextPage = expectedPage + 1;
    const expectedFilter = this.catalogFilterSignature();
    const vod = section === 'movie' || section === 'series';
    const guideOnly = section === 'live' && this.liveLayout() === 'guide' && this.liveView() === 'all' && this.runtimeSupports('external-epg');
    const guideGrouped = guideOnly && this.runtimeSupports('live-guide-groups');
    this.loadingMore.set(true);
    this.loadMoreError.set('');
    this.itemsRequest?.unsubscribe();
    const includeHidden = expectedSection === 'live' && this.liveIncludeHidden();
    this.itemsRequest = this.api.items(
      expectedSource, expectedSection, this.categoryId(), this.languageId(), nextPage, this.search(), vod,
      vod ? this.viewState.discoveryGenre() : '', vod && this.otherContent(), 0, guideOnly, guideGrouped, includeHidden,
    ).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        if (this.source()?.id !== expectedSource || this.section() !== expectedSection || this.catalogFilterSignature() !== expectedFilter || this.page() !== expectedPage) return;
        const merged = this.mergeCatalogItems([...this.items(), ...result.items]);
        this.items.set(merged);
        this.total.set(result.total);
        this.otherHasMore.set(result.hasMore === true);
        this.page.set(typeof result.page === 'number' && result.page > expectedPage ? result.page : nextPage);
        if (result.grouped === true) this.liveGuideGrouped.set(true);
        this.loadingMore.set(false);
        if (expectedSection === 'live') this.prefetchVisibleLiveGuides(result.items);
        this.cacheCatalogContentUrls(result.items);
        this.rememberCatalogSnapshot();
        this.syncCatalogPageUrl();
      },
      error: err => {
        if (this.source()?.id !== expectedSource || this.section() !== expectedSection || this.catalogFilterSignature() !== expectedFilter || this.page() !== expectedPage) return;
        this.loadingMore.set(false);
        this.loadMoreError.set(this.safeMessage(err, 'No se pudieron cargar más resultados.'));
      },
    });
  }

  loadMoreCatalog(): void {
    if (this.busy() || this.loadingMore() || !this.hasNextCatalogPage()) return;
    this.loadMoreError.set('');
    const section = this.section();
    if (this.viewState.discoveryMode() && (section === 'movie' || section === 'series')) { this.loadDiscoveryNextPage(); return; }
    if (section === 'live' && this.liveView() !== 'all') { this.loadMoreSavedLiveChannels(); return; }
    this.loadCatalogNextPage();
  }

  retryLoadMoreCatalog(): void {
    this.loadMoreCatalog();
  }

  private commitSearchDraft(): void {
    this.searchTask.cancel();
    this.search.set(this.searchDraft().slice(0, 150));
  }

  chooseCategory(id: string): void { this.commitSearchDraft(); this.categoryId.set(id); this.page.set(1); this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); if (this.viewState.discoveryMode()) this.items.set([]); void this.navigateCatalogRoute(false, true); }
  chooseLanguage(id: string): void {
    this.commitSearchDraft();
    this.facetGeneration++;
    this.categoryRequest?.unsubscribe();
    this.itemsRequest?.unsubscribe();
    this.busy.set(false);
    this.catalogLanguageAuto = false;
    this.languageId.set(id);
    this.categoryId.set('');
    this.page.set(1);
    this.items.set([]); this.total.set(0);
    this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false);
    void this.navigateCatalogRoute(false, true);
  }
  hasNextCatalogPage(): boolean {
    if (this.viewState.discoveryMode() && (this.section() === 'movie' || this.section() === 'series')) return !!this.viewState.discoveryNextCursor();
    if (this.section() === 'live' && this.liveView() !== 'all') return this.otherHasMore();
    return this.total() < 0 ? this.otherHasMore() : this.page() < this.pageCount();
  }
  onSearch(value: string): void {
    this.searchDraft.set(value.slice(0, 150));
    this.searchTask.schedule(280, () => {
      this.search.set(this.searchDraft());
      this.otherContent.set(false);
      this.itemsRequest?.unsubscribe();
      this.busy.set(true);
      this.page.set(1); this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set('');
      void this.navigateCatalogRoute(true, true);
    });
  }

  toggleOtherContent(): void {
    this.commitSearchDraft();
    this.otherContent.update(value => !value);
    this.search.set(''); this.searchDraft.set(''); this.viewState.discoveryGenre.set(''); this.page.set(1);
    this.viewState.discoveryCursors.set([]); this.items.set([]);
    void this.navigateCatalogRoute(false, true);
  }

  setCatalogMode(mode: 'library' | 'explore'): void {
    if (this.section() !== 'movie' && this.section() !== 'series') return;
    this.commitSearchDraft();
    const exploring = mode === 'explore';
    this.viewState.discoveryMode.set(exploring);
    this.otherContent.set(false);
    this.search.set('');
    this.searchDraft.set('');
    this.viewState.discoverySearch.set(exploring ? this.viewState.discoverySearch() : '');
    this.viewState.discoverySearchDraft.set(exploring ? this.viewState.discoverySearchDraft() : '');
    this.viewState.discoveryCursors.set([]);
    this.viewState.discoveryNextCursor.set('');
    this.viewState.discoveryHasMore.set(false);
    this.viewState.discoveryPartial.set(false);
    this.viewState.discoveryGenre.set(exploring ? this.viewState.discoveryGenre() : '');
    this.page.set(1);
    this.items.set([]);
    this.total.set(0);
    this.error.set('');
    this.catalogNavigationNotice.set('');
    this.catalogRecoveryAvailable.set(false);
    void this.navigateCatalogRoute(false, true);
  }

  activeCatalogFilterCount(): number {
    return Number(!!this.languageId()) + Number(!!this.categoryId())
      + Number(this.viewState.discoveryMode() && !!this.viewState.discoveryGenre());
  }

  clearCatalogFilters(): void {
    this.commitSearchDraft();
    this.catalogLanguageAuto = false;
    this.languageId.set('');
    this.categoryId.set('');
    this.viewState.discoveryGenre.set('');
    this.page.set(1);
    this.viewState.discoveryCursors.set([]);
    this.viewState.discoveryNextCursor.set('');
    this.viewState.discoveryHasMore.set(false);
    this.items.set([]);
    void this.navigateCatalogRoute(false, true);
  }

  setLiveView(mode: 'all' | 'favorites' | 'recent'): void {
    if (this.section() !== 'live' || mode === this.liveView()) return;
    this.liveView.set(mode);
    this.liveSavedVisibleCount.set(20);
    this.page.set(1);
    this.items.set([]);
    void this.navigateCatalogRoute(false, true);
  }

  toggleLiveIncludeHidden(): void {
    if (this.section() !== 'live' || !this.runtimeSupports('live-channel-health')) return;
    this.liveIncludeHidden.update(value => !value);
    this.page.set(1);
    this.items.set([]);
    this.total.set(0);
    this.resetLoadMoreState();
    void this.navigateCatalogRoute(false, true);
  }

  visibleCatalogItems(): CatalogItem[] {
    const values = this.items();
    const section = this.section();
    const sort = section === 'live' || section === 'movie' || section === 'series' ? this.catalogSort()[section] : 'default';
    if (sort === 'default') return values;
    const direction = sort === 'az' ? 1 : -1;
    return [...values].sort((first, second) => first.title.localeCompare(second.title, 'es', { sensitivity: 'base', numeric: true }) * direction);
  }

  private liveRecentStorageKey(userId: string, sourceId: string): string | null {
    return this.storage.key('live-recent', userId, sourceId);
  }

  private readLiveRecentIds(userId: string, sourceId: string): string[] {
    const ids = this.storage.readJson(this.liveRecentStorageKey(userId, sourceId), (value): string[] | null => {
      if (!Array.isArray(value)) return null;
      const valid = value.filter((id): id is string => typeof id === 'string' && /^[0-9]{1,32}$/.test(id));
      return [...new Set(valid)].slice(0, 20);
    });
    return ids ?? [];
  }

  rememberLiveRecent(item: CatalogItem): void {
    if (item.kind !== 'live' || !/^[0-9]{1,32}$/.test(item.id)) return;
    const userId = this.auth.user()?.id, sourceId = this.source()?.id;
    if (!userId || !sourceId) return;
    const ids = [item.id, ...this.readLiveRecentIds(userId, sourceId).filter(id => id !== item.id)].slice(0, 20);
    this.storage.writeJson(this.liveRecentStorageKey(userId, sourceId), ids);
  }

  loadMoreSavedLiveChannels(): void {
    if (this.busy() || this.loadingMore() || this.section() !== 'live' || this.liveView() !== 'favorites' || !this.otherHasMore()) return;
    const source = this.source();
    if (!source) return;
    this.loadMoreError.set('');
    this.loadSavedLiveChannels(source.id, true);
  }

  private cancelSavedLiveChannels(): void {
    this.liveRequestGeneration++;
    this.liveSavedRequest?.unsubscribe();
    this.liveSavedRequest = undefined;
    this.loadingMore.set(false);
    this.loadMoreError.set('');
    this.otherHasMore.set(false);
  }

  private loadSavedLiveChannels(sourceId: string, append = false): void {
    const userId = this.auth.user()?.id;
    if (!userId) return;
    const expectedSection = this.section();
    const expectedView = this.liveView();
    if (append && (expectedSection !== 'live' || expectedView !== 'favorites')) return;
    const expectedCategory = this.categoryId();
    const expectedLanguage = this.languageId();
    const expectedSearch = this.search();
    const expectedPage = this.page();
    const expectedSearchDraft = this.searchDraft();
    const expectedCount = this.liveSavedVisibleCount();
    const nextCount = append ? expectedCount + 20 : expectedCount;
    const allIds = expectedView === 'recent'
      ? this.readLiveRecentIds(userId, sourceId)
      : this.favorites().filter(item => item.kind === 'live' && (!item.sourceId || item.sourceId === sourceId))
        .map(item => item.itemId || this.contentKeyItemId(item.contentKey)).filter((id): id is string => !!id && /^[0-9]{1,32}$/.test(id));
    const uniqueIds = [...new Set(allIds)];
    const windowIds = uniqueIds.slice(0, append ? nextCount : (expectedView === 'recent' ? 20 : expectedCount));
    const requestIds = append ? uniqueIds.slice(expectedCount, nextCount) : windowIds;
    const generation = ++this.liveRequestGeneration;
    this.liveSavedRequest?.unsubscribe();
    if (append) {
      this.loadingMore.set(true);
      this.loadMoreError.set('');
    } else {
      this.resetLoadMoreState();
      this.viewState.catalogCacheKey.set('');
      this.busy.set(true); this.error.set(''); this.items.set([]);
    }
    this.otherHasMore.set(expectedView === 'favorites' && uniqueIds.length > windowIds.length);
    if (!requestIds.length) {
      if (append) { this.loadingMore.set(false); this.otherHasMore.set(false); }
      else {
        this.total.set(0); this.busy.set(false);
        this.rememberCatalogSnapshot();
        this.restorePendingCatalogScroll();
      }
      return;
    }
    const isCurrent = () => generation === this.liveRequestGeneration && this.source()?.id === sourceId && this.section() === expectedSection
      && this.section() === 'live' && this.liveView() === expectedView && this.categoryId() === expectedCategory
      && this.languageId() === expectedLanguage && this.search() === expectedSearch && this.page() === expectedPage
      && this.searchDraft() === expectedSearchDraft
      && this.liveSavedVisibleCount() === expectedCount;
    this.liveSavedRequest = forkJoin(requestIds.map(id => this.api.item(sourceId, 'live', id).pipe(catchError(() => of(null))))).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: values => {
        if (!isCurrent()) return;
        const query = expectedSearch.trim().toLocaleLowerCase();
        const matches = values.filter((item): item is CatalogItem => !!item && item.kind === 'live')
          .filter(item => (!expectedCategory || item.categoryId === expectedCategory) && (!expectedLanguage || item.language === expectedLanguage) && (!query || item.title.toLocaleLowerCase().includes(query)));
        if (append) {
          const merged = this.mergeCatalogItems([...this.items(), ...matches]);
          this.liveSavedVisibleCount.set(nextCount);
          this.items.set(merged); this.total.set(merged.length);
          this.loadingMore.set(false);
          this.otherHasMore.set(expectedView === 'favorites' && uniqueIds.length > nextCount);
          this.prefetchVisibleLiveGuides(matches);
          this.cacheCatalogContentUrls(matches);
          this.rememberCatalogSnapshot();
          return;
        }
        this.items.set(matches); this.total.set(matches.length); this.busy.set(false);
        this.otherHasMore.set(expectedView === 'favorites' && uniqueIds.length > windowIds.length);
        this.restorePendingCatalogScroll();
        this.tryRestorePendingFocus();
        this.prefetchVisibleLiveGuides(matches);
        this.cacheCatalogContentUrls(matches);
        this.rememberCatalogSnapshot();
      }, error: () => {
        if (!isCurrent()) return;
        if (append) {
          this.loadingMore.set(false);
          this.loadMoreError.set('No se pudieron cargar más canales guardados.');
        } else {
          this.pendingCatalogScrollY = null; this.items.set([]); this.error.set('No se pudieron recuperar los canales guardados.'); this.busy.set(false);
        }
      },
    });
  }

  private contentKeyItemId(contentKey: string): string | null {
    const match = /^live:([0-9]{1,32})$/.exec(contentKey);
    return match?.[1] || null;
  }

  onDiscoverySearch(value: string): void { this.viewState.discoverySearchDraft.set(value.slice(0, 150)); }
  submitDiscoverySearch(): void { this.search.set(''); this.searchDraft.set(''); this.viewState.discoverySearch.set(this.viewState.discoverySearchDraft().slice(0,150)); this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); this.page.set(1); this.items.set([]); void this.navigateCatalogRoute(true, true); }
  chooseDiscoveryGenre(value: string): void { this.commitSearchDraft(); this.viewState.discoveryGenre.set(value); this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); this.page.set(1); this.items.set([]); void this.navigateCatalogRoute(false, true); }
  private loadDiscovery(cursor: string): void {
    const source = this.source(), section = this.section();
    if (!source || (section !== 'movie' && section !== 'series')) return;
    if (!this.runtimeSupports('cinemeta-discovery')) {
      this.busy.set(false); this.items.set([]); this.error.set('La API no ofrece Descubrir Cinemeta. Actualiza la API o vuelve a Mi catálogo.');
      this.catalogRecoveryAvailable.set(true);
      return;
    }
    this.itemsRequest?.unsubscribe(); this.busy.set(true); this.error.set('');
    this.resetLoadMoreState();
    this.viewState.catalogCacheKey.set('');
    const expectedSource = source.id, expectedSection = section, expectedPage = this.page();
    this.itemsRequest = this.api.discovery(source.id, section, this.viewState.discoveryGenre(), this.categoryId(), this.languageId(), this.viewState.discoverySearch(), cursor).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        if (this.source()?.id !== expectedSource || this.section() !== expectedSection || this.page() !== expectedPage) return;
        this.catalogRecoveryAvailable.set(false);
        this.items.set(result.items); this.total.set(result.items.length); this.busy.set(false);
        this.tryRestorePendingFocus();
        this.restorePendingCatalogScroll();
        if (expectedPage === 1) this.viewState.discoveryCursors.update(values => values[0] === (result.cursor || cursor) ? values : [result.cursor || cursor]);
        else this.viewState.discoveryCursors.update(values => { const next = [...values]; next[expectedPage - 1] = result.cursor || cursor; return next.slice(0, 100); });
        this.viewState.discoveryNextCursor.set(result.nextCursor || ''); this.viewState.discoveryHasMore.set(result.hasMore); this.viewState.discoveryPartial.set(result.partial); this.viewState.discoveryStatus.set(result.status);
        if (result.status === 'restart_required') {
          this.page.set(1);
          this.error.set('');
          this.catalogNavigationNotice.set('El catálogo cambió. Se reinició desde la primera página.');
          this.viewState.discoveryCursors.set([]);
          this.viewState.discoveryNextCursor.set('');
          this.viewState.discoveryHasMore.set(false);
          this.viewState.catalogCacheKey.set('');
          void this.navigateCatalogRoute(true, true);
          return;
        }
        this.cacheCatalogContentUrls(result.items);
        this.rememberCatalogSnapshot();
        this.syncCatalogPageUrl();
      }, error: err => {
        if (this.source()?.id !== expectedSource || this.section() !== expectedSection) return;
        this.pendingCatalogScrollY = null;
        this.busy.set(false);
        this.items.set([]);
        this.viewState.discoveryStatus.set('unavailable');
        const detail = err?.status === 429 ? 'Cinemeta ha limitado las consultas.' : 'Cinemeta no está disponible temporalmente.';
        this.error.set('');
        this.catalogNavigationNotice.set(`${detail} Puedes volver a tu catálogo IPTV; la búsqueda local sigue disponible.`);
        this.catalogRecoveryAvailable.set(true);
      },
    });
  }

  private loadDiscoveryNextPage(): void {
    const source = this.source(), section = this.section();
    if (!source || (section !== 'movie' && section !== 'series') || this.busy() || this.loadingMore() || !this.viewState.discoveryMode()) return;
    const cursor = this.viewState.discoveryNextCursor();
    if (!cursor) return;
    const expectedSource = source.id, expectedSection = section, expectedPage = this.page();
    const expectedFilter = this.catalogFilterSignature();
    this.loadingMore.set(true);
    this.loadMoreError.set('');
    this.itemsRequest?.unsubscribe();
    this.itemsRequest = this.api.discovery(expectedSource, expectedSection, this.viewState.discoveryGenre(), this.categoryId(), this.languageId(), this.viewState.discoverySearch(), cursor).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        if (this.source()?.id !== expectedSource || this.section() !== expectedSection || this.page() !== expectedPage || this.catalogFilterSignature() !== expectedFilter) return;
        if (result.status === 'restart_required') {
          this.loadingMore.set(false);
          this.page.set(1);
          this.error.set('');
          this.catalogNavigationNotice.set('El catálogo cambió. Se reinició desde la primera página.');
          this.viewState.discoveryCursors.set([]);
          this.viewState.discoveryNextCursor.set('');
          this.viewState.discoveryHasMore.set(false);
          this.viewState.discoveryPartial.set(false);
          this.viewState.discoveryStatus.set(result.status);
          this.items.set([]); this.total.set(0);
          this.viewState.catalogCacheKey.set('');
          void this.navigateCatalogRoute(true, true);
          return;
        }
        const merged = this.mergeCatalogItems([...this.items(), ...result.items]);
        this.items.set(merged);
        this.total.set(merged.length);
        this.page.set(expectedPage + 1);
        this.viewState.discoveryCursors.update(values => {
          const next = [...values];
          next[expectedPage] = result.cursor || cursor;
          return next.slice(0, 100);
        });
        this.viewState.discoveryNextCursor.set(result.nextCursor || '');
        this.viewState.discoveryHasMore.set(result.hasMore);
        this.viewState.discoveryPartial.set(result.partial);
        this.viewState.discoveryStatus.set(result.status);
        this.loadingMore.set(false);
        this.cacheCatalogContentUrls(result.items);
        this.rememberCatalogSnapshot();
        this.syncCatalogPageUrl();
      },
      error: err => {
        if (this.source()?.id !== expectedSource || this.section() !== expectedSection || this.catalogFilterSignature() !== expectedFilter) return;
        this.loadingMore.set(false);
        this.loadMoreError.set(this.safeMessage(err, 'No se pudieron cargar más resultados.'));
      },
    });
  }

  private presentDetail(item: CatalogItem, trigger: HTMLElement | null = null): void {
    if (this.catalogLinkScrollY !== null) {
      this.detailReturnScrollY = this.catalogLinkScrollY;
      this.catalogLinkScrollY = null;
    }
    const preserveScroll = this.keepDetailScrollOnNavigate;
    this.keepDetailScrollOnNavigate = false;
    const restoredScroll = preserveScroll ? null : this.takeDetailScrollRestore();
    this.favoriteActionError.set('');
    this.versionSelectionGeneration++;
    this.loadVersionPreference();
    this.detailTrigger = trigger;
    this.metadataRequest?.unsubscribe(); this.metadataSeasonRequest?.unsubscribe(); this.versionsRequest?.unsubscribe();
    this.detailBulkRequest?.unsubscribe();
    this.detailBulkBusy.set(''); this.detailBulkError.set(''); this.detailBulkNotice.set('');
    this.metadata.set({ status: 'loading' }); this.metadataSeason.set(null);
    this.detailFor.set(item); this.detailVersions.set([item]); this.versionsDisclosureOpen.set(false); this.versionsCursorValue = ''; this.versionsLoading.set(false); this.versionsHasMore.set(false); this.versionsPartial.set(false); this.versionsError.set('');
    this.focusAfterRender(() => {
      if (!preserveScroll && typeof window !== 'undefined') {
        if (restoredScroll !== null) this.restoreDetailScrollWhenReady(restoredScroll);
        else window.scrollTo({ top: 0, left: 0, behavior: 'auto' });
      }
      const heading = document.querySelector<HTMLElement>('.detail-title');
      if (heading) heading.focus({ preventScroll: true });
    });
    this.error.set('');
    const source = this.source();
    if (source) void this.contentRoutes.item(source, item).then(url => { if (this.source()?.id === source.id) this.contentUrls.update(urls => ({ ...urls, [`${item.kind}:${item.id}`]: url })); }).catch(() => undefined);
    if (item.kind === 'movie' && item.contentKey) this.loadLibraryItemState(item.contentKey, true);
    if (item.kind === 'series') this.loadSeriesFollows();
    if (source && (item.kind === 'movie' || item.kind === 'series')) this.loadItemVersions(item, '', false);
    if (source) this.metadataRequest = this.api.metadata(source.id, item.kind as 'movie'|'series', item.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({ next: value => this.metadata.set(value), error: () => this.metadata.set({ status: 'unavailable' }) });
    if (item.kind === 'series') {
      if (!source) return;
      this.loadEpisodes(item);
    } else this.episodesFor.set(null);
  }

  private loadEpisodes(item: CatalogItem): void {
      const source = this.source();
      if (!source || item.kind !== 'series') return;
      const sourceId = source.id;
      this.detailBulkRequest?.unsubscribe();
      this.detailBulkBusy.set(''); this.detailBulkError.set(''); this.detailBulkNotice.set('');
      this.episodesFor.set(item); this.episodesError.set(''); this.episodes.set([]); this.selectedSeason.set(null); this.episodesLoading.set(true);
      this.episodesRequest?.unsubscribe();
      this.episodesRequest = this.api.episodes(sourceId, item.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
        next: ({ episodes, states }) => {
          if (this.source()?.id !== sourceId || this.detailFor()?.id !== item.id || this.routeRef()?.id !== item.id) return;
          if (states) this.libraryStates.update(values => ({ ...values, ...states }));
          this.episodes.set(episodes);
          const seasons = [...new Set(episodes.map(episode => episode.season))].sort((a, b) => a - b);
          const legacy = this.route.snapshot.data['legacy'] === true;
          const rawSeason = this.route.snapshot.queryParamMap.get(legacy ? 'season' : 'temporada');
          const requested = rawSeason === null ? Number.NaN : Number(rawSeason);
          const season = seasons.includes(requested) ? requested : seasons[0] ?? null;
          this.selectedSeason.set(season); this.episodesLoading.set(false);
          for (const episode of episodes) void this.contentRoutes.episode(source, item, episode, season).then(url => { if (this.source()?.id === sourceId && this.detailFor()?.id === item.id) this.contentUrls.update(urls => ({ ...urls, [`episode:${item.id}:${episode.id}`]: url })); }).catch(() => undefined);
          if (season !== null) {
            this.loadSeasonMetadata(item, season);
            if (rawSeason !== null && requested !== season) void this.replaceSeasonInUrl(item, season);
          }
        },
        error: err => { if (this.source()?.id !== sourceId || this.detailFor()?.id !== item.id) return; this.episodesError.set(this.safeMessage(err, 'No se pudieron cargar los episodios.')); this.episodesLoading.set(false); },
      });
  }

  retryEpisodes(): void { const item = this.episodesFor(); if (item) this.loadEpisodes(item); }

  private loadItemVersions(item: CatalogItem, cursor: string, append: boolean): void {
    const source = this.source();
    if (!source || (item.kind !== 'movie' && item.kind !== 'series')) return;
    const sourceId = source.id, itemId = item.id, kind = item.kind;
    this.versionsRequest?.unsubscribe(); this.versionsLoading.set(true); this.versionsError.set('');
    this.versionsRequest = this.api.itemVersions(sourceId, kind, itemId, this.categoryId(), this.languageId(), cursor).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        if (this.source()?.id !== sourceId || this.detailFor()?.id !== itemId || this.detailFor()?.kind !== kind) return;
        const anchor = this.detailFor();
        const current = append ? this.detailVersions() : [];
        const seen = new Set<string>(), deduplicated: CatalogItem[] = [];
        for (const version of [...(anchor ? [anchor] : [item]), ...current, ...result.items]) {
          if (seen.has(version.id)) continue;
          seen.add(version.id); deduplicated.push(version);
        }
        this.detailVersions.set(deduplicated);
        if (!append) this.versionsDisclosureOpen.set(deduplicated.length > 1);
        this.versionsCursorValue = result.nextCursor || ''; this.versionsHasMore.set(result.hasMore); this.versionsPartial.set(result.partial); this.versionsLoading.set(false);
        if (result.status === 'restart_required') this.versionsError.set('El catálogo cambió. Vuelve a abrir la ficha para cargar versiones actuales.');
      },
      error: () => {
        if (this.source()?.id !== sourceId || this.detailFor()?.id !== itemId || this.detailFor()?.kind !== kind) return;
        this.versionsLoading.set(false); this.versionsError.set('No se pudieron cargar las versiones IPTV. La reproducción de esta versión sigue disponible.');
      },
    });
  }

  loadMoreItemVersions(): void {
    const item = this.detailFor();
    if (item && this.versionsHasMore() && !this.versionsLoading()) {
      const nextCursor = this.versionsCursor();
      if (nextCursor) this.loadItemVersions(item, nextCursor, true);
    }
  }

  setVersionsDisclosureOpen(event: Event): void {
    this.versionsDisclosureOpen.set((event.currentTarget as HTMLDetailsElement).open);
  }

  private versionsCursorValue = '';
  private versionsCursor(): string { return this.versionsCursorValue; }

  versionAttributesSummary(item: CatalogItem): string {
    const parts = [this.versionLanguageLabel(item), this.versionQualityLabel(item), this.versionFormat(item)].filter(Boolean);
    return parts.length ? parts.join(' · ') : 'Datos de idioma y calidad no disponibles.';
  }

  versionLabel(item: CatalogItem): string { return this.versionOptionLabel(item); }

  versionLanguageLabel(item: CatalogItem): string {
    const id = this.normalizeVersionLanguage(item.language || 'und');
    if (!id || id === 'und') return '';
    const catalogName = this.languages().find(language => language.id.toLowerCase() === id)?.name?.trim();
    if (catalogName && !/sin especificar/i.test(catalogName)) return catalogName;
    if (id === 'mul') return 'Varios idiomas';
    if (id === 'es') return 'Español';
    if (id === 'es-es') return 'Castellano';
    if (id === 'es-419') return 'Español latino';
    try {
      const name = new Intl.DisplayNames(['es'], { type: 'language' }).of(id);
      if (name && name.toLowerCase() !== id) return name.charAt(0).toUpperCase() + name.slice(1);
    } catch { /* Unknown or malformed provider language tag. */ }
    return id.toUpperCase();
  }

  versionQualityLabel(item: CatalogItem): string {
    return (this.versionResolutionCode(item) || '').toUpperCase();
  }

  private versionBaseLabel(item: CatalogItem): string {
    return [this.versionLanguageLabel(item), this.versionQualityLabel(item)].filter(Boolean).join(' · ');
  }

  versionOptionLabel(item: CatalogItem): string {
    const base = this.versionBaseLabel(item);
    if (!base) {
      const unknown = this.detailVersions()
        .filter(version => !this.versionBaseLabel(version))
        .sort((left, right) => left.id.localeCompare(right.id, 'en', { numeric: true }));
      return `Versión ${Math.max(1, unknown.findIndex(version => version.id === item.id) + 1)}`;
    }
    const key = this.versionOptionKey(item);
    const equivalent = this.detailVersions().filter(version => this.versionOptionKey(version) === key);
    if (equivalent.length < 2) return base;
    const ordered = equivalent.slice().sort((left, right) => left.id.localeCompare(right.id, 'en', { numeric: true }));
    const option = ordered.findIndex(version => version.id === item.id) + 1;
    return `${base} · Opción ${option || 1}`;
  }

  private versionOptionKey(item: CatalogItem): string {
    return [this.normalizeVersionLanguage(item.language || 'und'), this.versionResolutionCode(item) || ''].join('\u0000');
  }

  private versionLanguageRank(item: CatalogItem): number {
    switch (this.normalizeVersionLanguage(item.language || 'und')) {
      case 'es-es': return 0;
      case 'es-419': return 1;
      case 'es': return 2;
      case 'en': return 3;
      case 'und': return 5;
      default: return 4;
    }
  }

  private versionResolutionRank(item: CatalogItem): number {
    const code = this.versionResolutionCode(item);
    const ranks: Record<string, number> = {
      '8k': 0, '7680': 1, '4k': 2, '4320': 3, '2160': 4, '2k': 5, '1440': 7, '1080': 8,
      '720': 9, '576': 10, '540': 11, '480': 12, '360': 13, '240': 14,
    };
    if (!code) return 99;
    const digits = /^(\d+)/.exec(code)?.[1];
    return ranks[code] ?? (digits ? ranks[digits] ?? 50 : 50);
  }

  orderedVersionOptions(): CatalogItem[] {
    const preference = this.versionPreference();
    return this.detailVersions().map((item, index) => ({
      item, index,
      preferred: preference !== null && this.matchesVersionPreference(item, preference),
      languageRank: this.versionLanguageRank(item),
      resolutionRank: this.versionResolutionRank(item),
    })).sort((a, b) => Number(b.preferred) - Number(a.preferred) || a.languageRank - b.languageRank
      || a.resolutionRank - b.resolutionRank || a.index - b.index)
      .map(entry => entry.item);
  }

  isPreferredVersion(item: CatalogItem): boolean {
    const preference = this.versionPreference();
    return preference !== null && this.matchesVersionPreference(item, preference);
  }

  private versionResolutionCode(item: CatalogItem): string | null {
    const match = /(?:^|[^a-z0-9])(8k|4k|2k|7680|4320|2160|1440|1080|720|576|540|480|360|240)(p|i)?(?:[^a-z0-9]|$)/i.exec(item.title);
    if (!match) return null;
    return `${match[1].toLowerCase()}${(match[2] || '').toLowerCase()}`;
  }

  private versionFormat(item: CatalogItem): string {
    const extension = item.containerExtension?.trim().replace(/^\./, '').toLowerCase();
    return extension && /^[a-z0-9]{1,10}$/.test(extension) ? `.${extension}` : '';
  }

  private normalizeVersionLanguage(value: string): string {
    return value.trim().replaceAll('_', '-').toLowerCase() || 'und';
  }

  private versionPreferenceStorageKey(userId: string): string | null {
    return this.storage.key('version-preference', userId);
  }

  private loadVersionPreference(): void {
    const userId = this.auth.user()?.id;
    if (!userId) {
      this.versionPreference.set(null);
      return;
    }
    const preference = this.storage.readJson(this.versionPreferenceStorageKey(userId), (value): VersionPreference | null => {
      if (!value || typeof value !== 'object') return null;
      const parsed = value as Partial<VersionPreference>;
      const language = typeof parsed.language === 'string' ? this.normalizeVersionLanguage(parsed.language) : '';
      const resolution = parsed.resolution === null ? null : typeof parsed.resolution === 'string' && /^(?:\d{3,4}[pi]?|[248]k)$/i.test(parsed.resolution) ? parsed.resolution.toLowerCase() : undefined;
      return language && resolution !== undefined ? { language, resolution } : null;
    });
    this.versionPreference.set(preference);
  }

  private rememberVersionPreference(item: CatalogItem): void {
    const userId = this.auth.user()?.id;
    if (!userId) return;
    const preference: VersionPreference = {
      language: this.normalizeVersionLanguage(item.language || 'und'),
      resolution: this.versionResolutionCode(item),
    };
    this.versionPreference.set(preference);
    this.storage.writeJson(this.versionPreferenceStorageKey(userId), preference);
  }

  private matchesVersionPreference(item: CatalogItem, preference: VersionPreference): boolean {
    return this.normalizeVersionLanguage(item.language || 'und') === preference.language &&
      (preference.resolution === null || this.versionResolutionCode(item) === preference.resolution);
  }

  selectItemVersion(id: string): void {
    const selectionGeneration = ++this.versionSelectionGeneration;
    const item = this.detailVersions().find(version => version.id === id), source = this.source();
    if (!item || !source || item.id === this.detailFor()?.id) return;
    this.rememberVersionPreference(item);
    const sourceId = source.id, anchorId = this.detailFor()?.id, anchorKind = this.detailFor()?.kind;
    const season = item.kind === 'series' ? this.selectedSeason() : null;
    this.versionsRequest?.unsubscribe(); this.episodesRequest?.unsubscribe(); this.metadataRequest?.unsubscribe(); this.metadataSeasonRequest?.unsubscribe();
    if (item.kind === 'series') { this.episodesFor.set(null); this.episodes.set([]); this.selectedSeason.set(null); this.metadataSeason.set(null); this.episodesLoading.set(false); }
    const destinationRequest = item.kind === 'series' ? this.contentRoutes.series(source, item, season) : this.contentRoutes.item(source, item);
    void destinationRequest.then(destination => {
      if (this.versionSelectionGeneration !== selectionGeneration || this.source()?.id !== sourceId || this.detailFor()?.id !== anchorId || this.detailFor()?.kind !== anchorKind) return;
      this.keepDetailScrollOnNavigate = true;
      void this.router.navigateByUrl(destination, { replaceUrl: true, state: this.contentNavigationState() });
    });
  }

  itemUrl(item: CatalogItem): UrlTree | null { return this.urlTree(this.contentUrls()[`${item.kind}:${item.id}`]); }
  movieUrl(): UrlTree | null {
    const item = this.detailFor(), source = this.source();
    if (!item || !source) return null;
    const cached = this.contentUrls()[`${item.kind}:${item.id}`];
    return cached ? this.urlTree(`${cached.slice(0, cached.indexOf('?'))}/ver${cached.slice(cached.indexOf('?'))}`) : null;
  }
  episodeUrl(episode: Episode): UrlTree | null {
    const item = this.detailFor();
    if (!item) return null;
    const cached = this.contentUrls()[`episode:${item.id}:${episode.id}`];
    if (!cached) return null;
    const [path, query] = cached.split('?');
    const origin = new URLSearchParams(query).get('o');
    return origin ? this.urlTree(`${path}?o=${encodeURIComponent(origin)}&temporada=${episode.season}`) : null;
  }

  private urlTree(url: string | null | undefined): UrlTree | null { return url ? this.router.parseUrl(url) : null; }

  selectSeason(season: number): void {
    this.detailBulkNotice.set('');
    this.detailBulkError.set('');
    this.selectedSeason.set(season);
    const item = this.detailFor();
    if (item?.kind === 'series') {
      this.loadSeasonMetadata(item, season);
      void this.navigateToSeason(item, season, true);
    }
  }
  private async navigateToSeason(item: CatalogItem, season: number, replaceUrl = true): Promise<void> {
    const source = this.source(); if (!source) return;
    const destination = await this.contentRoutes.series(source, item, season);
    if (this.source()?.id === source.id && this.detailFor()?.id === item.id) await this.router.navigateByUrl(destination, { replaceUrl, state: this.contentNavigationState() });
  }
  private replaceSeasonInUrl(item: CatalogItem, season: number): Promise<void> { return this.navigateToSeason(item, season, true); }
  private syncSeasonFromRoute(): void {
    const item = this.detailFor();
    const params = this.route.snapshot.paramMap;
    if (this.route.snapshot.data['screen'] !== 'detail' || this.route.snapshot.data['contentKind'] !== 'series' || item?.kind !== 'series' || item.id !== this.routeRef()?.id || this.episodesFor()?.id !== item.id || !this.episodes().length) return;
    const seasons = this.seasons();
    const legacy = this.route.snapshot.data['legacy'] === true;
    const raw = this.route.snapshot.queryParamMap.get(legacy ? 'season' : 'temporada');
    const requested = raw === null ? Number.NaN : Number(raw);
    const season = seasons.includes(requested) ? requested : seasons[0];
    if (season === undefined) return;
    if (this.selectedSeason() !== season) {
      this.selectedSeason.set(season);
      this.loadSeasonMetadata(item, season);
    }
    if (raw !== null && requested !== season) void this.replaceSeasonInUrl(item, season);
  }
  private loadSeasonMetadata(item: CatalogItem, season: number): void {
    const source = this.source(); if (!source) return;
    this.metadataSeasonRequest?.unsubscribe(); this.metadataSeason.set({ status: 'loading' });
    this.metadataSeasonRequest = this.api.seasonMetadata(source.id, item.id, season).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({ next: value => { if (this.source()?.id === source.id && this.routeRef()?.id === item.id && this.detailFor()?.id === item.id && this.selectedSeason() === season) this.metadataSeason.set(value); }, error: () => { if (this.source()?.id === source.id && this.detailFor()?.id === item.id && this.selectedSeason() === season) this.metadataSeason.set({ status: 'unavailable' }); } });
  }
  metadataEpisodeData(episode: Episode): MetadataEpisode | null { return this.metadataSeason()?.season?.episodes?.find(item => item.number === episode.episode) || null; }
  metadataEpisodeTitle(episode: Episode): string { return this.metadataEpisodeData(episode)?.name || episode.title; }
  metadataEpisodeStill(episode: Episode): string { return this.metadataEpisodeData(episode)?.stillUrl || ''; }
  metadataEpisodeOverview(episode: Episode): string { return this.metadataEpisodeData(episode)?.overview || ''; }
  metadataEpisodeRuntimeText(episode: Episode): string { return this.durationText(this.metadataEpisodeData(episode)?.runtime); }
  metadataEpisodeAirDate(episode: Episode): string { return this.airDateText(this.metadataEpisodeData(episode)?.airDate); }
  metadataEpisodeRatingText(episode: Episode): string { return this.ratingText(this.metadataEpisodeData(episode)?.rating); }
  metadataRatingText(): string { return this.ratingText(this.metadata()?.metadata?.rating); }
  ratingText(value?: number | null): string { return typeof value === 'number' && Number.isFinite(value) && value > 0 ? value.toFixed(1).replace('.', ',') : ''; }
  durationText(minutes?: number | null): string {
    if (typeof minutes !== 'number' || !Number.isFinite(minutes) || minutes <= 0) return '';
    const total = Math.round(minutes), hours = Math.floor(total / 60), rest = total % 60;
    if (!hours) return `${rest} min`;
    return rest ? `${hours} h ${rest} min` : `${hours} h`;
  }
  airDateText(value?: string | null): string {
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec((value || '').trim());
    if (!match) return '';
    const month = Number(match[2]), day = Number(match[3]);
    const months = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
    if (month < 1 || month > 12 || day < 1 || day > 31) return '';
    return `${day} ${months[month - 1]} ${match[1]}`;
  }
  episodeCode(episode: Episode): string { return `T${String(episode.season).padStart(2, '0')} E${String(episode.episode).padStart(2, '0')}`; }
  containerFormat(item: CatalogItem | null | undefined): string {
    const extension = (item?.containerExtension || '').trim().replace(/^\./, '').toLowerCase();
    return extension && /^[a-z0-9]{1,10}$/.test(extension) ? `.${extension}` : '';
  }
  episodeFormatLabel(episode: Episode): string {
    const extension = (episode.containerExtension || '').trim().replace(/^\./, '').toLowerCase();
    return extension && /^[a-z0-9]{1,10}$/.test(extension) ? `.${extension}` : '';
  }
  versionResolutionLabel(item: CatalogItem): string { return this.versionQualityLabel(item); }

  detailBackLabel(): string {
    const item = this.detailFor();
    const context = typeof window !== 'undefined'
      ? (window.history.state as { catalogContext?: { userId?: unknown; sourceId?: unknown; section?: unknown } })?.catalogContext
      : null;
    const section = context && context.userId === this.auth.user()?.id && context.sourceId === this.source()?.id && typeof context.section === 'string'
      ? context.section as LibrarySection : null;
    switch (section) {
      case 'home': return 'Inicio';
      case 'live': return 'En directo';
      case 'events': return 'Eventos';
      case 'movie': return 'Películas';
      case 'series': return 'Series';
      case 'favorites': return 'Mi lista';
      default: return item?.kind === 'series' ? 'Series' : 'Películas';
    }
  }
  private detailEpisodeProgressEntry(episode: Episode): Progress | null {
    if (!episode.contentKey) return null;
    return this.progress().find(entry => entry.kind === 'episode' && !entry.nextUp && entry.contentKey === episode.contentKey) || null;
  }
  detailEpisodeProgress(episode: Episode): number | null {
    const entry = this.detailEpisodeProgressEntry(episode);
    if (!entry) return null;
    const percent = Math.round(this.progressPercent(entry));
    return percent > 0 && percent < 100 ? percent : null;
  }
  private watchedFromLibraryAndProgress(state: LibraryItemState | null, entry: Progress | null): boolean {
    if (state?.watched === true || entry?.watched === true) return true;
    const stateUpdatedAt = state?.updatedAt || entry?.libraryUpdatedAt;
    if (stateUpdatedAt) {
      const stateAt = Date.parse(stateUpdatedAt);
      const entryAt = entry?.updatedAt ? Date.parse(entry.updatedAt) : Number.NaN;
      if (Number.isFinite(stateAt) && (!Number.isFinite(entryAt) || stateAt >= entryAt)) return false;
    }
    return !!entry && this.progressPercent(entry) >= WATCHED_PROGRESS_PERCENT;
  }
  detailContentWatched(contentKey?: string): boolean {
    if (!contentKey) return false;
    const entry = this.progress().find(item => !item.nextUp && item.contentKey === contentKey) || null;
    return this.watchedFromLibraryAndProgress(this.libraryStateFor(contentKey), entry);
  }
  detailMovieStateLabel(state: LibraryItemState, contentKey?: string): string {
    const watched = contentKey ? this.detailContentWatched(contentKey) : state.watched;
    return `${watched ? this.homeText('stateWatched') : this.homeText('stateUnwatched')}${state.hidden ? ' · ' + this.homeText('stateHidden') : ''}`;
  }
  detailEpisodeWatched(episode: Episode): boolean {
    return this.watchedFromLibraryAndProgress(this.libraryStateFor(episode.contentKey), this.detailEpisodeProgressEntry(episode));
  }
  blurUnwatchedEpisode(episode: Episode): boolean {
    return !!this.playbackPrefs.preferences().blurUnwatched && !this.detailEpisodeWatched(episode);
  }
  detailContinueEpisode(): Episode | null {
    if (this.detailFor()?.kind !== 'series') return null;
    const episodes = this.episodes();
    if (!episodes.length) return null;
    const entries = this.progress()
      .filter(entry => entry.kind === 'episode' && !entry.nextUp && this.progressPercent(entry) > 0 && this.progressPercent(entry) < WATCHED_PROGRESS_PERCENT)
      .sort((left, right) => (right.updatedAt || '').localeCompare(left.updatedAt || ''));
    for (const entry of entries) {
      const episode = episodes.find(candidate => candidate.contentKey === entry.contentKey);
      if (episode) return episode;
    }
    return null;
  }
  detailPrimaryEpisode(): Episode | null {
    if (this.detailFor()?.kind !== 'series') return null;
    const continueEpisode = this.detailContinueEpisode();
    if (continueEpisode) return continueEpisode;
    const episodes = [...this.episodes()].sort((left, right) => left.season - right.season || left.episode - right.episode);
    if (!episodes.length) return null;
    const nextUpEntry = this.progress().find(entry => entry.kind === 'episode' && entry.nextUp === true);
    if (nextUpEntry) {
      const nextEpisode = episodes.find(episode => episode.contentKey === nextUpEntry.contentKey);
      if (nextEpisode) return nextEpisode;
    }
    return episodes.find(episode => !!episode.contentKey && !this.detailEpisodeWatched(episode)) || episodes[0];
  }
  detailEpisodeIsPrimary(episode: Episode): boolean {
    const continueEpisode = this.detailContinueEpisode();
    if (continueEpisode) return continueEpisode.id === episode.id;
    const primary = this.detailPrimaryEpisode();
    if (!primary || this.detailEpisodeWatched(primary)) return false;
    return primary.id === episode.id;
  }
  detailEpisodeActionLabel(episode: Episode): string {
    const entry = this.detailEpisodeProgressEntry(episode);
    const percent = entry ? this.progressPercent(entry) : 0;
    return `${percent > 0 && percent < WATCHED_PROGRESS_PERCENT ? 'Continuar' : 'Reproducir'} ${this.episodeCode(episode)}`;
  }
  detailSeasonWatchedCount(): number { return this.detailSeasonWatchedTargets().length; }
  detailPreviousWatchedCount(): number { return this.detailPreviousWatchedTargets().length; }
  canMarkSelectedSeasonWatched(): boolean {
    return !this.detailBulkBusy() && this.runtimeSupports('library-bulk-actions') && this.detailSeasonWatchedTargets().length > 0;
  }
  canMarkPreviousEpisodesWatched(): boolean {
    return !this.detailBulkBusy() && this.runtimeSupports('library-bulk-actions') && this.detailPreviousWatchedTargets().length > 0;
  }
  seasonWatchedBulkTitle(): string {
    const season = this.selectedSeason();
    if (season === null) return '';
    const count = this.detailSeasonWatchedCount();
    if (!count) return `Marcar temporada ${season} como vista: ya está vista.`;
    return `Marcar temporada ${season} como vista: ${count} ${count === 1 ? 'episodio pendiente' : 'episodios pendientes'}.`;
  }
  previousEpisodesBulkTitle(): string {
    const primary = this.detailPrimaryEpisode();
    const count = this.detailPreviousWatchedCount();
    if (!primary) return 'Marcar capítulos anteriores como vistos: no hay capítulos anteriores.';
    if (!count) return `Marcar capítulos anteriores como vistos: no hay capítulos pendientes antes de ${this.episodeCode(primary)}.`;
    return `Marcar capítulos anteriores como vistos: ${count} ${count === 1 ? 'capítulo pendiente' : 'capítulos pendientes'} antes de ${this.episodeCode(primary)}.`;
  }
  markSelectedSeasonWatched(): void {
    if (!this.canMarkSelectedSeasonWatched()) return;
    const season = this.selectedSeason();
    if (season === null) return;
    this.markDetailEpisodesWatched('season', this.detailSeasonWatchedTargets(), `Temporada ${season}`);
  }
  markPreviousEpisodesWatched(): void {
    if (!this.canMarkPreviousEpisodesWatched()) return;
    const primary = this.detailPrimaryEpisode();
    if (!primary) return;
    this.markDetailEpisodesWatched('previous', this.detailPreviousWatchedTargets(), `anteriores a ${this.episodeCode(primary)}`);
  }
  private markDetailEpisodesWatched(kind: 'season' | 'previous', episodes: Episode[], label: string): void {
    if (this.detailBulkBusy() || !this.runtimeSupports('library-bulk-actions')) return;
    const keys = Array.from(new Set(episodes.map(episode => episode.contentKey).filter((key): key is string => !!key)));
    if (!keys.length) return;
    this.detailBulkBusy.set(kind);
    this.detailBulkError.set('');
    this.detailBulkNotice.set('');
    this.detailBulkRequest?.unsubscribe();
    this.detailBulkRequest = this.api.setLibraryItemsState(keys, 'watched').pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        const states = Array.isArray(result.states) ? result.states : [];
        this.libraryStates.update(values => {
          const next = { ...values };
          for (const state of states) if (state?.contentKey) next[state.contentKey] = state;
          return next;
        });
        const failed = states.filter(state => state.syncStatus === 'failed').length;
        const pending = states.filter(state => state.syncStatus === 'pending').length;
        const count = states.length;
        let notice = kind === 'season'
          ? `${label} marcada como vista (${count} ${count === 1 ? 'episodio' : 'episodios'}).`
          : `Capítulos ${label} marcados como vistos (${count} ${count === 1 ? 'episodio' : 'episodios'}).`;
        if (failed) notice += ` ${failed} no se ${failed === 1 ? 'pudo' : 'pudieron'} enviar a Trakt.`;
        else if (pending) notice += ' Sincronización con Trakt pendiente.';
        this.detailBulkNotice.set(notice);
        this.detailBulkError.set('');
        this.loadProgress(true);
      },
      error: err => {
        this.detailBulkError.set(this.safeMessage(err, 'No se pudieron marcar los episodios como vistos.'));
        this.detailBulkBusy.set('');
      },
      complete: () => this.detailBulkBusy.set(''),
    });
  }
  metadataGenreText(): string { return this.metadata()?.metadata?.genres?.map(genre => genre.name).join(' · ') || ''; }
  metadataCreditText(): string { return this.metadata()?.metadata?.credits?.map(person => person.character ? `${person.name} (${person.character})` : person.name).join(' · ') || ''; }
  metadataSeasonStatusText(): string { const value = this.metadataSeason(); if (!value || value.status === 'loading') return this.episodes().length ? 'Cargando detalles…' : ''; if (value.status === 'ready' || value.status === 'stale') return ''; return 'Detalles no disponibles.'; }
  private lockDetailScroll(): void {
    if (this.detailScrollStyles || typeof document === 'undefined') return;
    this.detailScrollStyles = { body: document.body.style.overflow, root: document.documentElement.style.overflow };
    document.body.style.overflow = 'hidden';
    document.documentElement.style.overflow = 'hidden';
  }
  private restoreDetailScroll(): void {
    if (!this.detailScrollStyles || typeof document === 'undefined') return;
    document.body.style.overflow = this.detailScrollStyles.body;
    document.documentElement.style.overflow = this.detailScrollStyles.root;
    this.detailScrollStyles = null;
  }
  private detailDialogElement(): HTMLElement | null {
    return typeof document === 'undefined' ? null : document.querySelector<HTMLElement>('.detail-dialog');
  }
  handleDetailKeydown(event: KeyboardEvent, kind: 'detail' | 'delete' | 'library'): void {
    const dialog = kind === 'detail' ? this.detailDialogElement() : kind === 'delete' ? this.deleteDialog?.nativeElement : this.libraryConfirmDialog?.nativeElement;
    if (!dialog) return;
    if (event.key === 'Escape') {
      event.preventDefault(); event.stopPropagation();
      if (kind === 'detail') { this.closeDetail(); return; }
      if (this.busy()) return;
      if (kind === 'delete') this.closeDeleteConfirmation();
      else this.cancelLibraryAction();
      return;
    }
    if (event.key !== 'Tab') return;
    event.stopPropagation();
    const controls = Array.from(dialog.querySelectorAll<HTMLElement>('button:not([disabled]), summary, select:not([disabled]), input:not([disabled]), textarea:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])'))
      .filter(control => control.getClientRects().length > 0);
    if (!controls.length) { event.preventDefault(); dialog.focus(); return; }
    const first = controls[0], last = controls[controls.length - 1];
    if (event.shiftKey && (document.activeElement === first || !dialog.contains(document.activeElement))) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && (document.activeElement === last || !dialog.contains(document.activeElement))) { event.preventDefault(); first.focus(); }
  }
  private clearDetail(): void {
    this.detailScrollRestoreCleanup?.();
    this.restoreDetailScroll();
    this.detailReturnScrollY = null;
    this.catalogLinkScrollY = null;
    this.favoriteActionError.set('');
    this.routeResolveGeneration++;
    this.versionSelectionGeneration++;
    this.detailBulkRequest?.unsubscribe();
    this.detailBulkBusy.set(''); this.detailBulkError.set(''); this.detailBulkNotice.set('');
    this.episodesRequest?.unsubscribe(); this.metadataRequest?.unsubscribe(); this.metadataSeasonRequest?.unsubscribe(); this.versionsRequest?.unsubscribe(); this.versionsCursorValue = ''; this.detailVersions.set([]); this.versionsLoading.set(false); this.versionsHasMore.set(false); this.versionsPartial.set(false); this.versionsError.set(''); this.episodesLoading.set(false); this.detailFor.set(null); this.episodesFor.set(null); this.episodes.set([]); this.selectedSeason.set(null); this.metadata.set(null); this.metadataSeason.set(null); this.detailTrigger = null;
  }
  async closeDetail(restoreFocus = true): Promise<void> {
    const historyContext = (window.history.state as { catalogContext?: { focusKey?: string } })?.catalogContext;
    const trigger = this.detailTrigger; this.detailTrigger = null;
    const returnScroll = this.detailReturnScrollY;
    this.pendingCatalogScrollY = returnScroll !== null && returnScroll > 0 ? returnScroll : null;
    const currentUrl = this.router.url;
    const returningToCatalog = /^\/(?:sources\/[^/]+\/(?:movies|series)\/[^/]+|peliculas\/[^/]+|series\/[^/]+)/.test(this.router.url);
    this.clearDetail();
    if (returningToCatalog) {
      const destination = await this.currentCatalogUrl();
      if (this.router.url === currentUrl) {
        await this.router.navigateByUrl(destination, { replaceUrl: true, state: this.contentNavigationState(historyContext?.focusKey) });
      }
    }
    if (restoreFocus && !this.destroyed) this.restoreDetailFocus(trigger, historyContext?.focusKey);
  }

  private resetHomeForSource(): void {
    this.undoHide();
    this.savingHide.set('');
    this.guideBatch.reset();
    this.clearLiveGuide();
    this.searchTask.cancel();
    this.homeRequestGeneration++;
    this.homeRequest?.unsubscribe();
    this.homeCategoryRequest?.unsubscribe();
    this.homeFeaturedRequest?.unsubscribe();
    this.homeFeaturedMetadataCache.clear();
    this.homeFeaturedIndex.set(0);
    this.homeLoadingSourceId = null;
    this.homeLoadedSourceId = null;
    this.homeLoadedAt = 0;
    this.homeLoadedLanguage = '';
    this.homeLoadedCatalogVersion = '';
    this.homeRecommendations.set([]);
    this.homeFeaturedMetadata.set(null);
    this.homeFeaturedBackdropFailed.set(false);
    this.homeLoadError.set('');
    this.homeLoadWarning.set('');
    this.homeLoading.set(false);
  }

  private pollCatalogStatus(): void {
    const source = this.source();
    if (!source || this.destroyed) return;
    if (this.catalogStatus()?.status === 'syncing') {
      if (!this.catalogWatch || this.catalogWatch.closed) this.watchCatalog(source.id);
      return;
    }
    if (this.catalogStatusRefreshing) return;
    this.catalogStatusRefreshing = true;
    this.api.catalogStatus(source.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: status => {
        this.catalogStatusRefreshing = false;
        if (this.destroyed || this.source()?.id !== source.id) return;
        const previous = this.catalogStatus();
        this.catalogStatus.set(status);
        if (status.status === 'syncing') {
          if (!this.catalogWatch || this.catalogWatch.closed) this.watchCatalog(source.id);
          return;
        }
        const catalogSection = ['live', 'movie', 'series'].includes(this.section());
        if (status.status === 'error' && previous?.status !== 'error' && catalogSection) {
          this.error.set('Falló la sincronización. Se conserva la última copia.');
        }
        const refreshed = !!previous && status.status === 'ready' && status.lastSucceededAt !== previous.lastSucceededAt;
        if (!refreshed || this.isContentDetailRoute()) return;
        if (this.section() === 'home') this.loadHome(false, false);
        else if (catalogSection && !this.busy()) this.loadCatalogFacets(source.id, this.section() as CatalogKind);
      },
      error: () => { this.catalogStatusRefreshing = false; },
    });
  }

  private checkHomeCatalogStatus(sourceId: string): void {
    this.catalogWatch?.unsubscribe();
    this.catalogWatch = this.api.catalogStatus(sourceId).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: status => {
        if (this.source()?.id !== sourceId) return;
        this.catalogStatus.set(status);
        if (status.status === 'empty') this.beginCatalogRefresh(sourceId);
        else if (status.status === 'syncing') this.watchCatalog(sourceId);
      },
      error: () => undefined,
    });
  }

  private loadHome(force = false, refreshProgress = true): void {
    const source = this.source();
    if (!source) { this.resetHomeForSource(); return; }
    if (refreshProgress) this.loadProgress(force);
    const languages = this.activeHomeLanguages();
    const languageKey = languages.join(',');
    const catalogVersion = this.catalogStatus()?.lastSucceededAt || this.catalogStatus()?.updatedAt || '';
    const fresh = this.homeLoadedSourceId === source.id && this.homeLoadedLanguage === languageKey
      && this.homeLoadedCatalogVersion === catalogVersion && Date.now() - this.homeLoadedAt < 15 * 60 * 1000;
    if (!force && (this.homeLoadingSourceId === source.id || fresh)) return;
    if (!force && !this.catalogStatus()) this.checkHomeCatalogStatus(source.id);
    if (force) this.homeLoadedSourceId = null;
    this.homeFeaturedIndex.set(0);

    this.homeRequest?.unsubscribe();
    this.homeCategoryRequest?.unsubscribe();
    this.homeFeaturedRequest?.unsubscribe();
    this.homeFeaturedMetadata.set(null);
    this.homeFeaturedBackdropFailed.set(false);
    this.homeLoadError.set('');
    this.homeLoadWarning.set('');
    const generation = ++this.homeRequestGeneration;
    this.homeLoadingSourceId = source.id;
    this.homeLoading.set(true);
    const failures = new Set<string>();
    const english = this.accountLanguage() === 'en-US';
    const popular = (kind: 'movie' | 'series') => this.homeText(kind === 'movie' ? 'popularMovies' : 'popularSeries');
    const resilient = <T>(label: string, request: Observable<T>) => request.pipe(
      retry({ count: 1, delay: error => error instanceof HttpErrorResponse && [0, 408, 500, 502, 503, 504].includes(error.status)
        ? timer(700) : throwError(() => error) }),
      catchError(() => { failures.add(label); return of(null); }),
    );
    const currentYear = new Date().getFullYear();
    const discoveryByLanguage = (kind: 'movie' | 'series') => concat(...languages.map(language =>
      resilient(popular(kind), this.api.discovery(source.id, kind, '', '', language, '')).pipe(
        map((page): { language: string; page: DiscoveryPage | null } => ({ language, page })),
      ))).pipe(toArray());
    const yearItemsByLanguage = (kind: 'movie' | 'series') => forkJoin(languages.map(language =>
      resilient(`${this.homeText(kind === 'movie' ? 'movies' : 'series')} ${currentYear}`,
        this.api.items(source.id, kind, '', language, 1, '', true, '', false, currentYear)).pipe(
        map(result => ({ language, items: result?.items || [] as CatalogItem[] })),
      )));
    const categoriesByLanguage = (kind: 'movie' | 'series') => forkJoin(languages.map(language =>
      resilient(english ? 'Categories' : 'Categorías', this.api.categories(source.id, kind, language)).pipe(
        map(result => ({ language, categories: result?.categories || [] as Category[] })),
      )));
    const requests = forkJoin({
      movies: discoveryByLanguage('movie'),
      series: discoveryByLanguage('series'),
      yearMovies: yearItemsByLanguage('movie'),
      yearSeries: yearItemsByLanguage('series'),
      movieCategories: categoriesByLanguage('movie'),
      seriesCategories: categoriesByLanguage('series'),
    });
    const mergeItems = (groups: CatalogItem[][]): CatalogItem[] =>
      [...new Map(groups.flat().map(item => [item.kind + ':' + item.id, item])).values()];
    this.homeRequest = requests.pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: data => {
        if (generation !== this.homeRequestGeneration || this.source()?.id !== source.id) return;
        if (data.movies.some(entry => entry.page?.status === 'unavailable')) failures.add(popular('movie'));
        if (data.series.some(entry => entry.page?.status === 'unavailable')) failures.add(popular('series'));
        const discoveryMovies = mergeItems(data.movies.map(entry => entry.page?.items || []));
        const discoverySeries = mergeItems(data.series.map(entry => entry.page?.items || []));
        const yearMovies = mergeItems(data.yearMovies.map(entry => entry.items));
        const yearSeries = mergeItems(data.yearSeries.map(entry => entry.items));
        const rows: HomeRecommendationRow[] = [];
        if (discoveryMovies.length) rows.push({ id: 'cinemeta-movies', kicker: 'CINEMETA · DISPONIBLES EN TU IPTV', title: 'Películas populares', items: discoveryMovies.slice(0, 12) });
        if (discoverySeries.length) rows.push({ id: 'cinemeta-series', kicker: 'CINEMETA · DISPONIBLES EN TU IPTV', title: 'Series populares', items: discoverySeries.slice(0, 12) });
        if (yearMovies.length) rows.push({ id: 'year-movies', kicker: 'ESTRENOS DEL AÑO', title: `${this.homeText('movies')} ${currentYear}`, items: yearMovies.slice(0, 12) });
        if (yearSeries.length) rows.push({ id: 'year-series', kicker: 'ESTRENOS DEL AÑO', title: `${this.homeText('series')} ${currentYear}`, items: yearSeries.slice(0, 12) });

        const yearCategoryMatch = new RegExp(`\\b${currentYear}\\b|\\b(?:estrenos?|novedades|recientes?|nuev[oa]s?|[uú]ltim[oa]s|lanzamientos?)\\b`, 'i');
        const definitions: Array<{ id: string; title: string; match: RegExp; types: readonly ('movie' | 'series')[] }> = [
          { id: 'netflix', title: 'Netflix', match: /\bnetflix\b/i, types: ['movie', 'series'] },
          { id: 'hbo-max', title: 'HBO / Max', match: /\bhbo\b|\bmax\b/i, types: ['movie', 'series'] },
          { id: 'trending', title: this.homeText('trending'), match: /\btrending\b|\btendencias?\b/i, types: ['movie', 'series'] },
          { id: 'year-movies', title: `${this.homeText('movies')} ${currentYear}`, match: yearCategoryMatch, types: ['movie'] },
          { id: 'year-series', title: `${this.homeText('series')} ${currentYear}`, match: yearCategoryMatch, types: ['series'] },
        ];
        type MatchedCategory = { definition: typeof definitions[number]; type: 'movie' | 'series'; category: Category; languages: string[] };
        const matches: MatchedCategory[] = [];
        for (const definition of definitions) {
          for (const type of definition.types) {
            const groups = type === 'movie' ? data.movieCategories : data.seriesCategories;
            const grouped = new Map<string, { category: Category; languages: string[] }>();
            for (const group of groups) {
              if (!group) continue;
              for (const category of group.categories) {
                if (!definition.match.test(category.name)) continue;
                const existing = grouped.get(category.id);
                if (existing) {
                  if (!existing.languages.includes(group.language)) existing.languages.push(group.language);
                } else {
                  grouped.set(category.id, { category, languages: [group.language] });
                }
              }
            }
            const selected = [...grouped.values()][0];
            if (selected) matches.push({ definition, type, category: selected.category, languages: selected.languages });
          }
        }
        const categoryRequests = matches.map(match => forkJoin(match.languages.map(language =>
          resilient(match.definition.title, this.api.items(source.id, match.type, match.category.id, language, 1, '', true)).pipe(
            map(result => result?.items ?? []),
          ))).pipe(map(groups => mergeItems(groups))));
        const providerRows = (categoryResults: CatalogItem[][]) => {
          const combined = new Map<string, HomeRecommendationRow>();
          matches.forEach((match, index) => {
            const items = categoryResults[index] || [];
            if (!items.length) return;
            const row = combined.get(match.definition.id) || { id: match.definition.id, kicker: 'CATEGORÍA VERIFICADA DEL PROVEEDOR', title: match.definition.title, items: [] };
            row.items.push(...items.slice(0, 8));
            combined.set(match.definition.id, row);
          });
          return [...combined.values()].map(row => ({ ...row, items: [...new Map(row.items.map(item => [item.kind + ':' + item.id, item])).values()].slice(0, 12) })).filter(row => row.items.length);
        };
        const finish = (provider: HomeRecommendationRow[]) => {
          const merged = [...rows];
          for (const row of provider) {
            const existing = merged.find(candidate => candidate.id === row.id);
            if (!existing) { merged.push(row); continue; }
            existing.items = [...new Map([...existing.items, ...row.items].map(item => [item.kind + ':' + item.id, item])).values()].slice(0, 12);
          }
          const freshRows = merged;
          const sameCatalog = this.homeLoadedSourceId === source.id && this.homeLoadedLanguage === languageKey && this.homeLoadedCatalogVersion === catalogVersion;
          const allRows = freshRows.length || !failures.size || !sameCatalog ? freshRows : this.homeRecommendations();
          const unique = new Map(allRows.flatMap(row => row.items).map(item => [item.kind + ':' + item.id, item]));
          void Promise.all([...unique].map(async ([key, item]) => [key, await this.contentRoutes.item(source, item)] as const)).then(entries => {
            if (generation !== this.homeRequestGeneration || this.source()?.id !== source.id) return;
            this.contentUrls.update(urls => ({ ...urls, ...Object.fromEntries(entries) }));
            this.homeRecommendations.set(allRows);
            this.tryRestorePendingFocus();
            this.restorePendingCatalogScroll();
            this.homeLoadedSourceId = source.id;
            this.homeLoadedAt = failures.size ? 0 : Date.now();
            this.homeLoadedLanguage = languageKey;
            this.homeLoadedCatalogVersion = this.catalogStatus()?.lastSucceededAt || this.catalogStatus()?.updatedAt || '';
            this.homeLoadingSourceId = null;
            this.homeLoading.set(false);
            this.updateHomeRequestStatus(allRows, failures);
          }).catch(() => {
            if (generation !== this.homeRequestGeneration || this.source()?.id !== source.id) return;
            this.homeRecommendations.set(allRows);
            this.tryRestorePendingFocus();
            this.restorePendingCatalogScroll();
            this.homeLoadedSourceId = source.id;
            this.homeLoadedAt = 0;
            this.homeLoadedLanguage = languageKey;
            this.homeLoadedCatalogVersion = this.catalogStatus()?.lastSucceededAt || this.catalogStatus()?.updatedAt || '';
            this.homeLoadingSourceId = null;
            this.homeLoading.set(false);
            failures.add(english ? 'Title links' : 'Enlaces de títulos');
            this.updateHomeRequestStatus(allRows, failures);
          });
        };
        if (!matches.length) { finish([]); return; }
        this.homeCategoryRequest = forkJoin(categoryRequests).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
          next: categoryResults => finish(providerRows(categoryResults)),
          error: () => finish([]),
        });
      },
      error: () => {
        if (generation !== this.homeRequestGeneration || this.source()?.id !== source.id) return;
        this.pendingCatalogScrollY = null;
        this.homeLoadedSourceId = null; this.homeLoadedAt = 0; this.homeLoadingSourceId = null; this.homeLoading.set(false);
        this.homeLoadError.set('Comprueba la conexión.');
      },
    });
  }

  private updateHomeRequestStatus(rows: HomeRecommendationRow[], failures: Set<string>): void {
    if (!failures.size) { this.homeLoadError.set(''); this.homeLoadWarning.set(''); return; }
    if (rows.length) {
      this.homeLoadError.set('');
      const prefix = this.accountLanguage() === 'en-US' ? 'Could not refresh' : 'No se pudo actualizar';
      this.homeLoadWarning.set(`${prefix}: ${[...failures].join(', ')}.`);
    } else {
      this.homeLoadWarning.set('');
      this.homeLoadError.set('Comprueba la conexión.');
    }
  }

  private loadHomeFeaturedMetadata(source: Source, item: CatalogItem, generation: number): void {
    const cacheKey = `${source.id}:${item.kind}:${item.id}:${this.accountLanguage()}`;
    const cached = this.homeFeaturedMetadataCache.get(cacheKey);
    this.homeFeaturedRequest?.unsubscribe();
    this.homeFeaturedBackdropFailed.set(false);
    if (cached) {
      this.homeFeaturedMetadata.set(cached);
      return;
    }
    this.homeFeaturedMetadata.set(null);
    this.homeFeaturedRequest = this.api.recommendationMetadata(source.id, item.kind as 'movie' | 'series', item.id)
      .pipe(catchError(() => of(null)), takeUntilDestroyed(this.destroyRef))
      .subscribe(metadata => {
        const value = metadata?.metadata || null;
        if (value) this.homeFeaturedMetadataCache.set(cacheKey, value);
        const current = this.homeFeatured();
        if (generation !== this.homeRequestGeneration || this.source()?.id !== source.id || current?.kind !== item.kind || current?.id !== item.id) return;
        this.homeFeaturedMetadata.set(value);
      });
  }

  markHomeBackdropFailed(): void { this.homeFeaturedBackdropFailed.set(true); }
  readonly failedPoster = signal<CatalogItem | null>(null);
  featuredPosterError(event: Event, item: CatalogItem): void {
    this.showPosterFallback(event, item.fallbackImageUrl);
    if ((event.currentTarget as HTMLImageElement).hidden) this.failedPoster.set(item);
  }
  hasFeaturedPoster(featured: CatalogItem): boolean { return this.failedPoster() !== featured && !!(featured.imageUrl || this.homeFeaturedMetadata()?.posterUrl || featured.fallbackImageUrl); }
  retryHome(): void { this.loadHome(true, true); }

  loadLibrary(forceProgress = false): void {
    this.loadFavorites();
    this.loadProgress(forceProgress);
    this.loadLists();
  }
  loadLists(force = false): void {
    if (!force && (this.listsLoading() || this.listsLoaded())) return;
    this.listsRequest?.unsubscribe();
    this.listsLoading.set(true);
    this.listsError.set('');
    this.listsRequest = this.api.lists().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ lists }) => {
        this.lists.set(lists);
        this.listsLoaded.set(true);
        this.listsLoading.set(false);
        this.listsError.set('');
      },
      error: err => {
        this.listsError.set(this.safeMessage(err, 'No se pudieron cargar las listas.'));
        this.listsLoading.set(false);
      },
    });
  }
  private async reloadLists(): Promise<void> {
    const { lists } = await firstValueFrom(this.api.lists());
    this.lists.set(lists);
    this.listsLoaded.set(true);
    this.listsError.set('');
  }
  async createUserList(title: string, note: string): Promise<UserList | null> {
    if (this.listBusy()) return null;
    this.listBusy.set(true); this.listActionError.set(''); this.listActionNotice.set('');
    try {
      const list = await firstValueFrom(this.api.createList(title.trim(), note.trim()));
      await this.reloadLists();
      this.listActionNotice.set('Lista creada');
      return list;
    } catch (err) {
      this.listActionError.set(this.safeMessage(err, 'No se pudo crear la lista.'));
      return null;
    } finally {
      this.listBusy.set(false);
    }
  }
  async updateUserList(id: string, title: string, note: string): Promise<boolean> {
    if (this.listBusy()) return false;
    this.listBusy.set(true); this.listActionError.set(''); this.listActionNotice.set('');
    try {
      await firstValueFrom(this.api.updateList(id, title.trim(), note.trim()));
      await this.reloadLists();
      this.listActionNotice.set('Lista actualizada');
      return true;
    } catch (err) {
      this.listActionError.set(this.safeMessage(err, 'No se pudo guardar la lista.'));
      return false;
    } finally {
      this.listBusy.set(false);
    }
  }
  async deleteUserList(id: string): Promise<boolean> {
    if (this.listBusy()) return false;
    this.listBusy.set(true); this.listActionError.set(''); this.listActionNotice.set('');
    try {
      await firstValueFrom(this.api.deleteList(id));
      await this.reloadLists();
      this.listActionNotice.set('Lista eliminada');
      return true;
    } catch (err) {
      this.listActionError.set(this.safeMessage(err, 'No se pudo eliminar la lista.'));
      return false;
    } finally {
      this.listBusy.set(false);
    }
  }
  private listItemFor(list: UserList, contentKey: string): UserListItem | undefined {
    return list.items.find(item => item.contentKey === contentKey);
  }
  async toggleContentInList(listId: string, contentKey: string, title: string, kind: ListKind): Promise<boolean> {
    if (this.listBusy()) return false;
    const list = this.lists().find(candidate => candidate.id === listId);
    if (!list) return false;
    this.listBusy.set(true); this.listActionError.set(''); this.listActionNotice.set('');
    try {
      const existing = this.listItemFor(list, contentKey);
      if (existing) await firstValueFrom(this.api.removeListItem(listId, existing.id));
      else await firstValueFrom(this.api.addListItem(listId, contentKey, title, kind));
      await this.reloadLists();
      this.listActionNotice.set(existing ? 'Quitado de la lista' : 'Añadido a la lista');
      return true;
    } catch (err) {
      this.listActionError.set(this.safeMessage(err, 'No se pudo actualizar la lista.'));
      return false;
    } finally {
      this.listBusy.set(false);
    }
  }
  async removeListItem(listId: string, itemId: string): Promise<boolean> {
    if (this.listBusy()) return false;
    this.listBusy.set(true); this.listActionError.set(''); this.listActionNotice.set('');
    try {
      await firstValueFrom(this.api.removeListItem(listId, itemId));
      await this.reloadLists();
      this.listActionNotice.set('Título quitado de la lista');
      return true;
    } catch (err) {
      this.listActionError.set(this.safeMessage(err, 'No se pudo quitar el título de la lista.'));
      return false;
    } finally {
      this.listBusy.set(false);
    }
  }
  listContains(list: UserList, contentKey: string): boolean { return !!this.listItemFor(list, contentKey); }
  loadHomePersonalization(): void {
    this.loadNotifications();
    this.loadReminders();
    this.api.homePreferences().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ rows }) => this.homeRowPrefs.set(Array.isArray(rows) ? rows : []),
      error: () => undefined,
    });
    this.api.contentFeedback().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ feedback }) => {
        const map: Record<string, ContentFeedback> = {};
        for (const item of feedback || []) if (item.contentKey) map[item.contentKey] = item;
        this.contentFeedback.set(map);
      },
      error: () => undefined,
    });
  }
  async saveHomeRows(rows: HomeRowPreference[]): Promise<boolean> {
    const previous = this.homeRowPrefs();
    this.homeRowPrefs.set(rows);
    try {
      const saved = await firstValueFrom(this.api.saveHomePreferences(rows));
      this.homeRowPrefs.set(saved.rows || rows);
      return true;
    } catch (err) {
      this.homeRowPrefs.set(previous);
      this.notice.set(this.safeMessage(err, 'No se pudieron guardar las preferencias de Inicio.'));
      return false;
    }
  }
  feedbackFor(contentKey?: string): ContentFeedback {
    if (!contentKey) return { contentKey: '', liked: false, disliked: false, seen: false, dismissed: false };
    return this.contentFeedback()[contentKey] || { contentKey, liked: false, disliked: false, seen: false, dismissed: false };
  }
  isContentDismissed(contentKey?: string): boolean { return !!contentKey && !!this.contentFeedback()[contentKey]?.dismissed; }
  async setContentFeedback(contentKey: string, patch: Partial<Pick<ContentFeedback, 'liked' | 'disliked' | 'seen' | 'dismissed'>>): Promise<void> {
    if (!contentKey) return;
    this.contentFeedbackError.set('');
    const previous = this.feedbackFor(contentKey);
    const next: ContentFeedback = { ...previous, ...patch };
    if (patch.liked === true) next.disliked = false;
    if (patch.disliked === true) next.liked = false;
    this.contentFeedback.update(map => ({ ...map, [contentKey]: next }));
    try {
      const saved = await firstValueFrom(this.api.saveContentFeedback(contentKey, patch));
      this.contentFeedback.update(map => ({ ...map, [contentKey]: saved }));
    } catch (err) {
      this.contentFeedback.update(map => ({ ...map, [contentKey]: previous }));
      this.contentFeedbackError.set(this.safeMessage(err, 'No se pudo guardar la valoración.'));
    }
  }
  openSimilarSuggestion(title: string, kind: 'movie' | 'series'): void {
    if (!title) return;
    this.clearDetail();
    this.searchCatalogTitle(title, kind === 'series' ? 'series' : 'movie');
  }
  loadNotifications(force = false): void {
    if (this.notificationsLoading() && !force) return;
    this.notificationsLoading.set(true);
    this.api.notifications().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ notifications }) => {
        this.notifications.set(Array.isArray(notifications) ? notifications : []);
        this.notificationsError.set('');
        this.notificationsLoading.set(false);
      },
      error: err => {
        this.notificationsLoading.set(false);
        this.notificationsError.set(this.safeMessage(err, 'No se pudieron cargar los avisos.'));
      },
    });
  }
  loadReminders(): void {
    this.api.reminders().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ reminders }) => this.reminders.set(Array.isArray(reminders) ? reminders : []),
      error: () => undefined,
    });
  }
  openNotifications(): void {
    this.notificationsOpen.set(true);
    this.notificationsError.set('');
    this.loadNotifications(true);
    this.loadReminders();
  }
  closeNotifications(): void { this.notificationsOpen.set(false); }
  hasReminder(kind: 'series' | 'event', key: string): boolean {
    return this.reminders().some(item => item.kind === kind && item.key === key);
  }
  async markNotificationRead(notification: AppNotification): Promise<void> {
    if (notification.read || this.notificationBusy()) return;
    this.notifications.update(items => items.map(item => item.id === notification.id ? { ...item, read: true } : item));
    try { await firstValueFrom(this.api.markNotificationRead(notification.id)); }
    catch { this.notifications.update(items => items.map(item => item.id === notification.id ? { ...item, read: false } : item)); }
  }
  async markAllNotificationsRead(): Promise<void> {
    if (this.notificationBusy()) return;
    this.notificationBusy.set('all');
    const previous = this.notifications();
    this.notifications.update(items => items.map(item => ({ ...item, read: true })));
    try { await firstValueFrom(this.api.markAllNotificationsRead()); }
    catch (err) {
      this.notifications.set(previous);
      this.notificationsError.set(this.safeMessage(err, 'No se pudieron marcar los avisos como leídos.'));
    } finally { this.notificationBusy.set(''); }
  }
  async toggleReminder(kind: 'series' | 'event', key: string, title: string, detail: string): Promise<void> {
    if (!this.runtimeSupports('notifications-and-reminders') || this.notificationBusy()) return;
    this.notificationBusy.set(kind + ':' + key);
    this.notificationsError.set('');
    try {
      if (this.hasReminder(kind, key)) {
        await firstValueFrom(this.api.removeReminder(kind, key));
        this.reminders.update(items => items.filter(item => !(item.kind === kind && item.key === key)));
      } else {
        const saved = await firstValueFrom(this.api.putReminder(kind, key, title, detail));
        this.reminders.update(items => [...items.filter(item => !(item.kind === kind && item.key === key)), saved]);
      }
      this.loadNotifications(true);
    } catch (err) {
      this.notificationsError.set(this.safeMessage(err, 'No se pudo guardar el recordatorio.'));
    } finally { this.notificationBusy.set(''); }
  }
  openNotification(notification: AppNotification): void {
    void this.markNotificationRead(notification);
    this.closeNotifications();
    if (notification.targetKind === 'event') {
      this.selectSection('events');
      return;
    }
    if (notification.targetKind === 'series') {
      const follow = this.seriesFollows().find(item => item.seriesId === notification.targetKey);
      if (follow) { void this.openFollowedSeries(follow); return; }
    }
  }
  requestSeriesReminder(seriesId: string, title: string, detail: string): void {
    void this.toggleReminder('series', seriesId, title, detail);
  }
  private loadProgress(force = false): void {
    this.loadWatchedMovieKeys();
    this.loadWatchedSeriesKeys();
    if (!force && this.progressLoading() && this.progressRequest && !this.progressRequest.closed) return;
    this.progressRequest?.unsubscribe();
    if (this.progressArtworkRetryTimer) clearTimeout(this.progressArtworkRetryTimer);
    this.progressArtworkRetryTimer = undefined;
    this.progressArtworkRetried = false;
    this.progressError.set('');
    this.progressLoading.set(true);
    this.progressRequest = this.api.progress().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: payload => {
        this.progressLoading.set(false);
        this.applyProgressPayload(payload);
      },
      error: err => { this.progressLoading.set(false); this.progressIntegrationStatus.set('degraded'); this.progressError.set(this.safeMessage(err, 'No se pudo sincronizar el progreso de Trakt.')); },
    });
  }
  private applyProgressPayload(payload: ProgressResponse): void {
    this.progress.set(payload.progress); this.progressError.set('');
    this.progressIntegrationStatus.set(payload.integrationStatus || null);
    this.progressIntegrationErrorCode.set(payload.integrationErrorCode || '');
    this.tryRestorePendingFocus();
    const missingArtwork = payload.progress.some(entry => !entry.posterUrl && !entry.backdropUrl && !entry.imageUrl);
    if (!missingArtwork || this.progressArtworkRetried || this.destroyed) return;
    // The API fills missing Trakt artwork from TMDB right after responding.
    // Re-read once quietly so the first visit also ends up with real images.
    this.progressArtworkRetried = true;
    this.progressArtworkRetryTimer = setTimeout(() => {
      this.progressArtworkRetryTimer = undefined;
      if (this.destroyed) return;
      this.api.progress().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
        next: payload => {
          this.progress.set(payload.progress);
          this.progressIntegrationStatus.set(payload.integrationStatus || null);
          this.progressIntegrationErrorCode.set(payload.integrationErrorCode || '');
        },
        error: () => undefined,
      });
    }, 2200);
  }
  progressIntegrationMessage(): string {
    if (this.progressError()) return this.progress().length
      ? 'No se pudo actualizar el progreso; se muestran los últimos datos disponibles.'
      : 'No se pudo cargar el progreso; inténtalo de nuevo.';
    const status = this.progressIntegrationStatus();
    if (!status || status === 'healthy') return '';
    if (status === 'not_configured') return 'Trakt no está configurado; este progreso procede de tu catálogo local.';
    const cause = this.progressIntegrationErrorCode();
    const reason = cause === 'rate_limited' ? 'Trakt ha limitado las solicitudes'
      : cause === 'authorization_required' ? 'Trakt requiere una nueva autorización'
      : cause === 'remote_unavailable' ? 'Trakt no está disponible'
      : cause === 'network_error' ? 'No se pudo conectar con Trakt'
      : 'No se pudo sincronizar con Trakt';
    return `${reason}; se muestra el progreso local.`;
  }
  retryProgress(): void { this.loadProgress(true); }
  loadFavorites(): void {
    this.favoritesRequest?.unsubscribe();
    this.favoritesLoading.set(true); this.favoritesError.set('');
    this.loadSeriesFollows(true);
    this.favoritesRequest = this.api.favorites().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ favorites }) => { this.favorites.set(favorites); this.favoritesError.set(''); this.favoritesLoading.set(false); if (this.section() === 'live' && this.liveView() === 'favorites') this.loadItems(); },
      error: err => { this.favoritesError.set(this.safeMessage(err, 'No se pudo cargar Mi lista.')); this.favoritesLoading.set(false); },
    });
  }
  loadSeriesFollows(force = false): void {
    if (!this.runtimeSupports('series-follows')) { this.seriesFollowsError.set('La API necesita actualizarse para mostrar el seguimiento de series.'); this.seriesFollowsLoaded.set(false); this.seriesFollowsLoading.set(false); return; }
    if (this.seriesFollowsLoading() || (!force && this.seriesFollowsLoaded())) return;
    this.seriesFollowsLoading.set(true);
    this.seriesFollowsError.set('');
    this.api.seriesFollows().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ follows }) => { this.seriesFollows.set(follows); this.seriesFollowsLoaded.set(true); this.seriesFollowsError.set(''); },
      error: err => {
        this.seriesFollowsError.set(this.safeMessage(err, 'No se pudo cargar el seguimiento de series.'));
        this.seriesFollowsLoading.set(false);
      },
      complete: () => this.seriesFollowsLoading.set(false),
    });
  }
  private seriesFollowKey(value: CatalogItem | SeriesFollow): string {
    const sourceId = 'sourceId' in value ? value.sourceId : this.source()?.id || '';
    const seriesId = 'seriesId' in value ? value.seriesId : value.id;
    return `${sourceId}:${seriesId}`;
  }
  seriesFollowFor(item: CatalogItem): SeriesFollow | null {
    if (item.kind !== 'series') return null;
    const sourceId = this.source()?.id;
    return sourceId ? this.seriesFollows().find(follow => follow.sourceId === sourceId && follow.seriesId === item.id) || null : null;
  }
  seriesFollowBusy(value: CatalogItem | SeriesFollow): boolean { return !!this.seriesFollowBusyKeys()[this.seriesFollowKey(value)]; }
  seriesFollowActionError(value: CatalogItem | SeriesFollow): string { return this.seriesFollowActionErrors()[this.seriesFollowKey(value)] || ''; }
  seriesFollowAvailabilityLabel(follow: SeriesFollow): string {
    switch (follow.availability) {
      case 'source_unavailable': return 'Fuente no disponible';
      case 'catalog_unavailable': return 'Disponibilidad no confirmada';
      case 'series_unavailable': return 'Serie no disponible';
      default: return 'Disponible en el catálogo';
    }
  }
  toggleSeriesFollow(item: CatalogItem): void {
    if (!this.runtimeSupports('series-follows')) {
      const key = this.seriesFollowKey(item);
      this.seriesFollowActionErrors.update(values => ({ ...values, [key]: 'Actualiza la API para seguir series.' }));
      return;
    }
    const source = this.source();
    if (!source || item.kind !== 'series' || this.seriesFollowBusy(item)) return;
    const key = this.seriesFollowKey(item);
    const current = this.seriesFollowFor(item);
    this.seriesFollowBusyKeys.update(values => ({ ...values, [key]: true }));
    this.seriesFollowActionErrors.update(values => ({ ...values, [key]: '' }));
    const fail = (err: unknown) => {
      this.seriesFollowActionErrors.update(values => ({ ...values, [key]: this.safeMessage(err, current ? 'No se pudo dejar de seguir la serie.' : 'No se pudo seguir la serie.') }));
      this.seriesFollowBusyKeys.update(values => ({ ...values, [key]: false }));
    };
    const complete = () => this.seriesFollowBusyKeys.update(values => ({ ...values, [key]: false }));
    if (current) {
      this.api.unfollowSeries(current.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
        next: () => {
          this.seriesFollows.update(follows => follows.filter(follow => follow.id !== current.id));
          this.seriesContinuations.update(values => { const next = { ...values }; delete next[current.id]; return next; });
          this.seriesFollowsLoaded.set(true);
          this.notice.set('Serie quitada de Mi lista.');
        },
        error: fail,
        complete,
      });
      return;
    }
    this.api.followSeries(source.id, item.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: follow => {
        this.seriesFollows.update(follows => [...follows.filter(existing => existing.id !== follow.id && this.seriesFollowKey(existing) !== key), follow]);
        this.seriesFollowsLoaded.set(true);
        this.notice.set('Serie añadida a Mi lista.');
      },
      error: fail,
      complete,
    });
  }
  private seriesWatchKey(item: CatalogItem): string {
    return `${this.source()?.id || ''}:${item.id}`;
  }
  seriesWatchBusy(item: CatalogItem): boolean { return !!this.seriesWatchBusyKeys()[this.seriesWatchKey(item)]; }
  seriesWatchError(item: CatalogItem): string { return this.seriesWatchErrors()[this.seriesWatchKey(item)] || ''; }
  async markSeriesWatchedFromCatalog(item: CatalogItem): Promise<void> {
    if (item.kind !== 'series') return;
    const source = this.source();
    const key = this.seriesWatchKey(item);
    if (!source || this.seriesWatchBusy(item)) return;
    this.seriesWatchBusyKeys.update(values => ({ ...values, [key]: true }));
    this.seriesWatchErrors.update(values => ({ ...values, [key]: '' }));
    const sourceId = source.id;
    try {
      if (!this.runtimeSupports('library-bulk-actions')) {
        this.seriesWatchErrors.update(values => ({ ...values, [key]: 'La API necesita actualizarse para marcar los episodios como vistos.' }));
        return;
      }
      const payload = await firstValueFrom(this.api.episodes(sourceId, item.id));
      if (this.source()?.id !== sourceId) return;
      if (payload.states) this.libraryStates.update(values => ({ ...values, ...payload.states }));
      const episodes = (payload.episodes || []).filter(episode => !!episode.contentKey);
      if (!episodes.length) {
        this.seriesWatchErrors.update(values => ({ ...values, [key]: 'La serie no tiene episodios disponibles para marcar como vistos.' }));
        return;
      }
      const pending = episodes.map(episode => episode.contentKey!).filter(contentKey => !payload.states?.[contentKey]?.watched);
      const updated: LibraryItemState[] = [];
      for (let index = 0; index < pending.length; index += 400) {
        const result = await firstValueFrom(this.api.setLibraryItemsState(pending.slice(index, index + 400), 'watched'));
        if (this.source()?.id !== sourceId) return;
        const states = result.states || [];
        updated.push(...states);
        this.libraryStates.update(values => {
          const next = { ...values };
          for (const state of states) if (state?.contentKey) next[state.contentKey] = state;
          return next;
        });
      }
      if (item.contentKey) {
        const seriesState = await firstValueFrom(this.api.setLibraryItemState(item.contentKey, 'watched'));
        if (this.source()?.id !== sourceId) return;
        this.watchedSeriesKeys.update(keys => { const next = new Set(keys); next.add(item.contentKey!); return next; });
        if (seriesState?.contentKey) {
          this.libraryStates.update(values => ({ ...values, [item.contentKey!]: seriesState }));
        }
      }
      this.loadProgress(true);
      if (!pending.length) {
        this.notice.set('La serie ya está marcada como vista.');
        return;
      }
      const count = updated.length || pending.length;
      const failed = updated.filter(state => state.syncStatus === 'failed').length;
      const syncPending = updated.filter(state => state.syncStatus === 'pending').length;
      let message = `Serie marcada como vista (${count} ${count === 1 ? 'episodio' : 'episodios'}).`;
      if (failed) message += ` ${failed} no se ${failed === 1 ? 'pudo' : 'pudieron'} enviar a Trakt.`;
      else if (syncPending) message += ' Sincronización con Trakt pendiente.';
      this.notice.set(message);
    } catch (err) {
      if (this.source()?.id !== sourceId) return;
      this.seriesWatchErrors.update(values => ({ ...values, [key]: this.safeMessage(err, 'No se pudo marcar la serie como vista.') }));
    } finally {
      this.seriesWatchBusyKeys.update(values => { const next = { ...values }; delete next[key]; return next; });
    }
  }
  unfollowSeries(follow: SeriesFollow): void {
    if (!this.runtimeSupports('series-follows')) return;
    const key = this.seriesFollowKey(follow);
    if (this.seriesFollowBusy(follow)) return;
    this.seriesFollowBusyKeys.update(values => ({ ...values, [key]: true }));
    this.seriesFollowActionErrors.update(values => ({ ...values, [key]: '' }));
    this.api.unfollowSeries(follow.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.seriesFollows.update(follows => follows.filter(item => item.id !== follow.id));
        this.seriesContinuations.update(values => { const next = { ...values }; delete next[follow.id]; return next; });
        this.notice.set('Serie quitada de Mi lista.');
      },
      error: err => {
        this.seriesFollowActionErrors.update(values => ({ ...values, [key]: this.safeMessage(err, 'No se pudo dejar de seguir la serie.') }));
        this.seriesFollowBusyKeys.update(values => ({ ...values, [key]: false }));
      },
      complete: () => this.seriesFollowBusyKeys.update(values => ({ ...values, [key]: false })),
    });
  }
  sourceForFollow(follow: SeriesFollow): Source | null {
    return this.sources().find(source => source.id === follow.sourceId)
      || (this.source()?.id === follow.sourceId ? this.source() : null);
  }
  followOpening(follow: SeriesFollow): boolean { return !!this.seriesOpeningKeys()[this.seriesFollowKey(follow)]; }
  private activateFollowSource(follow: SeriesFollow): Source | null {
    const source = this.sourceForFollow(follow);
    if (!source) return null;
    if (this.source()?.id !== source.id) {
      this.source.set(source);
      this.viewState.setSourceId(source.id);
      this.resetHomeForSource();
      this.catalogStatus.set(null);
      this.languages.set([]);
      this.contentUrls.set({});
    }
    return source;
  }
  async openFollowedSeries(follow: SeriesFollow): Promise<void> {
    const key = this.seriesFollowKey(follow);
    if (this.followOpening(follow)) return;
    const source = this.activateFollowSource(follow);
    if (!source) {
      this.seriesFollowActionErrors.update(values => ({ ...values, [key]: 'Fuente no disponible.' }));
      return;
    }
    this.seriesOpeningKeys.update(values => ({ ...values, [key]: true }));
    this.seriesFollowActionErrors.update(values => ({ ...values, [key]: '' }));
    try {
      const series = await firstValueFrom(this.api.item(source.id, 'series', follow.seriesId));
      if (series.kind !== 'series' || series.id !== follow.seriesId || series.contentKey !== follow.contentKey) throw new Error('FOLLOW_SERIES_MISMATCH');
      const target = await this.contentRoutes.item(source, series);
      await this.router.navigateByUrl(target, { state: this.contentNavigationState() });
    } catch (err) {
      this.seriesFollowActionErrors.update(values => ({ ...values, [key]: this.safeMessage(err, 'No se pudo abrir la serie.') }));
      this.loadSeriesFollows(true);
    } finally {
      this.seriesOpeningKeys.update(values => ({ ...values, [key]: false }));
    }
  }
  searchFollowedSeries(follow: SeriesFollow): void {
    const source = this.activateFollowSource(follow);
    if (!source) {
      this.seriesFollowActionErrors.update(values => ({ ...values, [this.seriesFollowKey(follow)]: 'Fuente no disponible.' }));
      return;
    }
    this.section.set('series');
    this.search.set(follow.title); this.searchDraft.set(follow.title);
    this.categoryId.set(''); this.languageId.set(''); this.catalogLanguageAuto = false; this.page.set(1); this.otherContent.set(false);
    this.viewState.discoveryMode.set(false); this.viewState.discoveryGenre.set(''); this.viewState.discoverySearch.set(''); this.viewState.discoverySearchDraft.set('');
    this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); this.viewState.discoveryPartial.set(false);
    this.notice.set('Busca la serie y elige una ficha.');
    void this.navigateCatalogRoute(false, true);
  }
  seriesContinuationFor(followID: string): SeriesContinuation | null { return this.seriesContinuations()[followID] || null; }
  seriesContinuationLoading(followID: string): boolean { return !!this.seriesContinuationLoadingKeys()[followID]; }
  seriesContinuationError(followID: string): string { return this.seriesContinuationErrors()[followID] || ''; }
  loadSeriesContinuation(follow: SeriesFollow, force = false): void {
    if (this.seriesContinuationLoading(follow.id) || (!force && this.seriesContinuationFor(follow.id))) return;
    this.seriesContinuationLoadingKeys.update(values => ({ ...values, [follow.id]: true }));
    this.seriesContinuationErrors.update(values => ({ ...values, [follow.id]: '' }));
    this.api.seriesContinuation(follow.sourceId, follow.seriesId).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => this.seriesContinuations.update(values => ({ ...values, [follow.id]: result })),
      error: err => {
        this.seriesContinuationErrors.update(values => ({ ...values, [follow.id]: this.safeMessage(err, 'No se pudo consultar la continuación.') }));
        this.seriesContinuationLoadingKeys.update(values => ({ ...values, [follow.id]: false }));
      },
      complete: () => this.seriesContinuationLoadingKeys.update(values => ({ ...values, [follow.id]: false })),
    });
  }
  seriesContinuationLabel(continuation: SeriesContinuation): string {
    if (continuation.status === 'finished') return 'Sin siguiente episodio.';
    if (continuation.status === 'ambiguous') return 'Varios episodios coinciden; elige uno en la ficha.';
    if (continuation.reason === 'no_regular_episode') return 'Sin siguiente episodio regular.';
    if (continuation.reason === 'special_episode_not_ordered') return 'Los especiales no tienen continuación automática.';
    if (continuation.reason === 'catalog_changed') return 'El catálogo cambió. Vuelve a consultar.';
    return 'Fuente o episodios no disponibles.';
  }
  async continueFollowedSeries(follow: SeriesFollow): Promise<void> {
    const continuation = this.seriesContinuationFor(follow.id);
    if (continuation?.status !== 'ready' || !continuation.episode) return;
    const key = this.seriesFollowKey(follow);
    const source = this.activateFollowSource(follow);
    if (!source || this.followOpening(follow)) {
      this.seriesFollowActionErrors.update(values => ({ ...values, [key]: 'Fuente no disponible.' }));
      return;
    }
    this.seriesOpeningKeys.update(values => ({ ...values, [key]: true }));
    this.seriesFollowActionErrors.update(values => ({ ...values, [key]: '' }));
    try {
      const series = await firstValueFrom(this.api.item(source.id, 'series', follow.seriesId));
      if (series.kind !== 'series' || series.id !== follow.seriesId || series.contentKey !== follow.contentKey) throw new Error('FOLLOW_SERIES_MISMATCH');
      const { episodes } = await firstValueFrom(this.api.episodes(source.id, follow.seriesId));
      const selected = episodes.find(episode => episode.id === continuation.episode!.id
        && episode.contentKey === continuation.episode!.contentKey
        && episode.season === continuation.episode!.season && episode.episode === continuation.episode!.episode);
      if (!selected) throw new Error('FOLLOW_EPISODE_MISMATCH');
      const target = await this.contentRoutes.episode(source, series, selected, selected.season);
      await this.router.navigateByUrl(target, { state: this.contentNavigationState() });
    } catch (err) {
      this.seriesFollowActionErrors.update(values => ({ ...values, [key]: this.safeMessage(err, 'No se pudo validar el episodio exacto. Vuelve a consultar la continuación o abre la ficha.') }));
      this.loadSeriesContinuation(follow, true);
    } finally {
      this.seriesOpeningKeys.update(values => ({ ...values, [key]: false }));
    }
  }
  favoriteItem(favorite: Favorite): CatalogItem | undefined {
    if (!this.source()) return undefined;
    return [...this.items(), ...this.homeRecommendations().flatMap(row => row.items)]
      .find(item => item.contentKey === favorite.contentKey && item.kind === favorite.kind);
  }
  favoriteHasDestination(favorite: Favorite): boolean {
    if (!favorite.sourceId || this.source()?.id !== favorite.sourceId || !favorite.itemId) return false;
    if (favorite.kind !== 'episode') return true;
    return !!favorite.seriesId && Number.isInteger(favorite.season) && Number.isInteger(favorite.episode);
  }
  async openFavorite(favorite: Favorite): Promise<void> {
    const source = this.source();
    if (this.favoriteOpening() || !source || !this.favoriteHasDestination(favorite) || source.id !== favorite.sourceId) {
      this.favoriteActionError.set('Este favorito ya no coincide con la fuente activa. Puedes buscarlo o quitarlo de Mi lista.');
      return;
    }
    this.favoriteOpening.set(favorite.id); this.favoriteActionError.set('');
    try {
      let destination: string;
      if (favorite.kind === 'episode') {
        const seriesId = favorite.seriesId!;
        const series = await firstValueFrom(this.api.item(source.id, 'series', seriesId));
        if (series.id !== seriesId || series.kind !== 'series') throw new Error('SERIES_MISMATCH');
        const { episodes } = await firstValueFrom(this.api.episodes(source.id, seriesId));
        const episode = episodes.find(candidate => candidate.id === favorite.itemId && candidate.contentKey === favorite.contentKey && candidate.season === favorite.season && candidate.episode === favorite.episode);
        if (!episode) throw new Error('EPISODE_NOT_FOUND');
        destination = await this.contentRoutes.episode(source, series, episode, favorite.season);
      } else {
        const item = await firstValueFrom(this.api.item(source.id, favorite.kind, favorite.itemId!));
        if (item.id !== favorite.itemId || item.kind !== favorite.kind || item.contentKey !== favorite.contentKey) throw new Error('FAVORITE_MISMATCH');
        destination = await this.contentRoutes.item(source, item);
      }
      await this.router.navigateByUrl(destination, { state: this.contentNavigationState() });
    } catch (err) {
      this.favoriteActionError.set(this.safeMessage(err, 'No se pudo abrir el contenido exacto. Puedes buscarlo en el catálogo o quitarlo de Mi lista.'));
    } finally { this.favoriteOpening.set(''); }
  }
  searchFavorite(favorite: Favorite): void {
    this.searchCatalogTitle(favorite.title, favorite.kind === 'live' ? 'live' : favorite.kind === 'episode' ? 'series' : 'movie');
  }
  private searchCatalogTitle(title: string, section: 'live' | 'movie' | 'series'): void {
    if (!this.source()) {
      this.notice.set('Conecta una fuente IPTV para buscar este título.');
      this.selectSection('home');
      return;
    }
    this.clearLiveGuide();
    this.searchTask.cancel();
    this.facetGeneration++;
    this.categoryRequest?.unsubscribe();
    this.itemsRequest?.unsubscribe();
    this.catalogWatch?.unsubscribe();
    this.categoriesLoading.set(false);
    this.section.set(section);
    this.search.set(title); this.searchDraft.set(title); this.categoryId.set(''); this.languageId.set(''); this.catalogLanguageAuto = false; this.page.set(1);
    this.otherContent.set(false);
    this.viewState.discoveryMode.set(false); this.viewState.discoveryGenre.set(''); this.viewState.discoverySearch.set(''); this.viewState.discoverySearchDraft.set('');
    this.viewState.discoveryCursors.set([]); this.viewState.discoveryNextCursor.set(''); this.viewState.discoveryHasMore.set(false); this.viewState.discoveryPartial.set(false); this.viewState.discoveryStatus.set('ready');
    this.items.set([]); this.total.set(0);
    this.notice.set('Busca el título en el catálogo. Se abrirá únicamente si existe una coincidencia exacta.');
    void this.navigateCatalogRoute(false, true);
  }
  async openListEntry(item: UserListItem): Promise<void> {
    const source = this.sources().find(candidate => candidate.id === item.sourceId);
    if (source && item.itemId && (item.kind === 'movie' || item.kind === 'live' || item.kind === 'series')) {
      try {
        const catalogItem = await firstValueFrom(this.api.item(source.id, item.kind, item.itemId));
        if (catalogItem.id !== item.itemId || catalogItem.kind !== item.kind || catalogItem.contentKey !== item.contentKey) throw new Error('LIST_ITEM_MISMATCH');
        const target = item.kind === 'movie' ? await this.contentRoutes.movie(source, catalogItem)
          : item.kind === 'live' ? await this.contentRoutes.item(source, catalogItem)
          : await this.contentRoutes.series(source, catalogItem);
        await this.router.navigateByUrl(target);
        return;
      } catch {
        this.notice.set('El título original ya no está disponible. Se buscará en el catálogo.');
      }
    }
    const section = item.kind === 'live' ? 'live' : item.kind === 'movie' ? 'movie' : 'series';
    this.searchCatalogTitle(item.title, section);
  }
  favoriteImage(favorite: Favorite): string | undefined {
    if (favorite.posterUrl) return favorite.posterUrl;
    if (favorite.backdropUrl) return favorite.backdropUrl;
    if (favorite.imageUrl) return favorite.imageUrl;
    const item = this.favoriteItem(favorite);
    return item?.imageUrl || item?.fallbackImageUrl;
  }
  favoriteFallbackImage(favorite: Favorite): string | undefined {
    const primary = this.favoriteImage(favorite);
    if (favorite.posterUrl && favorite.posterUrl !== primary) return favorite.posterUrl;
    if (favorite.imageUrl && favorite.imageUrl !== primary) return favorite.imageUrl;
    const item = this.favoriteItem(favorite);
    return item?.imageUrl && item.imageUrl !== primary ? item.imageUrl : item?.fallbackImageUrl;
  }
  isFavorite(contentKey?: string): boolean { return !!contentKey && this.favorites().some(f => f.contentKey === contentKey); }
  favoriteBusy(contentKey?: string): boolean { return !!contentKey && !!this.favoriteBusyKeys()[contentKey]; }
  private setFavoriteBusy(keys: string[], busy: boolean): void {
    this.favoriteBusyKeys.update(values => {
      const next = { ...values };
      for (const key of keys) { if (busy) next[key] = true; else delete next[key]; }
      return next;
    });
  }
  toggleFavorite(item: CatalogItem): void {
    this.favoriteActionError.set('');
    if (item.kind === 'series') { this.notice.set('Abre un episodio para añadirlo a Mi lista.'); return; }
    const contentKey = item.contentKey;
    if (!contentKey) { this.notice.set('Este contenido todavía no tiene una clave de catálogo disponible. Actualiza el catálogo.'); return; }
    if (this.favoriteBusy(contentKey)) return;
    const current = this.favorites().find(f => f.contentKey === contentKey);
    if (current) { this.removeFavorite(current); return; }
    this.setFavoriteBusy([contentKey], true);
    this.api.addFavorite(contentKey, item.title, item.kind).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => { this.notice.set('Añadido a Mi lista.'); this.loadFavorites(); },
      error: err => { this.favoriteActionError.set(this.safeMessage(err, 'No se pudo guardar el favorito.')); },
      complete: () => this.setFavoriteBusy([contentKey], false),
    });
  }
  toggleEpisodeFavorite(episode: Episode): void {
    this.favoriteActionError.set('');
    const contentKey = episode.contentKey;
    if (!contentKey || this.favoriteBusy(contentKey)) return;
    const current = this.favorites().find(f => f.contentKey === contentKey);
    if (current) { this.removeFavorite(current); return; }
    this.setFavoriteBusy([contentKey], true);
    this.api.addFavorite(contentKey, episode.title, 'episode').pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => { this.notice.set('Episodio añadido a Mi lista.'); this.loadFavorites(); },
      error: err => { this.favoriteActionError.set(this.safeMessage(err, 'No se pudo guardar el favorito.')); },
      complete: () => this.setFavoriteBusy([contentKey], false),
    });
  }
  removeFavorite(favorite: Favorite): void {
    this.favoriteActionError.set('');
    if (this.favoriteBusy(favorite.contentKey)) return;
    this.setFavoriteBusy([favorite.contentKey], true);
    this.api.removeFavorite(favorite.id).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: () => {
        this.favorites.update(list => list.filter(f => f.id !== favorite.id));
        this.notice.set('Quitado de Mi lista.');
        if (this.section() === 'live' && this.liveView() === 'favorites') this.loadItems();
      },
      error: err => { this.favoriteActionError.set(this.safeMessage(err, 'No se pudo actualizar Mi lista.')); },
      complete: () => this.setFavoriteBusy([favorite.contentKey], false),
    });
  }
  loadLibraryStateOnToggle(event: Event, contentKey: string | undefined): void {
    if ((event.currentTarget as HTMLDetailsElement | null)?.open && contentKey) this.loadLibraryItemState(contentKey);
  }
  loadLibraryItemState(contentKey: string, force = false): void {
    if (!contentKey || this.libraryStateLoading(contentKey) || (!force && this.libraryStateFor(contentKey))) return;
    if (!this.runtimeSupports('library-item-state')) {
      this.libraryStateErrors.update(values => ({ ...values, [contentKey]: 'La API necesita actualizarse para consultar el estado del catálogo.' }));
      return;
    }
    this.libraryStateLoadingKeys.update(values => ({ ...values, [contentKey]: true }));
    this.libraryStateErrors.update(values => ({ ...values, [contentKey]: '' }));
    this.api.libraryItemState(contentKey).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: state => this.libraryStates.update(values => ({ ...values, [contentKey]: state })),
      error: err => {
        this.libraryStateErrors.update(values => ({ ...values, [contentKey]: this.safeMessage(err, 'No se pudo leer el estado de visionado.') }));
        this.libraryStateLoadingKeys.update(values => ({ ...values, [contentKey]: false }));
      },
      complete: () => this.libraryStateLoadingKeys.update(values => ({ ...values, [contentKey]: false })),
    });
  }
  libraryStateFor(contentKey?: string): LibraryItemState | null { return contentKey ? this.libraryStates()[contentKey] || null : null; }
  libraryStateLoading(contentKey?: string): boolean { return !!contentKey && !!this.libraryStateLoadingKeys()[contentKey]; }
  libraryStateError(contentKey?: string): string { return contentKey ? this.libraryStateErrors()[contentKey] || '' : ''; }
  libraryActionBusy(contentKey?: string): boolean { return !!contentKey && !!this.libraryActionBusyKeys()[contentKey]; }
  libraryActionError(contentKey?: string): string { return contentKey ? this.libraryActionErrors()[contentKey] || '' : ''; }
  libraryStateLabel(state: LibraryItemState): string {
    return `${state.watched ? this.homeText('stateWatched') : this.homeText('stateUnwatched')}${state.hidden ? ' · ' + this.homeText('stateHidden') : ''}`;
  }
  librarySyncDescription(state: LibraryItemState): string {
    if (state.syncStatus === 'not_applicable' && state.sequence === 0 && !state.updatedAt) return this.homeText('noActions');
    switch (state.syncStatus) {
      case 'pending': return this.homeText('syncPending');
      case 'synced': return this.homeText('syncComplete');
      case 'failed': return this.homeText('syncFailed');
      default: return this.homeText('localOnly');
    }
  }
  requestLibraryAction(event: MouseEvent, contentKey: string | undefined, title: string, action: LibraryItemAction, trigger?: HTMLElement | null): void {
    if (!contentKey || this.libraryActionBusy(contentKey) || this.detailBulkBusy()) return;
    this.libraryConfirmTrigger = trigger ?? event.currentTarget as HTMLElement;
    this.libraryActionErrors.update(values => ({ ...values, [contentKey]: '' }));
    if (action === 'unwatched' || action === 'restart') {
      this.pendingLibraryAction.set({ contentKey, title, action });
      this.focusAfterRender(() => this.cancelLibraryActionButton?.nativeElement.focus());
      return;
    }
    this.performLibraryAction(contentKey, title, action, false);
  }
  cancelLibraryAction(): void {
    if (this.pendingLibraryAction() && this.libraryActionBusy(this.pendingLibraryAction()?.contentKey)) return;
    if (!this.pendingLibraryAction()) return;
    this.pendingLibraryAction.set(null);
    const trigger = this.libraryConfirmTrigger;
    this.libraryConfirmTrigger = null;
    this.restoreFocus(trigger);
  }
  confirmLibraryAction(): void {
    const pending = this.pendingLibraryAction();
    if (!pending || this.libraryActionBusy(pending.contentKey)) return;
    this.pendingLibraryAction.set(null);
    this.performLibraryAction(pending.contentKey, pending.title, pending.action, pending.action === 'unwatched');
  }
  // The server removes local progress and may sync Trakt. Give the user a
  // chance to undo before issuing that irreversible request.
  scheduleHide(entry: Progress): void {
    if (!entry.contentKey || this.pendingHide() || this.savingHide() || this.libraryActionBusy(entry.contentKey)) return;
    this.pendingHide.set(entry);
    this.hideTask.schedule(8000, () => this.commitHide());
    this.focusAfterRender(() => document.getElementById('undo-hide')?.focus({ preventScroll: true }));
  }
  undoHide(): void {
    this.hideTask.cancel();
    const entry = this.pendingHide();
    this.pendingHide.set(null);
    if (entry) this.focusAfterRender(() => this.focusTargetForKey(this.progressFocusKey(entry))?.focus());
  }
  commitHide(): void {
    this.hideTask.cancel();
    const entry = this.pendingHide();
    this.pendingHide.set(null);
    if (!entry || this.libraryActionBusy(entry.contentKey)) return;
    if (!this.progress().includes(entry)) {
      this.notice.set('El progreso ha cambiado. Vuelve a elegir el título.');
      return;
    }
    this.savingHide.set(entry.contentKey);
    this.performLibraryAction(entry.contentKey, this.progressHeading(entry), 'hidden', false);
  }
  private clearSeriesWatchedMarkerForEpisode(contentKey: string): void {
    const detail = this.detailFor();
    const entry = this.progress().find(item => item.contentKey === contentKey);
    const destination = entry?.destination;
    const catalogSeries = destination?.sourceId && destination.seriesId
      ? [...this.items(), ...this.homeRecommendations().flatMap(row => row.items)]
        .find(item => item.kind === 'series' && item.id === destination.seriesId)
      : undefined;
    const seriesKey = detail?.kind === 'series' ? detail.contentKey
      : this.episodesFor()?.contentKey || catalogSeries?.contentKey;
    if (!seriesKey || !this.watchedSeriesKeys().has(seriesKey)) return;
    this.watchedSeriesKeys.update(keys => { const next = new Set(keys); next.delete(seriesKey); return next; });
    this.api.setLibraryItemState(seriesKey, 'unwatched', true).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({ error: () => undefined });
  }
  private performLibraryAction(contentKey: string, title: string, action: LibraryItemAction, confirmHistoryRemoval: boolean): void {
    this.libraryActionBusyKeys.update(values => ({ ...values, [contentKey]: true }));
    this.libraryActionErrors.update(values => ({ ...values, [contentKey]: '' }));
    this.api.setLibraryItemState(contentKey, action, confirmHistoryRemoval).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: state => {
        if (action === 'hidden') {
          this.progress.update(rows => rows.filter(row => row.contentKey !== contentKey));
          this.savingHide.set('');
        }
        this.libraryStates.update(values => ({ ...values, [contentKey]: state }));
        this.libraryStateErrors.update(values => ({ ...values, [contentKey]: '' }));
        if (action === 'watched') this.notice.set('Marcado como visto.');
        else if (action === 'unwatched') {
          this.notice.set('Marcado como no visto.');
          if (state.kind === 'series') this.watchedSeriesKeys.update(keys => { const next = new Set(keys); next.delete(contentKey); return next; });
          else if (state.kind === 'episode') this.clearSeriesWatchedMarkerForEpisode(contentKey);
        }
        this.loadProgress(true);
      },
      error: err => {
        if (action === 'hidden') this.savingHide.set('');
        this.libraryActionErrors.update(values => ({ ...values, [contentKey]: this.safeMessage(err, `No se pudo guardar el estado de «${title}».`) }));
        this.libraryActionBusyKeys.update(values => ({ ...values, [contentKey]: false }));
        const trigger = this.libraryConfirmTrigger;
        this.libraryConfirmTrigger = null;
        if (trigger) this.restoreFocus(trigger);
      },
      complete: () => {
        this.libraryActionBusyKeys.update(values => ({ ...values, [contentKey]: false }));
        const trigger = this.libraryConfirmTrigger;
        this.libraryConfirmTrigger = null;
        if (trigger) this.restoreFocus(trigger);
      },
    });
  }
  progressKey(entry: Progress): string { return entry.progressId || entry.contentKey || entry.title; }
  progressFocusKey(entry: Progress): string { return `progress:${this.progressKey(entry)}`; }
  progressCanResumeExact(entry: Progress): boolean { return entry.resolutionStatus === 'exact' && !!entry.destination && !!entry.contentKey; }
  progressActionLabel(entry: Progress): string {
    if (entry.nextUp) return this.homeText('nextEpisode');
    return this.homeText(this.progressCanResumeExact(entry) ? 'continueExact' : 'chooseVersion');
  }
  progressKindLabel(entry: Progress): string {
    if (entry.nextUp) return this.homeText('nextEpisode');
    return entry.kind === 'episode' ? this.homeText('seriesSingular') : this.homeKindName(entry.kind);
  }
  progressAriaDescription(entry: Progress): string {
    return entry.nextUp ? this.progressEpisodeContext(entry) : this.progressDescription(entry);
  }

  async resume(entry: Progress): Promise<void> {
    if (this.progressOpening()) return;
    const key = this.progressKey(entry);
    const requestUrl = this.router.url;
    this.progressOpening.set(key);
    this.progressActionError.set('');
    try {
      if (!this.progressCanResumeExact(entry)) {
        this.searchProgress(entry, entry.resolutionStatus === 'ambiguous'
          ? 'Varias versiones coinciden. Elige una en el catálogo.'
          : 'La versión original no está disponible. Busca y elige otra.');
        return;
      }
      const destination = entry.destination!;
      const source = this.sources().find(candidate => candidate.id === destination.sourceId);
      if (!source) {
        this.searchProgress(entry, 'La fuente original no está disponible. Elige otra fuente.');
        return;
      }

      let target: string;
      if (entry.kind === 'movie') {
        const item = await firstValueFrom(this.api.item(source.id, 'movie', destination.itemId));
        if (item.id !== destination.itemId || item.kind !== 'movie' || item.contentKey !== entry.contentKey) throw new Error('PROGRESS_DESTINATION_MISMATCH');
        target = await this.contentRoutes.movie(source, item, true);
      } else if (entry.kind === 'episode' && destination.seriesId && Number.isInteger(destination.season) && Number.isInteger(destination.episode)) {
        const series = await firstValueFrom(this.api.item(source.id, 'series', destination.seriesId));
        if (series.id !== destination.seriesId || series.kind !== 'series') throw new Error('PROGRESS_SERIES_MISMATCH');
        const { episodes } = await firstValueFrom(this.api.episodes(source.id, destination.seriesId));
        const episode = episodes.find(candidate => candidate.id === destination.itemId && candidate.contentKey === entry.contentKey
          && candidate.season === destination.season && candidate.episode === destination.episode);
        if (!episode) throw new Error('PROGRESS_EPISODE_MISMATCH');
        target = await this.contentRoutes.episode(source, series, episode, episode.season);
      } else {
        throw new Error('PROGRESS_DESTINATION_UNAVAILABLE');
      }
      if (requestUrl !== this.router.url || this.progressOpening() !== key) return;
      await this.router.navigateByUrl(target, { state: this.progressReturnState(source.id, this.progressFocusKey(entry)) });
    } catch {
      if (requestUrl !== this.router.url || this.progressOpening() !== key) return;
      this.searchProgress(entry, 'No se pudo validar la referencia exacta. Busca el título y elige una versión disponible; no se abrió otro contenido.');
    } finally {
      if (this.progressOpening() === key) this.progressOpening.set('');
    }
  }

  async openProgressDetails(entry: Progress): Promise<void> {
    if (!this.progressCanResumeExact(entry) || this.progressOpening()) return;
    const key = this.progressKey(entry);
    const requestUrl = this.router.url;
    this.progressOpening.set(key);
    this.progressActionError.set('');
    try {
      const destination = entry.destination!;
      const source = this.sources().find(candidate => candidate.id === destination.sourceId);
      if (!source) {
        this.searchProgress(entry, 'La fuente original no está disponible. Elige otra fuente.');
        return;
      }

      let target: string;
      if (entry.kind === 'movie') {
        const item = await firstValueFrom(this.api.item(source.id, 'movie', destination.itemId));
        if (item.id !== destination.itemId || item.kind !== 'movie' || item.contentKey !== entry.contentKey) throw new Error('PROGRESS_DESTINATION_MISMATCH');
        target = await this.contentRoutes.movie(source, item);
      } else if (entry.kind === 'episode' && destination.seriesId && Number.isInteger(destination.season) && Number.isInteger(destination.episode)) {
        const series = await firstValueFrom(this.api.item(source.id, 'series', destination.seriesId));
        if (series.id !== destination.seriesId || series.kind !== 'series') throw new Error('PROGRESS_SERIES_MISMATCH');
        target = await this.contentRoutes.series(source, series, destination.season);
      } else {
        throw new Error('PROGRESS_DESTINATION_UNAVAILABLE');
      }
      if (requestUrl !== this.router.url || this.progressOpening() !== key) return;
      await this.router.navigateByUrl(target, { state: this.progressReturnState(source.id, this.progressFocusKey(entry)) });
    } catch {
      if (requestUrl !== this.router.url || this.progressOpening() !== key) return;
      this.searchProgress(entry, 'No se pudo validar la referencia exacta. Busca el título y elige una versión disponible; no se abrió otro contenido.');
    } finally {
      if (this.progressOpening() === key) this.progressOpening.set('');
    }
  }

  private progressReturnState(sourceId: string, focusKey: string): Record<string, unknown> {
    const userId = this.auth.user()?.id;
    if (!userId) return {};
    const context = this.viewState.captureContext(userId, focusKey);
    if (context?.sourceId === sourceId) return { catalogContext: context };
    return { catalogContext: {
      userId, sourceId, section: 'home', categoryId: '', languageId: '', page: 1, search: '',
      otherContent: false, discoveryMode: false, discoveryGenre: '', discoverySearch: '', discoverySearchDraft: '',
      discoveryCursors: [], discoveryNextCursor: '', discoveryHasMore: false, discoveryPartial: false, focusKey,
    } satisfies CatalogNavigationContext };
  }

  private searchProgress(entry: Progress, message: string): void {
    const desiredSourceId = entry.destination?.sourceId;
    const source = (desiredSourceId ? this.sources().find(candidate => candidate.id === desiredSourceId) : undefined)
      || this.source() || this.sources()[0] || null;
    if (!source) {
      this.progressActionError.set('Conecta una fuente IPTV para buscar este título.');
      this.notice.set(message);
      return;
    }
    if (this.source()?.id !== source.id) {
      this.viewState.setSourceId(source.id);
      this.source.set(source);
      this.catalogStatus.set(null);
      this.languages.set([]);
      this.contentUrls.set({});
      this.resetHomeForSource();
    }
    const section: LibrarySection = entry.kind === 'episode' ? 'series' : entry.kind === 'movie' ? 'movie' : 'live';
    const searchTitle = entry.catalogTitle || entry.title;
    if (this.section() !== section) {
      this.facetGeneration++;
      this.categoryRequest?.unsubscribe();
      this.itemsRequest?.unsubscribe();
      this.catalogWatch?.unsubscribe();
      this.otherContent.set(false);
      this.viewState.discoveryMode.set(false);
      this.viewState.discoveryGenre.set('');
      this.viewState.discoverySearch.set('');
      this.viewState.discoverySearchDraft.set('');
      this.viewState.discoveryCursors.set([]);
      this.viewState.discoveryNextCursor.set('');
      this.viewState.discoveryHasMore.set(false);
      this.viewState.discoveryPartial.set(false);
    }
    this.section.set(section);
    this.search.set(searchTitle);
    this.searchDraft.set(searchTitle);
    this.categoryId.set('');
    this.languageId.set('');
    this.catalogLanguageAuto = false;
    this.page.set(1);
    this.error.set('');
    this.notice.set(`${message} Búsqueda preparada para “${searchTitle}”.`);
    void this.navigateCatalogRoute(false, true);
  }
  progressPercent(entry: Progress): number {
    if (entry.durationSeconds > 0) return Math.min(100, Math.max(0, entry.positionSeconds / entry.durationSeconds * 100));
    return Math.min(100, Math.max(0, entry.progressPercent || 0));
  }
  progressPercentText(entry: Progress): string {
    const value = this.progressPercent(entry);
    return value > 0 && value < 1 ? '<1%' : `${Math.round(value)}%`;
  }
  progressDescription(entry: Progress): string {
    if (entry.durationSeconds > 0) return `${this.formatTime(entry.positionSeconds)} ${this.homeText('timeOf')} ${this.formatTime(entry.durationSeconds)}`;
    if (entry.progressPercent !== undefined) return `${Math.round(this.progressPercent(entry))}% ${this.homeText('seen')}`;
    return this.formatTime(entry.positionSeconds);
  }
  remainingTime(entry: Progress): string {
    if (entry.nextUp || !(entry.durationSeconds > entry.positionSeconds)) return this.progressActionLabel(entry);
    const minutes = Math.ceil((entry.durationSeconds - entry.positionSeconds) / 60);
    return this.accountLanguage().startsWith('en') ? `${minutes} min left` : `${minutes === 1 ? 'Queda' : 'Quedan'} ${minutes} min`;
  }
  progressHeading(entry: Progress): string {
    return entry.kind === 'episode' ? entry.catalogTitle || entry.title : entry.title;
  }
  progressEpisodeContext(entry: Progress): string {
    if (entry.kind !== 'episode') return '';
    const title = entry.title.trim();
    const marker = /\b[TS]\s*(\d{1,2})\s*[.\- ]?\s*E\s*(\d{1,3})\b\s*(?:[·–—:\-]\s*(.+))?/i.exec(title);
    if (marker) {
      const code = `T${String(Number(marker[1])).padStart(2, '0')} E${String(Number(marker[2])).padStart(2, '0')}`;
      const episodeTitle = marker[3]?.trim();
      return episodeTitle ? `${code} · ${episodeTitle}` : code;
    }
    const series = entry.catalogTitle?.trim();
    if (series && title.toLowerCase().startsWith(series.toLowerCase())) return title.slice(series.length).replace(/^\s*[·–—-]\s*/, '') || 'Episodio';
    return title || 'Episodio';
  }
  progressArtwork(entry: Progress): string | undefined {
    if (entry.backdropUrl) return entry.backdropUrl;
    if (entry.posterUrl) return entry.posterUrl;
    if (entry.imageUrl) return entry.imageUrl;
    const kind: CatalogKind = entry.kind === 'episode' ? 'series' : entry.kind;
    const catalog = [...this.items(), ...this.homeRecommendations().flatMap(row => row.items)];
    const exact = catalog.find(item => item.contentKey && item.contentKey === entry.contentKey && item.kind === kind);
    if (exact) return exact.imageUrl || exact.fallbackImageUrl;

    const imdb = entry.identityKeys?.find(key => key.startsWith('imdb:'))?.slice(5).split(':')[0]?.toLowerCase();
    if (imdb) {
      const byIdentity = catalog.find(item => item.kind === kind && (item as CatalogItem & { externalId?: string }).externalId?.toLowerCase() === imdb);
      if (byIdentity) return byIdentity.imageUrl || byIdentity.fallbackImageUrl;
    }

    const normalize = (value: string) => value.toLocaleLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/[^\p{L}\p{N}]+/gu, ' ').trim();
    const title = normalize(entry.catalogTitle || entry.title);
    const byTitle = catalog.find(item => item.kind === kind && normalize(item.title) === title);
    return byTitle?.imageUrl || byTitle?.fallbackImageUrl;
  }
  progressArtworkFallback(entry: Progress): string | undefined {
    const primary = this.progressArtwork(entry);
    if (entry.posterUrl && entry.posterUrl !== primary) return entry.posterUrl;
    if (entry.imageUrl && entry.imageUrl !== primary) return entry.imageUrl;
    return undefined;
  }
  formatTime(seconds: number): string { const s = Math.max(0, Math.floor(seconds)); return `${Math.floor(s / 60)}:${String(s % 60).padStart(2,'0')}`; }
  languageSortRank(id: string): number {
    const normalized = id.trim().toLowerCase();
    if (normalized === 'und') return 2;
    if (normalized === 'mul') return 1;
    return 0;
  }
  statusCount(status: CatalogStatus): number { return status.counts.live + status.counts.movie + status.counts.series; }
  formatCatalogDate(value: string): string {
    const date = new Date(value);
    if (!Number.isFinite(date.getTime())) return '';
    const sameYear = date.getFullYear() === new Date().getFullYear();
    return new Intl.DateTimeFormat('es-ES', {
      day: 'numeric', month: 'short', ...(sameYear ? {} : { year: 'numeric' }), hour: '2-digit', minute: '2-digit',
    }).format(date).replaceAll(',', '');
  }
  categoryName(id: string): string { return this.categories().find(category => category.id === id)?.name || 'Sin categoría'; }
  languageName(id: string): string {
    const normalized = id.trim().replaceAll('_', '-').toLowerCase();
    const catalogName = this.languages().find(language => language.id.toLowerCase() === normalized)?.name;
    if (catalogName) return catalogName;
    const regionalSpanish: Record<string, string> = {
      und: 'Idioma no especificado',
      mul: 'Varios idiomas',
      es: 'Español (sin especificar)',
      'es-es': 'Castellano',
      'es-419': 'Español latino',
    };
    if (regionalSpanish[normalized]) return regionalSpanish[normalized];
    try {
      const name = new Intl.DisplayNames(['es'], { type: 'language' }).of(normalized);
      if (name && name.toLowerCase() !== normalized) return name;
    } catch { /* Unknown or malformed provider language tag. */ }
    return normalized ? `Idioma no identificado (${normalized})` : 'Idioma no especificado';
  }
  largePosterUrl(url?: string | null): string {
    return (url || '').replace('https://image.tmdb.org/t/p/w500/', 'https://image.tmdb.org/t/p/w780/');
  }
  showPosterFallback(event: Event, fallback?: string): void { const img = event.currentTarget as HTMLImageElement; if (fallback && img.dataset['fallbackTried'] !== 'true') { img.dataset['fallbackTried'] = 'true'; img.src = fallback; } else img.hidden = true; }
  hideBrokenImage(event: Event): void { (event.currentTarget as HTMLImageElement).hidden = true; }
  kindName(kind: string): string { return kind === 'live' ? 'Directo' : kind === 'episode' ? 'Episodio' : kind === 'series' ? 'Serie' : 'Película'; }
  async logout(): Promise<void> { this.traktDeviceAuth.reset(); try { await this.auth.signOut(); } finally { void this.router.navigateByUrl('/login'); } }
  private safeMessage(err: unknown, fallback: string): string {
    return apiErrorMessage(err, fallback);
  }
}
