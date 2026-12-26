/* WalacTV · rediseño · utilidades de render y piezas compartidas */
(function () {
  const esc = (v) => String(v == null ? '' : v)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  const ic = (name, cls) => `<svg class="ic${cls ? ' ' + cls : ''}" aria-hidden="true"><use href="#${name}"/></svg>`;
  const norm = (s) => String(s).toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '');
  const brand = () => `<span class="brand"><span class="brand-mark" aria-hidden="true"></span><span class="brand-word">walac<span>tv</span></span></span>`;
  const avatar = () => `<span class="avatar" aria-hidden="true">AL</span>`;

  function logoPlate(ch, size) {
    const l = ch.logo;
    return `<span class="ch-logo ch-logo--${size || 'md'}" style="--ch-bg:${l.bg};--ch-fg:${l.fg};--ch-accent:${l.accent}" aria-hidden="true">
      <span class="ch-logo-mark">${esc(l.mark)}</span><span class="ch-logo-sub">${esc(l.sub)}</span>
    </span>`;
  }

  function livePill(label) {
    return `<span class="live-pill"><span class="live-dot pulse"></span>${esc(label || 'En vivo')}</span>`;
  }

  function bar(pct, cls) {
    const p = Math.max(0, Math.min(100, Number(pct) || 0));
    return `<span class="pbar${cls ? ' ' + cls : ''}" aria-hidden="true"><span class="pbar-fill" style="width:${p}%"></span></span>`;
  }

  function heartBtn(on, label, extra) {
    return `<button class="round-btn heart-btn${on ? ' is-on' : ''}${extra ? ' ' + extra : ''}" type="button" aria-pressed="${on ? 'true' : 'false'}" aria-label="${esc(label || (on ? 'Quitar de Mi lista' : 'Añadir a Mi lista'))}" data-action="toggle-heart">${ic(on ? 'heart-fill' : 'heart')}</button>`;
  }

  function posterCard(item, opts) {
    const o = opts || {};
    const nav = o.nav || (item.episodes ? 'series' : 'movies');
    const meta = item.episodes
      ? `${item.seasons || (item.seasonsCount + ' temporadas')} · ${esc(item.genre)}`
      : `${item.year} · ${esc(item.genre)}`;
    return `<a class="poster-card press" href="#ficha" data-action="detail:${item.id}:${item.episodes ? 'series' : 'movie'}" aria-label="${esc(item.title)} — ver ficha">
      <span class="poster-frame">
        ${window.WTV_ART.posterArt(item)}
        ${item.versions > 1 ? `<span class="poster-vers">${item.versions} versiones</span>` : ''}
        <span class="poster-play" aria-hidden="true">${ic('play')}</span>
      </span>
      <span class="poster-info">
        <strong class="poster-title">${esc(item.title)}</strong>
        <span class="poster-meta">${meta}${item.rating ? ` · <span class="rating">${ic('star', 'star-ic')}${esc(item.rating)}</span>` : ''}</span>
      </span>
    </a>`;
  }

  function channelCard(ch, dir) {
    const now = ch.now;
    return `<article class="channel-card press" data-dir-style="${dir}">
      <a class="channel-open" href="#directo" data-action="player-live:${ch.id}" aria-label="Ver ${esc(ch.name)} en directo">
        <span class="channel-screen">
          <span class="channel-bg" aria-hidden="true">${window.WTV_ART.liveArt(ch)}</span>
          <span class="channel-top">${livePill('En vivo')}</span>
          <span class="channel-plate">${logoPlate(ch, 'lg')}</span>
          <span class="channel-play" aria-hidden="true">${ic('play')}</span>
        </span>
      </a>
      <div class="channel-body">
        <div class="channel-head">
          <div class="channel-titles">
            <h3 class="channel-name" title="${esc(ch.name)}">${esc(ch.name)}</h3>
            <p class="channel-tags">${esc(ch.group)} <span class="sep">·</span> ${esc(ch.lang)}</p>
          </div>
          ${heartBtn(ch.favorite, ch.favorite ? `Quitar ${ch.name} de favoritos` : `Añadir ${ch.name} a favoritos`)}
        </div>
        ${now ? `<div class="channel-now">
          <div class="channel-now-row"><span class="now-label">Ahora</span><span class="now-title" title="${esc(now.title)}">${esc(now.title)}</span><span class="now-time">${esc(now.start)}–${esc(now.end)}</span></div>
          ${bar(now.progress)}
        </div>` : `<div class="channel-now is-off"><span class="now-label">Sin programación</span></div>`}
      </div>
    </article>`;
  }

  /* ---------- buscador (overlay) ---------- */
  function searchData(q) {
    const d = window.WTV_DATA;
    const n = norm(q || '').trim();
    const match = (s) => !n || norm(s).includes(n);
    const lim = n ? 4 : 2;
    const channels = d.channels.filter((c) => match(c.name) || match(c.group) || match((c.now || {}).title || '')).slice(0, lim);
    const movies = d.movies.filter((m) => match(m.title) || match(m.genre)).slice(0, lim);
    const series = d.series.filter((s) => match(s.title) || match(s.genre)).slice(0, lim);
    return { channels, movies, series };
  }

  function searchResultsHTML(q) {
    const r = searchData(q);
    const total = r.channels.length + r.movies.length + r.series.length;
    if (!total) {
      return `<div class="search-empty"><span class="search-empty-ic">${ic('search')}</span><p>No hay resultados para «${esc(q)}».</p><small>Prueba con otro título, canal o género.</small></div>`;
    }
    const block = (label, items, render) => items.length ? `<section class="search-group"><h3>${label}<span>${items.length}</span></h3><div class="search-items">${items.map(render).join('')}</div></section>` : '';
    return [
      block('Canales', r.channels, (c) => `<a class="search-row" href="#directo" data-action="player-live:${c.id}">
        ${logoPlate(c, 'sm')}
        <span class="search-row-main"><strong>${esc(c.name)}</strong><small>${esc(c.group)} · ${esc(c.lang)}</small></span>
        ${c.now ? `<span class="search-row-now">${esc(c.now.title)}</span>` : ''}
        <span class="search-row-go">${ic('play')}</span>
      </a>`),
      block('Películas', r.movies, (m) => `<a class="search-row" href="#ficha" data-action="detail:${m.id}:movie">
        <span class="search-thumb">${window.WTV_ART.posterArt(m)}</span>
        <span class="search-row-main"><strong>${esc(m.title)}</strong><small>${m.year} · ${esc(m.genre)}</small></span>
        <span class="search-row-go">${ic('arrow-right')}</span>
      </a>`),
      block('Series', r.series, (s) => `<a class="search-row" href="#ficha" data-action="detail:${s.id}:series">
        <span class="search-thumb">${window.WTV_ART.posterArt(s)}</span>
        <span class="search-row-main"><strong>${esc(s.title)}</strong><small>${esc(s.seasons || '')} · ${esc(s.genre)}</small></span>
        <span class="search-row-go">${ic('arrow-right')}</span>
      </a>`),
    ].join('');
  }

  function searchOverlay(open) {
    if (open === false || open == null) return '';
    const q = typeof open === 'string' ? open : '';
    return `<div class="search-overlay" data-search-overlay>
      <div class="search-scrim" data-action="search-close"></div>
      <section class="search-panel" role="dialog" aria-modal="true" aria-label="Buscar en WalacTV">
        <div class="search-field">
          ${ic('search')}
          <input type="search" placeholder="Busca canales, películas o series…" aria-label="Buscar canales, películas y series" value="${esc(q)}" data-search-input autocomplete="off" spellcheck="false">
          <button class="search-esc" type="button" data-action="search-close" aria-label="Cerrar búsqueda">Esc</button>
        </div>
        <div class="search-suggest" data-search-suggest${q.trim() ? ' hidden' : ''}>
          <p>Búsquedas rápidas</p>
          <div class="search-chips">
            <button type="button" data-search-chip="cine">cine</button>
            <button type="button" data-search-chip="noticias">noticias</button>
            <button type="button" data-search-chip="ciencia ficción">ciencia ficción</button>
            <button type="button" data-search-chip="comedia">comedia</button>
          </div>
        </div>
        <div class="search-results" data-search-results>${searchResultsHTML(q)}</div>
        <footer class="search-foot">
          <span>Escribe para filtrar canales, películas y series</span><span><kbd>Esc</kbd> cerrar</span>
        </footer>
      </section>
    </div>`;
  }

  window.WTV_UI = { esc, ic, norm, brand, avatar, logoPlate, livePill, bar, heartBtn, posterCard, channelCard, searchOverlay, searchResultsHTML };
})();
