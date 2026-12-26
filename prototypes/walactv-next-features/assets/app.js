/* WalacTV · Próximas funciones · prototipo interactivo.
   Renderiza pantallas nuevas/modificadas sobre la dirección Coral editorial.
   Todos los datos son de ejemplo (assets/data.js + assets/feature-data.js). */
(function () {
  const D = window.WTV_DATA, F = window.WTV_FEATURES, A = window.WTV_ART, U = window.WTV_UI;
  const { esc, ic, norm, brand, avatar, logoPlate, livePill, bar } = U;
  const app = document.getElementById('app');
  const frame = document.getElementById('frame');

  const clone = (o) => JSON.parse(JSON.stringify(o));
  const find = (id) => {
    const m = D.movies.find((x) => x.id === id);
    if (m) return { item: m, kind: 'movie', isSeries: false };
    const s = D.series.find((x) => x.id === id);
    if (s) return { item: s, kind: 'series', isSeries: true };
    return null;
  };
  const itemById = (id) => { const f = find(id); return f ? f.item : null; };

  const S = {
    screen: 'inicio',
    view: 'desktop',
    openMenuId: null,
    editRows: clone(F.homeRows),
    favFilter: 'all', favSort: 'added', favQuery: '',
    histFilter: 'all', histQuery: '', histRemoved: [],
    favRemoved: [], favAdded: [],
    lists: clone(F.lists), activeList: 'sabado-terror',
    notifications: clone(F.notifications), notifFilter: 'all',
    events: clone(F.events), eventDay: 'Todos',
    downloads: clone(F.downloads),
    feedback: {},
    reminders: {},
    moodId: 'familia', moodDuration: 'cualquiera',
    modal: null, trailerPlaying: false,
    skipPromptHidden: false, playing: true,
    detailSeries: 'severance', detailMovie: 'interstellar',
    playerItem: 'severance',
    audioTrack: 'es', subTrack: 'es-forced',
    prefs: {
      audioLang: 'es', subLang: 'es', forced: true, onlyPreferred: false,
      subSize: 'M', subColor: 'white', subBg: 'dark', subBold: false, subOutline: true, subPos: 'abajo',
      speed: '1×', rememberTracks: true,
      autoSkipIntro: true, autoSkipRecap: true,
      autoplayNext: true, nextWhen: 'credits', stillWatching: true, stillEvery: '3', blurUnwatched: true,
      notifyEpisodes: true, notifyReleases: true, notifyEvents: true,
      pushEnabled: false, quietHours: false,
      installed: false,
    },
  };
  F.events.forEach((ev) => { S.reminders['event:' + ev.id] = !!ev.reminded; });
  F.notifications.forEach(() => {});

  /* ---------- utilidades de estilo y datos ---------- */
  const SUB_COLORS = { white: '#F6F1E9', menta: '#7FE0B8', amber: '#F4D58D' };
  const SUB_BGS = { dark: 'rgba(8, 8, 12, 0.72)', soft: 'rgba(8, 8, 12, 0.38)', none: 'transparent' };
  const SUB_SIZES = { S: 'clamp(14px, 1.8cqw, 17px)', M: 'clamp(18px, 2.2cqw, 23px)', L: 'clamp(23px, 2.8cqw, 30px)' };
  const SUB_SIZES_PREVIEW = { S: '14px', M: '17px', L: '21px' };
  const SPEEDS = ['0,75×', '1×', '1,25×', '1,5×'];
  function subStyle(preview) {
    const p = S.prefs;
    const size = preview ? SUB_SIZES_PREVIEW[p.subSize] : SUB_SIZES[p.subSize];
    return `--sub-size:${size};--sub-color:${SUB_COLORS[p.subColor]};--sub-bg:${SUB_BGS[p.subBg]};--sub-weight:${p.subBold ? 750 : 600};--sub-stroke:${p.subOutline ? '0 1px 2px rgba(0,0,0,.95), 0 0 8px rgba(0,0,0,.6)' : 'none'};`;
  }
  function subPosClass() { return S.prefs.subPos === 'centro' ? 'is-centro' : S.prefs.subPos === 'arriba' ? 'is-arriba' : ''; }
  function unreadCount() { return S.notifications.filter((n) => n.unread).length; }
  function isFavorite(id) { return D.favorites.items.includes(id) ? !S.favRemoved.includes(id) : S.favAdded.includes(id); }
  function fbOf(id) { return S.feedback[id] || {}; }
  function historyStatus(id) {
    const h = F.history.find((x) => x.id === id);
    if (!h) return { key: 'unwatched', label: 'Sin empezar', progress: 0 };
    return h.status === 'watched'
      ? { key: 'watched', label: 'Visto', progress: 100 }
      : { key: 'inprogress', label: 'En curso', progress: h.progress };
  }
  function noticeIcon(type) { return type === 'episode' ? 'series' : type === 'event' ? 'calendar' : 'star'; }
  function itemFromHistory(entry) { return itemById(entry.id); }
  function screenForDetail(kind, id) {
    if (kind === 'series') { S.detailSeries = id; return 'detalle-serie'; }
    S.detailMovie = id; return 'detalle-pelicula';
  }
  function go(screen) {
    S.screen = screen;
    S.modal = null;
    S.trailerPlaying = false;
    S.openMenuId = null;
    render(false);
  }
  function handleOpenScreen(target) {
    if (target === 'inicio-editar') { S.screen = 'inicio-editar'; render(false); return; }
    if (target === 'antojo') { S.screen = 'antojo'; render(false); return; }
    if (target.startsWith('ajustes-')) { S.screen = target; render(false); return; }
    if (target === 'inicio') { S.screen = 'inicio'; render(false); return; }
    if (target === 'biblioteca' || target === 'historial' || target === 'listas' || target === 'avisos' || target === 'eventos' || target === 'descargas' || target === 'lista-detalle') { S.screen = target; S.modal = null; render(false); return; }
    S.screen = target; render(false);
  }

  const SCREEN_ITEMS = [
    ['inicio', 'Inicio · personalizada'],
    ['inicio-menu', 'Inicio · menú de tarjeta'],
    ['inicio-editar', 'Inicio · personalizar'],
    ['antojo', 'Inicio · ¿Qué te apetece?'],
    ['biblioteca', 'Mi lista · filtros'],
    ['historial', 'Historial'],
    ['listas', 'Listas · todas'],
    ['lista-detalle', 'Lista · detalle'],
    ['detalle-serie', 'Ficha · serie'],
    ['detalle-pelicula', 'Ficha · película'],
    ['reproductor', 'Reproductor · VOD'],
    ['reproductor-siguiente', 'Reproductor · siguiente'],
    ['reproductor-sigues', 'Reproductor · ¿Sigues viendo?'],
    ['ajustes-reproduccion', 'Ajustes · Reproducción'],
    ['ajustes-maraton', 'Ajustes · Maratón'],
    ['ajustes-avisos', 'Ajustes · Avisos'],
    ['ajustes-app', 'Ajustes · Aplicación'],
    ['ajustes-cuenta', 'Ajustes · Cuenta y fuente'],
    ['avisos', 'Avisos · centro'],
    ['eventos', 'Eventos · recordatorios'],
    ['descargas', 'Descargas offline'],
  ];
  const VIEWS = [['desktop', 'Escritorio'], ['tablet', 'Tablet'], ['mobile', 'Móvil 390'], ['small', 'Móvil 320']];

  /* ---------- tarjetas ---------- */
  function simpleCard(item) {
    const isSeries = !!item.episodes;
    const kind = isSeries ? 'series' : 'movie';
    const meta = `${item.year} · ${esc(item.genre)}`;
    return `<a class="poster-card press" href="#ficha" data-action="detail:${kind}:${esc(item.id)}" aria-label="${esc(item.title)} — ver ficha">
      <span class="poster-frame">${A.posterArt(item)}${item.versions > 1 ? `<span class="poster-vers">${item.versions} versiones</span>` : ''}</span>
      <span class="poster-info"><strong class="poster-title">${esc(item.title)}</strong><span class="poster-meta">${meta}${item.rating ? ` · <span class="rating">${ic('star')}${esc(item.rating)}</span>` : ''}</span></span>
    </a>`;
  }

  function feedbackMenu(item, fb) {
    return `<div class="nf-card-menu" role="menu" aria-label="Opciones de ${esc(item.title)}">
      <p class="nf-card-menu-title">${esc(item.title)}</p>
      <button type="button" role="menuitemcheckbox" aria-checked="${!!fb.like}" class="${fb.like ? 'is-active' : ''}" data-action="feedback:${esc(item.id)}:like">${ic('thumb-up')} Me gusta</button>
      <button type="button" role="menuitemcheckbox" aria-checked="${!!fb.seen}" class="${fb.seen ? 'is-active' : ''}" data-action="feedback:${esc(item.id)}:seen">${ic('check')} Ya la vi</button>
      <hr>
      <button type="button" role="menuitem" data-action="feedback:${esc(item.id)}:dismiss">${ic('close')} No me interesa</button>
    </div>`;
  }

  function recCard(item) {
    const isSeries = !!item.episodes;
    const kind = isSeries ? 'series' : 'movie';
    const fb = fbOf(item.id);
    const open = S.openMenuId === item.id;
    const stateTag = fb.seen
      ? `<span class="nf-card-state">${ic('check')} Vista</span>`
      : fb.like ? `<span class="nf-card-state">${ic('thumb-up')} Me gusta</span>` : '';
    return `<div class="nf-card-wrap${open ? ' is-menu-open' : ''}" data-card="${esc(item.id)}">
      <a class="poster-card press" href="#ficha" data-action="detail:${kind}:${esc(item.id)}" aria-label="${esc(item.title)} — ver ficha">
        <span class="poster-frame">${A.posterArt(item)}${item.versions > 1 ? `<span class="poster-vers">${item.versions} versiones</span>` : ''}${stateTag}</span>
        <span class="poster-info"><strong class="poster-title">${esc(item.title)}</strong><span class="poster-meta">${item.year} · ${esc(item.genre)}${item.rating ? ` · <span class="rating">${ic('star')}${esc(item.rating)}</span>` : ''}</span></span>
      </a>
      <button type="button" class="nf-card-more press" data-action="toggle-menu:${esc(item.id)}" aria-label="Opciones de ${esc(item.title)}" aria-haspopup="menu" aria-expanded="${open}">${ic('more')}</button>
      ${open ? feedbackMenu(item, fb) : ''}
    </div>`;
  }

  function cwCard(c) {
    const item = itemById(c.id);
    if (!item) return '';
    return `<a class="cw-card press" href="#ver" data-action="player-vod:${esc(c.id)}" aria-label="Continuar ${esc(item.title)}">
      <span class="cw-art">${A.wideArt(item)}<span class="cw-badge">${esc(c.kind)}</span><span class="cw-pct">${c.progress}%</span><span class="cw-play" aria-hidden="true">${ic('play')}</span></span>
      <span class="cw-copy"><strong class="cw-title">${esc(item.title)}</strong><span class="cw-context">${esc(c.context)}</span>${bar(c.progress, 'cw-bar')}</span>
    </a>`;
  }

  function miniPoster(item) {
    return `<span class="poster-art-mini">${A.posterArt(item)}</span>`;
  }
  function listCover(list, large) {
    const items = list.items.map(itemById).filter(Boolean);
    const cells = [0, 1, 2].map((i) => {
      const item = items.length ? items[i % items.length] : null;
      return item ? A.posterArt(item) : '';
    });
    return `<span class="nf-list-cover${large ? ' nf-list-cover--large' : ''}">
      <span class="nf-cover-main">${cells[0]}</span>
      <span class="nf-cover-side"><span class="nf-cover-cell">${cells[1]}</span><span class="nf-cover-cell">${cells[2]}</span></span>
      <span class="nf-list-cover-count">${list.items.length} ${list.items.length === 1 ? 'título' : 'títulos'}</span>
    </span>`;
  }

  /* ============================================================
     INICIO
     ============================================================ */
  function rowIds(rowId) {
    switch (rowId) {
      case 'for-you': return F.forYou.items;
      case 'popular-movies': return D.shelves[0].items;
      case 'popular-series': return D.shelves[1].items;
      case 'netflix': return ['interstellar', 'la-llegada', 'parasitos', 'her', 'the-bear'];
      case 'hbo-max': return ['succession', 'chernobyl', 'the-leftovers', 'dune-2', 'dark'];
      case 'trending': return ['dune-2', 'severance', 'perfect-days', 'blade-runner', 'fleabag', 'la-llegada'];
      default: return [];
    }
  }
  function rowSubtitle(row) {
    if (row.id === 'for-you') return F.forYou.reason;
    if (row.kind === 'catálogo') return 'Cinemeta · disponibles en tu IPTV';
    if (row.kind === 'categoría del proveedor') return 'Categoría de tu proveedor';
    return '';
  }
  function homeRowHTML(row) {
    if (row.id === 'continue') {
      const cards = D.continueWatching.slice(0, 4).map(cwCard).join('');
      return `<section class="shelf" aria-label="Seguir viendo">
        <header class="shelf-head"><div><h2 class="shelf-title">${esc(row.title)}</h2></div><button class="shelf-link press" type="button" data-action="open-screen:historial">Historial ${ic('arrow-right')}</button></header>
        <div class="cw-rail">${cards}</div>
      </section>`;
    }
    const ids = rowIds(row.id)
      .filter((id) => itemById(id))
      .filter((id) => !fbOf(id).dismissed);
    if (!ids.length) return '';
    const sub = rowSubtitle(row);
    const cards = ids.map((id) => recCard(itemById(id))).join('');
    const link = row.id === 'for-you'
      ? `<button class="shelf-link press" type="button" data-action="open-screen:inicio-editar">Afinar ${ic('sliders')}</button>`
      : '';
    return `<section class="shelf nf-rec-shelf" aria-label="${esc(row.title)}">
      <header class="shelf-head"><div><h2 class="shelf-title">${esc(row.title)}</h2>${sub ? `<p class="nf-shelf-sub">${esc(sub)}</p>` : ''}</div>${link}</header>
      <div class="poster-row">${cards}</div>
    </section>`;
  }

  function homeHTML() {
    const hero = itemById('interstellar');
    const rows = S.editRows.filter((r) => r.visible).map(homeRowHTML).join('');
    return `<div class="page home-a nf-home">
      <header class="home-a-head">
        <div><p class="home-hello">Buenas noches, Alex</p><h1 class="page-title">Inicio</h1></div>
        <div class="nf-home-tools">
          <button class="nf-chip-btn press" type="button" data-action="open-screen:antojo">${ic('mood')} ¿Qué te apetece?</button>
          <button class="nf-chip-btn press" type="button" data-action="open-screen:inicio-editar">${ic('sliders')} Personalizar Inicio</button>
        </div>
      </header>

      <section class="hero-a" aria-label="Destacado">
        <div class="hero-a-art" aria-hidden="true">${A.wideArt(hero)}</div>
        <div class="hero-a-shade" aria-hidden="true"></div>
        <div class="hero-a-copy">
          <p class="hero-a-kicker">Película · 2014 · Ciencia ficción · 2 h 49 min</p>
          <h2 class="hero-a-title">Interstellar</h2>
          <p class="hero-a-desc">Con la Tierra al borde del colapso, un piloto y un pequeño equipo cruzan un agujero de gusano en busca de un nuevo hogar para la humanidad.</p>
          <div class="hero-a-cta">
            <a class="btn btn-primary" href="#ficha" data-action="detail:movie:interstellar">${ic('play')} Ver ficha</a>
            <button class="btn btn-ghost press" type="button" data-action="open-screen:antojo">${ic('mood')} ¿Qué veo?</button>
          </div>
        </div>
        <p class="hero-a-rating"><span class="star">${ic('star')}</span> 8,7 <span class="sep">·</span> 3 versiones</p>
      </section>

      ${rows}
    </div>`;
  }

  function homeEditHTML() {
    const visibleCount = S.editRows.filter((r) => r.visible).length;
    const rows = S.editRows.map((row, idx) => {
      const locked = row.id === 'continue';
      return `<div class="nf-edit-row${row.visible ? '' : ' is-hidden-row'}${locked ? ' is-locked' : ''}" data-row="${row.id}">
        <span class="nf-edit-order">${String(idx + 1).padStart(2, '0')}</span>
        <span class="nf-edit-grip" aria-hidden="true">${ic('grip')}</span>
        <div class="nf-edit-copy"><strong>${esc(row.title)}</strong><small>${esc(row.kind)} · ${esc(row.note)}</small></div>
        <div class="nf-edit-controls">
          ${locked ? `<span class="nf-edit-lock">Siempre arriba</span>` : `
            <button class="nf-icon-btn press" type="button" data-action="move-row:${row.id}:-1" aria-label="Subir ${esc(row.title)}"${idx <= 1 ? ' disabled' : ''}>${ic('arrow-up')}</button>
            <button class="nf-icon-btn press" type="button" data-action="move-row:${row.id}:1" aria-label="Bajar ${esc(row.title)}"${idx === S.editRows.length - 1 ? ' disabled' : ''}>${ic('arrow-down')}</button>
            <span class="nf-switch-hit"><button class="nf-switch" type="button" role="switch" aria-checked="${row.visible}" aria-label="Mostrar ${esc(row.title)} en Inicio" data-action="toggle-row:${row.id}"></button></span>`}
        </div>
      </div>`;
    }).join('');
    return `<div class="page nf-edit-page">
      <button class="back-link press" type="button" data-action="open-screen:inicio">${ic('arrow-left')} Volver a Inicio</button>
      <header class="nf-edit-head">
        <p class="nf-serif-kicker">Tu portada</p>
        <h1 class="page-title">Personalizar Inicio</h1>
        <p class="nf-lead">Elige qué filas ves y en qué orden. Solo cambia tu cuenta y puedes deshacerlo cuando quieras.</p>
      </header>
      <div class="nf-edit-layout">
        <aside class="nf-edit-aside">
          <p>Seguir viendo queda siempre arriba. Las filas ocultas dejan de cargarse en tu portada y las recomendaciones siguen aprendiendo de tus valoraciones.</p>
          <div class="nf-edit-stat"><strong>${visibleCount}</strong><span>filas visibles de ${S.editRows.length}</span></div>
          <ul>
            <li>${ic('sliders')} Usa las flechas o el interruptor</li>
            <li>${ic('thumb-up')} «Me gusta» y «No me interesa» se aplican al instante</li>
            <li>${ic('refresh')} Puedes restablecer el orden original</li>
          </ul>
        </aside>
        <section class="nf-edit-panel" aria-label="Filas de Inicio">
          ${rows}
          <footer class="nf-edit-foot"><button class="link-btn press" type="button" data-action="reset-rows">Restablecer</button><button class="btn btn-primary press" type="button" data-action="open-screen:inicio">Listo</button></footer>
        </section>
      </div>
    </div>`;
  }

  function moodDialogHTML() {
    const active = F.moods.find((m) => m.id === S.moodId) || F.moods[0];
    const items = active.results.map(itemById).filter(Boolean);
    const durations = [['cualquiera', 'Cualquiera'], ['90', 'Hasta 90 min'], ['120', 'Hasta 2 h'], ['noche', 'Una noche entera']];
    const moodCards = F.moods.map((m) => {
      const first = itemById(m.results[0]);
      const on = m.id === active.id;
      return `<button class="nf-mood press${on ? ' is-active' : ''}" type="button" data-action="select-mood:${m.id}" aria-pressed="${on}">
        <span class="nf-mood-art" aria-hidden="true">${first ? A.posterArt(first) : ''}</span>
        <span class="nf-mood-copy"><strong>${esc(m.label)}</strong><small>${esc(m.note)}</small></span>
      </button>`;
    }).join('');
    const resultCards = items.map(simpleCard).join('');
    return `<div class="nf-overlay" role="presentation">
      <div class="nf-overlay-scrim" data-action="close-mood"></div>
      <section class="nf-dialog nf-mood-dialog" role="dialog" aria-modal="true" aria-labelledby="nf-mood-title">
        <header class="nf-dialog-head">
          <div><p class="nf-serif-kicker">Taquilla de antojos</p><h2 id="nf-mood-title">¿Qué te apetece?</h2></div>
          <button class="nf-icon-btn press" type="button" data-action="close-mood" aria-label="Cerrar">${ic('close')}</button>
        </header>
        <p class="nf-dialog-lead">Elige cómo quieres que se sienta la sesión. Solo verás títulos que ya están en tu fuente.</p>
        <div class="nf-moods" role="group" aria-label="Estado de ánimo">${moodCards}</div>
        <div class="nf-mood-foot">
          <div class="nf-duration-group" role="group" aria-label="Duración">
            <span class="nf-mono-label">Tiempo</span>
            ${durations.map(([v, l]) => `<button class="nf-chip-btn press${S.moodDuration === v ? ' is-active' : ''}" type="button" data-action="mood-duration:${v}" aria-pressed="${S.moodDuration === v}">${l}</button>`).join('')}
          </div>
        </div>
        <div class="nf-mood-results">
          <header><h3>${esc(active.label)} <span>${items.length} títulos en tu fuente</span></h3></header>
          <div class="nf-mood-grid">${resultCards}</div>
        </div>
        <footer class="nf-dialog-foot">
          <button class="btn btn-ghost press" type="button" data-action="close-mood">Cerrar</button>
          <button class="btn btn-primary press" type="button" data-action="mood-shuffle">${ic('refresh')} Otra combinación</button>
        </footer>
      </section>
    </div>`;
  }

  /* ============================================================
     BIBLIOTECA · MI LISTA / HISTORIAL / LISTAS
     ============================================================ */
  function libHeader(tab) {
    const titles = { favorites: ['Mi lista', 'Lo que guardaste para después.'], history: ['Historial', 'Lo que has visto, por dónde vas y qué puedes retomar.'], lists: ['Listas', 'Colecciones con nombre para ordenar lo que te apetece.'] };
    const [title, sub] = titles[tab];
    const tools = tab === 'lists'
      ? `<button class="btn btn-primary press" type="button" data-action="new-list">${ic('plus')} Nueva lista</button>`
      : '';
    const favCount = D.favorites.items.filter((id) => !S.favRemoved.includes(id)).length + S.favAdded.filter((id) => !D.favorites.items.includes(id)).length + D.favorites.channels.length;
    return `<header class="page-head">
      <div class="page-head-copy"><p class="nf-serif-kicker">Tu archivo</p><h1 class="page-title">${title}</h1><p class="page-sub">${sub}</p></div>
      <div class="page-head-tools">${tools}</div>
    </header>
    <nav class="nf-tabs" role="tablist" aria-label="Biblioteca">
      <button class="nf-tab press" role="tab" id="nf-tab-fav" aria-selected="${tab === 'favorites'}" data-action="library-tab:favorites">Mi lista <span>${favCount}</span></button>
      <button class="nf-tab press" role="tab" id="nf-tab-hist" aria-selected="${tab === 'history'}" data-action="library-tab:history">Historial <span>${F.history.length - S.histRemoved.length}</span></button>
      <button class="nf-tab press" role="tab" id="nf-tab-lists" aria-selected="${tab === 'lists'}" data-action="library-tab:lists">Listas <span>${S.lists.length}</span></button>
    </nav>`;
  }

  function favChips() {
    const chips = [['all', 'Todo'], ['movie', 'Películas'], ['series', 'Series'], ['channel', 'Canales'], ['unwatched', 'Sin empezar'], ['inprogress', 'En curso'], ['watched', 'Vistos']];
    return `<div class="filter-row" role="group" aria-label="Filtrar Mi lista">${chips.map(([k, l]) => `<button class="filter-chip press${S.favFilter === k ? ' is-active' : ''}" type="button" data-action="fav-filter:${k}" aria-pressed="${S.favFilter === k}">${l}</button>`).join('')}</div>`;
  }
  function libraryFavoritesHTML() {
    const favIds = [...D.favorites.items.filter((id) => !S.favRemoved.includes(id)), ...S.favAdded.filter((id) => !D.favorites.items.includes(id))];
    let titles = favIds.map((id) => ({ item: itemById(id), status: historyStatus(id) })).filter((x) => x.item);
    const channels = D.favorites.channels.map((id) => D.channels.find((c) => c.id === id)).filter(Boolean);
    const typeFilter = S.favFilter;
    if (typeFilter === 'movie' || typeFilter === 'series') titles = titles.filter((x) => (x.item.episodes ? 'series' : 'movie') === typeFilter);
    if (['unwatched', 'inprogress', 'watched'].includes(typeFilter)) titles = titles.filter((x) => x.status.key === typeFilter);
    if (typeFilter === 'channel') titles = [];
    const showChannels = typeFilter === 'all' || typeFilter === 'channel';
    const q = norm(S.favQuery.trim());
    const byQuery = (title) => !q || norm(title).includes(q);
    titles = titles.filter((x) => byQuery(x.item.title));
    const sorters = {
      added: () => {},
      az: (a, b) => a.item.title.localeCompare(b.item.title, 'es'),
      rating: (a, b) => Number(String(b.item.rating).replace(',', '.')) - Number(String(a.item.rating).replace(',', '.')),
      year: (a, b) => b.item.year - a.item.year,
    };
    (sorters[S.favSort] || sorters.added)(titles);
    const visibleChannels = showChannels ? channels.filter((c) => byQuery(c.name)) : [];
    const card = (x) => {
      const item = x.item; const isSeries = !!item.episodes; const kind = isSeries ? 'series' : 'movie';
      const statusText = x.status.key === 'watched' ? `<span class="nf-status-inline is-watched">Visto</span>` : x.status.key === 'inprogress' ? `<span class="nf-status-inline">En curso · ${x.status.progress}%</span>` : '';
      return `<div class="nf-lib-item nf-card-wrap" data-lib-item data-title="${esc(item.title)}">
        <a class="poster-card press" href="#ficha" data-action="detail:${kind}:${esc(item.id)}" aria-label="${esc(item.title)} — ver ficha">
          <span class="poster-frame">${A.posterArt(item)}${item.versions > 1 ? `<span class="poster-vers">${item.versions} versiones</span>` : ''}</span>
          <span class="poster-info"><strong class="poster-title">${esc(item.title)}</strong><span class="poster-meta">${isSeries ? 'Serie' : 'Película'} · ${item.year}${statusText ? ` · ${statusText}` : ''}</span></span>
        </a>
        <button class="nf-lib-heart press" type="button" data-action="remove-fav:${esc(item.id)}" aria-label="Quitar ${esc(item.title)} de Mi lista">${ic('heart-fill')}</button>
      </div>`;
    };
    const titleCards = titles.map(card).join('');
    const channelCards = visibleChannels.map((c) => `<div class="nf-lib-item nf-chan-card" data-lib-item data-title="${esc(c.name)}">
      <div class="nf-chan-frame">${logoPlate(c, 'lg')}<span class="live-pill"><span class="live-dot"></span>En vivo</span></div>
      <div><h3>${esc(c.name)}</h3><p>${esc(c.group)} · ${esc(c.lang)}</p></div>
      <button class="nf-lib-heart press" type="button" data-action="remove-fav:${esc(c.id)}" aria-label="Quitar ${esc(c.name)} de Mi lista">${ic('heart-fill')}</button>
    </div>`).join('');
    const empty = !titleCards && !channelCards;
    return `${favChips()}
      <div class="nf-lib-toolbar">
        <label class="nf-search"><span class="sr-only">Buscar en Mi lista</span>${ic('search')}<input class="nf-input" type="search" placeholder="Buscar en Mi lista…" value="${esc(S.favQuery)}" data-live-filter="favorites" autocomplete="off" spellcheck="false"></label>
        <div class="nf-toolbar-right">
          <span class="nf-lib-count">${titles.length + visibleChannels.length} elementos</span>
          <span class="nf-select-wrap"><select class="nf-select" data-select="favSort" aria-label="Ordenar Mi lista">
            <option value="added"${S.favSort === 'added' ? ' selected' : ''}>Añadido recientemente</option>
            <option value="az"${S.favSort === 'az' ? ' selected' : ''}>A - Z</option>
            <option value="rating"${S.favSort === 'rating' ? ' selected' : ''}>Mejor valoradas</option>
            <option value="year"${S.favSort === 'year' ? ' selected' : ''}>Más recientes</option>
          </select>${ic('chevron-down')}</span>
        </div>
      </div>
      ${empty ? `<div class="nf-empty"><strong>Nada con ese filtro</strong><p>Prueba con otro tipo de contenido o limpia los filtros para ver todo lo que guardaste.</p><button class="link-btn press" type="button" data-action="fav-clear">Limpiar filtros</button></div>`
        : `<div class="poster-grid nf-lib-grid">${titleCards}${channelCards}</div>`}`;
  }

  function historyChips() {
    const chips = [['all', 'Todo'], ['movie', 'Películas'], ['series', 'Series'], ['inprogress', 'En curso'], ['watched', 'Vistos']];
    return `<div class="filter-row" role="group" aria-label="Filtrar historial">${chips.map(([k, l]) => `<button class="filter-chip press${S.histFilter === k ? ' is-active' : ''}" type="button" data-action="hist-filter:${k}" aria-pressed="${S.histFilter === k}">${l}</button>`).join('')}</div>`;
  }
  function libraryHistoryHTML() {
    const rows = F.history.filter((h) => !S.histRemoved.includes(h.id)).filter((h) => {
      if (S.histFilter === 'all') return true;
      if (S.histFilter === 'movie' || S.histFilter === 'series') return h.kind === S.histFilter;
      return h.status === S.histFilter;
    }).filter((h) => {
      const item = itemFromHistory(h); if (!item) return false;
      const q = norm(S.histQuery.trim());
      return !q || norm(item.title + ' ' + (h.context || '') + ' ' + (h.code || '')).includes(q);
    });
    const rowHTML = rows.map((h) => {
      const item = itemFromHistory(h); if (!item) return '';
      const kind = h.kind === 'series' ? 'series' : 'movie';
      const inProgress = h.status === 'in_progress';
      return `<article class="nf-history-row" data-lib-item data-title="${esc(item.title + ' ' + (h.context || '') + ' ' + (h.code || ''))}">
        <span class="nf-history-art" aria-hidden="true">${A.wideArt(item)}</span>
        <div class="nf-history-copy">
          <h3>${esc(item.title)}${h.code ? ` · ${esc(h.code)}` : ''}</h3>
          <p>${esc(h.context)}</p>
          <div class="nf-history-meta">
            <span class="nf-status-dot${inProgress ? ' is-progress' : ''}"><span class="live-dot" style="background:currentColor"></span>${inProgress ? `En curso · ${h.progress}%` : 'Visto'}</span>
            <span class="nf-history-date">${esc(h.dateLabel)}</span>
          </div>
          ${inProgress ? `<div class="nf-history-progress">${bar(h.progress)}</div>` : ''}
        </div>
        <div class="nf-history-actions">
          ${inProgress
            ? `<button class="btn btn-primary btn-sm press" type="button" data-action="player-vod:${esc(h.id)}">${ic('play')} Continuar</button>`
            : `<button class="btn btn-ghost btn-sm press" type="button" data-action="player-vod:${esc(h.id)}">${ic('refresh')} Volver a ver</button>`}
          <button class="nf-icon-btn press" type="button" data-action="detail:${kind}:${esc(h.id)}" aria-label="Ver ficha de ${esc(item.title)}">${ic('arrow-right')}</button>
          <button class="nf-icon-btn press" type="button" data-action="history-remove:${esc(h.id)}" aria-label="Quitar ${esc(item.title)} del historial">${ic('trash')}</button>
        </div>
      </article>`;
    }).join('');
    return `${historyChips()}
      <div class="nf-lib-toolbar">
        <label class="nf-search"><span class="sr-only">Buscar en el historial</span>${ic('search')}<input class="nf-input" type="search" placeholder="Buscar en el historial…" value="${esc(S.histQuery)}" data-live-filter="history" autocomplete="off" spellcheck="false"></label>
        <div class="nf-toolbar-right"><span class="nf-lib-count">${rows.length} ${rows.length === 1 ? 'entrada' : 'entradas'}</span></div>
      </div>
      ${rows.length ? `<div class="nf-history-list">${rowHTML}</div>` : `<div class="nf-empty"><strong>Sin entradas</strong><p>Cuando veas algo aparecerá aquí para que puedas retomarlo o repetirlo.</p></div>`}`;
  }

  function libraryListsHTML() {
    const cards = S.lists.map((list) => {
      const items = list.items.map(itemById).filter(Boolean);
      const firstTwo = items.slice(0, 2).map((i) => i.genre).filter(Boolean).join(' · ');
      return `<a class="nf-list-card press" href="#lista" data-action="open-list:${esc(list.id)}">
        ${listCover(list, false)}
        <div><h2>${esc(list.title)}</h2><p>${esc(list.note || 'Sin nota')} · ${esc(firstTwo || 'Lista personal')}</p></div>
        <span class="nf-list-meta">${list.items.length} ${list.items.length === 1 ? 'título' : 'títulos'} · ${esc(list.createdLabel || 'Hoy')}</span>
      </a>`;
    }).join('');
    return `<div class="nf-lists-grid">${cards}<button class="nf-list-new press" type="button" data-action="new-list">${ic('plus')}<span>Crear una lista</span></button></div>`;
  }

  function libraryHTML(tab) {
    const active = tab === 'favorites' || tab === 'history' || tab === 'lists' ? tab : 'favorites';
    const content = active === 'favorites' ? libraryFavoritesHTML() : active === 'history' ? libraryHistoryHTML() : libraryListsHTML();
    return `<div class="page nf-lib-page">${libHeader(active)}${content}</div>`;
  }

  function listDetailHTML() {
    const list = S.lists.find((l) => l.id === S.activeList) || S.lists[0];
    const items = list.items.map(itemById).filter(Boolean);
    const cards = items.map((item) => {
      const isSeries = !!item.episodes; const kind = isSeries ? 'series' : 'movie';
      return `<div class="nf-card-wrap">
        <a class="poster-card press" href="#ficha" data-action="detail:${kind}:${esc(item.id)}" aria-label="${esc(item.title)} — ver ficha">
          <span class="poster-frame">${A.posterArt(item)}${item.versions > 1 ? `<span class="poster-vers">${item.versions} versiones</span>` : ''}</span>
          <span class="poster-info"><strong class="poster-title">${esc(item.title)}</strong><span class="poster-meta">${isSeries ? 'Serie' : 'Película'} · ${item.year}</span></span>
        </a>
        <button class="nf-card-more nf-card-remove press" type="button" data-action="remove-list-item:${esc(list.id)}:${esc(item.id)}" aria-label="Quitar ${esc(item.title)} de ${esc(list.title)}">${ic('close')}</button>
      </div>`;
    }).join('');
    return `<div class="page nf-list-detail">
      <button class="back-link press" type="button" data-action="open-screen:listas">${ic('arrow-left')} Volver a Listas</button>
      <header class="nf-list-hero">
        ${listCover(list, true)}
        <div class="nf-list-hero-copy">
          <p class="nf-serif-kicker">Lista privada</p>
          <h1 class="page-title">${esc(list.title)}</h1>
          ${list.note ? `<p class="nf-lead">${esc(list.note)}</p>` : ''}
          <p class="nf-list-meta"><span>${list.items.length} títulos</span><span>${ic('calendar')} ${esc(list.createdLabel || 'Creada hoy')}</span><span>${ic('shield')} Solo tú</span></p>
          <div class="nf-list-actions">
            <button class="btn btn-ghost btn-sm press" type="button" data-action="add-titles:${esc(list.id)}">${ic('plus')} Añadir títulos</button>
            <button class="btn btn-ghost btn-sm press" type="button" data-action="edit-list:${esc(list.id)}">${ic('sliders')} Editar lista</button>
          </div>
        </div>
      </header>
      <section class="nf-list-items" aria-label="Títulos de la lista">
        ${items.length ? `<div class="poster-grid">${cards}</div>` : `<div class="nf-empty"><strong>Esta lista está vacía</strong><p>Añade títulos desde el catálogo o desde la ficha de cualquier película o serie.</p><button class="btn btn-primary btn-sm press" type="button" data-action="add-titles:${esc(list.id)}">${ic('plus')} Añadir títulos</button></div>`}
      </section>
    </div>`;
  }

  /* ============================================================
     FICHA
     ============================================================ */
  function detailHTML(kind, itemId) {
    const pool = kind === 'series' ? D.series : D.movies;
    const item = pool.find((x) => x.id === itemId) || pool[0];
    const isSeries = kind === 'series';
    const cast = item.cast.split(',').map((s) => `<li>${esc(s.trim())}</li>`).join('');
    const meta = isSeries
      ? `${item.year} <i>·</i> ${esc(item.seasons)} <i>·</i> ${esc(item.genre)} <i>·</i> <span class="rating">${ic('star')} ${esc(item.rating)}</span>`
      : `${item.year} <i>·</i> ${esc(item.duration)} <i>·</i> ${esc(item.genre)} <i>·</i> <span class="rating">${ic('star')} ${esc(item.rating)}</span>`;
    const fb = fbOf(item.id);
    const favorite = isFavorite(item.id);
    const next = isSeries ? F.nextEpisode[item.id] : null;
    const reminded = !!S.reminders['series:' + item.id];
    const trailer = F.trailer[isSeries ? 'series' : 'movie'];
    const more = (F.moreLikeThis[item.id] || (isSeries ? D.series : D.movies).map((x) => x.id).filter((id) => id !== item.id))
      .map(itemById).filter(Boolean).filter((x) => x.id !== item.id).slice(0, 6);

    let mainBlock;
    if (isSeries) {
      const eps = item.episodes.map((e, idx) => `<li><a class="ep-row press" href="#ver" data-action="player-vod:${esc(item.id)}">
        <span class="ep-code">${esc(e.code.replace(/^S\d+\s+/, ''))}</span>
        <span class="ep-copy"><strong>${esc(e.title)}</strong><small>${esc(e.duration)}${e.progress ? ` · ${e.progress}% visto` : idx === 0 ? ' · En curso' : ''}</small>${e.progress ? bar(e.progress, 'ep-bar') : ''}</span>
        <span class="ep-play" aria-hidden="true">${ic('play')}</span>
      </a></li>`).join('');
      mainBlock = `<section class="detail-block episodes-block">
        <header class="detail-block-head"><h2>Episodios</h2>
          <div class="season-tabs" role="group" aria-label="Temporada">
            <button type="button" class="season-tab press" aria-pressed="false" data-action="toast:Este mockup muestra la temporada 2">T01</button>
            <button type="button" class="season-tab press is-active" aria-pressed="true">T02</button>
          </div>
        </header>
        <ol class="ep-list">${eps}</ol>
      </section>`;
    } else {
      const versions = [
        { lang: 'Español', tag: 'FHD 1080p', extra: 'HLS · 5.1', active: true },
        { lang: 'Español', tag: 'HD 720p', extra: 'HLS · Estéreo', active: false },
        { lang: 'Inglés', tag: 'FHD 1080p', extra: 'HLS · Subtítulos en español', active: false },
      ];
      mainBlock = `<section class="detail-block versions-block">
        <header class="detail-block-head"><h2>Versiones disponibles</h2><span class="detail-note">${versions.length} opciones</span></header>
        <ul class="version-list">${versions.map((v) => `<li><a class="version-row press${v.active ? ' is-active' : ''}" href="#ver" data-action="player-vod:${esc(item.id)}">
          <span class="version-radio" aria-hidden="true"></span>
          <span class="version-copy"><strong>${v.lang}</strong><small>${v.tag} · ${v.extra}</small></span>
          <span class="version-go" aria-hidden="true">${ic('play')}</span>
        </a></li>`).join('')}</ul>
      </section>`;
    }

    return `<div class="page detail-page detail-a detail-${kind} detail-kind-${kind} nf-detail">
      <button class="back-link press" type="button" data-action="detail-back">${ic('arrow-left')} Volver a Inicio</button>

      <section class="detail-hero">
        <div class="detail-backdrop" aria-hidden="true">${A.wideArt(item)}</div>
        <div class="detail-shade" aria-hidden="true"></div>
        <div class="detail-head">
          <div class="detail-poster">${A.posterArt(item)}${item.versions > 1 ? `<span class="detail-vers">${item.versions} versiones</span>` : ''}</div>
          <div class="detail-info">
            <p class="detail-kind">${isSeries ? 'Serie' : 'Película'}</p>
            <h1 class="detail-title">${esc(item.title)}</h1>
            <p class="detail-meta">${meta}</p>
            <p class="detail-overview">${esc(item.overview)}</p>
            <div class="detail-actions">
              <a class="btn btn-primary" href="#ver" data-action="player-vod:${esc(item.id)}">${ic('play')} ${isSeries ? 'Continuar T02 E01' : 'Reproducir'}</a>
              <button class="btn btn-ghost press" type="button" data-action="add-to-list:${esc(item.id)}">${ic('plus')} Añadir a lista</button>
              ${isSeries ? '' : `<button class="btn btn-ghost press" type="button" data-action="open-screen:descargas">${ic('download')} Descargar</button>`}
              <button class="nf-icon-btn press${favorite ? ' is-on' : ''}" type="button" data-action="toggle-fav:${esc(item.id)}" aria-label="${favorite ? 'Quitar de Mi lista' : 'Añadir a Mi lista'}" aria-pressed="${favorite}">${ic(favorite ? 'heart-fill' : 'heart')}</button>
            </div>
            <div class="nf-reactions" role="group" aria-label="Valorar ${esc(item.title)}">
              <button class="nf-reaction press${fb.like ? ' is-active' : ''}" type="button" data-action="reaction:${esc(item.id)}:like" aria-pressed="${!!fb.like}">${ic('thumb-up')} Me gusta</button>
              <button class="nf-reaction press${fb.dislike ? ' is-active' : ''}" type="button" data-action="reaction:${esc(item.id)}:dislike" aria-pressed="${!!fb.dislike}">${ic('thumb-down')} No me interesa</button>
            </div>
            <dl class="detail-facts">
              <div><dt>Audio</dt><dd>${esc(item.audio)}</dd></div>
              <div><dt>Subtítulos</dt><dd>${esc(item.subtitles)}</dd></div>
              <div><dt>Versiones</dt><dd>${item.versions} · ${esc(item.versionLabel)}</dd></div>
            </dl>
          </div>
        </div>
      </section>

      ${isSeries && next ? `<section class="nf-next-band" aria-label="Próximo episodio">
        <span class="nf-next-band-icon" aria-hidden="true">${ic('calendar')}</span>
        <div class="nf-next-band-copy">
          <p class="nf-mono-label">Próximo episodio</p>
          <strong>${esc(next.code)} · ${esc(next.title)}</strong>
          <small>${esc(next.date)} · ${esc(next.time)} · ${esc(next.note)}</small>
        </div>
        <div class="nf-next-band-action">
          <button class="btn btn-ghost btn-sm press${reminded ? ' is-on' : ''}" type="button" data-action="series-reminder:${esc(item.id)}" aria-pressed="${reminded}">${ic(reminded ? 'check' : 'bell')} ${reminded ? 'Recordatorio activado' : 'Recordármelo'}</button>
          <button class="link-btn nf-ics-link press" type="button" data-action="ics:series:${esc(item.id)}">${ic('calendar')} Añadir al calendario (.ics)</button>
        </div>
      </section>` : ''}

      <div class="detail-cols">
        <div class="detail-main">${mainBlock}</div>
        <aside class="detail-side">
          <section class="detail-block">
            <button class="nf-trailer-card press" type="button" data-action="open-trailer:${isSeries ? 'series' : 'movie'}">
              <span class="nf-trailer-thumb">${A.wideArt(item)}<span class="nf-trailer-play-badge" aria-hidden="true">${ic('play')}</span><span class="nf-trailer-duration">${esc(trailer.duration)}</span></span>
              <span class="nf-trailer-card-copy"><strong>Ver tráiler</strong><small>${esc(trailer.title)} · ${esc(trailer.duration)}</small></span>
            </button>
          </section>
          <section class="detail-block cast-block">
            <h2>Reparto</h2>
            <ul class="cast-list">${cast}</ul>
          </section>
          <section class="detail-block source-block">
            <h2>En tu biblioteca</h2>
            <p>${isSeries ? `Temporada completa · ${esc(item.versionLabel)}` : `Película · ${esc(item.versionLabel)}`}</p>
            <p class="source-ok"><span class="live-dot"></span> Lista privada · disponible</p>
          </section>
        </aside>
      </div>

      ${more.length ? `<section class="nf-similar" aria-label="Más como esto">
        <header class="nf-similar-head"><h2>Más como esto</h2><p>Disponibles en tu fuente</p></header>
        <div class="poster-row">${more.map(simpleCard).join('')}</div>
      </section>` : ''}
    </div>`;
  }

  /* ============================================================
     REPRODUCTOR
     ============================================================ */
  function playerHTML(mode) {
    const found = find(S.playerItem) || { item: D.series[0], kind: 'series', isSeries: true };
    const item = found.item; const isSeries = found.isSeries;
    const title = item.title;
    const sub = isSeries ? 'T02 E02 · Adiós, Mrs. Selvig' : `${item.versionLabel} · ${item.duration}`;
    const progress = mode === 'siguiente' ? 92 : mode === 'sigues' ? 46 : 34;
    const elapsed = mode === 'siguiente' ? '43:12' : mode === 'sigues' ? '21:35' : '18:12';
    const total = mode === 'siguiente' ? '47:00' : '46:20';
    const subCls = subPosClass();
    const playIcon = S.playing && mode !== 'sigues' ? 'pause' : 'play';
    const nextEp = { code: 'T02 E03', title: 'La frontera', meta: '46 min · FHD · Español' };

    const dialog = mode === 'sigues' ? `<div class="nf-player-dialog-layer">
      <div class="nf-player-dialog" role="dialog" aria-modal="true" aria-labelledby="nf-still-title">
        <p class="nf-serif-kicker">Pausa</p>
        <h2 id="nf-still-title">¿Sigues viendo?</h2>
        <p>Llevas 3 episodios seguidos de ${esc(title)}. Pulsa para continuar donde lo dejaste.</p>
        <div class="nf-player-dialog-actions">
          <button class="btn btn-primary press" type="button" data-action="player-resume">${ic('play')} Seguir viendo</button>
          <button class="btn btn-ghost press" type="button" data-action="player-back">Salir</button>
        </div>
      </div>
    </div>` : '';

    const nextCard = mode === 'siguiente' ? `<aside class="nf-next-card" aria-label="Siguiente episodio">
      <span class="nf-next-card-art" aria-hidden="true">${A.wideArt(item)}</span>
      <div class="nf-next-card-body">
        <p class="nf-mono-label">A continuación · se reproduce en <strong>8 s</strong></p>
        <h2>${esc(nextEp.code)} · ${esc(nextEp.title)}</h2>
        <p class="nf-next-card-meta">${esc(nextEp.meta)}</p>
        <div class="nf-next-card-progress"><i style="width:38%"></i></div>
        <div class="nf-next-card-actions">
          <button class="btn btn-primary btn-sm press" type="button" data-action="next-now">Ver ahora</button>
          <button class="btn btn-ghost btn-sm press" type="button" data-action="next-dismiss">Ahora no</button>
        </div>
      </div>
    </aside>` : '';

    const skip = mode === 'reproductor' && !S.skipPromptHidden ? `<button class="nf-skip-prompt press" type="button" data-action="skip-recap" aria-label="Saltar resumen, quedan 42 segundos">
      <span class="nf-skip-ring" aria-hidden="true" style="--p:72%"></span>
      <span>Saltar resumen <small>0:42</small></span>
    </button>` : '';

    return `<div class="nf-player${mode === 'siguiente' ? ' nf-player-mode-siguiente' : ''}" data-player>
      <div class="nf-player-art" aria-hidden="true">${A.wideArt(item)}</div>
      <div class="nf-player-shade" aria-hidden="true"></div>
      <header class="nf-player-top">
        <button class="nf-player-back press" type="button" data-action="player-back" aria-label="Volver a la ficha">${ic('arrow-left')}</button>
        <div class="nf-player-heading"><strong>${esc(title)}</strong><small>${esc(sub)}</small></div>
        <div class="nf-player-tags">
          ${mode === 'siguiente' ? `<span class="nf-player-chip"><span class="live-dot"></span> Autoplay activado</span>` : ''}
          ${isSeries ? `<span class="nf-player-chip">${ic('series')} Serie</span>` : ''}
          <span class="nf-player-chip">${ic('audio')} Español</span>
          <span class="nf-player-chip">${ic('subtitles')} Subtítulos</span>
          <span class="nf-player-chip nf-player-chip-strong">FHD</span>
        </div>
      </header>

      <div class="nf-player-subtitle-wrap ${subCls}">
        <p class="nf-subtitle" style="${subStyle(false)}">No debería estar aquí.</p>
      </div>

      ${skip}
      ${nextCard}

      <div class="nf-player-bottom">
        <div class="nf-player-timeline" role="slider" aria-label="Posición de reproducción" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${progress}" tabindex="0">
          <span class="nf-tl-track">
            <span class="nf-tl-fill" style="width:${progress}%"></span>
            <span class="nf-tl-seg is-recap" style="left:5%;width:5%"></span>
            <span class="nf-tl-seg is-intro" style="left:12%;width:11%"></span>
            <span class="nf-tl-seg is-outro" style="left:88%;width:10%"></span>
            <span class="nf-tl-thumb" style="left:${progress}%"></span>
          </span>
        </div>
        <div class="nf-player-controls">
          <div class="nf-pc-group">
            <button class="nf-pc-btn press" type="button" data-action="player-toggle" aria-label="${playIcon === 'pause' ? 'Pausar' : 'Reproducir'}">${ic(playIcon)}</button>
            <button class="nf-pc-btn nf-pc-skip press" type="button" aria-label="Retroceder 10 segundos">${ic('arrow-left')}<span>10</span></button>
            <button class="nf-pc-btn nf-pc-skip press" type="button" aria-label="Avanzar 10 segundos"><span>10</span>${ic('arrow-right')}</button>
            <button class="nf-pc-btn press" type="button" aria-label="Volumen">${ic('volume')}</button>
          </div>
          <div class="nf-pc-group nf-pc-right">
            <button class="nf-pc-btn nf-pc-text press" type="button" data-action="cycle-speed" aria-label="Velocidad de reproducción: ${esc(S.prefs.speed)}">${ic('speed')} <span>${esc(S.prefs.speed)}</span></button>
            <button class="nf-pc-btn nf-pc-text press" type="button" data-action="open-tracks" aria-label="Audio y subtítulos">${ic('subtitles')} <span class="nf-pc-label">Audio y subtítulos</span></button>
            <button class="nf-pc-btn press" type="button" aria-label="Versiones y fuentes">${ic('layers')}</button>
            <button class="nf-pc-btn press" type="button" aria-label="Picture in Picture">${ic('pip')}</button>
            <button class="nf-pc-btn press" type="button" aria-label="Pantalla completa">${ic('fullscreen')}</button>
          </div>
        </div>
      </div>
      ${dialog}
    </div>`;
  }

  /* ============================================================
     AJUSTES
     ============================================================ */
  const SETTINGS_TABS = [
    ['reproduccion', 'Reproducción', 'Audio, subtítulos y velocidad'],
    ['maraton', 'Maratón', 'Saltos y siguiente episodio'],
    ['avisos', 'Avisos', 'Series, eventos y push'],
    ['app', 'Aplicación', 'Instalar, pantalla de bloqueo'],
    ['cuenta', 'Cuenta y fuente', 'Idioma, progreso e IPTV'],
  ];

  function selectRow(label, desc, prefKey, options, current) {
    return `<div class="nf-row">
      <div class="nf-row-copy"><strong>${label}</strong><small>${desc}</small></div>
      <div class="nf-row-control"><span class="nf-select-wrap"><select class="nf-select" data-pref="${prefKey}" aria-label="${label}">${options.map(([v, l]) => `<option value="${v}"${current === v ? ' selected' : ''}>${l}</option>`).join('')}</select>${ic('chevron-down')}</span></div>
    </div>`;
  }
  function switchRow(label, desc, prefKey, checked, disabled) {
    return `<div class="nf-row">
      <div class="nf-row-copy"><strong>${label}</strong><small>${desc}</small></div>
      <div class="nf-row-control"><span class="nf-switch-hit"><button class="nf-switch" type="button" role="switch" aria-checked="${checked}" aria-label="${label}" data-action="toggle-pref:${prefKey}"${disabled ? ' disabled' : ''}></button></span></div>
    </div>`;
  }
  function segRow(label, desc, prefKey, options, current) {
    return `<div class="nf-row">
      <div class="nf-row-copy"><strong>${label}</strong>${desc ? `<small>${desc}</small>` : ''}</div>
      <div class="nf-row-control"><div class="nf-seg" role="group" aria-label="${label}">${options.map(([v, l]) => `<button type="button" class="${current === v ? 'is-active' : ''}" data-action="set-pref:${prefKey}:${v}" aria-pressed="${current === v}">${l}</button>`).join('')}</div></div>
    </div>`;
  }

  function settingsHeader() {
    return `<header class="page-head">
      <div class="page-head-copy"><p class="nf-serif-kicker">Tu cuenta</p><h1 class="page-title">Ajustes</h1><p class="page-sub">Cómo se reproduce, cómo se ve y qué te avisamos.</p></div>
      <div class="page-head-tools"><span class="saved-note">${ic('check')} Preferencias guardadas</span></div>
    </header>`;
  }
  function settingsShell(tab) {
    const activeTab = SETTINGS_TABS.some(([id]) => id === tab) ? tab : 'reproduccion';
    const nav = SETTINGS_TABS.map(([id, label, note]) => `<button class="nf-settings-tab press${activeTab === id ? ' is-active' : ''}" type="button" data-action="open-screen:ajustes-${id}"${activeTab === id ? ' aria-current="page"' : ''}><strong>${label}</strong><small>${note}</small></button>`).join('');
    const body = activeTab === 'reproduccion' ? settingsReproduccion()
      : activeTab === 'maraton' ? settingsMaraton()
      : activeTab === 'avisos' ? settingsAvisos()
      : activeTab === 'app' ? settingsApp()
      : settingsCuenta();
    return `<div class="page nf-settings-page">${settingsHeader()}<div class="nf-settings-shell"><nav class="nf-settings-nav" aria-label="Secciones de Ajustes">${nav}</nav><div class="nf-settings-panel">${body}</div></div></div>`;
  }

  function settingsReproduccion() {
    const p = S.prefs;
    const previewItem = itemById('severance');
    return `<div class="nf-settings-two">
      <div>
        <section class="nf-setting-section">
          <header class="nf-setting-head"><h2>Audio y subtítulos</h2><p>Se aplican al abrir cualquier película o episodio, si la pista existe.</p></header>
          <div class="nf-group">
            ${selectRow('Idioma de audio preferido', 'Si el archivo lo incluye, se selecciona solo.', 'audioLang', [['es', 'Español'], ['en', 'Inglés'], ['orig', 'Idioma original']], p.audioLang)}
            ${selectRow('Idioma de subtítulos preferido', 'Se intenta activar al empezar la reproducción.', 'subLang', [['es', 'Español'], ['en', 'Inglés'], ['off', 'Desactivados']], p.subLang)}
            ${switchRow('Subtítulos forzados', 'Muestra los subtítulos forzados del idioma elegido.', 'forced', p.forced)}
            ${switchRow('Mostrar solo pistas preferidas', 'Oculta en el menú el audio y subtítulos de otros idiomas.', 'onlyPreferred', p.onlyPreferred)}
          </div>
        </section>
        <section class="nf-setting-section">
          <header class="nf-setting-head"><h2>Estilo de subtítulos</h2><p>Se guarda en tu cuenta y se aplica también en la conversión compatible.</p></header>
          <div class="nf-group">
            ${segRow('Tamaño', '', 'subSize', [['S', 'S'], ['M', 'M'], ['L', 'L']], p.subSize)}
            <div class="nf-row"><div class="nf-row-copy"><strong>Color del texto</strong><small>Elige el que mejor leas sobre imagen clara u oscura.</small></div>
              <div class="nf-row-control"><div class="nf-swatches" role="group" aria-label="Color del texto">
                ${[['white', 'Blanco', '#F6F1E9'], ['menta', 'Menta', '#7FE0B8'], ['amber', 'Ámbar', '#F4D58D']].map(([id, name, color]) => `<button class="nf-swatch press${p.subColor === id ? ' is-active' : ''}" type="button" style="--sw:${color}" data-action="set-pref:subColor:${id}" aria-label="${name}" aria-pressed="${p.subColor === id}"></button>`).join('')}
              </div></div>
            </div>
            ${segRow('Fondo', '', 'subBg', [['dark', 'Oscuro'], ['soft', 'Suave'], ['none', 'Sin fondo']], p.subBg)}
            ${switchRow('Negrita', 'Más peso para salas con mucha luz.', 'subBold', p.subBold)}
            ${switchRow('Contorno y sombra', 'Separa el texto del vídeo sin recuadro.', 'subOutline', p.subOutline)}
            ${segRow('Posición', '', 'subPos', [['abajo', 'Abajo'], ['centro', 'Centro'], ['arriba', 'Arriba']], p.subPos)}
          </div>
        </section>
        <section class="nf-setting-section">
          <header class="nf-setting-head"><h2>Velocidad y continuidad</h2><p>Se puede cambiar en caliente desde el reproductor.</p></header>
          <div class="nf-group">
            ${selectRow('Velocidad de reproducción', 'Solo afecta al VOD; el directo no se modifica.', 'speed', SPEEDS.map((v) => [v, v]), p.speed)}
            ${switchRow('Recordar audio y subtítulos entre episodios', 'Mantiene la pista elegida al pasar al siguiente.' , 'rememberTracks', p.rememberTracks)}
          </div>
        </section>
      </div>
      <aside class="nf-sub-preview" aria-label="Vista previa de subtítulos">
        <div class="nf-preview-frame ${p.subPos === 'centro' ? 'is-centro' : p.subPos === 'arriba' ? 'is-arriba' : ''}">
          <div class="nf-preview-art" aria-hidden="true">${previewItem ? A.wideArt(previewItem) : ''}</div>
          <div class="nf-preview-shade" aria-hidden="true"></div>
          <p class="nf-subtitle" style="${subStyle(true)}">No debería estar aquí.</p>
        </div>
        <div class="nf-preview-caption"><span class="nf-mono-label">Vista previa</span><p>Así se verán tus subtítulos en el reproductor. Los cambios se guardan al instante.</p></div>
      </aside>
    </div>`;
  }

  function settingsMaraton() {
    const p = S.prefs;
    return `<section class="nf-setting-section">
      <header class="nf-setting-head"><h2>Saltar sin tocar el mando</h2><p>Usa los segmentos detectados por IntroDB cuando el episodio los tiene; si faltan, no cambia nada.</p></header>
      <div class="nf-group">
        ${switchRow('Saltar intro automáticamente', 'Va directo al final de la intro al empezar el episodio.', 'autoSkipIntro', p.autoSkipIntro)}
        ${switchRow('Saltar resumen automáticamente', 'Se salta el «previamente» del inicio si existe.', 'autoSkipRecap', p.autoSkipRecap)}
      </div>
    </section>
    <section class="nf-setting-section">
      <header class="nf-setting-head"><h2>Siguiente episodio</h2><p>El avance automático es opcional; el comportamiento de siempre pide confirmación.</p></header>
      <div class="nf-group">
        ${switchRow('Reproducir el siguiente episodio automáticamente', 'Empieza al entrar en créditos o al terminar el episodio.', 'autoplayNext', p.autoplayNext)}
        ${selectRow('Cuándo empezar', 'Solo se aplica si el autoplay está activado.', 'nextWhen', [['credits', 'Al entrar en créditos'], ['end', 'Al terminar el episodio']], p.nextWhen)}
        ${switchRow('¿Sigues viendo?', 'Pausa tras varios episodios seguidos para confirmar que sigues ahí.', 'stillWatching', p.stillWatching)}
        ${selectRow('Preguntar cada', 'Evita cortar una sesión de dos episodios.', 'stillEvery', [['2', '2 episodios'], ['3', '3 episodios'], ['4', '4 episodios']], p.stillEvery)}
      </div>
    </section>
    <section class="nf-setting-section">
      <header class="nf-setting-head"><h2>Menos spoilers</h2><p>Las miniaturas de episodios no vistos quedan cubiertas hasta que los veas.</p></header>
      <div class="nf-group">
        ${switchRow('Difuminar miniaturas de episodios no vistos', 'Se aplica en la ficha y en las listas de episodios.', 'blurUnwatched', p.blurUnwatched)}
      </div>
    </section>`;
  }

  function settingsAvisos() {
    const p = S.prefs;
    return `<section class="nf-setting-section">
      <header class="nf-setting-head"><h2>Qué quieres recibir</h2><p>Siempre verás estos avisos en el centro de la app. Elige también cuáles llegan a tu dispositivo.</p></header>
      <div class="nf-group">
        ${switchRow('Nuevos episodios de series seguidas', 'Cuando aparezcan en tu fuente o se acerque su fecha anunciada.', 'notifyEpisodes', p.notifyEpisodes)}
        ${switchRow('Estrenos y próximos episodios', 'Aviso cuando se acerque un estreno que sigues.', 'notifyReleases', p.notifyReleases)}
        ${switchRow('Eventos deportivos con recordatorio', 'Solo los que marques con «Recordármelo» en Eventos.', 'notifyEvents', p.notifyEvents)}
      </div>
    </section>
    <section class="nf-setting-section">
      <header class="nf-setting-head"><h2>En este dispositivo</h2><p>Las notificaciones push necesitan tu permiso. En iPhone o iPad, primero instala WalacTV.</p></header>
      <div class="nf-group">
        <div class="nf-row">
          <div class="nf-row-copy"><strong>Notificaciones push</strong><small>Un aviso breve con la acción para abrir el episodio, el evento o la ficha.</small></div>
          <div class="nf-row-control">${p.pushEnabled ? `<span class="status-pill is-ok"><span class="live-dot"></span> Activadas</span>` : ''}<button class="btn ${p.pushEnabled ? 'btn-ghost' : 'btn-primary'} btn-sm press" type="button" data-action="toggle-push">${p.pushEnabled ? 'Desactivar' : 'Activar notificaciones'}</button></div>
        </div>
        <div class="nf-row">
          <div class="nf-row-copy"><strong>Probar aviso</strong><small>Verás una notificación de ejemplo en este dispositivo.</small></div>
          <div class="nf-row-control"><button class="btn btn-ghost btn-sm press" type="button" data-action="test-notification">${ic('bell')} Probar aviso</button></div>
        </div>
        ${switchRow('No molestar', 'Silencia las notificaciones push de noche; en la app siguen apareciendo.', 'quietHours', p.quietHours)}
        ${p.quietHours ? `<div class="nf-row"><div class="nf-row-copy"><strong>Horario silencioso</strong></div><div class="nf-row-control"><span class="nf-select-wrap"><select class="nf-select" data-pref="quietFrom" aria-label="Desde"><option value="23">23:00</option><option value="22">22:00</option></select>${ic('chevron-down')}</span><span class="nf-mono-label">a</span><span class="nf-select-wrap"><select class="nf-select" data-pref="quietTo" aria-label="Hasta"><option value="8">08:00</option><option value="7">07:00</option></select>${ic('chevron-down')}</span></div></div>` : ''}
      </div>
      <div class="nf-note nf-settings-note">${ic('shield')}<span>Los avisos se guardan en tu cuenta. Lo que llega al dispositivo depende del permiso del navegador o de la app instalada.</span></div>
    </section>`;
  }

  function settingsApp() {
    const p = S.prefs;
    return `<section class="nf-setting-section">
      <header class="nf-setting-head"><h2>Lleva WalacTV contigo</h2><p>Instalar la app no descarga tu catálogo ni tus vídeos: solo acelera el acceso, la pantalla completa y los controles del sistema.</p></header>
      <div class="nf-app-card">
        <span class="nf-app-mark" aria-hidden="true">${ic('phone')}</span>
        <div class="nf-app-copy"><strong>${p.installed ? 'WalacTV está instalada' : 'Instalar WalacTV'}</strong><p>Se abre como una app en tu móvil u ordenador y añade controles de reproducción en la pantalla de bloqueo.</p></div>
        <button class="btn ${p.installed ? 'btn-ghost' : 'btn-primary'} press" type="button" data-action="toggle-install">${p.installed ? `${ic('check')} Instalada` : 'Instalar app'}</button>
      </div>
    </section>
    <section class="nf-setting-section">
      <header class="nf-setting-head"><h2>Controles y sesión de medios</h2><p>Lo que ves y oyes también se controla desde el sistema, sin abrir la app.</p></header>
      <div class="nf-group">
        <div class="nf-row"><div class="nf-row-copy"><strong>Pantalla de bloqueo</strong><small>Título del episodio y controles de play, pausa y salto en navegadores compatibles.</small></div><div class="nf-row-control"><span class="status-pill is-ok"><span class="live-dot"></span> Disponible</span></div></div>
        <div class="nf-row"><div class="nf-row-copy"><strong>Volver a la app</strong><small>Al tocar la notificación o el control se retoma la misma ruta y posición.</small></div><div class="nf-row-control"><span class="status-pill">Automático</span></div></div>
      </div>
    </section>
    <section class="nf-setting-section">
      <header class="nf-setting-head"><h2>Descargas sin conexión</h2><p>Función experimental para guardar títulos en este dispositivo.</p></header>
      <div class="nf-app-card">
        <span class="nf-app-mark" aria-hidden="true">${ic('download')}</span>
        <div class="nf-app-copy"><strong>Guardar para ver sin conexión</strong><p>Sujeta a los límites de conexiones de tu proveedor y al espacio del navegador. Se borra al cerrar sesión.</p></div>
        <button class="btn btn-ghost btn-sm press" type="button" data-action="open-screen:descargas">Abrir descargas</button>
      </div>
    </section>`;
  }

  function settingsCuenta() {
    return `<div class="settings-grid nf-settings-grid">
      <section class="setting-card setting-lang">
        <header class="setting-head"><span class="setting-ic">${ic('globe')}</span><div><h2>Idioma</h2><p>Idioma de la portada, las recomendaciones y los metadatos.</p></div></header>
        <div class="setting-body">
          <div class="form-field"><label for="nf-lang-select">Idioma de la cuenta</label><div class="select-wrap"><select id="nf-lang-select" class="nf-select" data-pref="accountLang" aria-label="Idioma de la cuenta"><option selected>Español (España)</option><option>Español (Latinoamérica)</option><option>English</option></select></div></div>
          <button class="btn btn-primary btn-sm press" type="button" data-action="toast:Idioma guardado">Guardar idioma ${ic('arrow-right')}</button>
        </div>
      </section>
      <section class="setting-card setting-nav">
        <header class="setting-head"><span class="setting-ic">${ic('layers')}</span><div><h2>Navegación</h2><p>Cómo se muestran los canales y dónde empieza la app.</p></div></header>
        <div class="setting-body">
          <div class="field-group"><span class="field-label" id="nf-nav-view-label">Vista de canales</span>
            <div class="seg-cards" role="group" aria-labelledby="nf-nav-view-label">
              <button class="seg-card press is-active" type="button" aria-pressed="true" data-action="toast:Vista de canales guardada">${ic('grid')}<span>Cuadrícula</span></button>
              <button class="seg-card press" type="button" aria-pressed="false" data-action="toast:Vista de canales guardada">${ic('list')}<span>Lista</span></button>
              <button class="seg-card press" type="button" aria-pressed="false" data-action="toast:Vista de canales guardada">${ic('calendar')}<span>Guía TV</span></button>
            </div>
          </div>
          <div class="form-field"><label for="nf-start-select">Sección inicial</label><div class="select-wrap"><select id="nf-start-select" class="nf-select" data-pref="startSection" aria-label="Sección inicial"><option value="home" selected>Inicio</option><option value="live">En directo</option><option value="movie">Películas</option><option value="series">Series</option></select></div></div>
        </div>
      </section>
      <section class="setting-card setting-progress">
        <header class="setting-head"><span class="setting-ic">${ic('clock')}</span><div><h2>Progreso</h2><p>Elige dónde se guarda lo que ves.</p></div></header>
        <div class="setting-body">
          <div class="radio-group" role="radiogroup" aria-label="Dónde guardar el progreso">
            <button class="radio-row press is-active" type="button" role="radio" aria-checked="true" data-action="toast:Progreso en Trakt (simulado)"><span class="radio-dot" aria-hidden="true"></span><span class="radio-copy"><strong>Trakt</strong><small>Sincroniza tu historial con Trakt</small></span></button>
            <button class="radio-row press" type="button" role="radio" aria-checked="false" data-action="toast:Progreso solo en WalacTV (simulado)"><span class="radio-dot" aria-hidden="true"></span><span class="radio-copy"><strong>WalacTV</strong><small>Solo en esta cuenta, sin servicios externos</small></span></button>
          </div>
          <div class="subpanel"><div class="subpanel-row"><span class="status-pill is-ok"><span class="live-dot"></span> Vinculado</span><span>Cuenta de Trakt conectada</span></div><div class="subpanel-actions"><button class="btn btn-ghost btn-sm press" type="button" data-action="toast:Comprobando Trakt…">Comprobar Trakt</button><button class="link-btn press" type="button" data-action="toast:Trakt desconectado (simulado)">Desconectar</button></div></div>
        </div>
      </section>
      <section class="setting-card setting-source">
        <header class="setting-head"><span class="setting-ic">${ic('shield')}</span><div><h2>Fuente y sesión</h2><p>Tu lista privada se guarda cifrada en el servidor.</p></div></header>
        <div class="setting-body">
          <div class="source-row"><span class="source-mark" aria-hidden="true">${ic('layers')}</span><div class="source-copy"><strong>Lista privada</strong><small>Fuente guardada y cifrada · Solo visible para tu cuenta</small></div><span class="status-pill is-ok"><span class="live-dot"></span> Conectada</span></div>
          <div class="source-actions"><button class="btn btn-ghost btn-sm press" type="button" data-action="toast:Reconectando fuente…">${ic('refresh')} Reconectar</button><button class="btn btn-danger btn-sm press" type="button" data-action="toast:Eliminar fuente pide confirmación">${ic('trash')} Eliminar fuente</button></div>
          <div class="session-row"><span class="avatar" aria-hidden="true">AL</span><div class="session-copy"><strong>Alex</strong><small>Sesión iniciada en este dispositivo</small></div><button class="btn btn-ghost btn-sm press" type="button" data-action="toast:Cerrar sesión (simulado)">${ic('logout')} Cerrar sesión</button></div>
        </div>
      </section>
    </div>`;
  }

  /* ============================================================
     AVISOS · EVENTOS · DESCARGAS
     ============================================================ */
  function noticesHTML() {
    const unread = unreadCount();
    const filters = [['all', 'Todos'], ['episode', 'Series'], ['event', 'Eventos'], ['release', 'Estrenos']];
    const list = S.notifications.filter((n) => S.notifFilter === 'all' || n.type === S.notifFilter);
    const groups = ['Hoy', 'Esta semana'].map((group) => {
      const items = list.filter((n) => n.group === group);
      if (!items.length) return '';
      const rows = items.map((n) => `<article class="nf-notice-row${n.unread ? ' is-unread' : ''}">
        <span class="nf-notice-icon" aria-hidden="true">${ic(noticeIcon(n.type))}</span>
        <div class="nf-notice-copy">
          <span class="nf-notice-type">${n.type === 'episode' ? 'Serie' : n.type === 'event' ? 'Evento' : 'Estreno'}</span>
          <strong>${esc(n.title)}</strong>
          <p>${esc(n.body)}</p>
          <button class="nf-notice-action press" type="button" data-action="notice-open:${esc(n.id)}">${esc(n.action)} ${ic('arrow-right')}</button>
        </div>
        <span class="nf-notice-time">${esc(n.time)}</span>
      </article>`).join('');
      return `<section class="nf-notice-group" aria-label="${group}"><header class="nf-notice-group-title"><h2>${group}</h2><span>${items.length}</span></header>${rows}</section>`;
    }).join('');
    return `<div class="page nf-notices-page">
      <header class="page-head">
        <div class="page-head-copy"><p class="nf-serif-kicker">Lo que ha llegado</p><h1 class="page-title">Avisos</h1><p class="page-sub">${unread ? `${unread} sin leer · ` : ''}Series, eventos y estrenos que sigues.</p></div>
        <div class="page-head-tools">
          <button class="link-btn press" type="button" data-action="open-settings:avisos">${ic('sliders')} Preferencias</button>
          <button class="btn btn-ghost btn-sm press" type="button" data-action="mark-all-read"${unread ? '' : ' disabled'}>${ic('check')} Marcar todo como leído</button>
        </div>
      </header>
      <div class="filter-row" role="group" aria-label="Filtrar avisos">${filters.map(([k, l]) => `<button class="filter-chip press${S.notifFilter === k ? ' is-active' : ''}" type="button" data-action="notice-filter:${k}" aria-pressed="${S.notifFilter === k}">${l}</button>`).join('')}</div>
      <div class="nf-notice-groups">${groups || `<div class="nf-empty"><strong>Sin avisos por aquí</strong><p>Cuando haya novedades de lo que sigues aparecerán en este espacio.</p><button class="link-btn press" type="button" data-action="notice-filter:all">Ver todos</button></div>`}</div>
    </div>`;
  }

  function eventsHTML() {
    const days = ['Todos', 'Hoy', 'Mañana'];
    const rows = S.events.filter((ev) => S.eventDay === 'Todos' || ev.day === S.eventDay).map((ev) => {
      const on = !!S.reminders['event:' + ev.id];
      return `<article class="nf-event-row">
        <div class="nf-event-time"><strong>${esc(ev.time)}</strong><small>${esc(ev.day)}</small></div>
        <div class="nf-event-main">
          <p class="nf-mono-label">${esc(ev.sport)} · ${esc(ev.competition)}</p>
          <h2 class="nf-event-title">${esc(ev.teams)}</h2>
          <p class="nf-event-channel"><b>${esc(ev.channel)}</b> · ${esc(ev.quality)} · disponible en tu fuente</p>
        </div>
        <div class="nf-event-actions">
          <button class="btn btn-ghost btn-sm press${on ? ' is-on' : ''}" type="button" data-action="event-reminder:${esc(ev.id)}" aria-pressed="${on}">${ic(on ? 'check' : 'bell')} ${on ? 'Recordatorio activado' : 'Recordármelo'}</button>
          <button class="link-btn nf-ics-link press" type="button" data-action="ics:event:${esc(ev.id)}">${ic('calendar')} Añadir al calendario (.ics)</button>
        </div>
      </article>`;
    }).join('');
    const remembered = S.events.filter((ev) => S.reminders['event:' + ev.id]).length;
    return `<div class="page nf-events-page">
      <header class="page-head">
        <div class="page-head-copy"><p class="nf-serif-kicker">Cartelera</p><h1 class="page-title">Eventos</h1><p class="page-sub">Marca los que no quieres perderte; te avisamos antes de que empiecen.</p></div>
        <div class="page-head-tools"><span class="status-pill is-ok">${ic('bell')} ${remembered} ${remembered === 1 ? 'recordatorio activo' : 'recordatorios activos'}</span></div>
      </header>
      <div class="filter-row" role="group" aria-label="Filtrar eventos por día">${days.map((d) => `<button class="filter-chip press${S.eventDay === d ? ' is-active' : ''}" type="button" data-action="event-day:${d}" aria-pressed="${S.eventDay === d}">${d}</button>`).join('')}</div>
      <div class="nf-events-list">${rows || `<div class="nf-empty"><strong>No hay eventos para ese día</strong><p>Prueba con «Todos» para ver la cartelera completa.</p></div>`}</div>
      <div class="nf-note nf-settings-note">${ic('calendar')}<span>Los recordatorios se avisan en la app y llegan al dispositivo si activaste las notificaciones. «Añadir al calendario (.ics)» descarga el evento para tu calendario.</span></div>
    </div>`;
  }

  function downloadsHTML() {
    const items = S.downloads;
    const rows = items.map((d) => {
      const item = itemById(d.itemId);
      const art = item ? A.wideArt(item) : '';
      const done = d.status === 'done';
      return `<article class="nf-dl-row">
        <span class="nf-dl-art" aria-hidden="true">${art}</span>
        <div class="nf-dl-copy">
          <h3>${esc(d.title)}</h3>
          <p>${esc(d.context)}</p>
          <div class="nf-dl-meta"><span>${esc(d.quality)}</span><span>${esc(d.size)}</span>${done ? `<span class="nf-dl-status">${ic('check-circle')} Disponible sin conexión</span>` : ''}</div>
          ${done ? '' : `<div class="nf-dl-progress"><div class="nf-dl-progress-head"><span>Descargando…</span><strong>${d.progress}%</strong></div>${bar(d.progress)}</div>`}
        </div>
        <div class="nf-dl-actions">
          ${done
            ? `<button class="nf-icon-btn press" type="button" data-action="delete-download:${esc(d.id)}" aria-label="Borrar ${esc(d.title)} de este dispositivo">${ic('trash')}</button>`
            : `<button class="btn btn-ghost btn-sm press" type="button" data-action="cancel-download:${esc(d.id)}">Cancelar</button>`}
        </div>
      </article>`;
    }).join('');
    return `<div class="page nf-downloads-page">
      <header class="page-head">
        <div class="page-head-copy"><p class="nf-serif-kicker">Sin conexión · experimental</p><h1 class="page-title">Descargas</h1><p class="page-sub">Títulos guardados solo en este dispositivo. Se borran al cerrar sesión.</p></div>
        <div class="page-head-tools"><span class="status-pill">${ic('phone')} Este dispositivo</span></div>
      </header>
      <section class="nf-storage-card" aria-label="Almacenamiento usado">
        <div class="nf-storage-copy"><strong>${esc(F.storage.used)} de ${esc(F.storage.total)}</strong><small>Almacenamiento usado por descargas</small></div>
        <div class="nf-storage-bar" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${F.storage.percent}" aria-label="Almacenamiento usado"><i style="width:${F.storage.percent}%"></i></div>
      </section>
      ${items.length ? `<div class="nf-dl-list">${rows}</div>` : `<div class="nf-empty"><strong>No hay descargas</strong><p>Puedes guardar una película o un episodio desde su ficha para verlo sin conexión.</p><button class="link-btn press" type="button" data-action="open-screen:detalle-pelicula">Ver una película</button></div>`}
      <div class="nf-dl-options">
        <div class="nf-note">${ic('alert')}<span>Función exploratoria: las descargas consumen conexiones de tu proveedor y espacio del navegador. Antes de activarla hay que validar límites, caducidad y almacenamiento por dispositivo.</span></div>
      </div>
    </div>`;
  }

  /* ============================================================
     MODALES
     ============================================================ */
  function trailerDialogHTML() {
    const kind = S.modal.kind === 'movie' ? 'movie' : 'series';
    const info = F.trailer[kind];
    const item = kind === 'movie' ? itemById(S.detailMovie) : itemById(S.detailSeries);
    const playing = S.trailerPlaying;
    return `<div class="nf-overlay" role="presentation">
      <div class="nf-overlay-scrim" data-action="close-modal"></div>
      <section class="nf-dialog nf-trailer-dialog" role="dialog" aria-modal="true" aria-labelledby="nf-trailer-title">
        <header class="nf-dialog-head">
          <div><p class="nf-serif-kicker">Cine dentro del cine</p><h2 id="nf-trailer-title">Tráiler</h2></div>
          <button class="nf-icon-btn press" type="button" data-action="close-modal" aria-label="Cerrar tráiler">${ic('close')}</button>
        </header>
        <div class="nf-trailer-frame${playing ? ' is-playing' : ''}">
          ${item ? A.wideArt(item) : ''}
          <button class="nf-trailer-play press" type="button" data-action="trailer-toggle" aria-label="${playing ? 'Pausar tráiler' : 'Reproducir tráiler'}">${ic(playing ? 'pause' : 'play')}</button>
          <span class="nf-trailer-state">${playing ? 'Reproduciendo tráiler (simulado)' : 'Tráiler bajo demanda · pulsa para reproducir'}</span>
          <span class="nf-trailer-progress"><i style="width:${playing ? '42%' : '0%'}"></i></span>
        </div>
        <div class="nf-trailer-meta"><strong>${esc(info.title)}</strong><span>${esc(info.source)} · ${esc(info.duration)}</span></div>
        <p class="nf-trailer-note">${esc(info.note)}</p>
        <footer class="nf-dialog-foot">
          <button class="btn btn-ghost press" type="button" data-action="close-modal">Cerrar</button>
          <button class="btn btn-primary press" type="button" data-action="toast:El tráiler se abriría en una pestaña nueva (simulado)">Abrir fuera</button>
        </footer>
      </section>
    </div>`;
  }

  function addListDialogHTML() {
    const item = itemById(S.modal.itemId);
    const rows = S.lists.map((list) => {
      const inList = list.items.includes(S.modal.itemId);
      const first = list.items.map(itemById).filter(Boolean).slice(0, 1)[0];
      return `<button class="nf-list-choice-row press${inList ? ' is-on' : ''}" type="button" role="checkbox" aria-checked="${inList}" data-action="toggle-modal-list:${esc(list.id)}">
        <span class="nf-choice-check" aria-hidden="true">${ic('check')}</span>
        <span class="nf-choice-copy"><span class="nf-choice-name">${esc(list.title)}</span><span class="nf-choice-meta">${list.items.length} ${list.items.length === 1 ? 'título' : 'títulos'}${list.note ? ` · ${esc(list.note)}` : ''}</span></span>
        <span class="nf-choice-cover" aria-hidden="true">${first ? miniPoster(first) : ''}</span>
      </button>`;
    }).join('');
    return `<div class="nf-overlay" role="presentation">
      <div class="nf-overlay-scrim" data-action="close-modal"></div>
      <section class="nf-dialog" role="dialog" aria-modal="true" aria-labelledby="nf-add-list-title">
        <header class="nf-dialog-head">
          <div><p class="nf-serif-kicker">Tu archivo</p><h2 id="nf-add-list-title">Añadir a lista</h2></div>
          <button class="nf-icon-btn press" type="button" data-action="close-modal" aria-label="Cerrar">${ic('close')}</button>
        </header>
        <p class="nf-dialog-lead">${item ? `Elige dónde guardar «${esc(item.title)}».` : 'Elige una lista.'}</p>
        <div class="nf-list-choice">${rows}</div>
        <button class="nf-new-list-link press" type="button" data-action="new-list-from-add">${ic('plus')} Crear lista nueva</button>
        <footer class="nf-dialog-foot"><button class="btn btn-primary press" type="button" data-action="close-modal">Listo</button></footer>
      </section>
    </div>`;
  }

  function newListDialogHTML() {
    const edit = S.modal.editId ? S.lists.find((l) => l.id === S.modal.editId) : null;
    const title = edit ? 'Editar lista' : 'Nueva lista';
    return `<div class="nf-overlay" role="presentation">
      <div class="nf-overlay-scrim" data-action="close-modal"></div>
      <section class="nf-dialog" role="dialog" aria-modal="true" aria-labelledby="nf-new-list-title">
        <header class="nf-dialog-head">
          <div><p class="nf-serif-kicker">${edit ? 'Tus listas' : 'Colecciona a tu manera'}</p><h2 id="nf-new-list-title">${title}</h2></div>
          <button class="nf-icon-btn press" type="button" data-action="close-modal" aria-label="Cerrar">${ic('close')}</button>
        </header>
        <p class="nf-dialog-lead">${edit ? 'Cambia el nombre o la nota. Los títulos se conservan.' : 'Ponle un nombre fácil de recordar. Podrás añadir títulos desde cualquier ficha.'}</p>
        <div class="nf-form">
          <div class="nf-field"><label for="nf-new-list-name">Nombre</label><input id="nf-new-list-name" class="nf-input" type="text" maxlength="60" placeholder="Sábado de terror" value="${edit ? esc(edit.title) : ''}" autocomplete="off"></div>
          <div class="nf-field"><label for="nf-new-list-note">Nota (opcional)</label><input id="nf-new-list-note" class="nf-input" type="text" maxlength="90" placeholder="Para cuando la casa duerme" value="${edit ? esc(edit.note) : ''}" autocomplete="off"></div>
        </div>
        <footer class="nf-dialog-foot">
          <button class="btn btn-ghost press" type="button" data-action="close-modal">Cancelar</button>
          <button class="btn btn-primary press" type="button" data-action="create-list">${edit ? 'Guardar cambios' : 'Crear lista'}</button>
        </footer>
      </section>
    </div>`;
  }

  function addTitlesDialogHTML() {
    const list = S.lists.find((l) => l.id === S.modal.listId);
    if (!list) return '';
    const catalogue = [...D.movies, ...D.series];
    const rows = catalogue.map((item) => {
      const inList = list.items.includes(item.id);
      const isSeries = !!item.episodes;
      return `<button class="nf-list-choice-row press${inList ? ' is-on' : ''}" type="button" role="checkbox" aria-checked="${inList}" data-action="toggle-list-title:${esc(list.id)}:${esc(item.id)}">
        <span class="nf-choice-check" aria-hidden="true">${ic('check')}</span>
        <span class="nf-choice-copy"><span class="nf-choice-name">${esc(item.title)}</span><span class="nf-choice-meta">${isSeries ? 'Serie' : 'Película'} · ${item.year} · ${esc(item.genre)}</span></span>
        <span class="nf-choice-cover" aria-hidden="true">${miniPoster(item)}</span>
      </button>`;
    }).join('');
    return `<div class="nf-overlay" role="presentation">
      <div class="nf-overlay-scrim" data-action="close-modal"></div>
      <section class="nf-dialog" role="dialog" aria-modal="true" aria-labelledby="nf-add-titles-title">
        <header class="nf-dialog-head">
          <div><p class="nf-serif-kicker">${esc(list.title)}</p><h2 id="nf-add-titles-title">Añadir títulos</h2></div>
          <button class="nf-icon-btn press" type="button" data-action="close-modal" aria-label="Cerrar">${ic('close')}</button>
        </header>
        <p class="nf-dialog-lead">Toca los que quieras sumar; se guardan al instante en la lista.</p>
        <div class="nf-list-choice nf-add-titles-list">${rows}</div>
        <footer class="nf-dialog-foot"><button class="btn btn-primary press" type="button" data-action="close-modal">Listo</button></footer>
      </section>
    </div>`;
  }

  function tracksDialogHTML() {
    const audioOptions = [['es', 'Español · 5.1'], ['en', 'Inglés · original'], ['desc', 'Español · audiodescripción']];
    const subOptions = [['off', 'Desactivados'], ['es-forced', 'Español (forzado)'], ['es', 'Español'], ['en', 'Inglés']];
    return `<div class="nf-overlay" role="presentation">
      <div class="nf-overlay-scrim" data-action="close-modal"></div>
      <section class="nf-dialog nf-tracks-dialog" role="dialog" aria-modal="true" aria-labelledby="nf-tracks-title">
        <header class="nf-dialog-head">
          <div><p class="nf-serif-kicker">Audio y subtítulos</p><h2 id="nf-tracks-title">Pistas</h2></div>
          <button class="nf-icon-btn press" type="button" data-action="close-modal" aria-label="Cerrar">${ic('close')}</button>
        </header>
        <div class="nf-track-group"><h3>Audio</h3>${audioOptions.map(([v, l]) => `<button class="nf-track-option press${S.audioTrack === v ? ' is-on' : ''}" type="button" data-action="set-track:audio:${v}" aria-pressed="${S.audioTrack === v}"><span>${l}</span>${ic('check')}</button>`).join('')}</div>
        <div class="nf-track-group"><h3>Subtítulos</h3>${subOptions.map(([v, l]) => `<button class="nf-track-option press${S.subTrack === v ? ' is-on' : ''}" type="button" data-action="set-track:sub:${v}" aria-pressed="${S.subTrack === v}"><span>${l}</span>${ic('check')}</button>`).join('')}</div>
        <footer class="nf-dialog-foot">
          <button class="link-btn press" type="button" data-action="open-settings:reproduccion">${ic('sliders')} Estilo de subtítulos</button>
          <button class="btn btn-primary press" type="button" data-action="close-modal">Listo</button>
        </footer>
      </section>
    </div>`;
  }

  function modalHTML() {
    if (!S.modal) return '';
    if (S.modal.type === 'search') return U.searchOverlay('');
    if (S.modal.type === 'trailer') return trailerDialogHTML();
    if (S.modal.type === 'add-list') return addListDialogHTML();
    if (S.modal.type === 'new-list') return newListDialogHTML();
    if (S.modal.type === 'add-titles') return addTitlesDialogHTML();
    if (S.modal.type === 'tracks') return tracksDialogHTML();
    return '';
  }

  /* ============================================================
     SHELL Y RENDER
     ============================================================ */
  const NAV = [
    { id: 'home', screen: 'inicio', label: 'Inicio', icon: 'home' },
    { id: 'live', screen: 'live', label: 'Directo', icon: 'live' },
    { id: 'eventos', screen: 'eventos', label: 'Eventos', icon: 'calendar' },
    { id: 'movies', screen: 'movies', label: 'Películas', icon: 'movie' },
    { id: 'series', screen: 'series', label: 'Series', icon: 'series' },
    { id: 'favorites', screen: 'biblioteca', label: 'Mi lista', icon: 'heart' },
    { id: 'settings', screen: 'ajustes-reproduccion', label: 'Ajustes', icon: 'settings' },
  ];
  function navLink(item, nav, cls) {
    const on = nav === item.id;
    return `<a class="${cls} press${on ? ' is-active' : ''}" href="#${item.screen}" data-nav="${item.screen}" data-nav-id="${item.id}"${on ? ' aria-current="page"' : ''}>${ic(item.icon)}<span>${item.label}</span>${item.id === 'live' && cls.includes('rail') ? '<i class="live-dot nav-live"></i>' : ''}</a>`;
  }
  function mobileChrome(nav) {
    const unread = unreadCount();
    const items = NAV.slice(0, 6).map((i) => navLink(i, nav, 'm-nav-link')).join('');
    return `<header class="m-top">
      <a class="brand" href="#inicio" data-nav="inicio" data-nav-id="home" aria-label="WalacTV, ir a Inicio">${brand()}</a>
      <div class="m-top-tools">
        <button class="m-icon press" type="button" data-action="search-open" aria-label="Buscar">${ic('search')}</button>
        <button class="m-icon m-bell press" type="button" data-action="open-screen:avisos" aria-label="Avisos${unread ? `, ${unread} sin leer` : ''}">${ic('bell')}${unread ? `<span class="nf-unread-dot">${unread}</span>` : ''}</button>
        <button class="m-icon press" type="button" data-action="open-screen:ajustes-reproduccion" aria-label="Ajustes">${ic('settings')}</button>
        <button class="m-avatar press" type="button" data-action="open-screen:ajustes-cuenta" aria-label="Cuenta de Alex">${avatar()}</button>
      </div>
    </header>
    <nav class="m-nav" aria-label="Navegación principal">${items}</nav>`;
  }
  function shell(nav, content) {
    const unread = unreadCount();
    const main = NAV.filter((i) => i.id !== 'settings').map((i) => navLink(i, nav, 'rail-link')).join('');
    return `<div class="shell shell-a">
      <aside class="rail">
        <a class="brand rail-brand" href="#inicio" data-nav="inicio" data-nav-id="home" aria-label="WalacTV, ir a Inicio">${brand()}</a>
        <button class="rail-search press" type="button" data-action="search-open">${ic('search')}<span>Buscar</span><kbd>Ctrl K</kbd></button>
        <nav class="rail-nav" aria-label="Navegación principal">${main}<span class="rail-rule" aria-hidden="true"></span>${navLink(NAV[NAV.length - 1], nav, 'rail-link')}</nav>
        <div class="rail-foot">
          <div class="rail-source"><span class="live-dot"></span><div><strong>Fuente conectada</strong><span>Lista privada</span></div><button class="rail-bell press" type="button" data-action="open-screen:avisos" aria-label="Avisos${unread ? `, ${unread} sin leer` : ''}">${ic('bell')}${unread ? `<span class="nf-unread-dot">${unread}</span>` : ''}</button></div>
          <div class="rail-user"><span class="avatar" aria-hidden="true">AL</span><div><strong>Alex</strong><span>Cuenta local</span></div><button class="rail-logout press" type="button" data-action="toast:Cerrar sesión (simulado)" aria-label="Cerrar sesión">${ic('logout')}</button></div>
        </div>
      </aside>
      ${mobileChrome(nav)}
      <div class="screen">${content}</div>
    </div>`;
  }

  function currentContent() {
    const s = S.screen;
    if (s === 'inicio' || s === 'inicio-menu') {
      if (s === 'inicio-menu') S.openMenuId = 'the-bear';
      return { nav: 'home', html: homeHTML() };
    }
    if (s === 'inicio-editar') return { nav: 'home', html: homeEditHTML() };
    if (s === 'antojo') return { nav: 'home', html: homeHTML() };
    if (s === 'biblioteca') return { nav: 'favorites', html: libraryHTML('favorites') };
    if (s === 'historial') return { nav: 'favorites', html: libraryHTML('history') };
    if (s === 'listas') return { nav: 'favorites', html: libraryHTML('lists') };
    if (s === 'lista-detalle') return { nav: 'favorites', html: listDetailHTML() };
    if (s === 'detalle-serie') return { nav: 'series', html: detailHTML('series', S.detailSeries) };
    if (s === 'detalle-pelicula') return { nav: 'movies', html: detailHTML('movie', S.detailMovie) };
    if (s === 'reproductor') return { raw: playerHTML('reproductor') };
    if (s === 'reproductor-siguiente') return { raw: playerHTML('siguiente') };
    if (s === 'reproductor-sigues') return { raw: playerHTML('sigues') };
    if (s.startsWith('ajustes-')) return { nav: 'settings', html: settingsShell(s.replace('ajustes-', '')) };
    if (s === 'avisos') return { nav: '', html: noticesHTML() };
    if (s === 'eventos') return { nav: 'eventos', html: eventsHTML() };
    if (s === 'descargas') return { nav: 'favorites', html: downloadsHTML() };
    return { nav: 'home', html: homeHTML() };
  }

  function render(keepScroll) {
    const oldScreen = app.querySelector('.screen');
    const prevTop = keepScroll && oldScreen ? oldScreen.scrollTop : 0;
    app.dataset.dir = 'a';
    app.dataset.pal = 'coral';
    const out = currentContent();
    const base = out.raw != null ? out.raw : shell(out.nav, out.html);
    const overlays = (S.modal ? modalHTML() : '') + (S.screen === 'antojo' ? moodDialogHTML() : '');
    app.innerHTML = base + overlays;
    const newScreen = app.querySelector('.screen');
    if (newScreen) newScreen.scrollTop = keepScroll ? prevTop : 0;
    buildToolbar();
    syncURL();
    if (toastState.text) paintToast();
    if (S.modal && S.modal.type === 'search') {
      const input = app.querySelector('[data-search-input]');
      if (input) setTimeout(() => input.focus({ preventScroll: true }), 20);
    }
  }

  /* ---------- barra del prototipo ---------- */
  const screenSel = document.getElementById('screenSel');
  const viewSeg = document.getElementById('viewSeg');
  const fullBtn = document.getElementById('fullBtn');
  function buildToolbar() {
    screenSel.innerHTML = SCREEN_ITEMS.map(([id, label]) => `<option value="${id}"${S.screen === id ? ' selected' : ''}>${label}</option>`).join('');
    viewSeg.innerHTML = VIEWS.map(([id, label]) => `<button type="button" data-view="${id}" aria-pressed="${S.view === id}">${label}</button>`).join('');
    frame.dataset.view = S.view;
  }
  function syncURL() {
    const p = new URLSearchParams();
    p.set('screen', S.screen); p.set('view', S.view);
    history.replaceState(null, '', '?' + p.toString());
  }
  screenSel.addEventListener('change', () => {
    S.screen = screenSel.value;
    S.modal = null; S.openMenuId = null; S.trailerPlaying = false;
    if (S.screen === 'antojo') { /* mood dialog */ }
    if (S.screen === 'reproductor' || S.screen === 'reproductor-siguiente' || S.screen === 'reproductor-sigues') { S.skipPromptHidden = false; S.playing = S.screen !== 'reproductor-sigues'; }
    if (S.screen === 'inicio') S.openMenuId = null;
    render(false);
  });
  viewSeg.addEventListener('click', (e) => {
    const b = e.target.closest('button[data-view]'); if (!b) return;
    S.view = b.dataset.view; frame.dataset.view = S.view; render(true);
  });
  fullBtn.addEventListener('click', () => {
    const on = document.body.classList.toggle('is-full');
    fullBtn.textContent = on ? 'Salir de pantalla completa' : 'Pantalla completa';
  });

  /* ---------- toast ---------- */
  const toastState = { text: '', on: false, timer: null };
  function paintToast() {
    if (!toastState.text) return;
    let t = app.querySelector('.toast');
    if (!t) { t = document.createElement('div'); t.className = 'toast'; t.setAttribute('role', 'status'); app.appendChild(t); }
    t.textContent = toastState.text;
    t.classList.toggle('is-on', toastState.on);
  }
  function showToast(msg) {
    toastState.text = msg;
    toastState.on = true;
    clearTimeout(toastState.timer);
    paintToast();
    toastState.timer = setTimeout(() => {
      toastState.on = false;
      const t = app.querySelector('.toast');
      if (t) t.classList.remove('is-on');
    }, 2400);
  }

  /* ---------- acciones ---------- */
  function togglePref(key) {
    S.prefs[key] = !S.prefs[key];
    render(true);
    if (key === 'pushEnabled') showToast(S.prefs.pushEnabled ? 'Notificaciones activadas en este dispositivo' : 'Notificaciones desactivadas');
    if (key === 'quietHours' || key === 'autoplayNext') showToast('Preferencia guardada');
  }

  function handleDetail(kind, id) {
    S.modal = null; S.openMenuId = null; S.trailerPlaying = false;
    if (kind === 'series') { S.detailSeries = id; S.screen = 'detalle-serie'; }
    else { S.detailMovie = id; S.screen = 'detalle-pelicula'; }
    render(false);
  }

  function handleAction(action, el, e) {
    const parts = action.split(':');
    const verb = parts[0]; const a = parts[1]; const b = parts[2];
    switch (verb) {
      case 'toast': showToast(action.slice(6)); break;
      case 'open-screen': handleOpenScreen(action.slice('open-screen:'.length)); break;
      case 'library-tab':
        if (a === 'favorites') go('biblioteca'); else if (a === 'history') go('historial'); else go('listas'); break;
      case 'open-list': S.activeList = a; go('lista-detalle'); break;
      case 'detail': handleDetail(a, b); break;
      case 'detail-back': go('inicio'); break;
      case 'player-vod': S.playerItem = a; S.playing = true; S.skipPromptHidden = false; S.modal = null; S.screen = 'reproductor'; render(false); break;
      case 'toggle-menu': S.openMenuId = S.openMenuId === a ? null : a; S.screen = 'inicio'; render(true); break;
      case 'feedback': {
        const f = S.feedback[a] || (S.feedback[a] = {});
        if (b === 'like') { f.like = !f.like; if (f.like) f.dislike = false; showToast(f.like ? 'Me gusta guardado' : 'Me gusta quitado'); }
        if (b === 'seen') { f.seen = true; showToast('Marcada como vista'); }
        if (b === 'dismiss') { f.dismissed = true; S.openMenuId = null; const item = itemById(a); showToast(`No volveremos a recomendarte ${item ? item.title : 'este título'}`); }
        render(true); break;
      }
      case 'reaction': {
        const f = S.feedback[a] || (S.feedback[a] = {});
        if (b === 'like') { f.like = !f.like; if (f.like) f.dislike = false; showToast(f.like ? 'Me gusta guardado' : 'Me gusta quitado'); }
        if (b === 'dislike') { f.dislike = !f.dislike; if (f.dislike) f.like = false; showToast(f.dislike ? 'No volveremos a priorizarlo' : 'Preferencia quitada'); }
        render(true); break;
      }
      case 'close-mood': go('inicio'); break;
      case 'select-mood': S.moodId = a; render(true); break;
      case 'mood-duration': S.moodDuration = a; render(true); break;
      case 'mood-shuffle': {
        const idx = F.moods.findIndex((m) => m.id === S.moodId);
        S.moodId = F.moods[(idx + 1) % F.moods.length].id;
        render(true); break;
      }
      case 'close-modal': S.modal = null; S.trailerPlaying = false; render(true); break;
      case 'open-trailer': S.modal = { type: 'trailer', kind: a }; S.trailerPlaying = false; render(true); break;
      case 'trailer-toggle': S.trailerPlaying = !S.trailerPlaying; render(true); break;
      case 'add-to-list': S.modal = { type: 'add-list', itemId: a }; render(true); break;
      case 'toggle-modal-list': {
        const list = S.lists.find((l) => l.id === a); if (!list || !S.modal || !S.modal.itemId) break;
        const id = S.modal.itemId;
        list.items = list.items.includes(id) ? list.items.filter((x) => x !== id) : [...list.items, id];
        render(true); break;
      }
      case 'new-list-from-add': S.modal = { type: 'new-list', addItemId: S.modal && S.modal.itemId }; render(true); break;
      case 'new-list': S.modal = { type: 'new-list' }; render(true); break;
      case 'edit-list': S.modal = { type: 'new-list', editId: a }; render(true); break;
      case 'create-list': {
        const nameEl = app.querySelector('#nf-new-list-name'); const noteEl = app.querySelector('#nf-new-list-note');
        const name = nameEl ? nameEl.value.trim() : ''; const note = noteEl ? noteEl.value.trim() : '';
        if (!name) { showToast('Ponle un nombre a la lista'); if (nameEl) nameEl.focus(); break; }
        if (S.modal.editId) {
          const list = S.lists.find((l) => l.id === S.modal.editId);
          if (list) { list.title = name; list.note = note; }
          showToast('Lista actualizada');
        } else {
          const id = 'list-' + Date.now();
          const items = S.modal.addItemId ? [S.modal.addItemId] : [];
          S.lists.unshift({ id, title: name, note: note || 'Lista personal', createdLabel: 'Creada hoy', cover: [], items });
          if (S.modal.addItemId) showToast('Lista creada y título añadido');
          else showToast('Lista creada');
        }
        S.modal = null; render(true); break;
      }
      case 'add-titles': S.modal = { type: 'add-titles', listId: a }; render(true); break;
      case 'toggle-list-title': {
        const list = S.lists.find((l) => l.id === a); if (!list) break;
        const id = b; list.items = list.items.includes(id) ? list.items.filter((x) => x !== id) : [...list.items, id];
        render(true); break;
      }
      case 'remove-list-item': {
        const list = S.lists.find((l) => l.id === a); if (!list) break;
        list.items = list.items.filter((x) => x !== b);
        showToast('Título quitado de la lista'); render(true); break;
      }
      case 'remove-fav': {
        if (D.favorites.items.includes(a)) { if (!S.favRemoved.includes(a)) S.favRemoved.push(a); }
        else if (D.favorites.channels.includes(a)) { D.favorites.channels = D.favorites.channels.filter((x) => x !== a); }
        S.favAdded = S.favAdded.filter((x) => x !== a);
        showToast('Quitado de Mi lista'); render(true); break;
      }
      case 'toggle-fav': {
        if (isFavorite(a)) {
          if (D.favorites.items.includes(a)) { if (!S.favRemoved.includes(a)) S.favRemoved.push(a); } else S.favAdded = S.favAdded.filter((x) => x !== a);
          showToast('Quitado de Mi lista');
        } else {
          if (D.favorites.items.includes(a)) S.favRemoved = S.favRemoved.filter((x) => x !== a); else if (!S.favAdded.includes(a)) S.favAdded.push(a);
          showToast('Añadido a Mi lista');
        }
        render(true); break;
      }
      case 'fav-filter': S.favFilter = a; render(true); break;
      case 'fav-clear': S.favFilter = 'all'; S.favQuery = ''; render(false); showToast('Filtros limpiados'); break;
      case 'hist-filter': S.histFilter = a; render(true); break;
      case 'history-remove': if (!S.histRemoved.includes(a)) S.histRemoved.push(a); showToast('Quitado del historial'); render(true); break;
      case 'toggle-row': {
        const row = S.editRows.find((r) => r.id === a);
        if (row && row.id !== 'continue') { row.visible = !row.visible; render(true); showToast(row.visible ? 'Fila visible en Inicio' : 'Fila oculta'); }
        break;
      }
      case 'move-row': {
        const idx = S.editRows.findIndex((r) => r.id === a); const dir = Number(b);
        const target = idx + dir;
        if (idx <= 0 || target <= 0 || target >= S.editRows.length) break;
        const tmp = S.editRows[idx]; S.editRows[idx] = S.editRows[target]; S.editRows[target] = tmp;
        render(true); break;
      }
      case 'reset-rows': S.editRows = clone(F.homeRows); render(true); showToast('Inicio restablecido'); break;
      case 'series-reminder': {
        const key = 'series:' + a; S.reminders[key] = !S.reminders[key];
        showToast(S.reminders[key] ? 'Recordatorio activado' : 'Recordatorio eliminado'); render(true); break;
      }
      case 'event-reminder': {
        const key = 'event:' + a; S.reminders[key] = !S.reminders[key];
        const ev = S.events.find((x) => x.id === a); if (ev) ev.reminded = S.reminders[key];
        showToast(S.reminders[key] ? 'Te avisaremos antes del evento' : 'Recordatorio eliminado'); render(true); break;
      }
      case 'ics': showToast('Calendario .ics descargado (simulado)'); break;
      case 'notice-filter': S.notifFilter = a; render(true); break;
      case 'mark-all-read': S.notifications.forEach((n) => { n.unread = false; }); render(true); showToast('Todo marcado como leído'); break;
      case 'notice-open': {
        const notice = S.notifications.find((n) => n.id === a); if (!notice) break;
        notice.unread = false;
        const target = notice.target || {};
        if (target.screen === 'detalle-serie') { S.detailSeries = target.id || S.detailSeries; S.screen = 'detalle-serie'; render(false); }
        else if (target.screen === 'detalle-pelicula') { S.detailMovie = target.id || S.detailMovie; S.screen = 'detalle-pelicula'; render(false); }
        else { S.screen = target.screen || 'avisos'; render(false); }
        break;
      }
      case 'open-settings': handleOpenScreen('ajustes-' + a); break;
      case 'toggle-pref': togglePref(a); break;
      case 'set-pref': S.prefs[a] = b; render(true); break;
      case 'toggle-push': togglePref('pushEnabled'); break;
      case 'test-notification': showToast('Aviso de prueba · Nuevo episodio de Separación'); break;
      case 'toggle-install': S.prefs.installed = !S.prefs.installed; render(true); showToast(S.prefs.installed ? 'WalacTV instalada (simulado)' : 'Instalación cancelada'); break;
      case 'player-toggle': S.playing = !S.playing; render(false); break;
      case 'player-back': {
        const f = find(S.playerItem) || { kind: 'series' };
        if (S.screen === 'reproductor-sigues') { S.playing = false; }
        if (f.kind === 'series') { S.screen = 'detalle-serie'; S.detailSeries = S.playerItem; } else { S.screen = 'detalle-pelicula'; S.detailMovie = S.playerItem; }
        S.modal = null; render(false); break;
      }
      case 'player-resume': S.playing = true; S.skipPromptHidden = false; go('reproductor'); break;
      case 'skip-recap': S.skipPromptHidden = true; render(false); showToast('Resumen saltado'); break;
      case 'next-now': S.playing = true; S.skipPromptHidden = false; S.screen = 'reproductor'; render(false); showToast('T02 E03 · La frontera (simulado)'); break;
      case 'next-dismiss': S.screen = 'reproductor'; render(false); showToast('Seguirás en este episodio'); break;
      case 'cycle-speed': {
        const i = SPEEDS.indexOf(S.prefs.speed); S.prefs.speed = SPEEDS[(i + 1) % SPEEDS.length];
        render(true); showToast(`Velocidad ${S.prefs.speed}`); break;
      }
      case 'open-tracks': S.modal = { type: 'tracks' }; render(true); break;
      case 'set-track': if (a === 'audio') S.audioTrack = b; else S.subTrack = b; render(true); break;
      case 'search-open': S.modal = { type: 'search' }; render(true); break;
      case 'search-close': S.modal = null; render(true); break;
      case 'delete-download': S.downloads = S.downloads.filter((d) => d.id !== a); showToast('Descarga borrada de este dispositivo'); render(true); break;
      case 'cancel-download': S.downloads = S.downloads.filter((d) => d.id !== a); showToast('Descarga cancelada'); render(true); break;
      case 'logout': showToast('Sesión cerrada (simulado)'); break;
      default: break;
    }
  }

  function handleNav(target) {
    if (target === 'inicio') return go('inicio');
    if (target === 'eventos') return go('eventos');
    if (target === 'biblioteca') return go('biblioteca');
    if (target === 'ajustes-reproduccion') return go('ajustes-reproduccion');
    if (target === 'avisos') return go('avisos');
    if (['live', 'movies', 'series', 'guide', 'login'].includes(target)) { showToast('Pantalla sin cambios en este mockup'); return; }
    go(target);
  }

  app.addEventListener('click', (e) => {
    const chip = e.target.closest('[data-search-chip]');
    if (chip && app.contains(chip)) {
      const input = app.querySelector('[data-search-input]');
      if (input) { input.value = chip.dataset.searchChip; input.dispatchEvent(new Event('input', { bubbles: true })); input.focus(); }
      return;
    }
    const navEl = e.target.closest('[data-nav]');
    if (navEl && app.contains(navEl)) { e.preventDefault(); handleNav(navEl.dataset.nav); return; }
    const actionEl = e.target.closest('[data-action]');
    if (!actionEl || !app.contains(actionEl)) return;
    if (actionEl.disabled) return;
    e.preventDefault();
    handleAction(actionEl.dataset.action, actionEl, e);
  });

  app.addEventListener('change', (e) => {
    const pref = e.target.closest('[data-pref]');
    if (pref) { S.prefs[pref.dataset.pref] = pref.value; render(true); showToast('Preferencia guardada'); return; }
    const sel = e.target.closest('[data-select="favSort"]');
    if (sel) { S.favSort = sel.value; render(true); }
  });

  app.addEventListener('input', (e) => {
    const t = e.target;
    if (t.matches('[data-search-input]')) {
      const results = app.querySelector('[data-search-results]');
      if (results) results.innerHTML = U.searchResultsHTML(t.value);
      const suggest = app.querySelector('[data-search-suggest]');
      if (suggest) suggest.hidden = t.value.trim().length > 0;
      return;
    }
    if (t.matches('[data-live-filter]')) {
      const scope = t.dataset.liveFilter; const q = norm(t.value);
      if (scope === 'favorites') S.favQuery = t.value; else S.histQuery = t.value;
      app.querySelectorAll('[data-lib-item]').forEach((el) => {
        el.hidden = !!q && !norm(el.dataset.title || '').includes(q);
      });
    }
  });

  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (S.modal) { S.modal = null; S.trailerPlaying = false; render(true); }
      else if (S.screen === 'antojo') go('inicio');
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      if (!S.modal) { S.modal = { type: 'search' }; render(true); }
    }
  });

  /* ---------- arranque ---------- */
  const params = new URLSearchParams(location.search);
  const initialScreen = params.get('screen');
  if (initialScreen && SCREEN_ITEMS.some(([id]) => id === initialScreen)) S.screen = initialScreen;
  const initialView = params.get('view');
  if (initialView && VIEWS.some(([id]) => id === initialView)) S.view = initialView;
  if (S.screen === 'inicio-menu') S.openMenuId = 'the-bear';
  if (S.screen === 'reproductor-sigues') S.playing = false;
  render(false);
})();
