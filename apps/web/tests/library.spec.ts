import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { resolve, sep } from 'node:path';
import { execFileSync } from 'node:child_process';
import type { CatalogItem, Source, Progress, SportsEvent, SportsEventsResponse } from '../src/app/models';
import { alignExternalSubtitleCues } from '../src/app/features/player/subtitle-sync';

const root = resolve('dist/walactv-web/browser');
const source: Source = { id: 'a', label: 'Demo', accountKey: 'demo', kind: 'xtream', maxConnections: 4, expiresAt: '' };
const progress: Progress = {
  contentKey: 'movie:1', kind: 'movie', title: 'Horizonte', positionSeconds: 300, durationSeconds: 3600,
  destination: { sourceId: source.id, itemId: '1' }, resolutionStatus: 'exact', updatedAt: new Date().toISOString(),
};

function localDateStamp(value: Date): string {
  return `${value.getFullYear()}-${String(value.getMonth() + 1).padStart(2, '0')}-${String(value.getDate()).padStart(2, '0')}`;
}
function localTimeStamp(value: Date): string {
  return `${String(value.getHours()).padStart(2, '0')}:${String(value.getMinutes()).padStart(2, '0')}`;
}
function eventVariant(id: string, title: string): CatalogItem {
  return { id, title, kind: 'live', categoryId: '1', categoryName: 'Deportes', language: 'es', contentKey: `live:${id}` };
}
function syntheticSportsResponse(base: Date): SportsEventsResponse {
  const at = (minutes: number) => {
    const value = new Date(base.getTime() + minutes * 60000);
    return { date: localDateStamp(value), time: localTimeStamp(value) };
  };
  const liveVariant = eventVariant('101', 'Deportes Uno FHD');
  const alternateVariant = eventVariant('103', 'Deportes Uno HD');
  const secondChannelVariant = eventVariant('102', 'Deportes Dos HD');
  const upcomingVariant = eventVariant('201', 'Cancha TV HD');
  const pastVariant = eventVariant('301', 'Canal antiguo');
  const futureVariant = eventVariant('401', 'Canal futuro');
  const events: SportsEvent[] = [
    {
      id: 'event-live', ...at(-20), sport: 'Fútbol', competition: 'Liga de prueba', competitionStage: 'Jornada 1',
      teams: 'Río FC vs Costa United', channels: [
        { source: 'guía sintética', name: 'Deportes Uno', provider: liveVariant, variants: [liveVariant, alternateVariant] },
        { source: 'guía sintética', name: 'Deportes Dos', provider: secondChannelVariant, variants: [secondChannelVariant] },
      ],
    },
    {
      id: 'event-unavailable', ...at(15), sport: 'Tenis', competition: 'Torneo de prueba',
      teams: 'Norte vs Sur', channels: [{ source: 'guía sintética', name: 'Señal no incluida' }],
    },
    {
      id: 'event-upcoming', ...at(30), sport: 'Baloncesto', competition: 'Copa de prueba',
      teams: 'Puerto BC vs Valle Basket', channels: [
        { source: 'guía sintética', name: 'Cancha TV', provider: upcomingVariant, variants: [upcomingVariant] },
      ],
    },
    {
      id: 'event-old', ...at(-180), sport: 'Fútbol', competition: 'Liga de prueba',
      teams: 'Antiguo vs Lejano', channels: [
        { source: 'guía sintética', name: 'Canal antiguo', provider: pastVariant, variants: [pastVariant] },
      ],
    },
    {
      id: 'event-far', ...at(90), sport: 'Fútbol', competition: 'Liga de prueba',
      teams: 'Lejano vs Futuro', channels: [
        { source: 'guía sintética', name: 'Canal futuro', provider: futureVariant, variants: [futureVariant] },
      ],
    },
  ];
  const byDate = new Map<string, SportsEvent[]>();
  for (const event of events) byDate.set(event.date, [...(byDate.get(event.date) || []), event]);
  return {
    source: source.id,
    fetchedAt: base.toISOString(),
    expiresAt: new Date(base.getTime() + 10 * 60000).toISOString(),
    days: [...byDate.entries()].sort(([left], [right]) => left.localeCompare(right))
      .map(([date, dayEvents]) => ({ date, events: dayEvents })),
  };
}

async function mock(page: Page, eventsBase = new Date()) {
  let hidden = false;
  const sports = syntheticSportsResponse(eventsBase);
  const errors: string[] = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.route('**/*', async route => {
    const url = new URL(route.request().url());
    if (url.origin !== 'http://localhost:4268') return route.abort();
    const path = url.pathname;
    if (!path.startsWith('/api/v1/')) {
      const file = resolve(root, route.request().isNavigationRequest() ? 'index.html' : path.slice(1));
      if (!file.startsWith(root + sep)) return route.abort();
      return route.fulfill({ path: file });
    }
    const kind = url.searchParams.get('type') || 'movie';
    const items: CatalogItem[] = ['Horizonte', 'Azul', 'Alba'].map((title, index) => ({
      id: String(index + 1), title, categoryId: '1', language: 'es', contentKey: `${kind}:${index + 1}`,
      kind: kind === 'live' || kind === 'series' ? kind : 'movie',
    }));
    const now = Date.now();
    const time = (minutes: number) => new Date(now + minutes * 60000).toISOString();
    const guide = {
      status: 'ready',
      current: { title: 'Noticias', startsAt: time(-10), endsAt: time(20) },
      next: { title: 'El tiempo', startsAt: time(20), endsAt: time(30) },
    };
    if (path.endsWith('/state')) {
      if (route.request().method() === 'PUT') hidden = true;
      return route.fulfill({ json: { contentKey: progress.contentKey, kind: 'movie', watched: false, hidden, sequence: 0, syncStatus: 'not_applicable' } });
    }
    if (path.endsWith('/playback-preferences')) return route.fulfill({ json: {
      audioLanguage: 'es', subtitleLanguage: 'es', forcedSubtitles: true, onlyPreferredTracks: false,
      subtitleStyle: { size: 'M', color: 'white', background: 'dark', bold: false, outline: true, position: 'down' },
      playbackSpeed: 1, rememberTracks: true, autoSkipIntro: false, autoSkipRecap: false, autoplayNext: false,
      nextEpisodeTrigger: 'credits', stillWatching: true, stillWatchingEvery: 3, blurUnwatched: true,
    } });
    if (path.endsWith('/items/movie/1')) return route.fulfill({ json: items[0] });
    if (path.endsWith('/events')) return route.fulfill({ json: sports });
    if (path.endsWith('/discovery')) return route.fulfill({ json: {
      items, nextCursor: '', hasMore: false, partial: false, status: 'ready', coverage: 'imdb-only',
    } });
    if (path.endsWith('/guide')) return route.fulfill({ json: guide });
    return route.fulfill({ json: {
      user: { id: '1', username: 'Demo', role: 'user' }, csrfToken: crypto.randomUUID(), sources: [source], contractVersion: 1,
      capabilities: ['sports-events', 'live-playback-diagnostics', 'admin-users', 'cinemeta-discovery', 'library-item-state', 'library-bulk-actions', 'home-watched-filter',
        'live-channel-health', 'live-channel-navigation', 'live-guide-batch', 'm3u-playlist-sources', 'per-user-xtream-provider', 'series-follows', 'unified-vod-catalog'],
      status: 'ready', counts: { movie: 3, series: 3, live: 3 }, categories: [{ id: '1', name: 'Drama' }],
      languages: [{ id: 'es', code: 'es-ES', name: 'Español', catalogLanguage: 'es' }], language: 'es-ES',
      items, total: items.length, page: 1, pageSize: 30, progress: hidden ? [] : [progress], progressSource: 'local',
      guides: { '1': guide }, rows: [], favorites: [], lists: [], sessions: [], follows: [], notifications: [],
      reminders: [], days: [], feedback: [], users: [], episodes: [], history: [], nextCursor: '', hasMore: false,
      partial: false, coverage: 'imdb-only',
    } });
  });
  return { errors, isHidden: () => hidden };
}

async function revealSportsRow(page: Page) {
  await page.waitForSelector('.home-sports-placeholder, wtv-home-sports', { state: 'attached' });
  await page.evaluate(() => {
    const node = document.querySelector('.home-sports-placeholder') || document.querySelector('wtv-home-sports');
    node?.scrollIntoView({ block: 'center' });
  });
  const sports = page.locator('wtv-home-sports');
  await expect(sports).toBeAttached();
  return sports;
}

test('recomendaciones: recupera un 503 y explica un límite sin repetirlo', async ({ page }) => {
  const { errors } = await mock(page);
  let movies = 0, series = 0;
  await page.route('**/discovery?*', route => {
    if (new URL(route.request().url()).searchParams.get('type') === 'movie') {
      if (++movies === 1) return route.fulfill({ status: 503, json: {} });
      return route.fallback();
    }
    series++;
    return route.fulfill({ status: 429, json: {} });
  });
  await page.goto('/');
  await expect(page.locator('.home-feedback-warning')).toContainText('No se pudo actualizar: Series populares.');
  await expect(page.locator('.home-featured')).toBeVisible();
  expect({ movies, series, errors }).toEqual({ movies: 2, series: 1, errors: [] });
  await page.unroute('**/discovery?*');
  await page.locator('.home-feedback-warning button').click();
  await expect(page.locator('.home-feedback-warning')).toHaveCount(0);
  await expect(page.locator('.home-shelf h2').filter({ hasText: 'Series populares' })).toBeVisible();
});

test('enlace inválido permite buscar sin reintentar', async ({ page }) => {
  const { errors } = await mock(page);
  await page.goto('/peliculas/1/ver');
  await expect(page.getByText('Buscar título')).toBeVisible();
  await expect(page.getByText('Reintentar')).toHaveCount(0);
  await page.getByRole('button', { name: 'Buscar título' }).click();
  await expect(page.locator('wtv-library-search input')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.locator('wtv-library-search')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('acceso, conexión de fuente y permisos de cuenta', async ({ page }) => {
  const { errors } = await mock(page);
  await page.route('**/auth/me', route => route.fulfill({ status: 401, json: {} }));
  await page.goto('/cuenta');
  await expect(page.locator('.login-submit')).toBeVisible();
  await expect(page.locator('#password')).toHaveAttribute('type', 'password');
  await page.locator('.password-visibility').click();
  await expect(page.locator('#password')).toHaveAttribute('type', 'text');
  await page.unroute('**/auth/me');
  await page.route('**/api/v1/sources', route => route.fulfill({ json: { sources: [] } }));
  await page.goto('/');
  await page.getByRole('button', { name: 'Lista M3U' }).click();
  await expect(page.locator('#provider-playlist')).toBeVisible();
  await page.goto('/cuenta');
  await page.locator('#settings-tab-cuenta').click();
  await expect(page.locator('#settings-panel-cuenta')).toBeVisible();
  await expect(page.locator('.admin-users-card')).toHaveCount(0);
  await page.route('**/auth/me', route => route.fulfill({ json: {
    user: { id: '1', username: 'Demo', role: 'admin' }, csrfToken: crypto.randomUUID(),
  } }));
  await page.reload();
  await page.locator('#settings-tab-cuenta').click();
  await expect(page.locator('.admin-users-card')).toBeVisible();
  expect(errors).toEqual([]);
});

test('una consulta nueva cancela los resultados anteriores', async ({ page }) => {
  const { errors } = await mock(page);
  await page.goto('/');
  await expect(page.locator('.home-featured')).toBeVisible();
  await page.keyboard.press('Control+k');
  const search = page.locator('wtv-library-search input');
  await expect(search).toBeFocused();
  const first = page.waitForRequest(request => request.url().includes('antigua'));
  await page.route(/\/items\?.*antigua/, async route => {
    await new Promise(resolve => setTimeout(resolve, 600));
    await route.fulfill({ json: { items: [{ id: '9', title: 'Consulta antigua', kind: 'movie' }] } });
  });
  await search.fill('antigua');
  await first;
  await search.fill('Horizonte');
  await expect(page.locator('wtv-library-search')).toContainText('Horizonte');
  await expect(page.locator('wtv-library-search')).not.toContainText('Consulta antigua');
  expect(errors).toEqual([]);
});

test('biblioteca adaptable, filtros y ficha', async ({ page }) => {
  const { errors } = await mock(page);
  await page.goto('/peliculas');
  const toggle = page.locator('.mobile-filters button').first();
  if (page.viewportSize()!.width < 720) {
    await toggle.focus();
    await page.keyboard.press('Enter');
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    await expect(page.locator('#catalog-filters select').first()).toBeVisible();
  }
  await page.locator('#catalog-filters .quick-chip-button').click();
  await page.locator('.category-tile').filter({ hasText: 'Drama' }).click();
  await expect(page).toHaveURL(/categoria=1/);
  if (page.viewportSize()!.width < 720) await toggle.click();
  const link = page.locator('a[href*="/peliculas/"]').first();
  await expect(link).toBeVisible();
  expect((await link.boundingBox())!.y).toBeLessThan(740);
  await link.click();
  await expect(page.locator('.detail-page')).toBeVisible();
  await expect(page.locator('.detail-title')).toBeVisible();
  await expect(page).toHaveURL(/\/peliculas\/horizonte-1\?o=/);
  await page.locator('.detail-back').click();
  await expect(page.locator('.detail-page')).toHaveCount(0);
  await expect(page).toHaveURL(/categoria=1/);
  await expect(link).toBeFocused();
  expect(errors).toEqual([]);
});

test('sin guía ni imágenes rotas que ocupen una portada vacía', async ({ page }) => {
  const { errors } = await mock(page);
  await page.route('**/metadata/recommendation*', route => route.fulfill({ json: {
    metadata: { backdropUrl: '/missing-backdrop.webp', posterUrl: '/missing-poster.webp' },
  } }));
  await page.route('**/missing-*.webp', route => route.fulfill({ status: 404, body: '' }));
  await page.route('**/live/guides?*', route => route.fulfill({ status: 503, json: {} }));
  await page.goto('/');
  await expect(page.locator('.home-featured')).toBeVisible();
  await expect(page.locator('.home-featured-backdrop-failed')).toBeVisible();
  await expect(page.locator('.home-featured-poster')).toHaveCount(0);
  await expect(page.locator('.home-progress-more').first()).toBeVisible();
  expect(errors).toEqual([]);
});

test('deshacer conserva el progreso y confirmar sí lo quita', async ({ page }) => {
  const { errors, isHidden } = await mock(page);
  await page.goto('/');
  await expect(page.getByText('Quedan 55 min').first()).toBeVisible();
  const hide = async () => {
    await page.locator('.home-progress-more').first().click();
    await page.getByText('Quitar de Seguir viendo').click();
    await expect(page.locator('#undo-hide')).toBeFocused();
  };
  await hide();
  await page.locator('#undo-hide').click();
  expect(isHidden()).toBe(false);
  await hide();
  await page.getByText('Quitar ahora').click();
  await expect.poll(isHidden).toBe(true);
  await expect(page.locator('.home-progress-more')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('Seguir viendo muestra una sola tarjeta por serie con el episodio más reciente', async ({ page }) => {
  const { errors } = await mock(page);
  const episode = (overrides: Partial<Progress> & Pick<Progress, 'contentKey' | 'title' | 'catalogTitle'>): Progress => ({
    progressId: `local:${overrides.contentKey}`, kind: 'episode', positionSeconds: 120, durationSeconds: 3000,
    resolutionStatus: 'exact', destination: { sourceId: source.id, itemId: 'episode', seriesId: 'series', season: 1, episode: 1 },
    ...overrides,
    updatedAt: overrides.updatedAt ?? '2026-12-27T00:00:00.000Z',
  });
  const entries: Progress[] = [
    episode({
      contentKey: 'episode:loki:s2e3', title: 'T02E03 · Glorioso propósito', catalogTitle: 'Loki',
      positionSeconds: 600, durationSeconds: 3000, updatedAt: '2026-12-27T12:00:00.000Z',
      identityKeys: ['tmdb:84958:s02e03'],
      destination: { sourceId: source.id, itemId: '203', seriesId: '1', season: 2, episode: 3 },
    }),
    episode({
      contentKey: 'episode:loki:s1e1', title: 'T01E01 · Piloto', catalogTitle: 'ES - Loki',
      updatedAt: '2026-12-26T12:00:00.000Z',
      destination: { sourceId: source.id, itemId: '101', seriesId: '1', season: 1, episode: 1 },
    }),
    episode({
      progressId: 'episode:tmdb:84958:s01e02', contentKey: '', title: 'Loki · S01E02 · La variante', catalogTitle: 'Loki (2021)',
      resolutionStatus: 'unavailable', destination: undefined, identityKeys: ['tmdb:84958:s01e02'],
      updatedAt: '2026-12-25T12:00:00.000Z',
    }),
    episode({
      contentKey: 'episode:dexter:s1e2', title: 'T01E02 · Crocodile', catalogTitle: 'Dexter',
      updatedAt: '2026-12-27T08:00:00.000Z',
      destination: { sourceId: source.id, itemId: '302', seriesId: '2', season: 1, episode: 2 },
    }),
    { ...progress, updatedAt: '2026-12-27T06:00:00.000Z' },
  ];
  await page.route('**/api/v1/progress', route => route.request().method() === 'GET'
    ? route.fulfill({ json: { progress: entries, source: 'local' } })
    : route.fallback());
  await page.goto('/');
  const cards = page.locator('.home-progress-card');
  await expect(cards).toHaveCount(3);
  await expect(cards.filter({ hasText: 'Loki' })).toHaveCount(1);
  await expect(cards.filter({ hasText: 'Dexter' })).toHaveCount(1);
  await expect(cards.filter({ hasText: 'Horizonte' })).toHaveCount(1);
  const loki = cards.filter({ hasText: 'Loki' });
  await expect(loki).toContainText('T02 E03 · Glorioso propósito');
  await expect(loki).not.toContainText('T01 E01');
  await expect(page.locator('.home-progress-list')).not.toContainText('La variante');
  expect(errors).toEqual([]);
});

test('guía, estados vacíos y secciones diferidas', async ({ page }) => {
  const { errors } = await mock(page);
  for (const [path, selector] of [
    ['/', '.home-featured'], ['/directo', '.channel-now'], ['/mi-lista', '.library-empty'],
    ['/eventos', '.events-page'], ['/cuenta', 'wtv-library-settings h1'], ['/multivista', '.mv-grid'],
  ]) {
    await page.goto(path);
    await expect(page.locator(selector).first()).toBeVisible();
    if (path === '/directo') {
      await expect(page.locator('.channel-now').first()).toContainText('Noticias');
      await page.locator('.live-guide-toggle').first().click();
      await expect(page.locator('.live-guide-panel')).toContainText('El tiempo');
      await page.locator('.live-guide-panel .live-guide-close').click();
    }
    if (path === '/mi-lista') await expect(page.locator('.library-toolbar')).toHaveCount(0);
    if (path === '/') {
      await revealSportsRow(page);
      await expect(page.locator('wtv-home-sports .home-sport-card').first()).toBeVisible();
      await expect(page.locator('wtv-home-sports h2')).toHaveText('Deportes ahora');
      expect((await page.locator('.home-featured').boundingBox())!.height).toBeLessThan(345);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), path).toBeTruthy();
    if ([320, 1280].includes(page.viewportSize()!.width)) {
      const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa']).analyze();
      expect(violations.map(v => [v.id, v.nodes.map(n => n.target)]), path).toEqual([]);
    }
  }
  expect(errors).toEqual([]);
});

test('Directo oculta canales con problemas y permite mostrarlos marcados', async ({ page }) => {
  const { errors } = await mock(page);
  let includeHiddenSeen = false;
  await page.route('**/api/v1/sources/a/items**', route => {
    const url = new URL(route.request().url());
    if (url.searchParams.get('type') !== 'live') return route.fallback();
    includeHiddenSeen = url.searchParams.get('includeHidden') === '1';
    const base = { kind: 'live' as const, categoryId: '1', language: 'es' };
    const items: CatalogItem[] = [
      { ...base, id: '1', title: 'Canal Sano', contentKey: 'live:1' },
      ...(includeHiddenSeen ? [{ ...base, id: '2', title: 'Canal Roto', contentKey: 'live:2', health: 'degraded' as const }] : []),
    ];
    return route.fulfill({ json: { items, total: items.length, page: 1, pageSize: 40, hasMore: false } });
  });
  await page.goto('/directo');
  await expect(page.locator('.channel-card').filter({ hasText: 'Canal Sano' })).toBeVisible();
  await expect(page.locator('.channel-card').filter({ hasText: 'Canal Roto' })).toHaveCount(0);
  const show = page.getByRole('button', { name: 'Mostrar con problemas', exact: true });
  await expect(show).toBeVisible();
  await show.click();
  await expect(page.locator('.channel-card').filter({ hasText: 'Canal Roto' })).toBeVisible();
  await expect(page.locator('.channel-health-flag')).toHaveText('Con problemas');
  expect(includeHiddenSeen).toBe(true);
  const hide = page.getByRole('button', { name: 'Ocultar con problemas', exact: true });
  await expect(hide).toBeVisible();
  await hide.click();
  await expect(page.locator('.channel-card').filter({ hasText: 'Canal Roto' })).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  expect(errors).toEqual([]);
});

test('Deportes ahora muestra eventos cercanos y abre el canal en directo', async ({ page }) => {
  const base = new Date(2026, 11, 27, 18, 0, 0, 0);
  await page.clock.setFixedTime(base);
  const { errors } = await mock(page, base);
  const clip = execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'color=black:s=160x90:r=5',
    '-t', '12', '-c:v', 'libvpx', '-threads', '1', '-f', 'webm', 'pipe:1']);
  let playbackBody: unknown = null;
  await page.route('**/api/v1/sources/a/items/live/101', route => route.fulfill({ json: eventVariant('101', 'Deportes Uno FHD') }));
  await page.route('**/api/v1/playbacks**', route => {
    const request = route.request();
    if (request.url().endsWith('/playbacks') && request.method() === 'POST') {
      playbackBody = request.postDataJSON();
      return route.fulfill({ json: { id: 'live-playback', title: 'Deportes Uno FHD', format: 'file', contentKey: 'live:101',
        url: '/api/v1/media/live-playback/root', expiresAt: new Date(base.getTime() + 60000).toISOString() } });
    }
    if (request.method() === 'DELETE') return route.fulfill({ json: {} });
    if (request.url().endsWith('/heartbeat')) return route.fulfill({ json: {} });
    if (request.url().endsWith('/diagnostic')) return route.fulfill({ json: { cause: 'unknown' } });
    return route.fulfill({ json: { status: 'unavailable', tracks: [] } });
  });
  await page.route('**/api/v1/media/**', route => route.fulfill({ contentType: 'video/webm', body: clip }));

  await page.goto('/');
  const sports = await revealSportsRow(page);
  await expect(sports.getByRole('heading', { name: 'Deportes ahora' })).toBeVisible();
  await expect(sports.getByRole('link', { name: /Ver eventos/ })).toHaveAttribute('href', '/eventos');

  const cards = sports.locator('.home-sport-card');
  await expect(cards).toHaveCount(3);
  const live = cards.nth(0);
  await expect(live).toContainText('Liga de prueba');
  await expect(live).toContainText('17:40');
  await expect(live).toContainText('Río FC vs Costa United');
  await expect(live).toContainText('En directo');
  await expect(live).toContainText('Deportes Uno');
  await expect(live).toContainText('FHD');
  await expect(live).toContainText('+1');
  await expect(live).toBeEnabled();
  await expect(live).toHaveAttribute('aria-label', 'Ver Río FC vs Costa United en Deportes Uno · Liga de prueba · En directo · FHD · 2 canales disponibles');

  const unavailable = cards.filter({ hasText: 'Norte vs Sur' });
  await expect(unavailable).toBeDisabled();
  await expect(unavailable).toContainText('En 15 min');
  await expect(unavailable).toContainText('Sin canal disponible');
  await expect(unavailable).not.toContainText('Ver');
  await expect(unavailable).toHaveAttribute('aria-label', 'Norte vs Sur · Torneo de prueba · En 15 min. Sin canal disponible');

  const upcoming = cards.filter({ hasText: 'Puerto BC vs Valle Basket' });
  await expect(upcoming).toBeEnabled();
  await expect(upcoming).toContainText('En 30 min');
  await expect(upcoming).toContainText('Cancha TV');
  await expect(upcoming).toContainText('HD');
  await expect(sports).not.toContainText('Antiguo vs Lejano');
  await expect(sports).not.toContainText('Lejano vs Futuro');

  const region = sports.getByRole('region', { name: /desplázate horizontalmente/ });
  await expect(region).toHaveAttribute('aria-roledescription', 'carrusel');
  await expect(region).toHaveAttribute('tabindex', '0');

  await live.focus();
  await expect(live).toBeFocused();
  await page.keyboard.press('Enter');
  await page.waitForURL(/\/directo\/deportes-uno-fhd-101\?o=/);
  await expect.poll(() => playbackBody).toMatchObject({ sourceId: 'a', kind: 'live', itemId: '101' });
  await page.waitForFunction(() => (document.querySelector('video')?.readyState ?? 0) >= 2, null, { timeout: 5000 });
  const state = await page.evaluate(() => history.state as { catalogContext?: Record<string, unknown> });
  expect(state.catalogContext).toMatchObject({ sourceId: 'a', section: 'home', focusKey: 'live:101' });
  const recent = await page.evaluate(() => Object.keys(localStorage)
    .filter(key => key.includes('live-recent')).map(key => localStorage.getItem(key) || ''));
  expect(recent.join(' ')).toContain('101');
  expect(errors).toEqual([]);
});

test('evento en directo: el reproductor muestra el evento y permite cambiar de canal', async ({ page }) => {
  const base = new Date(2026, 11, 27, 18, 0, 0, 0);
  await page.clock.setFixedTime(base);
  const { errors } = await mock(page, base);
  const clip = execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'color=black:s=160x90:r=5',
    '-t', '12', '-c:v', 'libvpx', '-threads', '1', '-f', 'webm', 'pipe:1']);
  const liveItems: Record<string, CatalogItem> = {
    '101': eventVariant('101', 'Deportes Uno FHD'),
    '102': eventVariant('102', 'Deportes Dos HD'),
    '103': eventVariant('103', 'Deportes Uno HD'),
    '1': eventVariant('1', 'Canal 1 HD'),
  };
  const itemFor = (id: string) => liveItems[id] || eventVariant(id, `Canal ${id} HD`);
  let playbackBody: { kind: string; itemId: string } | null = null;
  await page.route(/\/api\/v1\/sources\/a\/items\/live\/[0-9]+$/, route => {
    const id = route.request().url().split('/').pop() || '';
    return route.fulfill({ json: itemFor(id) });
  });
  await page.route('**/api/v1/playbacks**', route => {
    const request = route.request();
    if (request.url().endsWith('/playbacks') && request.method() === 'POST') {
      playbackBody = request.postDataJSON() as { kind: string; itemId: string };
      const item = itemFor(playbackBody.itemId);
      return route.fulfill({ json: {
        id: `live-${playbackBody.itemId}`, title: item.title, format: 'file',
        contentKey: item.contentKey || `live:${playbackBody.itemId}`,
        url: `/api/v1/media/live-${playbackBody.itemId}/root`, expiresAt: new Date(base.getTime() + 60000).toISOString(),
      } });
    }
    if (request.method() === 'DELETE') return route.fulfill({ json: {} });
    if (request.url().endsWith('/heartbeat')) return route.fulfill({ json: {} });
    if (request.url().endsWith('/diagnostic')) return route.fulfill({ json: { cause: 'unknown' } });
    return route.fulfill({ json: { status: 'unavailable', tracks: [] } });
  });
  await page.route('**/api/v1/media/**', route => route.fulfill({ contentType: 'video/webm', body: clip }));

  await page.goto('/');
  const sports = await revealSportsRow(page);
  await sports.locator('.home-sport-card').filter({ hasText: 'Río FC vs Costa United' }).click();
  await page.waitForURL(/\/directo\/deportes-uno-fhd-101\?o=/);
  await expect.poll(() => playbackBody?.itemId).toBe('101');

  await expect(page.locator('.player-title h1')).toHaveText('Río FC vs Costa United');
  const title = page.locator('.player-title');
  await expect(title).toContainText('Fútbol');
  await expect(title).toContainText('Liga de prueba');
  await expect(title).toContainText('Jornada 1');
  await expect(title.locator('.live-event-channel')).toContainText('Deportes Uno');
  await expect(title.locator('.live-event-when')).toContainText('Hoy');
  await expect(title.locator('.live-event-when')).toContainText('17:40');
  const switchButton = page.getByRole('button', { name: 'Otros canales', exact: true });
  await expect(switchButton).toBeVisible();
  await switchButton.click();
  await expect(page.locator('#live-channel-panel')).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Canales del evento' })).toBeVisible();
  await expect(page.getByRole('tab', { name: 'Del evento' })).toHaveAttribute('aria-selected', 'true');
  await expect(page.getByRole('button', { name: /^Deportes Uno · FHD · Deportes Uno FHD · En emisión$/ })).toBeDisabled();
  await page.getByRole('button', { name: /^Deportes Dos · HD · Deportes Dos HD$/ }).click();
  await page.waitForURL(/\/directo\/deportes-dos-hd-102\?o=/);
  await expect.poll(() => playbackBody?.itemId).toBe('102');
  await expect(page.locator('.player-title h1')).toHaveText('Río FC vs Costa United');
  await expect(page.locator('.live-event-channel')).toContainText('Deportes Dos');
  await expect(page.locator('.live-event-kicker')).toContainText('Fútbol');

  await page.getByRole('button', { name: 'Otros canales', exact: true }).click();
  await page.getByRole('button', { name: /^Deportes Uno · HD · Deportes Uno HD$/ }).click();
  await page.waitForURL(/\/directo\/deportes-uno-hd-103\?o=/);
  await expect.poll(() => playbackBody?.itemId).toBe('103');
  await expect(page.locator('.live-event-channel')).toContainText('Deportes Uno');
  await expect(page.locator('.player-title h1')).toHaveText('Río FC vs Costa United');

  await page.getByRole('button', { name: 'Canales', exact: true }).click();
  await page.getByRole('tab', { name: 'Todos los canales' }).click();
  await expect(page.locator('.live-tune-list button').filter({ hasText: 'Horizonte' })).toBeVisible();
  await page.locator('.live-tune-list button').filter({ hasText: 'Horizonte' }).click();
  await page.waitForURL(/\/directo\/horizonte-1\?o=/);
  await expect.poll(() => playbackBody?.itemId).toBe('1');
  await expect(page.locator('.player-title h1')).toHaveText('Canal 1 HD');
  await expect(page.locator('.live-event-kicker')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Otros canales', exact: true })).toHaveCount(0);
  expect(await page.evaluate(() => (history.state as { liveEvent?: unknown }).liveEvent)).toBeUndefined();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  expect(errors).toEqual([]);
});

test('Eventos: abrir un canal conserva el evento y volver regresa a la cartelera', async ({ page }) => {
  const base = new Date(2026, 11, 27, 18, 0, 0, 0);
  await page.clock.setFixedTime(base);
  const { errors } = await mock(page, base);
  const clip = execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'color=black:s=160x90:r=5',
    '-t', '12', '-c:v', 'libvpx', '-threads', '1', '-f', 'webm', 'pipe:1']);
  const liveItems: Record<string, CatalogItem> = {
    '101': eventVariant('101', 'Deportes Uno FHD'),
    '102': eventVariant('102', 'Deportes Dos HD'),
  };
  let playbackBody: { kind: string; itemId: string } | null = null;
  await page.route(/\/api\/v1\/sources\/a\/items\/live\/[0-9]+$/, route => {
    const id = route.request().url().split('/').pop() || '';
    return route.fulfill({ json: liveItems[id] || eventVariant(id, `Canal ${id} HD`) });
  });
  await page.route('**/api/v1/playbacks**', route => {
    const request = route.request();
    if (request.url().endsWith('/playbacks') && request.method() === 'POST') {
      playbackBody = request.postDataJSON() as { kind: string; itemId: string };
      const item = liveItems[playbackBody.itemId] || eventVariant(playbackBody.itemId, `Canal ${playbackBody.itemId} HD`);
      return route.fulfill({ json: {
        id: `live-${playbackBody.itemId}`, title: item.title, format: 'file',
        contentKey: item.contentKey || `live:${playbackBody.itemId}`,
        url: `/api/v1/media/live-${playbackBody.itemId}/root`, expiresAt: new Date(base.getTime() + 60000).toISOString(),
      } });
    }
    if (request.method() === 'DELETE') return route.fulfill({ json: {} });
    if (request.url().endsWith('/heartbeat')) return route.fulfill({ json: {} });
    if (request.url().endsWith('/diagnostic')) return route.fulfill({ json: { cause: 'unknown' } });
    return route.fulfill({ json: { status: 'unavailable', tracks: [] } });
  });
  await page.route('**/api/v1/media/**', route => route.fulfill({ contentType: 'video/webm', body: clip }));

  await page.goto('/eventos');
  await expect(page.locator('.events-page')).toBeVisible();
  await page.locator('.events-row-button').filter({ hasText: 'Río FC vs Costa United' }).click();
  await expect(page.locator('.tuner-title h2')).toHaveText('Río FC vs Costa United');
  await page.locator('.tuner-channel').filter({ hasText: 'Deportes Dos' }).click();
  await expect(page.getByRole('link', { name: /Ver Río FC vs Costa United en Deportes Dos en directo/ })).toBeVisible();
  await page.locator('.tuner-watch').click();
  await page.waitForURL(/\/directo\/deportes-dos-hd-102\?o=/);
  await expect.poll(() => playbackBody?.itemId).toBe('102');
  await expect(page.locator('.player-title h1')).toHaveText('Río FC vs Costa United');
  await expect(page.locator('.live-event-channel')).toContainText('Deportes Dos');
  await expect(page.getByRole('button', { name: 'Otros canales', exact: true })).toBeVisible();
  expect(await page.evaluate(() => (history.state as { catalogContext?: { section?: string } }).catalogContext?.section)).toBe('events');

  await page.locator('.back-link').click();
  await page.waitForURL(/\/eventos$/);
  await expect(page.locator('.events-page')).toBeVisible();
  await expect(page.locator('.events-row-button').filter({ hasText: 'Río FC vs Costa United' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('Deportes ahora recupera un error y distingue la cartelera vacía', async ({ page }) => {
  const base = new Date(2026, 11, 27, 18, 0, 0, 0);
  await page.clock.setFixedTime(base);
  const { errors } = await mock(page, base);
  let mode: 'error' | 'empty' | 'ready' = 'error';
  let eventRequests = 0;
  await page.route('**/api/v1/sources/a/events', route => {
    eventRequests++;
    if (mode === 'error') return route.fulfill({ status: 503, json: {} });
    if (mode === 'empty') return route.fulfill({ json: {
      source: 'a', fetchedAt: base.toISOString(), expiresAt: new Date(base.getTime() + 10 * 60000).toISOString(), days: [],
    } });
    return route.fallback();
  });

  await page.goto('/');
  let sports = await revealSportsRow(page);
  await expect(sports.getByRole('alert')).toContainText('No se pudieron cargar los eventos.');
  mode = 'ready';
  await sports.getByRole('button', { name: 'Reintentar' }).click();
  await expect(sports.locator('.home-sport-card')).toHaveCount(3);
  expect(eventRequests).toBe(2);

  mode = 'empty';
  await page.reload();
  sports = await revealSportsRow(page);
  await expect(sports.locator('.home-sports-empty')).toContainText('No hay eventos en directo ni próximos en este momento');
  await expect(sports.getByRole('link', { name: 'Eventos', exact: true })).toHaveAttribute('href', '/eventos');
  await expect(sports.locator('.home-sport-card')).toHaveCount(0);
  expect(eventRequests).toBe(3);
  expect(errors).toEqual([]);
});

test('Mi catálogo y Descubrir sustituyen a Biblioteca y Explorar', async ({ page }) => {
  const { errors } = await mock(page);
  await page.goto('/peliculas');
  const tabs = page.locator('.catalog-mode-switch [role="tab"]');
  await expect(tabs).toHaveText(['Mi catálogo', 'Descubrir']);
  await expect(tabs.nth(0)).toHaveAttribute('aria-selected', 'true');
  const search = page.locator('.catalog-toolbar input[type="search"]');
  await expect(search).toHaveAttribute('aria-label', 'Buscar en mi catálogo IPTV');
  await expect(search).toHaveAttribute('placeholder', 'Buscar en mi catálogo…');

  await tabs.nth(1).click();
  await expect(page).toHaveURL(/modo=descubrimiento/);
  await expect(tabs.nth(1)).toHaveAttribute('aria-selected', 'true');
  await expect(search).toHaveAttribute('aria-label', 'Buscar en Descubrir Cinemeta');
  await expect(search).toHaveAttribute('placeholder', 'Buscar títulos para descubrir…');
  await expect(page.locator('.catalog-toolbar .search-submit')).toHaveAttribute('aria-label', 'Buscar en Descubrir');
  expect(await page.locator('body').innerText()).not.toMatch(/biblioteca|explorar/i);

  await tabs.nth(0).click();
  await expect(page).not.toHaveURL(/modo=descubrimiento/);
  await expect(tabs.nth(0)).toHaveAttribute('aria-selected', 'true');

  await page.goto('/mi-lista');
  await expect(page.locator('.library-empty')).toBeVisible();
  await expect(page.locator('.empty-actions')).toContainText('Descubrir películas');
  await expect(page.locator('.library-tabs')).toHaveAttribute('aria-label', 'Secciones de Mi lista');
  expect(await page.locator('body').innerText()).not.toMatch(/biblioteca|explorar/i);

  await page.goto('/');
  await expect(page.locator('.home-featured')).toBeVisible();
  expect(await page.locator('body').innerText()).not.toMatch(/biblioteca|explorar/i);
  expect(errors).toEqual([]);
});

test('sesiones de vídeo sin lecturas ni latidos tras cerrar', async ({ page }, info) => {
  const cycles = info.project.name === '1280px' ? 10 : 2;
  const { errors } = await mock(page);
  const clip = execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'color=black:s=160x90:r=5',
    '-t', '12', '-c:v', 'libvpx', '-threads', '1', '-f', 'webm', 'pipe:1']);
  let opened = 0, closed = 0, late = 0;
  await page.route('**/api/v1/playbacks**', route => {
    const request = route.request();
    if (request.url().endsWith('/playbacks') && request.method() === 'POST') {
      opened++;
      return route.fulfill({ json: { id: String(opened), title: 'Horizonte', format: 'file', contentKey: 'movie:demo',
        url: `/api/v1/media/${opened}/root`, expiresAt: new Date(Date.now() + 60000).toISOString() } });
    }
    if (request.method() === 'DELETE' && /\/playbacks\/\d+$/.test(request.url())) closed++;
    if (request.url().endsWith('/heartbeat') && opened === closed) late++;
    return route.fulfill({ json: { status: 'unavailable', tracks: [] } });
  });
  await page.route('**/api/v1/media/**', route => {
    if (opened === closed) late++;
    return route.fulfill({ contentType: 'video/webm', body: clip });
  });
  await page.clock.install();
  await page.goto('/peliculas');
  await page.locator('a[href*="/peliculas/"]').first().click();
  for (let i = 1; i <= cycles; i++) {
    await page.locator('a[href*="/ver"]').first().click();
    await page.waitForFunction(() => (document.querySelector('video')?.readyState ?? 0) >= 2, null, { timeout: 5000 });
    await page.locator('.vod-heading-back').click();
    await expect(page.locator('video')).toHaveCount(0);
    await expect.poll(() => closed).toBe(i);
    await expect(page.locator('.detail-page')).toBeVisible();
  }
  await page.clock.fastForward(16000);
  expect({ opened, closed, late, errors }).toEqual({ opened: cycles, closed: cycles, late: 0, errors: [] });
});

test('Ajustes carga los valores guardados, vista previa neutra y áreas táctiles', async ({ page }) => {
  const { errors } = await mock(page);
  await page.route('**/playback-preferences', async route => {
    if (route.request().method() !== 'PUT') return route.fallback();
    return route.fulfill({ json: route.request().postDataJSON() });
  });
  await page.goto('/cuenta');
  const speed = page.locator('select[aria-label="Velocidad de reproducción"]');
  const every = page.locator('select[aria-label="Preguntar ¿Sigues viendo? cada cuántos episodios"]');
  await expect(speed.locator('option')).toHaveCount(7);
  expect(await speed.evaluate(el => (el as HTMLSelectElement).selectedOptions[0]?.textContent?.trim())).toBe('1×');
  expect(await page.locator('select[aria-label="Idioma de audio preferido"]').inputValue()).toBe('es');
  expect(await page.locator('select[aria-label="Idioma de subtítulos preferido"]').inputValue()).toBe('es');

  await expect(page.locator('.subtitle-style-section .subtitle-preview-text')).toHaveText('Todo comienza aquí.');
  await expect(page.locator('body')).not.toContainText('No debería estar aquí.');
  const precedence = await page.evaluate(() => {
    const audio = Array.from(document.querySelectorAll('.pref-heading h2')).find(node => node.textContent?.includes('Audio y subtítulos'));
    const preview = document.querySelector('.subtitle-preview-text');
    return !!audio && !!preview && !!(audio.compareDocumentPosition(preview) & Node.DOCUMENT_POSITION_FOLLOWING);
  });
  expect(precedence).toBe(true);

  for (const selector of ['.pref-switch', '.seg-choice button', '.pref-swatch']) {
    const box = await page.locator(selector).first().boundingBox();
    expect(box, selector).not.toBeNull();
    expect(box!.height, selector).toBeGreaterThanOrEqual(44);
    expect(box!.width, selector).toBeGreaterThanOrEqual(44);
  }

  await speed.selectOption({ label: '1,5×' });
  await expect(page.locator('.settings-save-toast')).toContainText('Preferencias guardadas');
  expect(await speed.evaluate(el => (el as HTMLSelectElement).selectedOptions[0]?.textContent?.trim())).toBe('1,5×');

  await page.locator('#settings-tab-maraton').click();
  await expect(every.locator('option')).toHaveCount(5);
  expect(await every.evaluate(el => (el as HTMLSelectElement).selectedOptions[0]?.textContent?.trim())).toBe('3 episodios');

  await page.locator('#settings-tab-cuenta').click();
  await expect(page.locator('#settings-panel-cuenta')).toBeVisible();
  await expect(page.locator('.settings-accordion')).toHaveCount(3);
  await page.locator('.settings-accordion-summary').first().click();
  await expect(page.locator('.trakt-card[open]')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  expect(errors).toEqual([]);
});

test('ficha de serie como página, versiones legibles y estado sin capítulos', async ({ page }) => {
  const { errors } = await mock(page);
  const seriesItem: CatalogItem = {
    id: '1', title: 'Horizonte', kind: 'series', language: 'es-es', containerExtension: 'mkv',
    categoryId: '1', categoryName: 'Drama', contentKey: 'series:1',
  };
  const version = (id: string, title: string, language: string, extension: string): CatalogItem => ({
    id, title, kind: 'series', language, containerExtension: extension, categoryId: '1',
    categoryName: 'Drama', contentKey: `series:${id}`,
  });
  const versions = [
    version('11', 'Horizonte 4K', 'es-es', 'mkv'),
    version('12', 'Horizonte 1080p', 'es', 'mp4'),
    version('13', 'Horizonte 4K HDR', 'es-es', 'mkv'),
    version('14', 'Horizonte', 'und', 'avi'),
  ];
  const episodes = [
    { id: '101', title: 'El principio', season: 1, episode: 1, containerExtension: 'mkv', contentKey: 'episode:101' },
    { id: '102', title: 'La grieta', season: 1, episode: 2, containerExtension: 'mkv', contentKey: 'episode:102' },
    { id: '201', title: 'Regreso', season: 2, episode: 1, containerExtension: 'mkv', contentKey: 'episode:201' },
  ];
  await page.route('**/api/v1/sources/a/items/series/1', route => route.fulfill({ json: seriesItem }));
  await page.route('**/api/v1/sources/a/items/series/1/versions*', route => route.fulfill({ json: {
    items: versions, nextCursor: '', hasMore: false, partial: false, status: 'ready',
  } }));
  await page.route('**/api/v1/sources/a/series/1/episodes', route => route.fulfill({ json: { episodes } }));
  await page.route('**/api/v1/sources/a/items/series/2', route => route.fulfill({ json: {
    id: '2', title: 'Azul', kind: 'series', language: 'es-es', categoryId: '1', contentKey: 'series:2',
  } }));
  await page.route('**/api/v1/sources/a/series/2/episodes', route => route.fulfill({ json: { episodes: [] } }));

  await page.goto('/series');
  await page.locator('a[href*="/series/"]').first().click();
  await expect(page.locator('.detail-page')).toBeVisible();
  await expect(page.locator('.detail-dialog')).toHaveCount(0);
  await expect(page.locator('h1')).toHaveCount(1);
  await expect(page.locator('#detail-title')).toHaveText('Horizonte');
  await expect(page.locator('.detail-back')).toContainText('Series');
  await expect(page.locator('.detail-version-trigger')).toContainText('Castellano');
  await expect(page.locator('.detail-version-trigger')).toHaveAttribute('aria-label', /4 versiones|5 versiones/);

  await expect(page.locator('.detail-tabs [role="tab"]')).toHaveText(['Episodios', 'También en series', 'Detalles']);
  await expect(page.locator('.detail-episode-card')).toHaveCount(2);
  await expect(page.locator('#detail-episode-rail')).toContainText('El principio');
  await expect(page.locator('#detail-episode-rail')).not.toContainText('Regreso');
  const seasonSelect = page.locator('#detail-season-select');
  await expect(seasonSelect.locator('option')).toHaveCount(2);
  await seasonSelect.selectOption({ label: 'Temporada 2' });
  await expect(page.locator('.detail-episode-card')).toHaveCount(1);
  await expect(page.locator('#detail-episode-rail')).toContainText('Regreso');

  await page.locator('.detail-version-trigger').click();
  await expect(page.locator('.detail-versions-sheet')).toBeVisible();
  const options = page.locator('.detail-versions-sheet .detail-version-option');
  await expect(options).toHaveCount(5);
  const labels = await options.locator('strong').allTextContents();
  expect(labels).toContain('Castellano · 4K · Opción 1');
  expect(labels).toContain('Castellano · 4K · Opción 2');
  expect(labels).toContain('Español · 1080P');
  expect(labels).toContain('Versión 1');
  expect(labels.join(' ')).not.toMatch(/\.(mkv|mp4|avi)/i);
  await page.locator('#detail-version-search').fill('4k');
  await expect(options).toHaveCount(2);
  await page.locator('#detail-version-search').fill('zzz');
  await expect(page.locator('.detail-versions-sheet')).toContainText('Sin coincidencias');
  await page.keyboard.press('Escape');
  await expect(page.locator('.detail-versions-sheet')).toHaveCount(0);
  await expect(page.locator('.detail-version-trigger')).toBeFocused();

  await page.locator('.detail-tabs [role="tab"]', { hasText: 'Detalles' }).click();
  await expect(page.locator('#detail-panel-details')).toContainText('Título en la fuente');
  await expect(page.locator('#detail-panel-details')).toContainText('Horizonte');

  await page.locator('.detail-tabs [role="tab"]', { hasText: 'Episodios' }).click();
  await page.locator('.detail-back').click();
  await expect(page.locator('.detail-page')).toHaveCount(0);
  await expect(page).toHaveURL(/\/series/);
  const secondSeries = page.locator('a[href*="/series/azul-2"]').first();
  await secondSeries.click();
  await expect(page.locator('.detail-page')).toBeVisible();
  await expect(page.locator('#detail-episode-rail')).toHaveCount(0);
  await expect(page.locator('#detail-season-select')).toHaveCount(0);
  await expect(page.locator('#detail-panel-episodes')).toContainText('Sin capítulos en tu fuente');
  await expect(page.locator('#detail-panel-episodes .detail-episode-card')).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  expect(errors).toEqual([]);
});

test('reproductor móvil: más controles con velocidad, volumen y versiones', async ({ page }) => {
  const width = page.viewportSize()!.width;
  test.skip(width > 580, 'controles compactos solo en pantallas estrechas');
  const { errors } = await mock(page);
  const clip = execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'color=black:s=160x90:r=5',
    '-t', '12', '-c:v', 'libvpx', '-threads', '1', '-f', 'webm', 'pipe:1']);
  const version = (id: string, title: string, language: string, extension: string): CatalogItem => ({
    id, title, kind: 'movie', language, containerExtension: extension, categoryId: '1',
    categoryName: 'Drama', contentKey: `movie:${id}`,
  });
  await page.route('**/api/v1/sources/a/items/movie/1/versions*', route => route.fulfill({ json: {
    items: [version('11', 'Horizonte 4K', 'es-es', 'mkv'), version('12', 'Horizonte 1080p', 'es', 'mp4')],
    nextCursor: '', hasMore: false, partial: false, status: 'ready',
  } }));
  await page.route('**/api/v1/playbacks**', route => {
    const request = route.request();
    if (request.url().endsWith('/playbacks') && request.method() === 'POST') {
      return route.fulfill({ json: { id: 'vod-1', title: 'Horizonte', format: 'file', contentKey: 'movie:1',
        url: '/api/v1/media/vod-1/root', expiresAt: new Date(Date.now() + 60000).toISOString() } });
    }
    if (request.method() === 'DELETE') return route.fulfill({ json: {} });
    if (request.url().endsWith('/heartbeat')) return route.fulfill({ json: {} });
    if (request.url().endsWith('/diagnostic')) return route.fulfill({ json: { cause: 'unknown' } });
    return route.fulfill({ json: { status: 'unavailable', tracks: [] } });
  });
  await page.route('**/api/v1/media/**', route => route.fulfill({ contentType: 'video/webm', body: clip }));

  await page.goto('/peliculas');
  await page.locator('a[href*="/peliculas/"]').first().click();
  await expect(page.locator('.detail-page')).toBeVisible();
  await page.locator('a[href*="/ver"]').first().click();
  await page.waitForFunction(() => (document.querySelector('video')?.readyState ?? 0) >= 2, null, { timeout: 5000 });

  const more = page.locator('.more-controls-button');
  await expect(more).toBeVisible();
  await expect(page.locator('.vod-control-bar wtv-player-volume')).toBeHidden();
  await expect(page.locator('.vod-control-bar .version-picker')).toBeHidden();
  await expect(page.locator('.vod-control-bar .speed-action')).toBeHidden();
  await expect(page.locator('.vod-control-bar .track-picker')).toBeVisible();

  await more.click();
  const sheet = page.locator('.more-sheet');
  await expect(sheet).toBeVisible();
  await expect(sheet.getByRole('heading', { name: 'Más controles' })).toBeVisible();
  await expect(sheet.locator('.more-sheet-close')).toBeFocused();
  await expect(page.locator('.vod-controls-dock')).not.toHaveClass(/controls-hidden/);

  await sheet.locator('.more-item', { hasText: 'Velocidad' }).click();
  await expect(sheet.getByRole('heading', { name: 'Velocidad' })).toBeVisible();
  await sheet.locator('.more-sheet-back').click();
  await expect(sheet.getByRole('heading', { name: 'Más controles' })).toBeVisible();
  await sheet.locator('.more-item', { hasText: 'Velocidad' }).click();
  await sheet.locator('.more-speed-grid button', { hasText: '1,5×' }).click();
  await expect.poll(() => page.evaluate(() => document.querySelector('video')?.playbackRate)).toBe(1.5);

  await sheet.locator('.more-sheet-back').click();
  await sheet.locator('.more-item', { hasText: 'Volumen' }).click();
  await expect(sheet.getByRole('heading', { name: 'Volumen' })).toBeVisible();
  await sheet.locator('.more-volume input[type="range"]').evaluate(el => {
    const input = el as HTMLInputElement;
    input.value = '0.5';
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
  await expect.poll(() => page.evaluate(() => document.querySelector('video')?.volume)).toBeCloseTo(0.5, 2);
  await expect(sheet.locator('.more-volume output')).toHaveText('50%');

  await sheet.locator('.more-sheet-back').click();
  await sheet.locator('.more-item', { hasText: /^Versiones/ }).click();
  await expect(sheet.getByRole('heading', { name: 'Versiones' })).toBeVisible();
  await expect(sheet.locator('.version-option')).toHaveCount(2);
  const labels = await sheet.locator('.version-option b').allTextContents();
  expect(labels).toContain('Castellano · 4K');
  expect(labels).toContain('Español · 1080P');
  expect(labels.join(' ')).not.toMatch(/\.(mkv|mp4)/i);

  await page.keyboard.press('Escape');
  await expect(sheet).toHaveCount(0);
  await expect(more).toBeFocused();
  await expect(page.locator('.vod-controls-dock')).toBeVisible();
  expect(errors).toEqual([]);
});

test('Películas: menú de acciones de tarjeta sin corazón', async ({ page }) => {
  const { errors } = await mock(page);
  let favorites: Array<{ id: string; contentKey: string; title: string; kind: string }> = [];
  const stateWrites: string[] = [];
  let movieState = {
    contentKey: 'movie:1', kind: 'movie', action: null as string | null, watched: false, hidden: false,
    sequence: 0, updatedAt: null as string | null, syncStatus: 'not_applicable',
  };
  await page.route('**/api/v1/favorites', route => {
    if (route.request().method() === 'POST') {
      const body = route.request().postDataJSON();
      const favorite = { id: 'fav-1', contentKey: body.contentKey, title: body.title, kind: body.kind };
      favorites = [favorite];
      return route.fulfill({ status: 201, json: favorite });
    }
    return route.fulfill({ json: { favorites } });
  });
  await page.route('**/api/v1/library/items/*/state', route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: movieState });
    const body = route.request().postDataJSON();
    stateWrites.push(body.action);
    movieState = {
      ...movieState, action: body.action, watched: body.action === 'watched',
      sequence: movieState.sequence + 1, updatedAt: new Date().toISOString(),
    };
    return route.fulfill({ json: movieState });
  });

  await page.goto('/peliculas');
  const card = page.locator('.media-card').first();
  await expect(card.locator('.favorite')).toHaveCount(0);
  const more = card.locator('.media-card-more');
  await expect(more).toHaveAttribute('aria-label', 'Acciones de Horizonte');
  await more.click();
  const menu = page.locator('.progress-menu');
  await expect(menu).toBeVisible();
  await expect(menu.getByRole('button', { name: 'Ver más detalles' })).toBeVisible();
  await expect(menu.getByText('No visto', { exact: true })).toBeVisible();
  await expect(menu.getByRole('button', { name: 'Marcar como vista' })).toBeVisible();

  await menu.getByRole('button', { name: 'Añadir a favoritos' }).click();
  await expect(menu).toHaveCount(0);
  await expect(page.locator('.toast')).toContainText('Añadido a Mi lista.');
  await more.click();
  await expect(menu.getByRole('button', { name: 'Quitar de favoritos' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(menu).toHaveCount(0);
  await expect(more).toBeFocused();

  await more.click();
  await menu.getByRole('button', { name: 'Marcar como vista' }).click();
  await expect.poll(() => stateWrites).toEqual(['watched']);
  await expect(page.locator('.toast')).toContainText('Marcado como visto.');
  await more.click();
  await expect(menu.getByText('Visto', { exact: true })).toBeVisible();
  await expect(menu.getByRole('button', { name: 'Marcar como no vista' })).toBeVisible();
  await expect(card.locator('.poster-status')).toHaveText('Visto');

  await menu.getByRole('button', { name: 'Ver más detalles' }).click();
  await expect(page.locator('.detail-page')).toBeVisible();
  await expect(page).toHaveURL(/\/peliculas\/horizonte-1\?o=/);
  expect(errors).toEqual([]);
});

test('Series: menú de acciones de tarjeta para favoritos, vista y detalles', async ({ page }) => {
  const { errors } = await mock(page);
  const seriesItem: CatalogItem = {
    id: '1', title: 'Horizonte', kind: 'series', language: 'es-es', containerExtension: 'mkv',
    categoryId: '1', categoryName: 'Drama', contentKey: 'series:1',
  };
  let follows: Array<Record<string, unknown>> = [];
  const bulkBodies: Array<{ action: string; contentKeys: string[] }> = [];
  const seriesStateWrites: string[] = [];
  await page.route('**/api/v1/library/watched*', route => {
    const kind = new URL(route.request().url()).searchParams.get('kind');
    return route.fulfill({ json: {
      kind,
      contentKeys: kind === 'series' && seriesStateWrites.includes('watched') ? ['series:1'] : [],
    } });
  });
  await page.route('**/api/v1/sources/a/items/series/1', route => route.fulfill({ json: seriesItem }));
  await page.route('**/api/v1/sources/a/items/series/1/versions*', route => route.fulfill({ json: {
    items: [seriesItem], nextCursor: '', hasMore: false, partial: false, status: 'ready',
  } }));
  await page.route('**/api/v1/sources/a/series/1/episodes', route => route.fulfill({ json: {
    episodes: [
      { id: '11', title: 'Piloto', season: 1, episode: 1, containerExtension: 'mkv', contentKey: 'episode:11' },
      { id: '12', title: 'Segundo', season: 1, episode: 2, containerExtension: 'mkv', contentKey: 'episode:12' },
    ],
    states: {},
  } }));
  await page.route('**/api/v1/series-follows', route => {
    if (route.request().method() === 'POST') {
      const body = route.request().postDataJSON();
      const follow = {
        id: 'follow-1', sourceId: body.sourceId, sourceLabel: 'Demo', seriesId: body.seriesId,
        contentKey: 'series:1', title: 'Horizonte', availability: 'available',
        createdAt: new Date().toISOString(), updatedAt: new Date().toISOString(),
      };
      follows = [follow];
      return route.fulfill({ status: 201, json: follow });
    }
    return route.fulfill({ json: { follows } });
  });
  await page.route('**/api/v1/library/items/*/state', route => {
    if (route.request().method() !== 'PUT') return route.fallback();
    const body = route.request().postDataJSON();
    seriesStateWrites.push(body.action);
    return route.fulfill({ json: {
      contentKey: 'series:1', kind: 'series', action: body.action, watched: body.action === 'watched',
      hidden: false, sequence: 1, updatedAt: new Date().toISOString(), syncStatus: 'not_applicable',
    } });
  });
  await page.route('**/api/v1/library/items/bulk-state', route => {
    const body = route.request().postDataJSON();
    bulkBodies.push(body);
    return route.fulfill({ json: {
      action: 'watched', contentKeys: body.contentKeys, updatedAt: new Date().toISOString(),
      states: body.contentKeys.map((contentKey: string) => ({
        contentKey, kind: 'episode', action: 'watched', watched: true, hidden: false,
        sequence: 1, updatedAt: new Date().toISOString(), syncStatus: 'not_applicable',
      })),
    } });
  });

  await page.goto('/series');
  const card = page.locator('.media-card').first();
  await expect(card.locator('.favorite')).toHaveCount(0);
  const more = card.locator('.media-card-more');
  await more.click();
  const menu = page.locator('.progress-menu');
  await expect(menu.getByRole('button', { name: 'Ver más detalles' })).toBeVisible();
  await expect(menu.getByRole('button', { name: 'Marcar como vista' })).toBeVisible();
  await expect(menu.getByRole('button', { name: 'Añadir a favoritos' })).toBeVisible();

  await menu.getByRole('button', { name: 'Añadir a favoritos' }).click();
  await expect.poll(() => follows.length).toBe(1);
  await expect(page.locator('.toast')).toContainText('Serie añadida a Mi lista.');
  await more.click();
  await expect(menu.getByRole('button', { name: 'Quitar de favoritos' })).toBeVisible();

  await menu.getByRole('button', { name: 'Marcar como vista' }).click();
  await expect.poll(() => bulkBodies.length).toBe(1);
  expect(bulkBodies[0]).toEqual({ action: 'watched', contentKeys: ['episode:11', 'episode:12'] });
  await expect.poll(() => seriesStateWrites).toEqual(['watched']);
  await expect(page.locator('.toast')).toContainText('Serie marcada como vista (2 episodios).');
  await expect(card.locator('.poster-status')).toHaveText('Visto');
  await more.click();
  await menu.getByRole('button', { name: 'Ver más detalles' }).click();
  await expect(page.locator('.detail-page')).toBeVisible();
  await expect(page).toHaveURL(/\/series\/horizonte-1\?o=/);
  expect(errors).toEqual([]);
});

test('Películas y Series muestran visto, progreso y siguiente episodio en las tarjetas', async ({ page }) => {
  const { errors } = await mock(page);
  const now = new Date().toISOString();
  await page.route('**/api/v1/library/watched*', route => {
    const kind = new URL(route.request().url()).searchParams.get('kind');
    return route.fulfill({ json: {
      kind,
      contentKeys: kind === 'series' ? ['series:2'] : kind === 'movie' ? ['movie:2'] : [],
    } });
  });
  await page.route('**/api/v1/progress', route => route.fulfill({ json: { progress: [
    {
      contentKey: 'movie:1', kind: 'movie', title: 'Horizonte', positionSeconds: 420, durationSeconds: 1000,
      updatedAt: now, resolutionStatus: 'exact', destination: { sourceId: 'a', itemId: '1' },
    },
    {
      contentKey: 'episode:1', kind: 'episode', title: 'Horizonte · T02E03 · Glorioso propósito', catalogTitle: 'Horizonte',
      positionSeconds: 420, durationSeconds: 1000, updatedAt: now, resolutionStatus: 'exact',
      destination: { sourceId: 'a', itemId: '101', seriesId: '1', season: 2, episode: 3 },
    },
    {
      contentKey: 'episode:3', kind: 'episode', title: 'Alba · S01E02 · Siguiente', catalogTitle: 'Alba',
      positionSeconds: 0, durationSeconds: 0, nextUp: true, updatedAt: now, resolutionStatus: 'exact',
      destination: { sourceId: 'a', itemId: '301', seriesId: '3', season: 1, episode: 2 },
    },
  ], source: 'local' } }));

  await page.goto('/peliculas');
  const movieCards = page.locator('.media-card');
  const movie1 = movieCards.filter({ hasText: 'Horizonte' });
  await expect(movie1.locator('.poster-progress')).toContainText('Continuar · 42%');
  await expect(movie1.locator('.poster-progress-meter i')).toHaveAttribute('style', /width: 42%/);
  await expect(movie1.locator('.poster')).toHaveAttribute('aria-label', /En curso, 42%/);
  const movie2 = movieCards.filter({ hasText: 'Azul' });
  await expect(movie2.locator('.poster-status')).toHaveText('Visto');
  await expect(movie2.locator('.poster')).toHaveAttribute('aria-label', /Visto/);
  await expect(movieCards.filter({ hasText: 'Alba' }).locator('.poster-status, .poster-progress')).toHaveCount(0);

  await page.goto('/series');
  const seriesCards = page.locator('.media-card');
  const series1 = seriesCards.filter({ hasText: 'Horizonte' });
  await expect(series1.locator('.poster-progress')).toContainText('T02 E03 · 42%');
  await expect(series1.locator('.poster-progress-meter i')).toHaveAttribute('style', /width: 42%/);
  await expect(series1.locator('.poster')).toHaveAttribute('aria-label', /En curso, T02 E03, 42%/);
  const series2 = seriesCards.filter({ hasText: 'Azul' });
  await expect(series2.locator('.poster-status')).toHaveText('Visto');
  const series3 = seriesCards.filter({ hasText: 'Alba' });
  await expect(series3.locator('.poster-progress')).toContainText('Siguiente · T01 E02');
  await expect(series3.locator('.poster-progress.is-next')).toBeVisible();
  await expect(series3.locator('.poster')).toHaveAttribute('aria-label', /Siguiente episodio, T01 E02/);
  expect(errors).toEqual([]);
});

test('reproductor: sincronización de subtítulos y búsqueda multilingüe en OpenSubtitles', async ({ page }) => {
  test.skip(page.viewportSize()!.width < 900, 'controles de escritorio en el menú de pistas');
  const { errors } = await mock(page);
  const clip = execFileSync('ffmpeg', ['-loglevel', 'error', '-f', 'lavfi', '-i', 'color=black:s=160x90:r=5',
    '-t', '12', '-c:v', 'libvpx', '-threads', '1', '-f', 'webm', 'pipe:1']);
  const searchBodies: unknown[] = [];
  const autoBodies: unknown[] = [];
  let trackRequests = 0;
  await page.route('**/api/v1/playbacks**', route => {
    const request = route.request();
    if (request.url().endsWith('/playbacks') && request.method() === 'POST') {
      return route.fulfill({ json: { id: 'vod-sync', title: 'Horizonte', format: 'file', contentKey: 'movie:1',
        url: '/api/v1/media/vod-sync/root', expiresAt: new Date(Date.now() + 60000).toISOString() } });
    }
    if (request.method() === 'DELETE') return route.fulfill({ json: {} });
    if (request.url().endsWith('/heartbeat')) return route.fulfill({ json: {} });
    if (request.url().endsWith('/tracks')) {
      trackRequests++;
      return route.fulfill({ json: { status: 'unavailable', tracks: [] } });
    }
    if (request.url().endsWith('/diagnostic')) return route.fulfill({ json: { cause: 'unknown' } });
    if (request.url().endsWith('/subtitles/auto')) {
      autoBodies.push(request.postDataJSON());
      return route.fulfill({ json: { status: 'ready', id: 'auto-subtitle-1234567890', label: 'Español auto', language: 'es',
        cueCount: 3, vtt: 'WEBVTT\n\n00:01.000 --> 00:03.000\nHola\n\n00:04.000 --> 00:05.000\nDos\n\n00:07.000 --> 00:08.000\nTres\n', results: [
          { id: 'auto-spanish-1234567890', label: 'Español auto 1', language: 'es', downloadCount: 60 },
          { id: 'auto-english-1234567890', label: 'English auto 1', language: 'en', downloadCount: 55 },
        ] } });
    }
    if (request.url().endsWith('/subtitles/search')) {
      searchBodies.push(request.postDataJSON());
      return route.fulfill({ json: { status: 'ready', results: [
        { id: 'candidate-spanish-1234567890', label: 'Español 1', language: 'es', downloadCount: 50 },
        { id: 'candidate-english-1234567890', label: 'English 1', language: 'en', downloadCount: 40 },
        { id: 'candidate-french-1234567890', label: 'Français 1', language: 'fr', downloadCount: 30 },
      ] } });
    }
    return route.fulfill({ json: { status: 'unavailable', tracks: [] } });
  });
  await page.route('**/api/v1/media/**', route => route.fulfill({ contentType: 'video/webm', body: clip }));

  await page.goto('/peliculas');
  await page.locator('a[href*="/peliculas/"]').first().click();
  await expect(page.locator('.detail-page')).toBeVisible();
  await page.locator('a[href*="/ver"]').first().click();
  await page.waitForFunction(() => (document.querySelector('video')?.readyState ?? 0) >= 2, null, { timeout: 5000 });
  await page.waitForFunction(() => {
    const video = document.querySelector('video');
    const track = Array.from(video?.textTracks ?? []).find(item => item.label === 'WalacTV · Subtítulos compatibles');
    return !!track?.cues?.length;
  }, null, { timeout: 5000 });

  await page.locator('.track-picker summary').click();
  const options = page.locator('.track-options');
  await expect(options).toBeVisible();
  await expect(options.locator('.subtitle-result')).toHaveCount(2);
  await expect(options.locator('.external-subtitle-section')).toContainText('2 subtítulos detectados');
  expect((autoBodies[0] as { languages?: string[] }).languages).toEqual(['es', 'en']);
  await options.locator('.subtitle-language-chip', { hasText: 'Español' }).click();
  await expect(options.locator('.subtitle-language-chip', { hasText: 'Español' })).toHaveAttribute('aria-pressed', 'false');
  await expect(options.locator('.subtitle-result')).toHaveCount(0);
  await options.locator('.subtitle-language-chip', { hasText: 'Español' }).click();
  await options.locator('.subtitle-language-chip', { hasText: 'Francés' }).click();
  const tracksBeforeRefresh = trackRequests;
  await options.getByRole('button', { name: 'Recargar pistas y subtítulos' }).click();
  await expect(options.locator('.subtitle-result')).toHaveCount(3);
  expect(trackRequests).toBeGreaterThan(tracksBeforeRefresh);
  await expect(options.locator('.subtitle-results')).toContainText('Español');
  await expect(options.locator('.subtitle-results')).toContainText('Inglés');
  await expect(options.locator('.subtitle-results')).toContainText('Francés');
  expect(Array.isArray(searchBodies[0])).toBe(false);
  expect((searchBodies[0] as { languages?: string[] }).languages).toEqual(['en', 'es', 'fr']);

  const cueTimes = () => page.evaluate(() => {
    const video = document.querySelector('video');
    const track = Array.from(video?.textTracks ?? []).find(item => item.label === 'WalacTV · Subtítulos compatibles');
    const cue = track?.cues?.[0];
    return cue ? { start: cue.startTime, end: cue.endTime } : null;
  });
  await expect.poll(cueTimes).toMatchObject({ start: 1, end: 3 });
  await page.evaluate(() => {
    const video = document.querySelector('video')!;
    const track = video.addTextTrack('subtitles', 'Referencia incrustada', 'es');
    track.mode = 'hidden';
    [[3.5, 5.5], [6.5, 7.5], [9.5, 10.5]].forEach(([start, end], index) => track.addCue(new VTTCue(start, end, `Ref ${index}`)));
  });
  await options.getByRole('button', { name: 'Alinear con pistas incrustadas' }).click();
  await expect(options.locator('.sync-auto-message')).toContainText('Alineación automática aplicada');
  await expect(options.locator('.sync-auto-message')).toContainText('Retrasados 2,5 s');
  await expect.poll(cueTimes).toMatchObject({ start: 3.5, end: 5.5 });
  await options.getByRole('button', { name: 'Restablecer' }).click();
  await expect.poll(cueTimes).toMatchObject({ start: 1, end: 3 });
  await expect(options.locator('.sync-auto-message')).toHaveCount(0);
  await options.getByRole('button', { name: 'Retrasar subtítulos medio segundo' }).click();
  await expect(options.locator('.subtitle-sync output')).toHaveText('Retrasados 0,5 s');
  await expect.poll(cueTimes).toMatchObject({ start: 1.5, end: 3.5 });
  await options.getByRole('button', { name: 'Adelantar subtítulos medio segundo' }).click();
  await expect.poll(cueTimes).toMatchObject({ start: 1, end: 3 });
  await options.getByRole('button', { name: 'Adelantar subtítulos medio segundo' }).click();
  await expect.poll(cueTimes).toMatchObject({ start: 0.5, end: 2.5 });
  await expect(options.locator('.subtitle-sync output')).toHaveText('Adelantados 0,5 s');
  const slider = options.locator('input[type="range"][aria-label="Desfase de subtítulos"]');
  await expect(slider).toHaveAttribute('min', '-60');
  await expect(slider).toHaveAttribute('max', '60');
  await slider.evaluate(el => {
    const input = el as HTMLInputElement;
    input.value = '2.5';
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
  await expect(options.locator('.subtitle-sync output')).toHaveText('Retrasados 2,5 s');
  await expect.poll(cueTimes).toMatchObject({ start: 3.5, end: 5.5 });
  await options.getByRole('button', { name: 'Restablecer' }).click();
  await expect(options.locator('.subtitle-sync output')).toHaveText('Sincronizados');
  await expect.poll(cueTimes).toMatchObject({ start: 1, end: 3 });
  expect(errors).toEqual([]);
});

test('sincronización automática: corrige desfase y rechaza referencias no relacionadas', async ({ page }) => {
  test.skip(page.viewportSize()!.width !== 1280, 'prueba unitaria de escritorio');
  const reference = Array.from({ length: 40 }, (_, index) => {
    const start = 20 + index * 4.3 + (index % 3) * 0.25;
    return { start, end: start + 1.2 + (index % 2) * 0.4, text: `Ref ${index}` };
  });
  const external = reference.map((cue, index) => ({
    start: cue.start + 4.7,
    end: cue.end + 4.7,
    text: `Traducido ${index}`,
  }));
  // A few SDH-only reference lines should not prevent alignment.
  reference.push({ start: 25.1, end: 26.0, text: 'Sonido' }, { start: 121.4, end: 122.2, text: 'Música' });
  reference.sort((left, right) => left.start - right.start);
  const aligned = alignExternalSubtitleCues(reference, external);
  expect(aligned).not.toBeNull();
  expect(aligned!.changed).toBe(true);
  expect(aligned!.offsetSeconds).toBeCloseTo(-4.7, 1);
  expect(aligned!.cues[0].start).toBeCloseTo(external[0].start - 4.7, 2);
  expect(aligned!.cues[0].end).toBeCloseTo(external[0].end - 4.7, 2);
  const already = alignExternalSubtitleCues(reference, reference);
  expect(already).not.toBeNull();
  expect(already!.changed).toBe(false);
  const unrelated = reference.map((cue, index) => ({
    start: 10 + index * 1.37,
    end: 10 + index * 1.37 + 0.5,
    text: `Otra ${index}`,
  }));
  expect(alignExternalSubtitleCues(reference, unrelated)).toBeNull();

  // Frame-rate drift: external subtitles run at a different speed across the film.
  const longReference = Array.from({ length: 90 }, (_, index) => {
    const start = 30 + index * 21.3 + (index % 4) * 0.35;
    return { start, end: start + 1.4, text: `Ref ${index}` };
  });
  const driftScale = 1.0427;
  const drifted = longReference.map((cue, index) => ({
    start: (cue.start + 1.8) / driftScale,
    end: (cue.end + 1.8) / driftScale,
    text: `Traducido ${index}`,
  }));
  const corrected = alignExternalSubtitleCues(longReference, drifted);
  expect(corrected).not.toBeNull();
  expect(corrected!.changed).toBe(true);
  expect(corrected!.scale).toBeCloseTo(driftScale, 2);
  expect(corrected!.cues[0].start).toBeCloseTo(longReference[0].start, 0);
  expect(corrected!.cues[corrected!.cues.length - 1].start).toBeCloseTo(longReference[longReference.length - 1].start, 0);
  expect(corrected!.message).toContain('escala');
});
