/* WalacTV · ficha · utilidades y datos derivados (solo muestra lo conocido) */
(function () {
  const esc = (v) => String(v == null ? '' : v)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

  const PATHS = {
    play: '<path d="m8 5 11 7-11 7z" fill="currentColor" stroke="none"/>',
    heart: '<path d="M20.3 8.8c0 5-8.3 10.2-8.3 10.2S3.7 13.8 3.7 8.8A4.2 4.2 0 0 1 12 7.3a4.2 4.2 0 0 1 8.3 1.5Z"/>',
    'heart-fill': '<path d="M20.3 8.8c0 5-8.3 10.2-8.3 10.2S3.7 13.8 3.7 8.8A4.2 4.2 0 0 1 12 7.3a4.2 4.2 0 0 1 8.3 1.5Z" fill="currentColor"/>',
    star: '<path d="m12 3.6 2.6 5.4 5.9.8-4.3 4.1 1 5.9-5.2-2.8-5.2 2.8 1-5.9-4.3-4.1 5.9-.8z" fill="currentColor" stroke="none"/>',
    'arrow-left': '<path d="M20 12H5m6 6-6-6 6-6"/>',
    'arrow-right': '<path d="M4 12h15m-6-6 6 6-6 6"/>',
    clock: '<circle cx="12" cy="12" r="8.75"/><path d="M12 7v5l3.25 2"/>',
    calendar: '<rect x="3.5" y="5" width="17" height="15" rx="2.6"/><path d="M3.5 9.5h17M8 3.5v3M16 3.5v3"/>',
    layers: '<path d="m12 3.5 8.5 4.75L12 13 3.5 8.25z"/><path d="m3.5 12.25 8.5 4.75 8.5-4.75"/><path d="m3.5 16.25 8.5 4.75 8.5-4.75"/>',
    check: '<path d="m5 12.5 4.5 4.5L19 6.5"/>',
    more: '<circle cx="5" cy="12" r="1.7" fill="currentColor" stroke="none"/><circle cx="12" cy="12" r="1.7" fill="currentColor" stroke="none"/><circle cx="19" cy="12" r="1.7" fill="currentColor" stroke="none"/>',
    'chevron-down': '<path d="m6 9 6 6 6-6"/>',
    info: '<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5m0-8h.01"/>',
  };

  function ic(name, cls) {
    return `<svg class="ic${cls ? ' ' + cls : ''}" viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">${PATHS[name] || ''}</svg>`;
  }

  function numberLabel(value) {
    return typeof value === 'number' && isFinite(value) ? value.toFixed(1).replace('.', ',') : '';
  }

  function dateLabel(iso) {
    if (!iso) return '';
    const date = new Date(iso + 'T00:00:00');
    if (Number.isNaN(date.getTime())) return '';
    return new Intl.DateTimeFormat('es-ES', { day: 'numeric', month: 'short', year: 'numeric' })
      .format(date).replace('.', '').replace(/\s+/g, ' ');
  }

  function durationLabel(minutes) {
    if (!minutes) return '';
    const h = Math.floor(minutes / 60), m = minutes % 60;
    if (!h) return `${m} min`;
    return m ? `${h} h ${m} min` : `${h} h`;
  }

  function versionTech(version) {
    const bits = [];
    if (version.resolution) bits.push(version.resolution);
    if (version.format) bits.push(`.${version.format}`);
    return bits;
  }

  function versionLabel(version) {
    return [version.language, ...versionTech(version)].filter(Boolean).join(' · ');
  }

  function bar(percent, cls) {
    const value = Math.max(0, Math.min(100, Number(percent) || 0));
    return `<span class="pbar${cls ? ' ' + cls : ''}" aria-hidden="true"><i style="width:${value}%"></i></span>`;
  }

  function seasonOf(data, number) {
    return data.seasons.find((season) => season.number === number) || data.seasons[0];
  }

  function nextEpisode(season) {
    return season.episodes.find((ep) => ep.progress > 0 && ep.progress < 100)
      || season.episodes.find((ep) => !ep.watched && ep.progress < 100)
      || season.episodes[0];
  }

  function playVerb(episode) {
    if (episode.progress > 0 && episode.progress < 100) return 'Continuar';
    if (episode.watched || episode.progress >= 100) return 'Volver a ver';
    return 'Reproducir';
  }

  function focusEpisode(season, state) {
    return season.episodes.find((ep) => ep.id === state.focusEp) || nextEpisode(season);
  }

  function activeVersion(data, state) {
    const index = state.version[data.kind] || 0;
    return data.versions[Math.min(index, data.versions.length - 1)];
  }

  function versionIndex(data, state, version) {
    return data.versions.findIndex((item) => item.id === version.id);
  }

  function facts(data, version) {
    const rows = [];
    if (data.category) rows.push(['Categoría', data.category]);
    if (version.language) rows.push(['Idioma', version.language]);
    if (version.resolution) rows.push(['Resolución', version.resolution]);
    if (version.format) rows.push(['Formato', `.${version.format}`]);
    if (data.kind === 'movie' && data.director) rows.push(['Dirección', data.director]);
    if (data.kind === 'series' && data.creator) rows.push(['Creación', data.creator]);
    if (data.kind === 'movie' && data.runtime) rows.push(['Duración', durationLabel(data.runtime)]);
    if (data.year) rows.push(['Año', String(data.year)]);
    if (data.genres?.length) rows.push(['Género', data.genres.join(', ')]);
    if (data.rating) rows.push(['Valoración', numberLabel(data.rating)]);
    return rows;
  }

  function factsHtml(data, version, cls) {
    const rows = facts(data, version);
    return `<dl class="${cls}">${rows.map(([label, value]) =>
      `<div class="fact"><dt>${esc(label)}</dt><dd>${esc(value)}</dd></div>`).join('')}</dl>`;
  }

  function posterArt(data) {
    return window.WTV_ART.posterArt({ id: data.id, art: data.art, artTitle: data.artTitle, title: data.title });
  }

  function wideArt(data) {
    return window.WTV_ART.wideArt({ id: data.id, art: data.art, artTitle: data.artTitle, title: data.title });
  }

  function episodeStill(data, episode) {
    return window.WTV_ART.wideArt({ id: `${data.id}-${episode.id}`, art: episode.art || data.art, title: '' });
  }

  function episodeMeta(episode) {
    const parts = [];
    if (episode.runtime) parts.push(`<span class="ep-meta-item">${ic('clock')}${esc(durationLabel(episode.runtime))}</span>`);
    if (episode.airDate) parts.push(`<span class="ep-meta-item">${ic('calendar')}${esc(dateLabel(episode.airDate))}</span>`);
    if (episode.rating) parts.push(`<span class="ep-meta-item ep-meta-rating">${ic('star')}${esc(numberLabel(episode.rating))}</span>`);
    return parts.join('');
  }

  function topbar(prefix, data, state) {
    const context = data.kind === 'series' ? 'Series' : 'Películas';
    return `<header class="${prefix}-top">
      <button type="button" class="${prefix}-top-btn ${prefix}-back" data-action="back" aria-label="Volver a ${context}">${ic('arrow-left')}<span>${context}</span></button>
      <span class="brand-lockup" aria-label="WalacTV"><img src="assets/logo.png" alt="" width="36" height="19"><span class="brand-word">walac<em>tv</em></span></span>
      <button type="button" class="${prefix}-top-btn ${prefix}-fav" data-action="favorite" aria-pressed="${state.favorite}" aria-label="${state.favorite ? 'Quitar de Mi lista' : 'Añadir a Mi lista'}">${ic(state.favorite ? 'heart-fill' : 'heart')}</button>
    </header>`;
  }

  function favoriteLabel(state) {
    return state.favorite ? 'En mi lista' : 'Mi lista';
  }

  window.WTV_DETAIL_UI = {
    esc, ic, numberLabel, dateLabel, durationLabel, versionTech, versionLabel, bar,
    seasonOf, nextEpisode, playVerb, focusEpisode, activeVersion, versionIndex,
    facts, factsHtml, posterArt, wideArt, episodeStill, episodeMeta, topbar, favoriteLabel,
  };
})();
