/* WalacTV · rediseño · En directo, Guía TV y reproductores */
(function () {
  const D = window.WTV_DATA, U = window.WTV_UI, A = window.WTV_ART;
  const { esc, ic, bar, channelCard, logoPlate, livePill } = U;

  function liveHead(dir, view) {
    const isGuide = view === 'guide';
    const bOver = dir === 'b' ? `<p class="b-overline">${isGuide ? 'Programación' : 'Emisión'} <span>·</span> Jueves 25 de diciembre</p>` : '';
    const sub = isGuide ? 'Programación de esta noche · 6 canales' : '12 canales · 4 favoritos · 4 emitiendo ahora';
    const tools = isGuide
      ? `<div class="view-switch" role="group" aria-label="Vista de canales"><button class="press" type="button" data-action="live-view:grid">${ic('grid')}<span>Canales</span></button><button class="press is-active" type="button" aria-pressed="true" data-action="live-view:guide">${ic('calendar')}<span>Guía TV</span></button></div>`
      : `<div class="view-switch" role="group" aria-label="Vista de canales"><button class="press is-active" type="button" aria-pressed="true" data-action="live-view:grid">${ic('grid')}<span>Cuadrícula</span></button><button class="press" type="button" data-action="live-view:guide">${ic('calendar')}<span>Guía TV</span></button></div>`;
    return `<header class="page-head live-head">
      <div class="page-head-copy">${bOver}<h1 class="page-title">${isGuide ? 'Guía TV' : 'En directo'}</h1><p class="page-sub">${sub}</p></div>
      <div class="page-head-tools">${tools}</div>
    </header>`;
  }

  function guideMarkup() {
    const slots = D.guide.slots;
    const times = slots.map((s, i) => `<span class="guide-time">${s}${i === 0 ? '<i>Ahora</i>' : ''}</span>`).join('');
    const rows = D.guideChannels.map((id) => {
      const ch = D.channels.find((c) => c.id === id);
      const progs = (D.guide.rows[id] || []).map((p) => `<a class="guide-prog press${p.current ? ' is-current' : ''}" style="grid-column:${p.col} / span ${p.span}" href="#directo" data-action="player-live:${ch.id}">
        ${p.current ? '<span class="guide-now"><span class="live-dot"></span>Ahora</span>' : ''}
        <strong title="${esc(p.title)}">${esc(p.title)}</strong>
        <small>${esc(p.meta)}</small>
      </a>`).join('');
      return `<div class="guide-row">
        <a class="guide-ch press" href="#directo" data-action="player-live:${ch.id}" aria-label="${esc(ch.name)} — ver en directo">
          ${logoPlate(ch, 'sm')}
          <span class="guide-ch-copy"><strong>${esc(ch.name)}</strong><small>${esc(ch.group)}</small></span>
        </a>
        <div class="guide-track">${progs}</div>
      </div>`;
    }).join('');
    return `<div class="guide-scroll" tabindex="0" role="region" aria-label="Guía de programación">
      <div class="guide">
        <div class="guide-row guide-row--head">
          <div class="guide-corner"><span>Hoy · 25 dic</span></div>
          <div class="guide-times">${times}</div>
        </div>
        ${rows}
      </div>
    </div>`;
  }

  function liveScreen(dir, view, opts) {
    const isGuide = view === 'guide';
    const filter = opts.liveFilter || 'Todos';
    let channels = D.channels;
    if (filter === 'Favoritos') channels = channels.filter((c) => c.favorite);
    if (filter === 'Recientes') channels = channels.slice(0, 4);
    const tabs = ['Todos', 'Favoritos', 'Recientes'].map((f) => `<button class="tab-btn press${f === filter ? ' is-active' : ''}" type="button" data-action="live-filter:${f}" aria-pressed="${f === filter}">${f}${f === 'Favoritos' ? `<span>${D.channels.filter((c) => c.favorite).length}</span>` : ''}</button>`).join('');
    const body = isGuide
      ? guideMarkup()
      : `<div class="live-bar">
          <div class="live-tabs" role="group" aria-label="Filtrar canales">${tabs}</div>
          <button class="live-search press" type="button" data-action="search">${ic('search')}<span>Buscar canal…</span></button>
        </div>
        <div class="channel-grid">${channels.map((c) => channelCard(c, dir)).join('')}</div>`;
    return `<div class="page live-page live-${dir}${isGuide ? ' is-guide' : ''}">
      ${liveHead(dir, view)}
      ${body}
    </div>`;
  }

  /* ---------- reproductor VOD ---------- */
  function playerVod(dir, itemId) {
    const item = D.series.find((s) => s.id === itemId) || D.movies.find((m) => m.id === itemId) || D.movies[0];
    const isSeries = !!item.episodes;
    const title = isSeries ? item.title : item.title;
    const sub = isSeries ? `${item.episodes[0].code} · ${item.episodes[0].title}` : `${item.versionLabel} · ${item.duration}`;
    const total = isSeries ? item.episodes[0].duration : item.duration;
    const next = isSeries ? item.episodes[1] : null;
    const backKind = isSeries ? 'series' : 'movies';
    return `<div class="screen no-gutter player-screen player-vod vod-${dir}" data-player>
      <span class="player-art" aria-hidden="true">${A.wideArt(item)}</span>
      <span class="player-shade" aria-hidden="true"></span>
      <header class="player-top">
        <button class="player-back tap press" type="button" data-nav="${backKind}" aria-label="Volver a ${isSeries ? 'Series' : 'Películas'}">${ic('arrow-left')}</button>
        <div class="player-heading"><strong>${esc(title)}</strong><small>${esc(sub)}</small></div>
        <span class="player-tag">${ic(isSeries ? 'series' : 'movie')} ${isSeries ? 'Serie' : 'Película'}</span>
      </header>

      <div class="player-center">
        <button class="player-big press" type="button" data-action="player-toggle" aria-label="Reproducir" data-player-big>${ic('play')}</button>
      </div>

      <div class="player-bottom">
        ${next ? `<aside class="player-next">
          <span class="player-next-art" aria-hidden="true">${A.wideArt(item)}</span>
          <span class="player-next-copy"><small>A continuación</small><strong>${esc(next.code)} · ${esc(next.title)}</strong><span>${esc(next.duration)}</span></span>
          <button class="player-next-play tap press" type="button" data-action="player-toggle" aria-label="Reproducir siguiente episodio">${ic('play')}</button>
        </aside>` : ''}
        <div class="player-seek" data-seek>
          <span class="seek-time">14:32</span>
          <span class="seek-bar" role="slider" aria-label="Progreso de reproducción" aria-valuemin="0" aria-valuemax="100" aria-valuenow="30" tabindex="0" data-player-seek>
            <span class="seek-buffer" style="width:48%"></span><span class="seek-fill" style="width:30%"><i></i></span>
          </span>
          <span class="seek-time">${esc(total)}</span>
        </div>
        <div class="player-controls">
          <div class="pc-group">
            <button class="pc-btn tap press" type="button" data-action="player-toggle" aria-label="Reproducir o pausar" data-player-main>${ic('play')}</button>
            <button class="pc-btn pc-skip tap press" type="button" aria-label="Retroceder 10 segundos">${ic('arrow-left')}<span>10</span></button>
            <button class="pc-btn pc-skip tap press" type="button" aria-label="Avanzar 10 segundos"><span>10</span>${ic('arrow-right')}</button>
            <span class="pc-volume">${ic('volume')}<span class="pc-vol-track"><i style="width:70%"></i></span></span>
          </div>
          <div class="pc-group pc-right">
            <span class="pc-chip">${ic('audio')} Español</span>
            <span class="pc-chip">${ic('subtitles')} Subtítulos</span>
            <span class="pc-chip pc-chip--strong">FHD</span>
            <button class="pc-btn tap press" type="button" aria-label="Pantalla completa">${ic('fullscreen')}</button>
          </div>
        </div>
      </div>
    </div>`;
  }

  /* ---------- reproductor de directo ---------- */
  function playerLive(dir, channelId) {
    const ch = D.channels.find((c) => c.id === channelId) || D.channels[0];
    const upcoming = (D.guide.rows[ch.id] || []).filter((p) => !p.current).slice(0, 3);
    const upRows = upcoming.length ? upcoming.map((p) => `<li><span class="pn-time">${esc(p.meta.split(' – ')[0])}</span><strong>${esc(p.title)}</strong><small>${esc(p.meta)}</small></li>`).join('') : '<li class="pn-empty">No hay más programas hoy.</li>';
    const quick = D.channels.slice(0, 4).map((c) => `<button class="live-quick${c.id === ch.id ? ' is-active' : ''}" type="button" data-action="player-live:${c.id}" aria-label="Cambiar a ${esc(c.name)}">${logoPlate(c, 'sm')}<span>${esc(c.name)}</span></button>`).join('');
    return `<div class="screen no-gutter player-screen player-live live-${dir}" data-player>
      <span class="player-art" aria-hidden="true">${A.liveArt(ch)}</span>
      <span class="player-shade player-shade--live" aria-hidden="true"></span>
      <header class="player-top">
        <button class="player-back tap press" type="button" data-action="back-live" aria-label="Volver a En directo">${ic('arrow-left')}</button>
        <span class="player-live-id">${livePill('En directo')}${logoPlate(ch, 'sm')}<span class="player-live-name"><strong>${esc(ch.name)}</strong><small>${esc(ch.group)} · ${esc(ch.lang)}</small></span></span>
        <div class="player-top-right">
          <span class="player-tag">FHD · Español</span>
          <button class="player-guide-btn press" type="button" data-nav="guide">${ic('calendar')}<span>Guía</span></button>
        </div>
      </header>

      <div class="player-center">
        <button class="player-big press" type="button" data-action="player-toggle" aria-label="Reproducir" data-player-big>${ic('play')}</button>
      </div>

      <div class="player-bottom player-bottom--live">
        <div class="live-now">
          <p class="live-now-kicker">Emitiendo ahora <i>·</i> ${ch.now ? `${esc(ch.now.start)}–${esc(ch.now.end)}` : ''}</p>
          <h2 class="live-now-title">${ch.now ? esc(ch.now.title) : 'Programación no disponible'}</h2>
          ${ch.now ? `<div class="live-now-bar">${bar(ch.now.progress)}<span>${ch.now.progress}% · quedan 22 min</span></div>` : ''}
        </div>
        <div class="player-controls">
          <div class="pc-group">
            <button class="pc-btn tap press" type="button" data-action="player-toggle" aria-label="Reproducir o pausar" data-player-main>${ic('play')}</button>
            <button class="pc-btn tap press" type="button" aria-label="Silenciar">${ic('volume')}</button>
            <span class="pc-live-flag"><span class="live-dot"></span> Directo</span>
          </div>
          <div class="pc-group pc-right">
            <button class="pc-btn tap press" type="button" aria-label="Pantalla completa">${ic('fullscreen')}</button>
          </div>
        </div>
      </div>

      <aside class="live-side">
        <section class="live-side-card">
          <header><h3>A continuación</h3><span>${esc(ch.name)}</span></header>
          <ul class="pn-list">${upRows}</ul>
        </section>
        <section class="live-side-card live-side-quick">
          <header><h3>Cambiar de canal</h3><span>${D.channels.length} disponibles</span></header>
          <div class="live-quick-list">${quick}</div>
        </section>
      </aside>
    </div>`;
  }

  window.WTV_LIVE = { liveScreen, playerVod, playerLive };
})();
