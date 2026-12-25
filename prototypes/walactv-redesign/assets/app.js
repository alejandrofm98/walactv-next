/* WalacTV · rediseño · estado, navegación y barra del prototipo */
(function () {
  const U = window.WTV_UI, CORE = window.WTV_CORE, LIVE = window.WTV_LIVE, MISC = window.WTV_MISC;
  const { esc, ic, brand, avatar, norm } = U;
  const app = document.getElementById('app');
  const frame = document.getElementById('frame');

  const DIRS = [
    { id: 'a', label: 'A · Coral editorial' },
    { id: 'b', label: 'B · Señal cobalto' },
    { id: 'c', label: 'C · Cineclub' },
  ];
  const PALETTES = {
    a: [
      { id: 'coral', name: 'Coral', colors: ['#FF6F7D', '#7FE0B8'] },
      { id: 'menta', name: 'Menta', colors: ['#86E3BF', '#FF8E99'] },
    ],
    b: [
      { id: 'ambar', name: 'Mantequilla', colors: ['#4D7CFA', '#F6C453'] },
      { id: 'turquesa', name: 'Turquesa', colors: ['#4DB8E8', '#5ADAD0'] },
    ],
    c: [
      { id: 'lila', name: 'Lila', colors: ['#C9A6FF', '#8FE3C0'] },
      { id: 'cereza', name: 'Cereza', colors: ['#FF9FB2', '#A8D8BE'] },
    ],
  };
  const SCREENS = [
    ['home', 'Inicio'], ['live', 'En directo'], ['guide', 'Guía TV'], ['movies', 'Películas'], ['series', 'Series'],
    ['detail-series', 'Ficha · serie'], ['detail-movie', 'Ficha · película'], ['favorites', 'Mi lista'], ['settings', 'Ajustes'],
    ['login', 'Iniciar sesión'], ['connect', 'Conectar fuente'], ['player-vod', 'Reproductor · VOD'], ['player-live', 'Reproductor · directo'], ['system', 'Sistema visual'],
  ];
  const VIEWS = [['desktop', 'Escritorio'], ['tablet', 'Tablet'], ['mobile', 'Móvil 390'], ['small', 'Móvil 320']];

  const SYSTEM_INFO = {
    a: {
      dir: 'a', name: 'Coral editorial',
      tagline: 'Una revista de cine y televisión: grafito cálido, coral vivo, serif con carácter y calma entre bloques.',
      fontDisplay: 'Instrument Serif', fontDisplayShort: 'Instrument Serif', fontBody: 'Instrument Sans', fontBodyShort: 'Instrument Sans',
      shape: 'Radios 10–20 px · filetes de 1 px · sombras casi inexistentes',
      principles: [
        'Jerarquía editorial: un título serif manda y el resto acompaña sin competir.',
        'Menos cromo: separadores finos en lugar de tarjetas dentro de tarjetas.',
        'El coral solo señala lo accionable y lo que estás viendo; la menta, lo que está ocurriendo.',
      ],
      avoid: 'Píldoras de filtro por todas partes, bordes brillantes y mayúsculas espaciadas como decoración.',
      metrics: [['Radio tarjeta', '18 px'], ['Radio póster', '14 px'], ['Botón', '44 px · pill'], ['Rejilla', '6 columnas'], ['Márgenes', '44 px']],
      pal: {
        coral: { name: 'Coral', roles: [['Fondo', '#101013', '--bg'], ['Superficie', '#18181E', '--surface'], ['Texto', '#F6F1E9', '--text'], ['Coral', '#FF6F7D', '--brand'], ['Menta', '#7FE0B8', '--live'], ['Línea', 'rgba(246,241,233,.11)', '--line']] },
        menta: { name: 'Menta', roles: [['Fondo', '#0E1211', '--bg'], ['Superficie', '#161C1A', '--surface'], ['Texto', '#F1F4EC', '--text'], ['Menta', '#86E3BF', '--brand'], ['Coral', '#FF8E99', '--live'], ['Línea', 'rgba(241,244,236,.11)', '--line']] },
      },
    },
    b: {
      dir: 'b', name: 'Señal cobalto',
      tagline: 'Sala de control de emisión: azul tinta, cobalto eléctrico, mantequilla y Archivo con metadatos en DM Mono.',
      fontDisplay: 'Archivo', fontDisplayShort: 'Archivo', fontBody: 'DM Mono', fontBodyShort: 'DM Mono',
      shape: 'Radios 6–10 px · retícula visible · etiquetas mono en mayúsculas',
      principles: [
        'Todo se lee como una emisión: qué dan, a qué hora y qué viene después.',
        'La retícula y las líneas de tiempo ordenan el directo; la guía TV es ciudadana de primera.',
        'Cobalto para navegar; mantequilla para la señal y la acción principal.',
      ],
      avoid: 'Tarjetas SaaS con sombras difusas, serif decorativa y métricas sin contexto.',
      metrics: [['Radio panel', '8 px'], ['Radio póster', '10 px'], ['Botón', '44 px · 6 px'], ['Rejilla', 'auto-fill 168 px'], ['Márgenes', '36 px']],
      pal: {
        ambar: { name: 'Mantequilla', roles: [['Fondo', '#070B15', '--bg'], ['Panel', '#0D1628', '--surface'], ['Texto', '#EEF3FC', '--text'], ['Cobalto', '#4D7CFA', '--brand'], ['Mantequilla', '#F6C453', '--signal'], ['Línea', 'rgba(146,169,214,.18)', '--line']] },
        turquesa: { name: 'Turquesa', roles: [['Fondo', '#060D14', '--bg'], ['Panel', '#0B1820', '--surface'], ['Texto', '#EDF6F7', '--text'], ['Cielo', '#4DB8E8', '--brand'], ['Turquesa', '#5ADAD0', '--signal'], ['Línea', 'rgba(143,189,196,.18)', '--line']] },
      },
    },
    c: {
      dir: 'c', name: 'Cineclub Terciopelo',
      tagline: 'Cine de barrio de noche: ciruela profundo, lila suave, menta y Fraunces; un dock flotante y tarjetas de gran radio.',
      fontDisplay: 'Fraunces', fontDisplayShort: 'Fraunces', fontBody: 'Manrope', fontBodyShort: 'Manrope',
      shape: 'Radios 18–32 px · píldoras · bordes translúcidos',
      principles: [
        'Cada sesión se parece a una función de cineclub, no a un panel de administración.',
        'Formas suaves y aire: los pósters y las imágenes llevan el peso visual.',
        'El lila marca la acción; la menta solo señala lo que está pasando ahora.',
      ],
      avoid: 'Cajas duras, densidad de tabla y grises fríos de sala de servidores.',
      metrics: [['Radio tarjeta', '26 px'], ['Radio póster', '18 px'], ['Botón', '46 px · pill'], ['Rejilla', 'auto-fill 160 px'], ['Márgenes', '40 px']],
      pal: {
        lila: { name: 'Lila', roles: [['Fondo', '#130D19', '--bg'], ['Superficie', '#1D1427', '--surface'], ['Texto', '#F8F1E7', '--text'], ['Lila', '#C9A6FF', '--brand'], ['Menta', '#8FE3C0', '--live'], ['Línea', 'rgba(248,241,231,.11)', '--line']] },
        cereza: { name: 'Cereza', roles: [['Fondo', '#160D15', '--bg'], ['Superficie', '#231320', '--surface'], ['Texto', '#FAF1E8', '--text'], ['Cereza', '#FF9FB2', '--brand'], ['Salvia', '#A8D8BE', '--live'], ['Línea', 'rgba(250,241,232,.11)', '--line']] },
      },
    },
  };

  const state = {
    dir: 'a', pal: 'coral', screen: 'home', view: 'desktop',
    detailId: null, playerItem: 'severance', liveChannel: 'n24',
    liveFilter: 'Todos', genreMovie: 'Todas', genreSeries: 'Todas', sortMovie: 0, sortSeries: 0,
    settingsNav: 'grid', progressSource: 'trakt',
  };

  /* ---------- navegación ---------- */
  const NAV = [
    { id: 'home', label: 'Inicio', icon: 'home' },
    { id: 'live', label: 'En directo', icon: 'live', short: 'Directo' },
    { id: 'movies', label: 'Películas', icon: 'movie' },
    { id: 'series', label: 'Series', icon: 'series' },
    { id: 'favorites', label: 'Mi lista', icon: 'heart' },
    { id: 'settings', label: 'Ajustes', icon: 'settings' },
  ];
  const activeNav = () => {
    const s = state.screen;
    if (s === 'guide' || s === 'live') return 'live';
    if (s === 'detail-series') return 'series';
    if (s === 'detail-movie') return 'movies';
    if (s === 'system') return '';
    return s;
  };
  function navLink(item, nav, cls) {
    const on = nav === item.id;
    return `<a class="${cls} press${on ? ' is-active' : ''}" href="#${item.id}" data-nav="${item.id}"${on ? ' aria-current="page"' : ''}>${ic(item.icon)}<span>${item.short || item.label}</span>${item.id === 'live' && cls.includes('rail') ? '<i class="live-dot nav-live"></i>' : ''}</a>`;
  }

  function mobileChrome(nav) {
    const items = NAV.slice(0, 5).map((i) => navLink(i, nav, 'm-nav-link')).join('');
    return `<header class="m-top">
        <a class="brand" href="#inicio" data-nav="home" aria-label="WalacTV, ir a Inicio">${brand()}</a>
        <div class="m-top-tools">
          <button class="m-icon press" type="button" data-action="search" aria-label="Buscar">${ic('search')}</button>
          <button class="m-icon press" type="button" data-nav="settings" aria-label="Ajustes">${ic('settings')}</button>
          <button class="m-avatar press" type="button" data-nav="settings" aria-label="Cuenta de Alex">${avatar()}</button>
        </div>
      </header>
      <nav class="m-nav" aria-label="Navegación principal">${items}</nav>`;
  }

  function shellA(nav, content) {
    const main = NAV.filter((i) => i.id !== 'settings').map((i) => navLink(i, nav, 'rail-link')).join('');
    const foot = `<div class="rail-foot">
        <div class="rail-source"><span class="live-dot"></span><div><strong>Fuente conectada</strong><span>Lista privada</span></div></div>
        <div class="rail-user"><span class="avatar" aria-hidden="true">AL</span><div><strong>Alex</strong><span>Cuenta local</span></div><button class="rail-logout tap press" type="button" data-nav="login" aria-label="Cerrar sesión">${ic('logout')}</button></div>
      </div>`;
    return `<div class="shell shell-a">
      <aside class="rail">
        <a class="brand rail-brand" href="#inicio" data-nav="home" aria-label="WalacTV, ir a Inicio">${brand()}</a>
        <button class="rail-search press" type="button" data-action="search">${ic('search')}<span>Buscar</span><kbd>Ctrl K</kbd></button>
        <nav class="rail-nav" aria-label="Navegación principal">${main}<span class="rail-rule" aria-hidden="true"></span>${navLink(NAV[5], nav, 'rail-link')}</nav>
        ${foot}
      </aside>
      ${mobileChrome(nav)}
      <div class="screen">${content}</div>
    </div>`;
  }

  function shellB(nav, content) {
    const main = NAV.slice(0, 5).map((i) => navLink(i, nav, 'mast-link')).join('');
    return `<div class="shell shell-b">
      <header class="mast">
        <a class="brand mast-brand" href="#inicio" data-nav="home" aria-label="WalacTV, ir a Inicio">${brand()}</a>
        <nav class="mast-nav" aria-label="Navegación principal">${main}</nav>
        <div class="mast-tools">
          <button class="mast-search press" type="button" data-action="search">${ic('search')}<span>Buscar</span><kbd>Ctrl K</kbd></button>
          <span class="mast-source" title="Fuente conectada"><span class="live-dot"></span>Fuente OK</span>
          <button class="mast-icon tap press" type="button" data-nav="settings" aria-label="Ajustes">${ic('settings')}</button>
          <button class="mast-avatar press" type="button" data-nav="settings" aria-label="Cuenta de Alex">AL</button>
        </div>
      </header>
      ${mobileChrome(nav)}
      <div class="screen">${content}</div>
    </div>`;
  }

  function shellC(nav, content) {
    const main = NAV.map((i) => navLink(i, nav, 'dock-link')).join('');
    return `<div class="shell shell-c">
      <aside class="dock">
        <a class="brand dock-brand" href="#inicio" data-nav="home" aria-label="WalacTV, ir a Inicio">${brand()}</a>
        <nav class="dock-nav" aria-label="Navegación principal">${main}</nav>
        <div class="dock-foot">
          <div class="rail-source"><span class="live-dot"></span><div><strong>Fuente conectada</strong><span>Lista privada</span></div></div>
          <div class="dock-user"><span class="avatar" aria-hidden="true">AL</span><div><strong>Alex</strong><span>Cuenta local</span></div><button class="dock-logout tap press" type="button" data-nav="login" aria-label="Cerrar sesión">${ic('logout')}</button></div>
        </div>
      </aside>
      ${mobileChrome(nav)}
      <div class="screen">${content}</div>
    </div>`;
  }

  function wrapShell(dir, nav, content) {
    if (dir === 'a') return shellA(nav, content);
    if (dir === 'b') return shellB(nav, content);
    return shellC(nav, content);
  }

  /* ---------- render ---------- */
  function currentContent() {
    const d = state.dir, s = state.screen;
    if (s === 'home') return { nav: 'home', html: { a: CORE.homeA, b: CORE.homeB, c: CORE.homeC }[d]() };
    if (s === 'live') return { nav: 'live', html: LIVE.liveScreen(d, 'live', { liveFilter: state.liveFilter }) };
    if (s === 'guide') return { nav: 'live', html: LIVE.liveScreen(d, 'guide', {}) };
    if (s === 'movies') return { nav: 'movies', html: CORE.catalogScreen(d, 'movie', { genre: state.genreMovie, sort: state.sortMovie }) };
    if (s === 'series') return { nav: 'series', html: CORE.catalogScreen(d, 'series', { genre: state.genreSeries, sort: state.sortSeries }) };
    if (s === 'detail-series') {
      const item = window.WTV_DATA.series.some((x) => x.id === state.detailId) ? state.detailId : 'severance';
      return { nav: 'series', html: CORE.detailScreen(d, 'series', item) };
    }
    if (s === 'detail-movie') {
      const item = window.WTV_DATA.movies.some((x) => x.id === state.detailId) ? state.detailId : 'interstellar';
      return { nav: 'movies', html: CORE.detailScreen(d, 'movie', item) };
    }
    if (s === 'favorites') return { nav: 'favorites', html: CORE.favoritesScreen(d) };
    if (s === 'settings') return { nav: 'settings', html: MISC.settingsScreen(d, { settingsNav: state.settingsNav, progressSource: state.progressSource }) };
    if (s === 'system') {
      const info = Object.assign({}, SYSTEM_INFO[d], { palName: PALETTES[d].find((p) => p.id === state.pal).name, roles: SYSTEM_INFO[d].pal[state.pal].roles });
      return { nav: '', html: MISC.systemScreen(info) };
    }
    if (s === 'login') return { raw: { a: MISC.loginA(), b: MISC.loginB(), c: MISC.loginC() }[d] };
    if (s === 'connect') return { raw: MISC.connectScreen(d) };
    if (s === 'player-vod') return { raw: LIVE.playerVod(d, state.playerItem || 'severance') };
    if (s === 'player-live') return { raw: LIVE.playerLive(d, state.liveChannel || 'n24') };
    return { nav: 'home', html: CORE.homeA() };
  }

  function render(keepScroll) {
    const prevScroll = keepScroll ? (app.querySelector('.screen')?.scrollTop || 0) : 0;
    app.dataset.dir = state.dir;
    app.dataset.pal = state.pal;
    const out = currentContent();
    app.innerHTML = out.raw != null ? out.raw : wrapShell(state.dir, out.nav, out.html);
    if (keepScroll) {
      const sc = app.querySelector('.screen');
      if (sc) sc.scrollTop = prevScroll;
    } else {
      const sc = app.querySelector('.screen');
      if (sc) sc.scrollTop = 0;
    }
    buildToolbar();
    syncURL();
    closeSearch();
  }

  function go(screen) {
    state.screen = screen;
    render(false);
  }
  function goDetail(id, kind) {
    state.detailId = id;
    state.screen = kind === 'series' ? 'detail-series' : 'detail-movie';
    render(false);
  }

  /* ---------- barra del prototipo ---------- */
  const dirSeg = document.getElementById('dirSeg');
  const palSeg = document.getElementById('palSeg');
  const screenSel = document.getElementById('screenSel');
  const viewSeg = document.getElementById('viewSeg');
  const fullBtn = document.getElementById('fullBtn');

  function swatchBg(p) { return `linear-gradient(135deg, ${p.colors[0]} 50%, ${p.colors[1]} 50%)`; }
  function buildToolbar() {
    dirSeg.innerHTML = DIRS.map((d) => `<button type="button" data-dir="${d.id}" aria-pressed="${state.dir === d.id}">${d.label}</button>`).join('');
    palSeg.innerHTML = PALETTES[state.dir].map((p) => `<button type="button" data-pal="${p.id}" aria-pressed="${state.pal === p.id}"><span class="swatch" style="background:${swatchBg(p)}"></span>${p.name}</button>`).join('');
    screenSel.innerHTML = SCREENS.map(([id, label]) => `<option value="${id}"${state.screen === id ? ' selected' : ''}>${label}</option>`).join('');
    viewSeg.innerHTML = VIEWS.map(([id, label]) => `<button type="button" data-view="${id}" aria-pressed="${state.view === id}">${label}</button>`).join('');
    frame.dataset.view = state.view;
  }
  function syncURL() {
    const p = new URLSearchParams();
    p.set('dir', state.dir); p.set('pal', state.pal); p.set('screen', state.screen); p.set('view', state.view);
    if (state.screen.startsWith('detail') && state.detailId) p.set('id', state.detailId);
    history.replaceState(null, '', '?' + p.toString());
  }

  dirSeg.addEventListener('click', (e) => {
    const b = e.target.closest('button[data-dir]'); if (!b) return;
    const d = b.dataset.dir; if (d === state.dir) return;
    state.dir = d; state.pal = PALETTES[d][0].id;
    render(false);
  });
  palSeg.addEventListener('click', (e) => {
    const b = e.target.closest('button[data-pal]'); if (!b || b.dataset.pal === state.pal) return;
    state.pal = b.dataset.pal; render(true);
  });
  screenSel.addEventListener('change', () => {
    const s = screenSel.value;
    state.screen = s;
    if (s === 'detail-series' || s === 'detail-movie') state.detailId = null;
    if (s === 'player-vod') state.playerItem = 'severance';
    if (s === 'player-live') state.liveChannel = 'n24';
    render(false);
  });
  viewSeg.addEventListener('click', (e) => {
    const b = e.target.closest('button[data-view]'); if (!b) return;
    state.view = b.dataset.view; frame.dataset.view = state.view;
    viewSeg.querySelectorAll('button').forEach((x) => x.setAttribute('aria-pressed', String(x.dataset.view === state.view)));
    syncURL();
  });
  fullBtn.addEventListener('click', () => {
    const on = document.body.classList.toggle('is-full');
    fullBtn.textContent = on ? 'Salir de pantalla completa' : 'Pantalla completa';
  });

  /* ---------- buscador ---------- */
  function bindSearch(overlay) {
    const input = overlay.querySelector('[data-search-input]');
    const results = overlay.querySelector('[data-search-results]');
    const suggest = overlay.querySelector('[data-search-suggest]');
    const update = () => {
      const q = input.value;
      results.innerHTML = U.searchResultsHTML(q);
      if (suggest) suggest.hidden = q.trim().length > 0;
    };
    input.addEventListener('input', update);
    input.addEventListener('keydown', (e) => { if (e.key === 'Enter') e.preventDefault(); });
    overlay.addEventListener('click', (e) => {
      const chip = e.target.closest('[data-search-chip]');
      if (chip) { input.value = chip.dataset.searchChip; update(); input.focus(); }
    });
    setTimeout(() => input.focus({ preventScroll: true }), 30);
  }
  function openSearch() {
    closeSearch();
    const overlay = document.createElement('div');
    overlay.innerHTML = U.searchOverlay('');
    const node = overlay.firstElementChild;
    app.appendChild(node);
    bindSearch(node);
  }
  function closeSearch() {
    app.querySelectorAll('[data-search-overlay]').forEach((n) => n.remove());
  }

  /* ---------- avisos ---------- */
  let toastTimer = null;
  function showToast(msg) {
    let t = app.querySelector('.toast');
    if (!t) { t = document.createElement('div'); t.className = 'toast'; t.setAttribute('role', 'status'); app.appendChild(t); }
    t.textContent = msg;
    t.classList.add('is-on');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { t.classList.remove('is-on'); }, 2400);
  }

  /* ---------- interacciones dentro de la app ---------- */
  app.addEventListener('click', (e) => {
    const season = e.target.closest('.season-tab');
    if (season && app.contains(season)) {
      season.closest('.season-tabs').querySelectorAll('.season-tab').forEach((b) => {
        const on = b === season; b.classList.toggle('is-active', on); b.setAttribute('aria-pressed', String(on));
      });
      return;
    }
    const ctab = e.target.closest('.connect-tabs button');
    if (ctab && app.contains(ctab)) {
      ctab.closest('.connect-tabs').querySelectorAll('button').forEach((b) => {
        const on = b === ctab; b.classList.toggle('is-active', on); b.setAttribute('aria-pressed', String(on));
      });
      return;
    }
    const chip = e.target.closest('[data-search-chip]');
    if (chip) return; // lo gestiona bindSearch

    const el = e.target.closest('[data-nav],[data-action]');
    if (!el || !app.contains(el)) return;
    if (el.tagName === 'A') e.preventDefault();

    const nav = el.dataset.nav;
    if (nav) {
      if (nav === 'guide') { state.screen = 'guide'; render(false); return; }
      state.screen = nav;
      if (nav === 'login') { /* estado del formulario se reinicia */ }
      render(false);
      return;
    }
    const action = el.dataset.action || '';
    const [kind, ...rest] = action.split(':');
    const arg = rest.join(':');

    if (kind === 'search') { openSearch(); return; }
    if (kind === 'search-close') { closeSearch(); return; }
    if (kind === 'detail') {
      const parts = arg.split(':');
      goDetail(parts[0], parts[1] || 'movie');
      return;
    }
    if (kind === 'back') {
      state.detailId = null;
      state.screen = state.screen === 'detail-series' ? 'series' : 'movies';
      render(false);
      return;
    }
    if (kind === 'player-vod') { state.playerItem = arg; state.screen = 'player-vod'; render(false); return; }
    if (kind === 'player-live') { state.liveChannel = arg; state.screen = 'player-live'; render(false); return; }
    if (kind === 'back-live') { state.screen = 'live'; render(false); return; }
    if (kind === 'filter') {
      if (state.screen === 'movies') state.genreMovie = arg; else if (state.screen === 'series') state.genreSeries = arg;
      render(true);
      return;
    }
    if (kind === 'sort-cycle') {
      if (state.screen === 'movies') state.sortMovie = (state.sortMovie + 1) % 3; else state.sortSeries = (state.sortSeries + 1) % 3;
      render(true);
      return;
    }
    if (kind === 'live-view') { state.screen = arg === 'guide' ? 'guide' : 'live'; render(false); return; }
    if (kind === 'live-filter') { state.liveFilter = arg; state.screen = 'live'; render(true); return; }
    if (kind === 'setting-nav') { state.settingsNav = arg; render(true); return; }
    if (kind === 'progress-source') { state.progressSource = arg; render(true); return; }
    if (kind === 'toast') { showToast(arg); return; }
    if (kind === 'toggle-heart') {
      const on = el.classList.toggle('is-on');
      el.setAttribute('aria-pressed', String(on));
      const use = el.querySelector('use');
      if (use) use.setAttribute('href', on ? '#heart-fill' : '#heart');
      return;
    }
    if (kind === 'toggle-pw') {
      const wrap = el.closest('.pw-wrap');
      const input = wrap && wrap.querySelector('input');
      if (!input) return;
      const show = input.type === 'password';
      input.type = show ? 'text' : 'password';
      el.setAttribute('aria-pressed', String(show));
      el.setAttribute('aria-label', show ? 'Ocultar contraseña' : 'Mostrar contraseña');
      const use = el.querySelector('use'); if (use) use.setAttribute('href', show ? '#eye-off' : '#eye');
      return;
    }
    if (kind === 'player-toggle') {
      const screen = el.closest('.player-screen');
      const playing = screen.classList.toggle('is-playing');
      screen.querySelectorAll('[data-player-big] use, [data-player-main] use').forEach((use) => use.setAttribute('href', playing ? '#pause' : '#play'));
      screen.querySelectorAll('[data-player-big]').forEach((b) => b.setAttribute('aria-label', playing ? 'Pausar' : 'Reproducir'));
      return;
    }
  });

  app.addEventListener('submit', (e) => {
    const form = e.target.closest('form[data-form]');
    if (!form) return;
    e.preventDefault();
    const type = form.dataset.form;
    if (type === 'login') { go('home'); showToast('Sesión iniciada · Bienvenido, Alex'); }
    if (type === 'connect') { go('home'); showToast('Fuente guardada y analizada · Biblioteca lista'); }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') { closeSearch(); return; }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      if (app.querySelector('[data-search-overlay]')) closeSearch(); else openSearch();
    }
  });

  /* ---------- arranque ---------- */
  (function init() {
    const q = new URLSearchParams(location.search);
    const d = q.get('dir'); if (PALETTES[d]) state.dir = d;
    const p = q.get('pal'); const p0 = PALETTES[state.dir].find((x) => x.id === p);
    state.pal = p0 ? p0.id : PALETTES[state.dir][0].id;
    const s = q.get('screen'); if (SCREENS.some(([id]) => id === s)) state.screen = s;
    const v = q.get('view'); if (VIEWS.some(([id]) => id === v)) state.view = v;
    const id = q.get('id'); if (id) state.detailId = id;
    if (state.screen === 'player-vod') state.playerItem = 'severance';
    if (state.screen === 'player-live') state.liveChannel = 'n24';
    render(false);
  })();

  window.WTV_DEBUG = { state, go, render };
})();
