import { test, expect, type Page } from '@playwright/test';
import { resolve, sep } from 'node:path';
import type { CatalogItem, Source } from '../src/app/models';

const root = resolve('dist/walactv-web/browser');
const source: Source = { id: 'a', label: 'Demo', accountKey: 'demo', kind: 'xtream', maxConnections: 4, expiresAt: '' };

function catalogItems(kind: 'live' | 'movie' | 'series', total = 45): CatalogItem[] {
  const prefix = kind === 'live' ? 'Canal' : kind === 'movie' ? 'Película' : 'Serie';
  return Array.from({ length: total }, (_, index) => ({
    id: String(index + 1), title: `${prefix} ${index + 1}`, kind, categoryId: '1', categoryName: 'Drama',
    language: 'es', contentKey: `${kind}:${index + 1}`,
  }));
}

async function mockApp(page: Page, handlers: { onItems?: (url: URL) => CatalogItem[] | number | null; onDiscovery?: (url: URL) => unknown } = {}) {
  const errors: string[] = [];
  const requests: string[] = [];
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
    requests.push(url.pathname + url.search);
    if (path === '/api/v1/sources/a/items') {
      const custom = handlers.onItems?.(url);
      if (typeof custom === 'number') return route.fulfill({ status: custom, json: {} });
      if (custom) {
        const pageNumber = Number(url.searchParams.get('page') || '1');
        const total = custom.length;
        const pageItems = custom.slice((pageNumber - 1) * 40, pageNumber * 40);
        return route.fulfill({ json: { items: pageItems, total, page: pageNumber, pageSize: 40 } });
      }
    }
    if (path.endsWith('/discovery')) {
      const custom = handlers.onDiscovery?.(url);
      if (custom) return route.fulfill({ json: custom });
    }
    if (path.startsWith('/api/v1/sources/a/items/')) {
      const parts = path.split('/');
      const kind = parts[6];
      const id = parts[7];
      if (kind && id && ['live', 'movie', 'series'].includes(kind)) {
        const items = catalogItems(kind as 'live' | 'movie' | 'series', Math.max(65, Number(id) || 0));
        const item = items.find(candidate => candidate.id === id) || items[0];
        if (parts[8] === 'versions') return route.fulfill({ json: { items: [item], nextCursor: '', hasMore: false, partial: false, status: 'ready' } });
        if (parts[8] === 'metadata') return route.fulfill({ json: { status: 'unavailable' } });
        return route.fulfill({ json: item });
      }
    }
    if (path.endsWith('/live/guides')) return route.fulfill({ json: { guides: {} } });
    if (path.endsWith('/guide')) return route.fulfill({ json: { status: 'empty' } });
    if (path.endsWith('/episodes')) return route.fulfill({ json: { episodes: [] } });
    if (path.endsWith('/favorites')) {
      return route.fulfill({ json: { favorites: catalogItems('live', 65).map(item => ({
        id: item.id, contentKey: item.contentKey!, title: item.title, kind: 'live', sourceId: source.id, itemId: item.id,
      })) } });
    }
    return route.fulfill({ json: {
      user: { id: '1', username: 'Demo', role: 'user' }, csrfToken: crypto.randomUUID(), sources: [source], contractVersion: 1,
      capabilities: ['sports-events', 'live-playback-diagnostics', 'admin-users', 'cinemeta-discovery', 'library-item-state',
        'live-channel-navigation', 'live-guide-batch', 'm3u-playlist-sources', 'per-user-xtream-provider', 'series-follows', 'unified-vod-catalog'],
      status: 'ready', counts: { movie: 45, series: 45, live: 45 }, categories: [{ id: '1', name: 'Drama' }],
      languages: [{ id: 'es', code: 'es-ES', name: 'Español', catalogLanguage: 'es' }], language: 'es-ES',
      items: [], total: 0, page: 1, pageSize: 40, progress: [], progressSource: 'local',
      guides: {}, rows: [], favorites: [], lists: [], sessions: [], follows: [], notifications: [],
      reminders: [], days: [], feedback: [], users: [], episodes: [], history: [], nextCursor: '', hasMore: false,
      partial: false, coverage: 'imdb-only',
    } });
  });
  return { errors, requests };
}

test('scroll infinito acumula páginas en Directo, Películas y Series sin controles de página', async ({ page }) => {
  const { errors, requests } = await mockApp(page, { onItems: url => catalogItems(url.searchParams.get('type') as 'live' | 'movie' | 'series') });
  for (const [path, kind] of [['/directo', 'live'], ['/peliculas', 'movie'], ['/series', 'series']] as const) {
    requests.length = 0;
    await page.goto(path);
    const cards = page.locator('.media-card, .channel-card');
    await expect(cards).toHaveCount(40);
    await expect(page.locator('.pagination')).toHaveCount(0);
    await expect(page.getByText(`${kind === 'live' ? 'Canal' : kind === 'movie' ? 'Película' : 'Serie'} 45`, { exact: true })).toHaveCount(0);
    expect(requests.filter(request => request.includes('/sources/a/items?') && request.includes('page=2'))).toHaveLength(0);
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    await expect(cards).toHaveCount(45);
    await expect(page.getByText(`${kind === 'live' ? 'Canal' : kind === 'movie' ? 'Película' : 'Serie'} 45`, { exact: true }).first()).toBeVisible();
    await expect(page.getByText(`${kind === 'live' ? 'Canal' : kind === 'movie' ? 'Película' : 'Serie'} 1`, { exact: true }).first()).toBeVisible();
    expect(requests.filter(request => request.includes('page=2')).length).toBeGreaterThanOrEqual(1);
  }
  expect(errors).toEqual([]);
});

test('scroll infinito en Descubrir continúa con el cursor y conserva lo ya cargado', async ({ page }) => {
  const movies = catalogItems('movie', 45).map((item, index) => ({ ...item, externalId: `tt${index + 1}`, genres: ['Drama'] }));
  const { errors, requests } = await mockApp(page, {
    onDiscovery: url => url.searchParams.get('cursor') === 'next-page'
      ? { items: movies.slice(40), cursor: 'next-page', nextCursor: '', hasMore: false, partial: false, status: 'ready', coverage: 'imdb-only' }
      : { items: movies.slice(0, 40), cursor: 'first-page', nextCursor: 'next-page', hasMore: true, partial: false, status: 'ready', coverage: 'imdb-only' },
  });
  await page.goto('/peliculas?idioma=todos&modo=descubrimiento');
  const cards = page.locator('.media-card');
  await expect(cards).toHaveCount(40);
  await expect(page.locator('.pagination')).toHaveCount(0);
  expect(requests.some(request => request.includes('/discovery?') && request.includes('cursor=next-page'))).toBe(false);
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect(cards).toHaveCount(45);
  await expect(page.getByText('Película 45', { exact: true }).first()).toBeVisible();
  expect(requests.some(request => request.includes('/discovery?') && request.includes('cursor=next-page'))).toBe(true);
  expect(errors).toEqual([]);
});

test('un enlace con pagina recupera la profundidad indicada en scroll infinito', async ({ page }) => {
  const { errors, requests } = await mockApp(page, { onItems: url => catalogItems(url.searchParams.get('type') as 'movie') });
  await page.goto('/peliculas?idioma=todos&pagina=2');
  const cards = page.locator('.media-card');
  await expect(cards).toHaveCount(45);
  expect(requests.some(request => request.includes('/sources/a/items?') && request.includes('page=1'))).toBe(true);
  expect(requests.some(request => request.includes('/sources/a/items?') && request.includes('page=2'))).toBe(true);
  await expect(page).toHaveURL(/pagina=2/);
  expect(errors).toEqual([]);
});

test('Directo en favoritos también carga más canales al hacer scroll', async ({ page }) => {
  const { errors } = await mockApp(page, { onItems: url => catalogItems(url.searchParams.get('type') as 'live') });
  await page.goto('/directo?idioma=es&vista=favorites');
  const cards = page.locator('.channel-card');
  await expect.poll(() => cards.count()).toBeGreaterThanOrEqual(20);
  expect(await cards.count()).toBeLessThan(65);
  await expect(page.locator('.pagination')).toHaveCount(0);
  for (let attempt = 0; attempt < 5 && await cards.count() < 65; attempt++) {
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
    await page.waitForTimeout(250);
  }
  await expect(cards).toHaveCount(65);
  await expect(page.getByText('Canal 65', { exact: true }).first()).toBeVisible();
  expect(errors).toEqual([]);
});

test('un fallo al cargar más mantiene las tarjetas y permite reintentar', async ({ page }) => {
  let failures = 1;
  const { errors } = await mockApp(page, {
    onItems: url => {
      if (url.searchParams.get('type') !== 'movie') return null;
      if (url.searchParams.get('page') === '2' && failures > 0) {
        failures--;
        return 503;
      }
      return catalogItems('movie', 45);
    },
  });
  await page.goto('/peliculas');
  const cards = page.locator('.media-card');
  await expect(cards).toHaveCount(40);
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect(cards).toHaveCount(40);
  await expect(page.locator('.catalog-infinite-error')).toBeVisible();
  await page.getByRole('button', { name: 'Reintentar' }).click();
  await expect(cards).toHaveCount(45);
  await expect(page.locator('.catalog-infinite-error')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('al volver de una ficha se conservan las páginas ya cargadas sin repetir la consulta', async ({ page }) => {
  const { errors, requests } = await mockApp(page, { onItems: url => catalogItems(url.searchParams.get('type') as 'movie') });
  await page.goto('/peliculas');
  const cards = page.locator('.media-card');
  await expect(cards).toHaveCount(40);
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect(cards).toHaveCount(45);
  const itemRequestsBeforeDetail = requests.filter(request => request.includes('/sources/a/items?')).length;
  await page.locator('a[href*="/peliculas/"]').first().click();
  await expect(page.locator('.detail-page')).toBeVisible();
  await page.locator('.detail-back').click();
  await expect(page.locator('.detail-page')).toHaveCount(0);
  await expect(cards).toHaveCount(45);
  await expect(page.getByText('Película 45', { exact: true }).first()).toBeVisible();
  expect(requests.filter(request => request.includes('/sources/a/items?')).length).toBe(itemRequestsBeforeDetail);
  expect(errors).toEqual([]);
});
