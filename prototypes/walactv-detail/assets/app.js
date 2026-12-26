/* WalacTV · ficha · estado del prototipo, conmutadores, interacción y teclado */
(function () {
  const D = window.WTV_DETAIL_DATA;
  const U = window.WTV_DETAIL_UI;
  const R = window.WTV_DETAIL_RENDER;
  const {
    esc, seasonOf, nextEpisode, focusEpisode, activeVersion, versionLabel, playVerb, numberLabel,
  } = U;

  const app = document.getElementById('app');
  const frame = document.getElementById('frame');
  const fullBtn = document.getElementById('fullBtn');
  const toastHost = document.getElementById('toastHost');

  const state = {
    proposal: 1,
    kind: 'series',
    view: 'desktop',
    season: 2,
    focusEp: null,
    version: { series: 0, movie: 0 },
    favorite: false,
  };

  const VIEWS = ['desktop', 'tablet', 'mobile', 'small'];
  const reduceMotion = () => window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  function readUrl() {
    const params = new URLSearchParams(window.location.search);
    const proposal = Number(params.get('p'));
    if ([1, 2, 3].includes(proposal)) state.proposal = proposal;
    const kind = params.get('t');
    if (kind === 'movie' || kind === 'series') state.kind = kind;
    const view = params.get('v');
    if (VIEWS.includes(view)) state.view = view;
  }

  function writeUrl() {
    try {
      const params = new URLSearchParams(window.location.search);
      params.set('p', String(state.proposal));
      params.set('t', state.kind);
      params.set('v', state.view);
      window.history.replaceState(null, '', `${window.location.pathname}?${params.toString()}`);
    } catch { /* file:// u orígenes restringidos: el prototipo sigue funcionando */ }
  }

  function syncControls() {
    frame.dataset.view = state.view;
    app.dataset.proposal = String(state.proposal);
    app.dataset.kind = state.kind;
    document.querySelectorAll('[data-proposal-button]').forEach((button) => {
      button.setAttribute('aria-pressed', String(Number(button.dataset.proposalButton) === state.proposal));
    });
    document.querySelectorAll('[data-kind-button]').forEach((button) => {
      button.setAttribute('aria-pressed', String(button.dataset.kindButton === state.kind));
    });
    document.querySelectorAll('[data-view-button]').forEach((button) => {
      button.setAttribute('aria-pressed', String(button.dataset.viewButton === state.view));
    });
  }

  let toastTimer = 0;
  function toast(message) {
    window.clearTimeout(toastTimer);
    toastHost.textContent = message;
    toastHost.classList.add('is-on');
    toastTimer = window.setTimeout(() => toastHost.classList.remove('is-on'), 2400);
  }

  function data() {
    return D[state.kind];
  }

  function render(options = {}) {
    const keepScroll = options.keepScroll === true;
    const scrollTop = keepScroll ? app.scrollTop : 0;
    app.innerHTML = R[state.proposal](data(), state);
    app.scrollTop = scrollTop;
    syncControls();
    writeUrl();
  }

  function currentSeriesContext() {
    const series = D.series;
    const season = seasonOf(series, state.season);
    const spotlight = state.proposal === 3
      ? focusEpisode(season, state)
      : nextEpisode(season);
    return { series, season, spotlight };
  }

  function findEpisode(id) {
    for (const seriesSeason of D.series.seasons) {
      const episode = seriesSeason.episodes.find((entry) => entry.id === id);
      if (episode) return episode;
    }
    return null;
  }

  function playAction() {
    if (state.kind === 'movie') {
      const movie = D.movie;
      const version = activeVersion(movie, state);
      toast(`Reproduciendo ${movie.title} · ${versionLabel(version)}`);
      return;
    }
    const { series, spotlight } = currentSeriesContext();
    toast(`Reproduciendo ${series.title} · ${spotlight.code} · ${spotlight.title}`);
  }

  function restoreFocus(selector) {
    window.requestAnimationFrame(() => {
      const target = app.querySelector(selector);
      if (target) target.focus({ preventScroll: true });
    });
  }

  function handleAction(element, event) {
    const action = element.dataset.action;
    if (!action) return;

    if (action === 'season') {
      state.season = Number(element.dataset.season);
      state.focusEp = null;
      render({ keepScroll: true });
      restoreFocus(`[data-action="season"][data-season="${state.season}"]`);
      return;
    }

    if (action === 'version') {
      const index = data().versions.findIndex((version) => version.id === element.dataset.version);
      if (index >= 0) {
        state.version[state.kind] = index;
        render({ keepScroll: true });
        toast(`Versión: ${versionLabel(data().versions[index])}`);
        restoreFocus(`[data-action="version"][data-version="${data().versions[index].id}"]`);
      }
      return;
    }

    if (action === 'favorite') {
      state.favorite = !state.favorite;
      render({ keepScroll: true });
      toast(state.favorite ? 'Añadido a Mi lista' : 'Quitado de Mi lista');
      const hasHeroFavorite = !!app.querySelector('.p1-btn[data-action="favorite"], .p2-btn[data-action="favorite"], .p3-btn[data-action="favorite"]');
      if (hasHeroFavorite) restoreFocus(`button[data-action="favorite"]`);
      return;
    }

    if (action === 'select-episode') {
      state.focusEp = element.dataset.episode;
      render({ keepScroll: true });
      restoreFocus(`[data-action="select-episode"][data-episode="${state.focusEp}"]`);
      return;
    }

    if (action === 'play') {
      playAction();
      return;
    }

    if (action === 'play-episode') {
      const episode = findEpisode(element.dataset.episode);
      if (episode) toast(`Reproduciendo ${D.series.title} · ${episode.code} · ${episode.title}`);
      return;
    }

    if (action === 'scroll-versions') {
      const target = app.querySelector(`#versions-${state.proposal}`);
      if (target) target.scrollIntoView({ behavior: reduceMotion() ? 'auto' : 'smooth', block: 'start' });
      return;
    }

    if (action === 'back') {
      toast(`Volver a ${state.kind === 'series' ? 'Series' : 'Películas'}`);
    }
  }

  app.addEventListener('click', (event) => {
    const element = event.target.closest('[data-action]');
    if (!element || !app.contains(element)) return;
    handleAction(element, event);
  });

  app.addEventListener('keydown', (event) => {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    const card = event.target.closest('.p3-rail [data-action="select-episode"]');
    if (!card) return;
    const cards = Array.from(app.querySelectorAll('.p3-rail [data-action="select-episode"]'));
    const index = cards.indexOf(card);
    const next = cards[index + (event.key === 'ArrowRight' ? 1 : -1)];
    if (next) {
      event.preventDefault();
      next.focus();
    }
  });

  document.querySelectorAll('[data-proposal-button]').forEach((button) => {
    button.addEventListener('click', () => {
      state.proposal = Number(button.dataset.proposalButton);
      state.focusEp = null;
      render();
    });
  });

  document.querySelectorAll('[data-kind-button]').forEach((button) => {
    button.addEventListener('click', () => {
      state.kind = button.dataset.kindButton;
      state.focusEp = null;
      render();
    });
  });

  document.querySelectorAll('[data-view-button]').forEach((button) => {
    button.addEventListener('click', () => {
      state.view = button.dataset.viewButton;
      syncControls();
      writeUrl();
    });
  });

  if (fullBtn) {
    fullBtn.addEventListener('click', () => {
      document.body.classList.toggle('is-full');
      const isFull = document.body.classList.contains('is-full');
      fullBtn.textContent = isFull ? 'Salir de pantalla completa' : 'Pantalla completa';
      fullBtn.setAttribute('aria-pressed', String(isFull));
    });
  }

  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && document.body.classList.contains('is-full')) {
      document.body.classList.remove('is-full');
      if (fullBtn) {
        fullBtn.textContent = 'Pantalla completa';
        fullBtn.setAttribute('aria-pressed', 'false');
      }
    }
  });

  readUrl();
  render();
})();
