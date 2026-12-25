/* WalacTV · rediseño · pantallas principales (Inicio, catálogo, ficha, Mi lista) */
(function () {
  const D = window.WTV_DATA, U = window.WTV_UI, A = window.WTV_ART;
  const { esc, ic, bar, posterCard, channelCard } = U;
  const find = (id) => D.movies.find((m) => m.id === id) || D.series.find((s) => s.id === id);

  function cwCard(c) {
    const item = find(c.id);
    return `<a class="cw-card press" href="#ver" data-action="player-vod:${c.id}" aria-label="Continuar ${esc(item.title)}">
      <span class="cw-art">${A.wideArt(item)}
        <span class="cw-badge">${esc(c.kind)}</span>
        <span class="cw-pct">${c.progress}%</span>
        <span class="cw-play" aria-hidden="true">${ic('play')}</span>
      </span>
      <span class="cw-copy">
        <strong class="cw-title">${esc(item.title)}</strong>
        <span class="cw-context">${esc(c.context)}</span>
        ${bar(c.progress, 'cw-bar')}
      </span>
    </a>`;
  }

  /* ============================ INICIO · A (Coral editorial) ============================ */
  function homeA() {
    const hero = find('interstellar');
    const cws = D.continueWatching.map(cwCard).join('');
    const movies = D.shelves[0].items.map((id) => posterCard(find(id))).join('');
    const series = D.shelves[1].items.map((id) => posterCard(find(id))).join('');
    return `<div class="page home-a">
      <header class="home-a-head">
        <div><p class="home-hello">Buenas noches, Alex</p><h1 class="page-title">Inicio</h1></div>
        <button class="search-trigger press" type="button" data-action="search">${ic('search')}<span>Buscar</span><kbd>Ctrl K</kbd></button>
      </header>

      <section class="hero-a" aria-label="Destacado">
        <div class="hero-a-art" aria-hidden="true">${A.wideArt(hero)}</div>
        <div class="hero-a-shade" aria-hidden="true"></div>
        <div class="hero-a-copy">
          <p class="hero-a-kicker">Película · 2014 · Ciencia ficción · 2 h 49 min</p>
          <h2 class="hero-a-title">Interstellar</h2>
          <p class="hero-a-desc">Con la Tierra al borde del colapso, un piloto y un pequeño equipo cruzan un agujero de gusano en busca de un nuevo hogar para la humanidad.</p>
          <div class="hero-a-cta">
            <a class="btn btn-primary" href="#ficha" data-action="detail:interstellar:movie">${ic('play')} Ver ficha</a>
            <a class="btn btn-ghost" href="#peliculas" data-nav="movies">Ver películas</a>
          </div>
        </div>
        <p class="hero-a-rating"><span class="star">${ic('star')}</span> 8,7 <span class="sep">·</span> 3 versiones</p>
      </section>

      <section class="shelf">
        <header class="shelf-head"><h2 class="shelf-title">Seguir viendo</h2><a class="shelf-link" href="#mi-lista" data-nav="favorites">Mi lista ${ic('arrow-right')}</a></header>
        <div class="cw-rail">${cws}</div>
      </section>

      <section class="shelf">
        <header class="shelf-head"><h2 class="shelf-title">Películas para esta noche</h2><a class="shelf-link" href="#peliculas" data-nav="movies">Ver todas ${ic('arrow-right')}</a></header>
        <div class="poster-row">${movies}</div>
      </section>

      <section class="shelf">
        <header class="shelf-head"><h2 class="shelf-title">Series que enganchan</h2><a class="shelf-link" href="#series" data-nav="series">Ver todas ${ic('arrow-right')}</a></header>
        <div class="poster-row">${series}</div>
      </section>
    </div>`;
  }

  /* ============================ INICIO · B (Señal cobalto) ============================ */
  function homeB() {
    const ch = D.channels[0];
    const cws = D.continueWatching.slice(0, 4).map(cwCard).join('');
    const movies = D.shelves[0].items.map((id) => posterCard(find(id))).join('');
    const next = [
      { t: '21:00', ch: 'n24', title: 'La noche en 24' },
      { t: '21:00', ch: 'la-isla', title: 'Episodio doble' },
      { t: '21:30', ch: 'mundo-musica', title: 'Sesión DJ' },
      { t: '21:45', ch: 'cine-norte', title: 'El gran hotel Budapest' },
    ];
    const nextRows = next.map((n) => {
      const c = D.channels.find((x) => x.id === n.ch);
      return `<li><a class="next-row press" href="#guia" data-nav="guide">
        <span class="next-time">${n.t}</span>
        ${U.logoPlate(c, 'sm')}
        <span class="next-copy"><strong>${esc(n.title)}</strong><small>${esc(c.name)}</small></span>
        <span class="next-go">${ic('chevron-right')}</span>
      </a></li>`;
    }).join('');
    return `<div class="page home-b">
      <header class="b-pagehead">
        <div><p class="b-overline">Panel de emisión <span>·</span> Jueves 25 de diciembre</p><h1 class="page-title">Inicio</h1></div>
        <div class="b-head-tools">
          <button class="b-search press" type="button" data-action="search">${ic('search')}<span>Buscar en la biblioteca</span><kbd>Ctrl K</kbd></button>
          <span class="b-onair"><span class="live-dot pulse"></span>12 canales · 4 en emisión</span>
        </div>
      </header>

      <section class="board-top" aria-label="Ahora en directo">
        <article class="onair-card">
          <div class="onair-screen">
            <span class="onair-art" aria-hidden="true">${A.liveArt(ch)}</span>
            <div class="onair-shade" aria-hidden="true"></div>
            <div class="onair-top">
              ${U.livePill('En directo')}
              <span class="onair-channel">${U.logoPlate(ch, 'sm')}<span>${esc(ch.name)}</span></span>
            </div>
            <div class="onair-copy">
              <p class="onair-kicker">Ahora · 20:00–21:00</p>
              <h2 class="onair-title">${esc(ch.now.title)}</h2>
              <div class="onair-progress">${bar(ch.now.progress)}<span>${ch.now.progress}% emitido</span></div>
              <div class="onair-cta">
                <a class="b-btn b-btn-amber" href="#directo" data-action="player-live:${ch.id}">${ic('play')} Ver canal</a>
                <a class="b-btn b-btn-line" href="#guia" data-nav="guide">${ic('calendar')} Abrir guía</a>
              </div>
            </div>
          </div>
        </article>

        <aside class="next-card">
          <header class="next-head"><h2>A continuación</h2><a href="#guia" data-nav="guide">Guía completa ${ic('arrow-right')}</a></header>
          <ol class="next-list">${nextRows}</ol>
        </aside>
      </section>

      <section class="b-section">
        <header class="b-sec-head"><div><h2>Tu continuación</h2><span class="b-count">4 títulos en curso</span></div><a href="#mi-lista" data-nav="favorites">Mi lista ${ic('arrow-right')}</a></header>
        <div class="cw-rail">${cws}</div>
      </section>

      <section class="b-section">
        <header class="b-sec-head"><div><h2>Películas en biblioteca</h2><span class="b-count">12 títulos</span></div><a href="#peliculas" data-nav="movies">Ver todas ${ic('arrow-right')}</a></header>
        <div class="poster-row">${movies}</div>
      </section>
    </div>`;
  }

  /* ============================ INICIO · C (Cineclub Terciopelo) ============================ */
  function homeC() {
    const hero = find('interstellar');
    const cwItems = D.continueWatching.slice(0, 3);
    const sideCw = cwItems.map((c, i) => {
      const item = find(c.id);
      return `<a class="c-cw press" href="#ver" data-action="player-vod:${c.id}">
        <span class="c-cw-art">${A.wideArt(item)}<span class="c-cw-play" aria-hidden="true">${ic('play')}</span></span>
        <span class="c-cw-copy"><strong>${esc(item.title)}</strong><span>${esc(c.context)}</span>${bar(c.progress)}</span>
        ${i === 2 ? '' : ''}
      </a>`;
    }).join('');
    const ch = D.channels[0];
    const posters = ['interstellar', 'la-llegada', 'her', 'parasitos', 'moonlight', 'dune-2'].map((id) => posterCard(find(id))).join('');
    const shows = ['severance', 'the-bear', 'dark'].map((id) => {
      const s = find(id);
      return `<a class="c-show press" href="#ficha" data-action="detail:${s.id}:series">
        <span class="c-show-art">${A.wideArt(s)}</span>
        <span class="c-show-shade"></span>
        <span class="c-show-info"><small>${esc(s.genre)} · ${esc(s.seasons)}</small><strong>${esc(s.title)}</strong><span>${ic('star')} ${esc(s.rating)} <i>·</i> ${s.versions} versión${s.versions > 1 ? 'es' : ''}</span></span>
        <span class="c-show-play" aria-hidden="true">${ic('play')}</span>
      </a>`;
    }).join('');
    return `<div class="page home-c">
      <header class="c-home-head">
        <div><p class="c-hello">Jueves, 25 de diciembre</p><h1 class="page-title">Buenas noches, <em>Alex</em></h1></div>
        <button class="c-search press" type="button" data-action="search">${ic('search')}<span>Buscar en tu cine</span><kbd>Ctrl K</kbd></button>
      </header>

      <section class="c-hero">
        <article class="c-feature">
          <span class="c-feature-art" aria-hidden="true">${A.wideArt(hero)}</span>
          <span class="c-feature-shade" aria-hidden="true"></span>
          <div class="c-feature-info">
            <p class="c-feature-kicker">La película de la noche</p>
            <h2 class="c-feature-title">Interstellar</h2>
            <p class="c-feature-meta">2014 <i>·</i> Ciencia ficción <i>·</i> 2 h 49 min <i>·</i> <span class="star">${ic('star')}</span> 8,7</p>
            <p class="c-feature-desc">Con la Tierra al borde del colapso, un piloto y un pequeño equipo cruzan un agujero de gusano en busca de un nuevo hogar para la humanidad.</p>
            <div class="c-feature-cta">
              <a class="c-btn c-btn-primary" href="#ficha" data-action="detail:interstellar:movie">${ic('play')} Ver ficha</a>
              <a class="c-btn c-btn-soft" href="#peliculas" data-nav="movies">Ver películas</a>
            </div>
          </div>
        </article>

        <aside class="c-side">
          <section class="c-side-block">
            <header class="c-side-head"><h2>Seguir viendo</h2><a href="#mi-lista" data-nav="favorites">Mi lista</a></header>
            <div class="c-cw-list">${sideCw}</div>
          </section>
          <section class="c-side-live">
            <header class="c-side-head"><h2>Ahora en directo</h2><a href="#directo" data-nav="live">Ver todo</a></header>
            <a class="c-live-card press" href="#directo" data-action="player-live:${ch.id}">
              ${U.logoPlate(ch, 'md')}
              <span class="c-live-copy"><span class="c-live-top"><span class="live-dot"></span>En directo · ${esc(ch.name)}</span><strong>${esc(ch.now.title)}</strong><small>${esc(ch.now.start)}–${esc(ch.now.end)} · ${ch.now.progress}%</small>${bar(ch.now.progress)}</span>
              <span class="c-live-play" aria-hidden="true">${ic('play')}</span>
            </a>
          </section>
        </aside>
      </section>

      <section class="c-shelf">
        <header class="c-shelf-head"><div><h2>Para esta noche</h2><p>Una selección para alargar la sobremesa.</p></div><a class="c-shelf-link" href="#peliculas" data-nav="movies">Ver películas ${ic('arrow-right')}</a></header>
        <div class="poster-row">${posters}</div>
      </section>

      <section class="c-shelf">
        <header class="c-shelf-head"><div><h2>Series para descubrir</h2><p>Tres historias para ver del tirón.</p></div><a class="c-shelf-link" href="#series" data-nav="series">Ver series ${ic('arrow-right')}</a></header>
        <div class="c-show-row">${shows}</div>
      </section>
    </div>`;
  }

  /* ============================ CATÁLOGO (Películas / Series) ============================ */
  function catalogScreen(dir, kind, opts) {
    const source = kind === 'movie' ? D.movies : D.series;
    const genre = opts.genre || 'Todas';
    const sorts = ['Popularidad', 'Título A–Z', 'Más recientes'];
    const sortIndex = opts.sort || 0;
    const genres = ['Todas', ...new Set(source.map((x) => x.genre))];
    let items = genre === 'Todas' ? source.slice() : source.filter((x) => x.genre === genre);
    if (sortIndex === 1) items.sort((a, b) => a.title.localeCompare(b.title, 'es'));
    if (sortIndex === 2) items.sort((a, b) => b.year - a.year);
    const isMovie = kind === 'movie';
    const title = isMovie ? 'Películas' : 'Series';
    const total = source.length;
    const plural = items.length === 1 ? 'título' : 'títulos';
    const chips = genres.map((g) => `<button class="filter-chip press${g === genre ? ' is-active' : ''}" type="button" data-action="filter:${esc(g)}" aria-pressed="${g === genre}">${esc(g)}${g === 'Todas' ? `<span>${total}</span>` : ''}</button>`).join('');
    return `<div class="page catalog-page">
      <header class="page-head">
        <div class="page-head-copy">
          ${dir === 'b' ? `<p class="b-overline">Biblioteca <span>·</span> ${isMovie ? 'Cine' : 'Series'}</p>` : ''}
          <h1 class="page-title">${title}</h1>
          <p class="page-sub">${esc(genre === 'Todas' ? `Explora los ${total} ${isMovie ? 'títulos' : 'títulos'} de tu biblioteca` : `${items.length} ${plural} en ${genre}`)}</p>
        </div>
        <div class="page-head-tools">
          <button class="sort-btn press" type="button" data-action="sort-cycle" aria-label="Cambiar orden: ${sorts[sortIndex]}">${ic('sort')}<span>${sorts[sortIndex]}</span></button>
        </div>
      </header>
      <div class="filter-row" role="group" aria-label="Filtrar por género">${chips}</div>
      <div class="catalog-count">${items.length} ${plural}${genre !== 'Todas' ? ` <button type="button" data-action="filter:Todas" class="clear-filter">Quitar filtro</button>` : ''}</div>
      <div class="poster-grid">${items.map((i) => posterCard(i)).join('')}</div>
    </div>`;
  }

  /* ============================ FICHA (serie o película) ============================ */
  function detailScreen(dir, kind, itemId) {
    const isSeries = kind === 'series';
    const item = (isSeries ? D.series.find((s) => s.id === itemId) : D.movies.find((m) => m.id === itemId)) || (isSeries ? D.series.find((s) => s.id === 'severance') : D.movies.find((m) => m.id === 'interstellar'));
    const cast = item.cast.split(',').map((s) => `<li>${esc(s.trim())}</li>`).join('');
    const meta = isSeries
      ? `${item.year} <i>·</i> ${esc(item.seasons)} <i>·</i> ${esc(item.genre)} <i>·</i> <span class="rating">${ic('star')} ${esc(item.rating)}</span>`
      : `${item.year} <i>·</i> ${esc(item.duration)} <i>·</i> ${esc(item.genre)} <i>·</i> <span class="rating">${ic('star')} ${esc(item.rating)}</span>`;
    const primary = isSeries
      ? `<a class="btn btn-primary" href="#ver" data-action="player-vod:${item.id}">${ic('play')} Reproducir T02 E01</a>`
      : `<a class="btn btn-primary" href="#ver" data-action="player-vod:${item.id}">${ic('play')} Reproducir</a>`;

    let mainBlock;
    if (isSeries) {
      const eps = item.episodes.map((e) => `<li><a class="ep-row press" href="#ver" data-action="player-vod:${item.id}">
        <span class="ep-code">${esc(e.code.replace('S02 ', ''))}</span>
        <span class="ep-copy"><strong>${esc(e.title)}</strong><small>${esc(e.duration)}${e.progress ? ` · ${e.progress}% visto` : ''}</small>${e.progress ? bar(e.progress, 'ep-bar') : ''}</span>
        <span class="ep-play" aria-hidden="true">${ic('play')}</span>
      </a></li>`).join('');
      mainBlock = `<section class="detail-block episodes-block">
        <header class="detail-block-head">
          <h2>Episodios</h2>
          <div class="season-tabs" role="group" aria-label="Temporada">
            <button type="button" class="season-tab press" aria-pressed="false">T01</button>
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
        <ul class="version-list">${versions.map((v) => `<li><a class="version-row press${v.active ? ' is-active' : ''}" href="#ver" data-action="player-vod:${item.id}">
          <span class="version-radio" aria-hidden="true"></span>
          <span class="version-copy"><strong>${v.lang}</strong><small>${v.tag} · ${v.extra}</small></span>
          <span class="version-go" aria-hidden="true">${ic('play')}</span>
        </a></li>`).join('')}</ul>
      </section>`;
    }

    return `<div class="page detail-page detail-${dir} detail-kind-${kind}">
      <button class="back-link press" type="button" data-action="back">${ic('arrow-left')} Volver a ${isSeries ? 'Series' : 'Películas'}</button>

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
              ${primary}
              <button class="btn btn-ghost press" type="button" data-action="toggle-heart">${ic('heart')} Mi lista</button>
            </div>
            <dl class="detail-facts">
              <div><dt>Audio</dt><dd>${esc(item.audio)}</dd></div>
              <div><dt>Subtítulos</dt><dd>${esc(item.subtitles)}</dd></div>
              <div><dt>Versiones</dt><dd>${item.versions} · ${esc(item.versionLabel)}</dd></div>
            </dl>
          </div>
        </div>
      </section>

      <div class="detail-cols">
        <div class="detail-main">${mainBlock}</div>
        <aside class="detail-side">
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
    </div>`;
  }

  /* ============================ MI LISTA ============================ */
  function favoritesScreen(dir) {
    const titles = D.favorites.items.map((id) => posterCard(find(id))).join('');
    const channels = D.favorites.channels.map((id) => channelCard(D.channels.find((c) => c.id === id), dir)).join('');
    return `<div class="page favorites-page">
      <header class="page-head">
        <div class="page-head-copy">
          ${dir === 'b' ? `<p class="b-overline">Guardado <span>·</span> Tu selección</p>` : ''}
          <h1 class="page-title">Mi lista</h1>
          <p class="page-sub">${D.favorites.items.length} títulos y ${D.favorites.channels.length} canales guardados</p>
        </div>
        <div class="page-head-tools"><span class="fav-count"><strong>${D.favorites.items.length + D.favorites.channels.length}</strong> en total</span></div>
      </header>

      <section class="fav-section">
        <header class="fav-head"><h2>Títulos</h2><span>${D.favorites.items.length}</span></header>
        <div class="poster-grid poster-grid--fav">${titles}</div>
      </section>

      <section class="fav-section">
        <header class="fav-head"><h2>Canales</h2><span>${D.favorites.channels.length}</span></header>
        <div class="channel-grid">${channels}</div>
      </section>
    </div>`;
  }

  window.WTV_CORE = { homeA, homeB, homeC, catalogScreen, detailScreen, favoritesScreen, cwCard };
})();
