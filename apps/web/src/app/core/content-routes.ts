import { Injectable } from '@angular/core';
import { CatalogKind, CatalogItem, Episode, LibrarySection, Source } from '../models';

export interface ParsedContentRef { slug: string; id: string; }
export interface ParsedEpisodeRef extends ParsedContentRef { season: number; episode: number; }
export interface CatalogRouteState {
  section: LibrarySection;
  origin: string | null;
  search: string;
  languageId: string;
  languageAll: boolean;
  categoryId: string;
  page: number;
  otherContent: boolean;
  discoveryMode: boolean;
  discoveryGenre: string;
  discoverySearch: string;
  liveView: 'all' | 'favorites' | 'recent';
  invalidParameters: boolean;
  invalidOrigin: boolean;
}

@Injectable({ providedIn: 'root' })
export class ContentRoutes {
  private static readonly slugPattern = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
  private static readonly originPattern = /^[A-Za-z0-9_-]{16}$/;
  private static readonly idPattern = /^[0-9]{1,32}$/;
  private static readonly sectionPaths: Record<LibrarySection, string> = {
    home: '/', live: '/directo', events: '/eventos', movie: '/peliculas', series: '/series',
    favorites: '/mi-lista', settings: '/cuenta',
  };
  private static readonly catalogSections = new Set<LibrarySection>(['live', 'movie', 'series']);
  private static readonly discoveryGenres = new Set([
    'Action', 'Adventure', 'Animation', 'Comedy', 'Crime', 'Documentary', 'Drama', 'Family',
    'Fantasy', 'History', 'Horror', 'Mystery', 'Romance', 'Sci-Fi', 'Thriller', 'War', 'Western',
    'Reality-TV', 'Talk-Show',
  ]);

  sectionPath(section: LibrarySection): string { return ContentRoutes.sectionPaths[section]; }

  catalogUrl(state: Omit<CatalogRouteState, 'invalidParameters' | 'invalidOrigin' | 'origin'>, origin?: string | null): string {
    const params = new URLSearchParams();
    if (origin && this.validOrigin(origin)) params.set('o', origin);
    if (ContentRoutes.catalogSections.has(state.section)) {
      if (state.search) params.set('buscar', state.search.slice(0, 150));
      if (state.languageAll) params.set('idioma', 'todos');
      else if (state.languageId) params.set('idioma', state.languageId.slice(0, 128));
      if (state.categoryId) params.set('categoria', state.categoryId.slice(0, 128));
      if (state.page > 1) params.set('pagina', String(Math.min(100000, Math.floor(state.page))));
      if (state.otherContent) params.set('modo', 'otros');
      else if (state.discoveryMode) params.set('modo', 'descubrimiento');
      if (state.section === 'live' && state.liveView !== 'all') params.set('vista', state.liveView);
      if (state.discoveryGenre && ContentRoutes.discoveryGenres.has(state.discoveryGenre)) params.set('genero', state.discoveryGenre);
      if (state.discoverySearch) params.set('busquedaDescubrimiento', state.discoverySearch.slice(0, 150));
    }
    const query = params.toString();
    return `${this.sectionPath(state.section)}${query ? `?${query}` : ''}`;
  }

  parseCatalogRoute(value: string): CatalogRouteState | null {
    if (!value.startsWith('/') || value.startsWith('//') || value.includes('#') || value.includes('\\')) return null;
    const [path, query = ''] = value.split('?');
    const section = (Object.entries(ContentRoutes.sectionPaths).find(([, routePath]) => routePath === path)?.[0] || null) as LibrarySection | null;
    if (!section) return null;
    const params = new URLSearchParams(query);
    const keys: string[] = [];
    params.forEach((_entry, key) => keys.push(key));
    let invalidParameters = new Set(keys).size !== keys.length;
    const single = (key: string): string | null => {
      const values = params.getAll(key);
      if (values.length > 1) { invalidParameters = true; return null; }
      return values[0] ?? null;
    };
    const allowed = new Set(['o', 'buscar', 'idioma', 'categoria', 'pagina', 'modo', 'genero', 'busquedaDescubrimiento', 'vista']);
    if (keys.some(key => !allowed.has(key))) invalidParameters = true;
    const rawOrigin = single('o');
    const invalidOrigin = rawOrigin !== null && !this.validOrigin(rawOrigin) || params.getAll('o').length > 1;
    const supportsCatalogFilters = ContentRoutes.catalogSections.has(section);
    const readText = (key: string, max: number): string => {
      const value = single(key);
      if (value === null || value === '') return '';
      if (value.length > max || /[\u0000-\u001f\u007f]/.test(value)) { invalidParameters = true; return ''; }
      return value;
    };
    const search = supportsCatalogFilters ? readText('buscar', 150) : '';
    const rawLanguage = supportsCatalogFilters ? readText('idioma', 128) : '';
    const languageAll = rawLanguage === 'todos';
    const languageId = languageAll ? '' : rawLanguage;
    const categoryId = supportsCatalogFilters ? readText('categoria', 128) : '';
    if ((languageId && !/^[A-Za-z0-9._:-]+$/.test(languageId)) || (categoryId && !/^[A-Za-z0-9._:-]+$/.test(categoryId))) invalidParameters = true;
    const rawPage = supportsCatalogFilters ? single('pagina') : null;
    let page = 1;
    if (rawPage !== null) {
      if (!/^[1-9][0-9]{0,5}$/.test(rawPage) || Number(rawPage) > 100000) invalidParameters = true;
      else page = Number(rawPage);
    }
    const mode = supportsCatalogFilters ? single('modo') : null;
    if (mode !== null && mode !== 'otros' && mode !== 'descubrimiento') invalidParameters = true;
    const rawGenre = supportsCatalogFilters ? readText('genero', 32) : '';
    const discoveryGenre = ContentRoutes.discoveryGenres.has(rawGenre) ? rawGenre : '';
    if (rawGenre && !discoveryGenre) invalidParameters = true;
    const discoverySearch = supportsCatalogFilters ? readText('busquedaDescubrimiento', 150) : '';
    const rawLiveView = supportsCatalogFilters && section === 'live' ? single('vista') : null;
    if (rawLiveView !== null && rawLiveView !== 'favorites' && rawLiveView !== 'recent') invalidParameters = true;
    if (search && (mode === 'descubrimiento' || discoverySearch)) invalidParameters = true;
    if (!supportsCatalogFilters && keys.length > 0) invalidParameters = true;
    return {
      section,
      origin: invalidOrigin ? null : rawOrigin,
      search,
      languageId,
      languageAll,
      categoryId,
      page,
      otherContent: mode === 'otros',
      discoveryMode: mode === 'descubrimiento',
      discoveryGenre,
      discoverySearch,
      liveView: rawLiveView === 'favorites' || rawLiveView === 'recent' ? rawLiveView : 'all',
      invalidParameters,
      invalidOrigin,
    };
  }

  slug(title: string, kind: CatalogKind | 'episode'): string {
    const visible = kind === 'live' ? title.replace(/#{2,}/g, ' ') : title;
    const slug = visible.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase()
      .replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 80).replace(/-+$/g, '');
    return slug || (kind === 'live' ? 'canal' : kind === 'movie' ? 'pelicula' : kind === 'series' ? 'serie' : 'episodio');
  }

  parseRef(value: string | null): ParsedContentRef | null {
    value = this.decodeSegment(value);
    if (!value) return null;
    const split = value.lastIndexOf('-');
    if (split < 1) return null;
    const slug = value.slice(0, split), id = value.slice(split + 1);
    return this.validSlug(slug) && ContentRoutes.idPattern.test(id) ? { slug, id } : null;
  }

  parseEpisodeRef(value: string | null): ParsedEpisodeRef | null {
    value = this.decodeSegment(value);
    if (!value) return null;
    const match = /^(t([0-9]{1,6})e([0-9]{1,6}))-([0-9]{1,32})$/.exec(value);
    if (!match) return null;
    return { slug: match[1], season: Number(match[2]), episode: Number(match[3]), id: match[4] };
  }

  validSlug(value: string): boolean { return value.length >= 1 && value.length <= 80 && ContentRoutes.slugPattern.test(value); }
  validOrigin(value: string | null): value is string { return !!value && ContentRoutes.originPattern.test(value); }

  private decodeSegment(value: string | null): string | null {
    if (!value || /%2f|%5c/i.test(value)) return null;
    let decoded: string;
    try { decoded = decodeURIComponent(value); } catch { return null; }
    return /[%/\\\u0000-\u001f]/.test(decoded) ? null : decoded;
  }

  async origin(sourceId: string): Promise<string> {
    const encoded = new TextEncoder().encode(sourceId);
    let bytes: Uint8Array | undefined;
    try {
      if (globalThis.crypto?.subtle?.digest) bytes = new Uint8Array(await globalThis.crypto.subtle.digest('SHA-256', encoded)).slice(0, 12);
    } catch { /* fall through to the standalone deterministic token */ }
    if (!bytes) {
      // Content links are opaque routing tokens, not an authentication secret.
      // Keep them usable on plain-HTTP LAN origins where Web Crypto is absent.
      const mixed = new Uint8Array(12);
      const seeds = [0x811c9dc5, 0x9e3779b9, 0x85ebca6b];
      seeds.forEach((seed, index) => {
        let hash = seed;
        for (const byte of encoded) {
          hash ^= byte;
          hash = Math.imul(hash, 0x01000193) >>> 0;
        }
        for (let offset = 0; offset < 4; offset++) mixed[index * 4 + offset] = (hash >>> (offset * 8)) & 0xff;
      });
      bytes = mixed;
    }
    let binary = '';
    for (const byte of bytes) binary += String.fromCharCode(byte);
    return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
  }

  async item(source: Source, item: CatalogItem): Promise<string> {
    const prefix = item.kind === 'live' ? '/directo' : item.kind === 'movie' ? '/peliculas' : '/series';
    return `${prefix}/${this.slug(item.title, item.kind)}-${item.id}?o=${await this.origin(source.id)}`;
  }

  async movie(source: Source, item: CatalogItem, watch = false): Promise<string> {
    const base = await this.item(source, item);
    return watch ? `${base.slice(0, base.indexOf('?'))}/ver${base.slice(base.indexOf('?'))}` : base;
  }

  async series(source: Source, item: CatalogItem, season?: number | null): Promise<string> {
    const base = await this.item(source, item);
    return season === undefined || season === null ? base : `${base}&temporada=${encodeURIComponent(String(season))}`;
  }

  async episode(source: Source, series: CatalogItem, episode: Episode, season?: number | null): Promise<string> {
    const slug = `t${episode.season}e${episode.episode}`;
    const origin = await this.origin(source.id);
    const suffix = season === undefined || season === null ? '' : `&temporada=${encodeURIComponent(String(season))}`;
    return `/series/${this.slug(series.title, 'series')}-${series.id}/episodios/${slug}-${episode.id}?o=${origin}${suffix}`;
  }

  movieRef(ref: ParsedContentRef, origin: string): string {
    return `/peliculas/${encodeURIComponent(ref.slug)}-${ref.id}?o=${origin}`;
  }

  seriesRef(ref: ParsedContentRef, origin: string, season?: number | null): string {
    return `/series/${encodeURIComponent(ref.slug)}-${ref.id}?o=${origin}${season === undefined || season === null ? '' : `&temporada=${encodeURIComponent(String(season))}`}`;
  }

  async canonical(kind: CatalogKind, source: Source, item: CatalogItem, options: { watch?: boolean; season?: number | null; episode?: Episode; series?: CatalogItem } = {}): Promise<string> {
    if (kind === 'movie') return this.movie(source, item, options.watch);
    if (kind === 'live') return this.item(source, item);
    if (options.episode && options.series) return this.episode(source, options.series, options.episode, options.season);
    return this.series(source, item, options.season);
  }

  returnAfterLogin(value: unknown): string {
    if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//') || value.includes('\\') || value.includes('#') || /[\u0000-\u001f]/.test(value)) return '/';
    if ((value.match(/\?/g) || []).length > 1) return '/';
    const [path, query = ''] = value.split('?');
    if (!path || path.startsWith('//') || /%2f|%5c/i.test(path)) return '/';
    const rawParts = path.split('/').slice(1);
    if (rawParts.some(part => !part)) return '/';
    const parts = rawParts.map(part => this.decodeSegment(part));
    if (parts.some(part => !part)) return '/';
    const decodedParts = parts as string[];
    const catalogRoute = this.parseCatalogRoute(value);
    let ok = !!catalogRoute;
    if (decodedParts[0] === 'directo' && decodedParts.length === 2) ok = !!this.parseRef(decodedParts[1]);
    if (decodedParts[0] === 'peliculas' && (decodedParts.length === 2 || decodedParts.length === 3 && decodedParts[2] === 'ver')) ok = !!this.parseRef(decodedParts[1]);
    if (decodedParts[0] === 'series' && (decodedParts.length === 2 || decodedParts.length === 4 && decodedParts[2] === 'episodios')) ok = !!this.parseRef(decodedParts[1]) && (decodedParts.length === 2 || !!this.parseEpisodeRef(decodedParts[3]));
    if (decodedParts[0] === 'sources' && decodedParts.length === 4 && ['live', 'movies', 'series'].includes(decodedParts[2])) {
      ok = /^[A-Za-z0-9._-]{1,128}$/.test(decodedParts[1]) && ContentRoutes.idPattern.test(decodedParts[3]);
    }
    if (decodedParts[0] === 'sources' && decodedParts.length === 5 && decodedParts[2] === 'movies' && decodedParts[4] === 'watch') {
      ok = /^[A-Za-z0-9._-]{1,128}$/.test(decodedParts[1]) && ContentRoutes.idPattern.test(decodedParts[3]);
    }
    if (decodedParts[0] === 'sources' && decodedParts.length === 6 && decodedParts[2] === 'series' && decodedParts[4] === 'episodes') {
      ok = /^[A-Za-z0-9._-]{1,128}$/.test(decodedParts[1]) && ContentRoutes.idPattern.test(decodedParts[3]) && ContentRoutes.idPattern.test(decodedParts[5]);
    }
    if (decodedParts[0] === 'multivista' && decodedParts.length === 1) ok = true;
    if (decodedParts.length === 1 && decodedParts[0] === 'player') ok = true;
    if (!ok || /^\/(?:login)(?:[/?#]|$)/i.test(path)) return '/';
    const params = new URLSearchParams(query);
    const keys: string[] = [];
    params.forEach((_value, key) => keys.push(key));
    if (new Set(keys).size !== keys.length) return '/';
    if (decodedParts[0] === 'multivista' && keys.length) return '/';
    if (catalogRoute) {
      const allowedCatalogKeys = new Set(['o', 'buscar', 'idioma', 'categoria', 'pagina', 'modo', 'genero', 'busquedaDescubrimiento', 'vista']);
      if (keys.some(key => !allowedCatalogKeys.has(key))) return '/';
      if (catalogRoute.invalidParameters || catalogRoute.invalidOrigin) return '/';
      return this.catalogUrl(catalogRoute, catalogRoute.origin);
    }
    if (keys.some(key => !['o', 'temporada', 'season'].includes(key))) return '/';
    const legacy = decodedParts[0] === 'sources';
    if (legacy && keys.some(key => key !== 'season')) return '/';
    if (!legacy && keys.includes('season')) return '/';
    if (legacy && keys.includes('season')) {
      const isSeries = decodedParts[2] === 'series' && (decodedParts.length === 4 || decodedParts.length === 6 && decodedParts[4] === 'episodes');
      if (!isSeries || !/^[0-9]{1,6}$/.test(params.get('season') || '')) return '/';
    }
    if (decodedParts[0] === 'series' && (decodedParts.length === 2 || decodedParts.length === 4 && decodedParts[2] === 'episodios') && keys.includes('temporada')) {
      const season = params.get('temporada') || '';
      if (!/^[0-9]{1,6}$/.test(season)) return '/';
    } else if (keys.includes('temporada')) return '/';
    if (decodedParts[0] !== 'sources' && decodedParts[0] !== 'player' && decodedParts[0] !== 'multivista') {
      if (!this.validOrigin(params.get('o'))) return '/';
    } else if (decodedParts[0] === 'player' && keys.length) return '/';
    return value;
  }
}
