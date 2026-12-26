/* WalacTV · ficha · tres propuestas visuales sobre la dirección Coral editorial */
(function () {
  const D = () => window.WTV_DETAIL_DATA;
  const U = window.WTV_DETAIL_UI;
  const {
    esc, ic, numberLabel, durationLabel, versionTech, versionLabel, bar,
    seasonOf, nextEpisode, playVerb, focusEpisode, activeVersion,
    factsHtml, posterArt, wideArt, episodeStill, episodeMeta, topbar, favoriteLabel,
  } = U;

  function footer() {
    return `<footer class="app-foot"><span>Datos de películas y series: TMDB</span><span>Mockup local · datos de muestra</span></footer>`;
  }

  function versionsCount(data) {
    return `${data.versions.length} ${data.versions.length === 1 ? 'versión' : 'versiones'}`;
  }

  function versionList(data, active, extraClass) {
    return `<div class="ver-list${extraClass ? ' ' + extraClass : ''}" role="group" aria-label="Versiones disponibles">
      ${data.versions.map((version) => {
        const tech = versionTech(version);
        return `<button type="button" class="ver-opt" data-action="version" data-version="${esc(version.id)}" aria-pressed="${version.id === active.id}">
          <span class="ver-radio" aria-hidden="true"></span>
          <span class="ver-copy">
            <strong>${esc(version.language)}</strong>
            ${tech.length ? `<span class="ver-tech">${tech.map((item) => `<span>${esc(item)}</span>`).join('')}</span>` : ''}
          </span>
        </button>`;
      }).join('')}
    </div>`;
  }

  function epMetaRow(episode, prefix) {
    return `<span class="${prefix}-ep-meta"><span class="ep-meta-code">${esc(episode.code)}</span>${episodeMeta(episode)}</span>`;
  }

  function seasonTabs(data, season, prefix) {
    return data.seasons.map((entry) => `<button type="button" class="${entry.number === season.number ? 'is-active' : ''}" data-action="season" data-season="${entry.number}" aria-pressed="${entry.number === season.number}">${esc(entry.name || 'Temporada ' + entry.number)}</button>`).join('');
  }

  /* ========================================================================
     PROPUESTA 1 · Sesión de cine (inmersiva, hero a sangre + próxima parada)
     ======================================================================== */
  function renderP1(data, state) {
    const isSeries = data.kind === 'series';
    const active = activeVersion(data, state);
    const season = isSeries ? seasonOf(data, state.season) : null;
    const next = isSeries ? nextEpisode(season) : null;
    const primaryLabel = isSeries ? `${playVerb(next)} ${next.code}` : 'Reproducir';

    const hero = `<section class="p1-hero" aria-label="${esc(data.title)}">
      <div class="p1-hero-art" aria-hidden="true">${wideArt(data)}</div>
      <div class="p1-hero-shade" aria-hidden="true"></div>
      <div class="p1-hero-inner">
        <div class="p1-poster">${posterArt(data)}<span class="p1-poster-badge">${isSeries ? `${data.seasons.length} temporadas` : durationLabel(data.runtime)}</span></div>
        <div class="p1-hero-copy">
          <p class="p1-kind">${esc(data.kindLabel)}</p>
          <h1>${esc(data.title)}</h1>
          <ul class="p1-meta">
            <li>${esc(String(data.year))}</li>
            <li>${esc(data.genres.join(', '))}</li>
            <li>${isSeries ? `${data.seasons.length} temporadas` : durationLabel(data.runtime)}</li>
            <li class="p1-meta-rating">${ic('star')}${esc(numberLabel(data.rating))}</li>
          </ul>
          <p class="p1-overview">${esc(data.overview)}</p>
          <div class="p1-actions">
            <button type="button" class="p1-btn p1-btn-primary" data-action="play">${ic('play')}${esc(primaryLabel)}</button>
            <button type="button" class="p1-btn p1-btn-ghost" data-action="favorite" aria-pressed="${state.favorite}">${ic(state.favorite ? 'heart-fill' : 'heart')}${favoriteLabel(state)}</button>
            <button type="button" class="p1-btn p1-btn-ghost" data-action="scroll-versions">${ic('layers')}${versionsCount(data)}</button>
          </div>
        </div>
      </div>
    </section>`;

    let main = '';
    let aside = '';

    if (isSeries) {
      const resume = next.progress > 0 && next.progress < 100 ? `<section class="p1-resume" aria-label="Continuar viendo">
        <div class="p1-resume-art">
          ${episodeStill(data, next)}
          <span class="p1-still-code">${esc(next.code)}</span>
          <span class="p1-still-bar">${bar(next.progress)}</span>
        </div>
        <div class="p1-resume-copy">
          <p class="p1-resume-label"><span class="p1-pulse" aria-hidden="true"></span>Continuar viendo</p>
          <h3>${esc(next.title)}</h3>
          <span class="p1-ep-meta">${episodeMeta(next)}<span class="ep-meta-item">${next.progress}% visto</span></span>
          <p class="p1-resume-overview">${esc(next.overview)}</p>
          <button type="button" class="p1-btn p1-btn-primary p1-btn-small" data-action="play-episode" data-episode="${esc(next.id)}">${ic('play')}Reanudar ${esc(next.code)}</button>
        </div>
      </section>` : '';

      const episodes = season.episodes.map((episode) => {
        const isNext = next && episode.id === next.id;
        const inProgress = episode.progress > 0 && episode.progress < 100;
        return `<article class="p1-ep${isNext ? ' is-next' : ''}${episode.watched ? ' is-watched' : ''}">
          <button type="button" class="p1-ep-link" data-action="play-episode" data-episode="${esc(episode.id)}" aria-label="${esc(playVerb(episode))} ${esc(episode.code)}, ${esc(episode.title)}">
            <span class="p1-ep-still">
              ${episodeStill(data, episode)}
              <span class="p1-still-code">${esc(episode.code)}</span>
              ${episode.watched ? `<span class="p1-still-watched">${ic('check')}Visto</span>` : ''}
              ${inProgress ? `<span class="p1-still-bar">${bar(episode.progress)}</span>` : ''}
            </span>
            <span class="p1-ep-copy">
              <span class="p1-ep-title-row"><strong>${esc(episode.title)}</strong>${isNext ? `<span class="p1-chip-next">${inProgress ? 'En curso' : 'Siguiente'}</span>` : ''}</span>
              ${epMetaRow(episode, 'p1')}
              <span class="p1-ep-overview">${esc(episode.overview)}</span>
            </span>
            <span class="p1-ep-action" aria-hidden="true">${ic('play')}</span>
          </button>
        </article>`;
      }).join('');

      main = `<section class="p1-season" aria-label="Episodios de la serie">
        <header class="p1-sec-head">
          <div><p class="p1-kicker">Temporada ${esc(String(season.number))}</p><h2>Episodios</h2></div>
          <div class="p1-seasons" role="group" aria-label="Temporada">${seasonTabs(data, season, 'p1')}</div>
        </header>
        ${season.overview ? `<p class="p1-season-overview">${esc(season.overview)}</p>` : ''}
        ${resume}
        <div class="p1-ep-list">${episodes}</div>
      </section>`;

      aside = `<section class="p1-aside-block" id="versions-1">
          <h2>Versiones</h2>
          ${versionList(data, active, 'is-compact')}
        </section>
        <section class="p1-aside-block">
          <h2>Ficha técnica</h2>
          ${factsHtml(data, active, 'p1-facts')}
        </section>
        <section class="p1-aside-block">
          <h2>Reparto</h2>
          <ul class="p1-cast">${data.cast.map((person) => `<li><strong>${esc(person.name)}</strong><span>${esc(person.role)}</span></li>`).join('')}</ul>
        </section>`;
    } else {
      main = `<section class="p1-versions" id="versions-1" aria-label="Versiones disponibles">
        <header class="p1-sec-head">
          <div><p class="p1-kicker">En tu fuente</p><h2>Versiones</h2></div>
          <span class="p1-sec-note">${data.versions.length} opciones</span>
        </header>
        ${versionList(data, active, 'is-large')}
      </section>`;

      aside = `<section class="p1-aside-block">
          <h2>Ficha técnica</h2>
          ${factsHtml(data, active, 'p1-facts')}
        </section>
        <section class="p1-aside-block">
          <h2>Reparto</h2>
          <ul class="p1-cast">${data.cast.map((person) => `<li><strong>${esc(person.name)}</strong><span>${esc(person.role)}</span></li>`).join('')}</ul>
        </section>`;
    }

    return `<div class="p1-page">
      ${topbar('p1', data, state)}
      ${hero}
      <div class="p1-body">
        <main class="p1-main">${main}</main>
        <aside class="p1-aside">${aside}</aside>
      </div>
      ${footer()}
    </div>`;
  }

  /* ========================================================================
     PROPUESTA 2 · Doble página (revista editorial, sumario de episodios)
     ======================================================================== */
  function renderP2(data, state) {
    const isSeries = data.kind === 'series';
    const active = activeVersion(data, state);
    const season = isSeries ? seasonOf(data, state.season) : null;
    const next = isSeries ? nextEpisode(season) : null;
    const primaryLabel = isSeries ? `${playVerb(next)} ${next.code}` : 'Reproducir';

    const leadFacts = [
      ['Año', String(data.year)],
      data.genres.length ? ['Género', data.genres.join(', ')] : null,
      isSeries ? ['Temporadas', String(data.seasons.length)] : ['Duración', durationLabel(data.runtime)],
    ].filter(Boolean);

    const spread = `<section class="p2-spread">
      <figure class="p2-plate">
        <div class="p2-poster">${posterArt(data)}</div>
        <figcaption>
          <span class="p2-plate-rating">${ic('star')}${esc(numberLabel(data.rating))}</span>
          <span class="p2-plate-kind">${esc(data.kindLabel)}</span>
          <span>${isSeries ? `${data.seasons.length} temporadas` : durationLabel(data.runtime)}</span>
        </figcaption>
      </figure>
      <div class="p2-lead">
        <p class="p2-kind">${isSeries ? `Serie de ${esc(data.creator)}` : `Película de ${esc(data.director)}`}</p>
        <h1>${esc(data.title)}</h1>
        <p class="p2-deck">${esc(data.overview)}</p>
        <dl class="p2-facts-line">${leadFacts.map(([label, value]) => `<div><dt>${esc(label)}</dt><dd>${value}</dd></div>`).join('')}</dl>
        <div class="p2-actions">
          <button type="button" class="p2-btn p2-btn-primary" data-action="play">${ic('play')}${esc(primaryLabel)}</button>
          <button type="button" class="p2-btn p2-btn-line" data-action="favorite" aria-pressed="${state.favorite}">${ic(state.favorite ? 'heart-fill' : 'heart')}${favoriteLabel(state)}</button>
          <button type="button" class="p2-btn p2-btn-link" data-action="scroll-versions">${ic('layers')}${versionsCount(data)}</button>
        </div>
      </div>
    </section>`;

    let main = '';
    let margin = '';

    if (isSeries) {
      const episodes = season.episodes.map((episode) => {
        const isNext = next && episode.id === next.id;
        const inProgress = episode.progress > 0 && episode.progress < 100;
        return `<article class="p2-ep${isNext ? ' is-next' : ''}${episode.watched ? ' is-watched' : ''}">
          <button type="button" class="p2-ep-btn" data-action="play-episode" data-episode="${esc(episode.id)}" aria-label="${esc(playVerb(episode))} ${esc(episode.code)}, ${esc(episode.title)}">
            <span class="p2-ep-num" aria-hidden="true">${String(episode.number).padStart(2, '0')}</span>
            <span class="p2-ep-copy">
              <span class="p2-ep-title-row">
                <strong class="p2-ep-title">${esc(episode.title)}</strong>
                ${isNext ? `<span class="p2-ep-badge is-next">${inProgress ? 'En curso' : 'Siguiente'}</span>` : episode.watched ? `<span class="p2-ep-badge is-watched">${ic('check')}Visto</span>` : ''}
              </span>
              ${epMetaRow(episode, 'p2')}
              <span class="p2-ep-overview">${esc(episode.overview)}</span>
              ${inProgress ? `<span class="p2-ep-progress">${bar(episode.progress)}<span>${episode.progress}% visto</span></span>` : ''}
            </span>
            <span class="p2-ep-still">
              ${episodeStill(data, episode)}
              ${inProgress ? `<span class="p2-still-bar">${bar(episode.progress)}</span>` : ''}
            </span>
          </button>
        </article>`;
      }).join('');

      main = `<section class="p2-episodes" aria-label="Episodios de la serie">
        <header class="p2-sec-head">
          <h2>Episodios</h2>
          <div class="p2-season-tabs" role="group" aria-label="Temporada">${seasonTabs(data, season, 'p2')}</div>
        </header>
        ${season.overview ? `<p class="p2-season-intro">${esc(season.overview)}</p>` : ''}
        <div class="p2-ep-list">${episodes}</div>
      </section>`;

      margin = `<section class="p2-margin-block" id="versions-2">
          <h2>Versiones</h2>
          ${versionList(data, active, 'is-compact')}
        </section>
        <section class="p2-margin-block">
          <h2>Ficha</h2>
          ${factsHtml(data, active, 'p2-facts')}
        </section>
        <section class="p2-margin-block">
          <h2>Reparto</h2>
          <ul class="p2-cast">${data.cast.map((person) => `<li><strong>${esc(person.name)}</strong><span>${esc(person.role)}</span></li>`).join('')}</ul>
        </section>`;
    } else {
      const versionRows = data.versions.map((version, index) => {
        const tech = versionTech(version);
        return `<button type="button" class="p2-version" data-action="version" data-version="${esc(version.id)}" aria-pressed="${version.id === active.id}">
          <span class="p2-version-index" aria-hidden="true">${String(index + 1).padStart(2, '0')}</span>
          <span class="p2-version-copy">
            <strong>${esc(version.language)}</strong>
            ${tech.length ? `<span class="p2-version-tech">${tech.map((item) => `<span>${esc(item)}</span>`).join('')}</span>` : ''}
          </span>
          <span class="ver-radio" aria-hidden="true"></span>
          <span class="p2-version-go" aria-hidden="true">${ic('arrow-right')}</span>
        </button>`;
      }).join('');

      main = `<section class="p2-versions" id="versions-2" aria-label="Versiones disponibles">
        <header class="p2-sec-head">
          <h2>Versiones disponibles</h2>
          <span class="p2-sec-note">${data.versions.length} opciones</span>
        </header>
        <div class="p2-version-list">${versionRows}</div>
      </section>`;

      margin = `<section class="p2-margin-block">
          <h2>Ficha</h2>
          ${factsHtml(data, active, 'p2-facts')}
        </section>
        <section class="p2-margin-block">
          <h2>Reparto</h2>
          <ul class="p2-cast">${data.cast.map((person) => `<li><strong>${esc(person.name)}</strong><span>${esc(person.role)}</span></li>`).join('')}</ul>
        </section>`;
    }

    return `<div class="p2-page">
      ${topbar('p2', data, state)}
      <div class="p2-wash" aria-hidden="true">${wideArt(data)}</div>
      ${spread}
      <div class="p2-columns">
        <main class="p2-main">${main}</main>
        <aside class="p2-margin">${margin}</aside>
      </div>
      ${footer()}
    </div>`;
  }

  /* ========================================================================
     PROPUESTA 3 · Función continua (escenario centrado + episodio destacado)
     ======================================================================== */
  function renderP3(data, state) {
    const isSeries = data.kind === 'series';
    const active = activeVersion(data, state);
    const season = isSeries ? seasonOf(data, state.season) : null;
    const next = isSeries ? nextEpisode(season) : null;
    const spotlight = isSeries ? focusEpisode(season, state) : null;
    const target = isSeries ? spotlight : null;
    const primaryLabel = isSeries ? `${playVerb(target)} ${target.code}` : 'Reproducir';

    const stage = `<section class="p3-stage" aria-label="${esc(data.title)}">
      <div class="p3-stage-art" aria-hidden="true">${wideArt(data)}</div>
      <div class="p3-stage-shade" aria-hidden="true"></div>
      <div class="p3-stage-inner">
        <p class="p3-kind">${esc(data.kindLabel)}</p>
        <h1>${esc(data.title)}</h1>
        <ul class="p3-meta">
          <li>${esc(String(data.year))}</li>
          <li>${esc(data.genres.join(', '))}</li>
          <li>${isSeries ? `${data.seasons.length} temporadas` : durationLabel(data.runtime)}</li>
          <li class="p3-meta-rating">${ic('star')}${esc(numberLabel(data.rating))}</li>
        </ul>
        <div class="p3-actions">
          <button type="button" class="p3-btn p3-btn-primary" data-action="play">${ic('play')}${esc(primaryLabel)}</button>
          <button type="button" class="p3-btn p3-btn-ghost" data-action="favorite" aria-pressed="${state.favorite}">${ic(state.favorite ? 'heart-fill' : 'heart')}${favoriteLabel(state)}</button>
          <button type="button" class="p3-btn p3-btn-ghost" data-action="scroll-versions">${ic('layers')}${versionsCount(data)}</button>
        </div>
      </div>
    </section>`;

    let body = '';

    if (isSeries) {
      const inProgress = spotlight.progress > 0 && spotlight.progress < 100;
      const isNext = next && spotlight.id === next.id;
      const hasUnwatched = season.episodes.some((episode) => !episode.watched && episode.progress < 100);
      const spotLabel = isNext
        ? (inProgress ? 'Continuar viendo' : (hasUnwatched ? 'A continuación' : 'Temporada completa'))
        : 'Episodio seleccionado';

      const cards = season.episodes.map((episode) => {
        const episodeNext = next && episode.id === next.id;
        const episodeInProgress = episode.progress > 0 && episode.progress < 100;
        return `<article class="p3-card${spotlight.id === episode.id ? ' is-selected' : ''}${episode.watched ? ' is-watched' : ''}">
          <button type="button" class="p3-card-select" data-action="select-episode" data-episode="${esc(episode.id)}" aria-pressed="${spotlight.id === episode.id}" aria-label="Elegir ${esc(episode.code)}, ${esc(episode.title)}">
            <span class="p3-card-still">
              ${episodeStill(data, episode)}
              <span class="p3-still-code">${esc(episode.code)}</span>
              ${episode.watched ? `<span class="p3-still-watched">${ic('check')}Visto</span>` : ''}
              ${episodeInProgress ? `<span class="p3-still-bar">${bar(episode.progress)}</span>` : ''}
            </span>
            <span class="p3-card-copy">
              <span class="p3-card-top">
                ${episodeNext ? `<span class="p3-card-next"><i aria-hidden="true"></i>${episodeInProgress ? 'En curso' : 'Siguiente'}</span>` : `<span class="p3-card-state">Episodio ${String(episode.number).padStart(2, '0')}</span>`}
                <span class="p3-card-duration">${esc(durationLabel(episode.runtime))}</span>
              </span>
              <strong class="p3-card-title">${esc(episode.title)}</strong>
              <span class="p3-card-meta">${episodeMeta({ ...episode, runtime: 0 })}</span>
              <span class="p3-card-overview">${esc(episode.overview)}</span>
            </span>
          </button>
        </article>`;
      }).join('');

      body = `<section class="p3-episodes" aria-label="Episodios de la serie">
          <header class="p3-head">
            <div><p class="p3-kicker">Temporada ${esc(String(season.number))}</p><h2>Episodios</h2></div>
            <div class="p3-season-tabs" role="group" aria-label="Temporada">${seasonTabs(data, season, 'p3')}</div>
          </header>
          <article class="p3-spotlight" aria-label="Episodio destacado">
            <button type="button" class="p3-spot-art" data-action="play-episode" data-episode="${esc(spotlight.id)}" aria-label="${esc(playVerb(spotlight))} ${esc(spotlight.code)}, ${esc(spotlight.title)}">
              ${episodeStill(data, spotlight)}
              <span class="p3-still-code">${esc(spotlight.code)}</span>
              ${spotlight.watched ? `<span class="p3-still-watched">${ic('check')}Visto</span>` : ''}
              <span class="p3-spot-play" aria-hidden="true">${ic('play')}</span>
              ${inProgress ? `<span class="p3-still-bar">${bar(spotlight.progress)}</span>` : ''}
            </button>
            <div class="p3-spot-copy">
              <p class="p3-spot-kicker${isNext ? ' is-next' : ''}">${isNext ? '<span class="p3-pulse" aria-hidden="true"></span>' : ''}${spotLabel}</p>
              <h3>${esc(spotlight.title)}</h3>
              <span class="p3-ep-meta"><span class="ep-meta-code">${esc(spotlight.code)}</span>${episodeMeta(spotlight)}</span>
              <p class="p3-spot-overview">${esc(spotlight.overview)}</p>
              ${inProgress ? `<p class="p3-spot-progress">${bar(spotlight.progress, 'p3-spot-bar')}<span>${spotlight.progress}% visto</span></p>` : ''}
              <div class="p3-spot-actions">
                <button type="button" class="p3-btn p3-btn-primary" data-action="play-episode" data-episode="${esc(spotlight.id)}">${ic('play')}${esc(playVerb(spotlight))} ${esc(spotlight.code)}</button>
                <button type="button" class="p3-btn p3-btn-ghost" data-action="favorite" aria-pressed="${state.favorite}">${ic(state.favorite ? 'heart-fill' : 'heart')}${favoriteLabel(state)}</button>
              </div>
            </div>
          </article>
          <div class="p3-rail-head"><h3>${esc(season.name || 'Temporada ' + season.number)}</h3><span>Elige un episodio para ver su detalle</span></div>
          <div class="p3-rail" role="list">${cards}</div>
        </section>
        <section class="p3-about">
          <div class="p3-about-main">
            <h2>Sinopsis</h2>
            <p>${esc(data.overview)}</p>
            <section class="p3-cast-inline">
              <h2>Reparto</h2>
              <ul class="p3-cast-list">${data.cast.map((person) => `<li><strong>${esc(person.name)}</strong><span>${esc(person.role)}</span></li>`).join('')}</ul>
            </section>
          </div>
          <aside class="p3-about-side">
            <div class="p3-side-block" id="versions-3">
              <h2>Versiones</h2>
              ${versionList(data, active, 'is-compact')}
            </div>
            <div class="p3-side-block">
              <h2>Ficha</h2>
              ${factsHtml(data, active, 'p3-facts')}
            </div>
          </aside>
        </section>`;
    } else {
      const tiles = data.versions.map((version, index) => {
        const tech = versionTech(version);
        return `<button type="button" class="p3-ver-tile" data-action="version" data-version="${esc(version.id)}" aria-pressed="${version.id === active.id}">
          <span class="p3-ver-top">
            <span class="ver-radio" aria-hidden="true"></span>
            <span class="p3-ver-index" aria-hidden="true">${String(index + 1).padStart(2, '0')}</span>
          </span>
          <strong>${esc(version.language)}</strong>
          ${tech.length ? `<span class="p3-ver-tags">${tech.map((item) => `<span>${esc(item)}</span>`).join('')}</span>` : ''}
        </button>`;
      }).join('');

      body = `<section class="p3-movie-versions" id="versions-3" aria-label="Versiones disponibles">
          <header class="p3-head">
            <div><p class="p3-kicker">En tu fuente</p><h2>Elige versión</h2></div>
            <span class="p3-sec-note">${data.versions.length} opciones</span>
          </header>
          <div class="p3-ver-grid">${tiles}</div>
        </section>
        <section class="p3-about">
          <div class="p3-about-main">
            <h2>Sinopsis</h2>
            <p>${esc(data.overview)}</p>
            <section class="p3-cast-inline">
              <h2>Reparto</h2>
              <ul class="p3-cast-list">${data.cast.map((person) => `<li><strong>${esc(person.name)}</strong><span>${esc(person.role)}</span></li>`).join('')}</ul>
            </section>
          </div>
          <aside class="p3-about-side">
            <div class="p3-side-block">
              <h2>Ficha</h2>
              ${factsHtml(data, active, 'p3-facts')}
            </div>
          </aside>
        </section>`;
    }

    return `<div class="p3-page">
      ${topbar('p3', data, state)}
      ${stage}
      <div class="p3-body">${body}</div>
      ${footer()}
    </div>`;
  }

  window.WTV_DETAIL_RENDER = {
    1: renderP1,
    2: renderP2,
    3: renderP3,
  };
})();
