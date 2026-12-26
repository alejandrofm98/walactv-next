/* WalacTV · mockup interactivo del reproductor de episodios
   - Avisos de resumen/intro con duración configurable
   - Tarjeta de siguiente episodio al entrar en créditos, con still o respaldo y cuenta atrás
   - Simulación local: sin vídeo real, sin red, sin API */
(function () {
  const DATA = window.WTV_PLAYER_DATA;
  const ART = window.WTV_PLAYER_ART;
  const episodes = DATA.episodes;
  const proposal = Number(document.body.dataset.proposal || 1);
  const reduceMotion = () => window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  const mount = document.getElementById('playerMount');
  const protoFrame = document.getElementById('protoFrame');
  const protoShell = document.querySelector('.proto-shell');

  const ICONS = {
    back: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 12H5m6 6-6-6 6-6"/></svg>',
    skip: '<svg class="skip-icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M5 5.5v13l9.4-6.5z"/><path d="M16.5 5.5h2.3v13h-2.3z"/></svg>',
    close: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18"/></svg>',
    play: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m8 5 11 7-11 7z"/></svg>',
    pause: '<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="6.5" y="5" width="3.6" height="14" rx="1"/><rect x="13.9" y="5" width="3.6" height="14" rx="1"/></svg>',
    playSmall: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m8 5 11 7-11 7z"/></svg>',
    back10: '<svg class="skip-icon-svg" viewBox="0 0 32 32" aria-hidden="true"><path d="M22 6a11 11 0 1 0 3 17M22 6l6 0M22 6v6"/><text x="14" y="20" text-anchor="middle">10</text></svg>',
    fwd10: '<svg class="skip-icon-svg" viewBox="0 0 32 32" aria-hidden="true"><path d="M10 6a11 11 0 1 1-3 17M10 6 4 6M10 6v6"/><text x="18" y="20" text-anchor="middle">10</text></svg>',
    volume: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9.5h3.2L12 5.8v12.4L7.2 14.5H4z"/><path d="M15.6 9.2a4 4 0 0 1 0 5.6M18.3 6.8a7.6 7.6 0 0 1 0 10.4"/></svg>',
    muted: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 9.5h3.2L12 5.8v12.4L7.2 14.5H4z"/><path d="m15.5 9.5 5 5m0-5-5 5"/></svg>',
    subtitles: '<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3.5" y="5" width="17" height="14" rx="2.4"/><path d="M7 11h4M13.5 11h3.5M7 14.5h2.5M12 14.5h5"/></svg>',
    layers: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m12 3.5 8.5 4.75L12 13 3.5 8.25z"/><path d="m3.5 12.25 8.5 4.75 8.5-4.75"/><path d="m3.5 16.25 8.5 4.75 8.5-4.75"/></svg>',
    pip: '<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="5" width="18" height="14" rx="2.4"/><rect x="12" y="11" width="6.5" height="4.8" rx="1"/></svg>',
    fullscreen: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8.5 4.5h-4v4M15.5 4.5h4v4M8.5 19.5h-4v-4M15.5 19.5h4v-4"/></svg>',
  };

  mount.innerHTML = `
    <div class="player-app" id="playerApp" data-proposal="${proposal}">
      <div class="stage">
        <div class="video-frame" id="videoFrame" data-controls="visible">
          <div class="art-ambient" id="artAmbient" aria-hidden="true"></div>
          <div class="art-layer" id="artLayer"></div>
          <div class="art-vignette" aria-hidden="true"></div>

          <header class="topbar overlay-chrome">
            <button class="icon-circle" id="backBtn" type="button" aria-label="Volver a la serie">${ICONS.back}</button>
            <div class="title-cluster">
              <div class="series-title" id="seriesTitle">${DATA.series.title}</div>
              <div class="episode-line"><span class="mono" id="currentCode">T02 E02</span><span aria-hidden="true">·</span><span class="ep-name" id="currentTitle">Adiós, Mrs. Selvig</span></div>
            </div>
            <div class="tech-chips" aria-label="Calidad y audio">
              <span class="tech-chip">1080p</span><span class="tech-chip">5.1</span><span class="tech-chip">ES</span>
            </div>
          </header>

          <div class="skip-slot">
            <button class="skip-prompt" id="skipPrompt" type="button">
              <span class="skip-icon-box">${ICONS.skip}</span>
              <span class="skip-copy"><span class="skip-sub" id="skipSub">Intro</span><span class="skip-label" id="skipLabel">Saltar intro</span></span>
              <span class="skip-timer" id="skipTimer" aria-hidden="true">7 s</span>
              <span class="skip-line" aria-hidden="true"><i id="skipLineFill"></i></span>
            </button>
          </div>

          <aside class="next-card" id="nextCard" role="region" aria-live="polite" aria-label="Siguiente episodio" data-mode="next">
            <div class="next-still">
              <div class="next-art" id="nextArt"></div>
              <div class="next-fallback" id="nextFallback" hidden><small id="nextFallbackSub">Temporada 2</small><strong id="nextFallbackCode">E03</strong></div>
              <span class="next-code-chip mono" id="nextChip">T02 E03</span>
            </div>
            <button class="next-close" id="nextClose" type="button" aria-label="Ahora no: cerrar el aviso de siguiente episodio">${ICONS.close}</button>
            <div class="next-body">
              <p class="next-kicker" id="nextKicker">Siguiente episodio</p>
              <h2 class="next-title" id="nextTitle">¿Quién está viva?</h2>
              <p class="next-meta" id="nextMeta"></p>
              <p class="next-overview" id="nextOverview"></p>
            </div>
            <div class="next-count-row" id="nextCountRow" aria-hidden="true">
              <div class="next-ring" id="nextRing"><span id="nextRingValue">8 s</span></div>
              <span class="next-count-label" id="nextCountLabel">Empieza en 8 s</span>
              <div class="next-count-line"><i id="nextCountFill"></i></div>
            </div>
            <div class="next-actions">
              <button class="next-primary" id="nextPlay" type="button"></button>
              <button class="next-secondary" id="nextSeries" type="button">Volver a la serie</button>
            </div>
          </aside>

          <div class="controls-dock overlay-chrome" id="controlsDock">
            <div class="timeline-row">
              <span class="time time-current" id="timeCurrent">00:00</span>
              <div class="timeline-track" id="timelineTrack">
                <div class="timeline-rail">
                  <span class="timeline-buffer" id="timelineBuffer"></span>
                  <span class="timeline-played" id="timelinePlayed"></span>
                  <i class="seg-mark seg-mark-recap" id="markRecap"></i>
                  <i class="seg-mark seg-mark-intro" id="markIntro"></i>
                  <i class="seg-mark seg-mark-outro" id="markOutro"></i>
                  <span class="timeline-knob" id="timelineKnob"></span>
                </div>
                <input id="timelineInput" type="range" min="0" max="100" step="1" value="0" aria-label="Posición de reproducción" aria-describedby="segmentSummary">
                <span id="segmentSummary" class="visually-hidden"></span>
              </div>
              <span class="time time-total" id="timeTotal">46:12</span>
            </div>
            <div class="control-row">
              <button class="ctl-btn play-btn" id="playBtn" type="button" aria-label="Reproducir">${ICONS.play}</button>
              <button class="ctl-btn back-ten-btn" id="back10" type="button" aria-label="Retroceder 10 segundos">${ICONS.back10}</button>
              <button class="ctl-btn plus-ten-btn" id="fwd10" type="button" aria-label="Avanzar 10 segundos">${ICONS.fwd10}</button>
              <button class="ctl-btn" id="volumeBtn" type="button" aria-label="Silenciar">${ICONS.volume}</button>
              <div class="volume-slider" aria-hidden="true"><i></i></div>
              <div class="ctl-spacer"></div>
              <button class="ctl-btn subtitles-btn" type="button" aria-label="Audio y subtítulos" title="Audio y subtítulos">${ICONS.subtitles}</button>
              <button class="ctl-btn versions-btn" type="button" aria-label="Fuentes y versiones" title="Fuentes y versiones">${ICONS.layers}</button>
              <button class="ctl-btn pip-btn" type="button" aria-label="Picture in Picture" title="Picture in Picture">${ICONS.pip}</button>
              <button class="ctl-btn fullscreen-btn" id="fullscreenBtn" type="button" aria-label="Pantalla completa" title="Pantalla completa">${ICONS.fullscreen}</button>
            </div>
          </div>
        </div>
      </div>
      <div class="toast" id="toast" role="status" aria-live="polite"></div>
    </div>`;

  const $ = (id) => document.getElementById(id);
  const app = $('playerApp');
  const videoFrame = $('videoFrame');
  const artLayer = $('artLayer');
  const artAmbient = $('artAmbient');
  const seriesTitle = $('seriesTitle');
  const currentCode = $('currentCode');
  const currentTitle = $('currentTitle');
  const skipPrompt = $('skipPrompt');
  const skipSub = $('skipSub');
  const skipLabel = $('skipLabel');
  const skipTimer = $('skipTimer');
  const skipLineFill = $('skipLineFill');
  const nextCard = $('nextCard');
  const nextArt = $('nextArt');
  const nextFallback = $('nextFallback');
  const nextFallbackSub = $('nextFallbackSub');
  const nextFallbackCode = $('nextFallbackCode');
  const nextChip = $('nextChip');
  const nextClose = $('nextClose');
  const nextKicker = $('nextKicker');
  const nextTitle = $('nextTitle');
  const nextMeta = $('nextMeta');
  const nextOverview = $('nextOverview');
  const nextCountRow = $('nextCountRow');
  const nextRing = $('nextRing');
  const nextRingValue = $('nextRingValue');
  const nextCountLabel = $('nextCountLabel');
  const nextCountFill = $('nextCountFill');
  const nextPlay = $('nextPlay');
  const nextSeries = $('nextSeries');
  const controlsDock = $('controlsDock');
  const timelineTrack = $('timelineTrack');
  const timelineInput = $('timelineInput');
  const timelinePlayed = $('timelinePlayed');
  const timelineKnob = $('timelineKnob');
  const timelineBuffer = $('timelineBuffer');
  const timeCurrent = $('timeCurrent');
  const timeTotal = $('timeTotal');
  const markRecap = $('markRecap');
  const markIntro = $('markIntro');
  const markOutro = $('markOutro');
  const segmentSummary = $('segmentSummary');
  const playBtn = $('playBtn');
  const backBtn = $('backBtn');
  const back10 = $('back10');
  const fwd10 = $('fwd10');
  const volumeBtn = $('volumeBtn');
  const fullscreenBtn = $('fullscreenBtn');
  const toastEl = $('toast');

  const VIEWS = ['desktop', 'tablet', 'mobile', 'small'];
  const SCENES = ['recap', 'intro', 'credits', 'final'];
  const state = {
    episodeIndex: 0,
    t: 0,
    playing: false,
    scene: 'credits',
    promptDuration: DATA.defaults.promptDuration,
    nextDuration: DATA.defaults.nextDuration,
    hideImage: false,
    controlsVisible: true,
    lastActivity: 0,
    muted: false,
    fullscreen: false,
    currentSegKey: null,
    prompt: { kind: null, active: false, remaining: 0, paused: false, segment: null },
    next: { active: false, mode: 'next', remaining: 0, paused: false, dismissed: false },
    view: 'desktop',
  };

  let lastFrame = performance.now();
  let toastTimer = 0;

  const currentEpisode = () => episodes[state.episodeIndex];
  const nextEpisode = () => episodes[state.episodeIndex + 1] || null;

  function formatTime(totalSeconds) {
    const s = Math.max(0, Math.floor(totalSeconds));
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    const sec = s % 60;
    const mm = String(m).padStart(2, '0');
    const ss = String(sec).padStart(2, '0');
    return h ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
  }
  function formatDuration(seconds) {
    const s = Math.max(0, Math.round(seconds));
    const m = Math.floor(s / 60), r = s % 60;
    return r ? `${m}:${String(r).padStart(2, '0')}` : `${m}:00`;
  }
  function toast(message) {
    window.clearTimeout(toastTimer);
    toastEl.textContent = message;
    toastEl.classList.add('is-on');
    toastTimer = window.setTimeout(() => toastEl.classList.remove('is-on'), 2300);
  }

  function segmentAt(episode, t) {
    const segs = episode.segments || {};
    if (segs.recap && t >= segs.recap.start && t < segs.recap.end) return { kind: 'recap', segment: segs.recap };
    if (segs.intro && t >= segs.intro.start && t < segs.intro.end) return { kind: 'intro', segment: segs.intro };
    if (segs.outro && t >= segs.outro.start && t < segs.outro.end) return { kind: 'outro', segment: segs.outro };
    return null;
  }

  function setPromptUI() {
    const p = state.prompt;
    skipPrompt.style.setProperty('--skip-p', String(Math.max(0, Math.min(1, p.remaining / state.promptDuration))));
    skipLineFill.style.width = `${Math.max(0, Math.min(100, (p.remaining / state.promptDuration) * 100))}%`;
    skipTimer.textContent = `${Math.max(0, Math.ceil(p.remaining))} s`;
    skipPrompt.classList.toggle('is-paused', !!p.paused);
  }
  function updateNextCountdownUI() {
    const n = state.next;
    if (!n.active || n.mode !== 'next') return;
    const p = Math.max(0, Math.min(1, n.remaining / state.nextDuration));
    nextCard.style.setProperty('--next-p', p.toFixed(4));
    nextCountFill.style.width = `${p * 100}%`;
    const secs = Math.max(0, Math.ceil(n.remaining));
    nextRingValue.textContent = `${secs} s`;
    nextCountLabel.textContent = n.paused ? 'En pausa' : (proposal === 3 ? 'Empieza en' : `Empieza en ${secs} s`);
  }
  function updatePlaybackUI() {
    const ep = currentEpisode();
    const dur = ep.duration;
    const pct = Math.max(0, Math.min(100, (state.t / dur) * 100));
    timelineInput.max = String(dur);
    timelineInput.value = String(Math.round(state.t));
    timelineInput.setAttribute('aria-valuetext', `${formatTime(state.t)} de ${formatTime(dur)}`);
    timeCurrent.textContent = formatTime(state.t);
    timeTotal.textContent = formatTime(dur);
    timelinePlayed.style.width = `${pct}%`;
    timelineKnob.style.left = `${pct}%`;
  }
  function updatePlayState() {
    app.dataset.playing = String(state.playing);
    playBtn.innerHTML = state.playing ? ICONS.pause : ICONS.play;
    playBtn.setAttribute('aria-label', state.playing ? 'Pausar' : 'Reproducir');
    if (state.playing) {
      state.lastActivity = performance.now();
    } else {
      setControlsVisible(true);
    }
  }
  function setControlsVisible(visible) {
    state.controlsVisible = visible;
    videoFrame.dataset.controls = visible ? 'visible' : 'hidden';
    if (visible) state.lastActivity = performance.now();
  }
  function revealControls() {
    setControlsVisible(true);
  }

  function updateArtForEpisode(animate) {
    const ep = currentEpisode();
    const artKey = ep.stillKey || 'corridor';
    artLayer.innerHTML = ART.wideArt(artKey);
    artAmbient.innerHTML = ART.wideArt(artKey);
    if (animate && !reduceMotion()) {
      artLayer.classList.remove('is-switching');
      void artLayer.offsetWidth;
      artLayer.classList.add('is-switching');
    }
    timelineBuffer.style.width = `${58 + (state.episodeIndex % 3) * 8}%`;
  }

  function updateEpisodeUI({ animate = false } = {}) {
    const ep = currentEpisode();
    seriesTitle.textContent = DATA.series.title;
    currentCode.textContent = ep.code;
    currentTitle.textContent = ep.title;
    timelineInput.max = String(ep.duration);
    updateArtForEpisode(animate);
    const dur = ep.duration;
    const placeMark = (el, seg) => {
      if (!seg) { el.style.display = 'none'; return; }
      el.style.display = '';
      el.style.left = `${(seg.start / dur) * 100}%`;
      el.style.width = `${Math.max(0, ((seg.end - seg.start) / dur) * 100)}%`;
    };
    placeMark(markRecap, ep.segments.recap);
    placeMark(markIntro, ep.segments.intro);
    placeMark(markOutro, ep.segments.outro);
    const parts = [];
    if (ep.segments.recap) parts.push(`resumen de ${formatTime(ep.segments.recap.start)} a ${formatTime(ep.segments.recap.end)}`);
    if (ep.segments.intro) parts.push(`intro de ${formatTime(ep.segments.intro.start)} a ${formatTime(ep.segments.intro.end)}`);
    if (ep.segments.outro) parts.push(`créditos de ${formatTime(ep.segments.outro.start)} a ${formatTime(ep.segments.outro.end)}`);
    segmentSummary.textContent = parts.length ? `Marcas del episodio: ${parts.join('; ')}.` : '';
  }

  function hidePrompt() {
    state.prompt.active = false;
    state.prompt.paused = false;
    state.prompt.kind = null;
    skipPrompt.classList.remove('is-visible', 'is-paused');
  }
  function armPrompt(kind, segment) {
    state.prompt = {
      kind,
      segment,
      active: true,
      paused: false,
      remaining: state.promptDuration,
    };
    const label = kind === 'intro' ? 'Saltar intro' : 'Saltar resumen';
    const segName = kind === 'intro' ? 'Intro' : 'Resumen';
    skipLabel.textContent = label;
    skipSub.textContent = `${segName} · ${formatDuration(segment.end - segment.start)}`;
    skipPrompt.setAttribute('aria-label', `${label}. ${segName} de ${formatDuration(segment.end - segment.start)}. El aviso se oculta en ${state.promptDuration} segundos.`);
    skipPrompt.classList.add('is-visible');
    skipPrompt.classList.remove('is-paused');
    setPromptUI();
  }

  function renderNextContent() {
    const n = state.next;
    const ep = currentEpisode();
    if (n.mode === 'final') {
      nextCard.dataset.mode = 'final';
      nextKicker.textContent = 'Fin de la serie';
      nextTitle.textContent = 'Has llegado al final de esta fuente.';
      nextMeta.innerHTML = '';
      nextOverview.textContent = '';
      nextCountRow.hidden = true;
      nextPlay.innerHTML = '<span>Volver a la serie</span>';
      nextSeries.textContent = 'Reproducir de nuevo';
      nextCard.setAttribute('aria-label', 'Fin de la serie. Has llegado al final de esta fuente.');
      return;
    }
    const next = nextEpisode();
    if (!next) return;
    nextCard.dataset.mode = 'next';
    nextChip.textContent = next.code;
    nextKicker.textContent = 'Siguiente episodio';
    nextTitle.textContent = next.title;
    const metaBits = [
      `<span>Temporada ${next.season} · Episodio ${next.number}</span>`,
      `<span>${next.runtime} min</span>`,
    ];
    if (typeof next.rating === 'number') metaBits.push(`<span>★ ${next.rating.toFixed(1).replace('.', ',')}</span>`);
    nextMeta.innerHTML = metaBits.join('');
    nextOverview.textContent = next.overview || '';
    nextCountRow.hidden = false;
    const hasImage = !!next.stillKey && !state.hideImage;
    if (hasImage) {
      nextArt.innerHTML = ART.wideArt(next.stillKey);
      nextArt.hidden = false;
      nextFallback.hidden = true;
    } else {
      nextArt.innerHTML = '';
      nextArt.hidden = true;
      nextFallback.hidden = false;
      nextFallbackSub.textContent = `Temporada ${next.season}`;
      nextFallbackCode.textContent = `E${String(next.number).padStart(2, '0')}`;
    }
    const primaryLabel = proposal === 2 ? 'Ver siguiente episodio' : 'Ver ahora';
    nextPlay.innerHTML = `${ICONS.playSmall}<span>${primaryLabel}</span>`;
    nextSeries.textContent = 'Volver a la serie';
    nextCard.setAttribute('aria-label', `Siguiente episodio: ${next.code}, ${next.title}.${hasImage ? '' : ' Sin imagen disponible.'}`);
  }

  function showNextCard(mode = 'next', { remaining = state.nextDuration } = {}) {
    if (mode === 'next' && !nextEpisode()) mode = 'final';
    state.next = { active: true, mode, remaining, paused: false, dismissed: false };
    renderNextContent();
    nextCard.classList.remove('is-paused');
    nextCard.classList.add('is-visible');
    updateNextCountdownUI();
  }
  function hideNextCard() {
    state.next.active = false;
    state.next.paused = false;
    nextCard.classList.remove('is-visible', 'is-paused');
  }

  function evaluateSegment({ seek = false } = {}) {
    const ep = currentEpisode();
    const seg = segmentAt(ep, state.t);
    const key = seg ? `${ep.id}:${seg.kind}:${seg.start}` : `${ep.id}:none`;
    if (!seek && key === state.currentSegKey) return;
    state.currentSegKey = key;
    if (seg && (seg.kind === 'recap' || seg.kind === 'intro')) {
      if (state.next.active) hideNextCard();
      const same = state.prompt.active && state.prompt.kind === seg.kind && !seek;
      if (!same) armPrompt(seg.kind, seg.segment);
    } else if (seg && seg.kind === 'outro') {
      hidePrompt();
      if (nextEpisode()) {
        showNextCard('next');
      } else {
        hideNextCard();
      }
    } else {
      hidePrompt();
      if (state.next.active && state.next.mode === 'next') hideNextCard();
    }
  }

  function endReached() {
    const ep = currentEpisode();
    state.t = ep.duration;
    state.playing = false;
    hidePrompt();
    updatePlaybackUI();
    updatePlayState();
    setControlsVisible(true);
    if (nextEpisode()) {
      showNextCard('next', { remaining: state.nextDuration });
    } else {
      showNextCard('final');
      updateNextCountdownUI();
    }
  }

  function loadScene(scene, { play = true, silent = false } = {}) {
    state.scene = scene;
    hidePrompt();
    hideNextCard();
    state.next.dismissed = false;
    state.currentSegKey = null;
    state.muted = false;
    volumeBtn.innerHTML = ICONS.volume;
    volumeBtn.setAttribute('aria-label', 'Silenciar');

    if (scene === 'final') {
      state.episodeIndex = episodes.length - 1;
      const ep = currentEpisode();
      state.t = ep.duration;
      state.playing = false;
      updateEpisodeUI({ animate: true });
      updatePlaybackUI();
      updatePlayState();
      setControlsVisible(true);
      showNextCard('final');
      if (!silent) toast(`Final de ${ep.code} · ${ep.title}`);
      syncSceneButtons();
      writeUrl();
      return;
    }

    let ep = currentEpisode();
    if (scene === 'recap' && !ep.segments.recap) { state.episodeIndex = 0; ep = currentEpisode(); }
    if (scene === 'intro' && !ep.segments.intro) { state.episodeIndex = 0; ep = currentEpisode(); }
    if (scene === 'credits' && !ep.segments.outro) { state.episodeIndex = 0; ep = currentEpisode(); }

    if (scene === 'recap') state.t = ep.segments.recap.start + 0.5;
    else if (scene === 'intro') state.t = ep.segments.intro.start + 0.5;
    else if (scene === 'credits') state.t = ep.segments.outro.start + 0.5;
    else state.t = 0;

    state.playing = play;
    updateEpisodeUI({ animate: !silent });
    evaluateSegment({ seek: true });
    updatePlaybackUI();
    updatePlayState();
    setControlsVisible(true);
    syncSceneButtons();
    writeUrl();
  }

  function playNext() {
    const next = nextEpisode();
    if (!next) return;
    hideNextCard();
    hidePrompt();
    state.episodeIndex += 1;
    state.t = 0;
    state.playing = true;
    state.scene = 'playing';
    state.currentSegKey = null;
    state.next = { active: false, mode: 'next', remaining: state.nextDuration, paused: false, dismissed: false };
    updateEpisodeUI({ animate: true });
    evaluateSegment({ seek: true });
    updatePlaybackUI();
    updatePlayState();
    setControlsVisible(true);
    clearSceneButtons();
    toast(`Reproduciendo ${next.code} · ${next.title}`);
    writeUrl();
  }

  function replayCurrent() {
    hideNextCard();
    hidePrompt();
    state.t = 0;
    state.playing = true;
    state.currentSegKey = null;
    state.next = { active: false, mode: 'next', remaining: state.nextDuration, paused: false, dismissed: false };
    const ep = currentEpisode();
    updateEpisodeUI({ animate: true });
    evaluateSegment({ seek: true });
    updatePlaybackUI();
    updatePlayState();
    setControlsVisible(true);
    toast(`Repitiendo ${ep.code} · ${ep.title}`);
  }

  function togglePlay() {
    if (state.t >= currentEpisode().duration) {
      if (state.next.active && state.next.mode === 'next' && nextEpisode()) {
        playNext();
      } else {
        replayCurrent();
      }
      return;
    }
    state.playing = !state.playing;
    if (state.playing) {
      state.lastActivity = performance.now();
    } else {
      setControlsVisible(true);
    }
    updatePlayState();
  }

  function seekTo(value) {
    const ep = currentEpisode();
    const dur = ep.duration;
    hidePrompt();
    state.t = Math.max(0, Math.min(dur, value));
    if (state.t >= dur) {
      updatePlaybackUI();
      endReached();
      return;
    }
    if (state.next.mode === 'final') {
      hideNextCard();
      state.next = { active: false, mode: 'next', remaining: state.nextDuration, paused: false, dismissed: false };
    }
    state.currentSegKey = null;
    evaluateSegment({ seek: true });
    updatePlaybackUI();
  }

  function dismissNext() {
    if (state.next.mode === 'final') return;
    state.next.dismissed = true;
    hideNextCard();
  }

  function setNextPaused(paused) {
    if (!state.next.active || state.next.mode !== 'next') return;
    state.next.paused = paused;
    nextCard.classList.toggle('is-paused', paused);
    updateNextCountdownUI();
  }
  function setPromptPaused(paused) {
    if (!state.prompt.active) return;
    state.prompt.paused = paused;
    skipPrompt.classList.toggle('is-paused', paused);
    setPromptUI();
  }

  /* ---------- Bucle de reproducción simulada ---------- */
  function tick(now) {
    const delta = Math.min(0.25, Math.max(0, (now - lastFrame) / 1000));
    lastFrame = now;

    if (state.playing) {
      const ep = currentEpisode();
      const nextT = state.t + delta;
      if (nextT >= ep.duration) {
        endReached();
      } else {
        state.t = nextT;
        evaluateSegment();
        updatePlaybackUI();
      }

      const p = state.prompt;
      if (p.active && !p.paused) {
        p.remaining -= delta;
        if (p.remaining <= 0) {
          p.remaining = 0;
          hidePrompt();
        } else {
          setPromptUI();
        }
      }

      const n = state.next;
      if (n.active && n.mode === 'next' && !n.paused && !n.dismissed) {
        n.remaining -= delta;
        if (n.remaining <= 0) {
          n.remaining = 0;
          if (nextEpisode()) {
            playNext();
          } else {
            hideNextCard();
          }
        } else {
          updateNextCountdownUI();
        }
      }

      // Autoocultado de controles a los 3 s de inactividad, salvo foco de teclado dentro del chrome
      const active = document.activeElement;
      const focusInChrome = active && controlsDock.contains(active);
      if (focusInChrome) state.lastActivity = now;
      if (state.controlsVisible && !focusInChrome && now - state.lastActivity > 3000) {
        setControlsVisible(false);
      }
    }

    requestAnimationFrame(tick);
  }

  /* ---------- Eventos del reproductor ---------- */
  playBtn.addEventListener('click', () => { revealControls(); togglePlay(); });
  videoFrame.addEventListener('click', (event) => {
    if (event.target.closest('button, input, .next-card, .skip-prompt')) return;
    togglePlay();
  });
  videoFrame.addEventListener('mousemove', () => {
    if (!state.controlsVisible) revealControls();
    else state.lastActivity = performance.now();
  });
  videoFrame.addEventListener('touchstart', () => {
    revealControls();
  }, { passive: true });
  videoFrame.addEventListener('focusin', () => {
    revealControls();
  });

  skipPrompt.addEventListener('click', () => {
    const p = state.prompt;
    if (!p.active || !p.kind) return;
    const kind = p.kind;
    const ep = currentEpisode();
    const seg = ep.segments[kind];
    if (!seg) return;
    state.t = Math.min(seg.end, ep.duration);
    hidePrompt();
    updatePlaybackUI();
    state.currentSegKey = null;
    if (state.t >= ep.duration) {
      endReached();
    } else {
      evaluateSegment({ seek: true });
      toast(kind === 'intro' ? 'Intro omitida' : 'Resumen omitido');
    }
    revealControls();
  });
  skipPrompt.addEventListener('mouseenter', () => setPromptPaused(true));
  skipPrompt.addEventListener('mouseleave', () => setPromptPaused(false));
  skipPrompt.addEventListener('focus', () => setPromptPaused(true));
  skipPrompt.addEventListener('blur', () => setPromptPaused(false));

  nextPlay.addEventListener('click', () => {
    if (state.next.mode === 'final') {
      toast('Volviendo a la ficha de la serie');
    } else {
      playNext();
    }
  });
  nextSeries.addEventListener('click', () => {
    if (state.next.mode === 'final') {
      replayCurrent();
    } else {
      toast('Volviendo a la ficha de la serie');
    }
  });
  nextClose.addEventListener('click', () => {
    dismissNext();
    revealControls();
  });
  nextCard.addEventListener('mouseenter', () => setNextPaused(true));
  nextCard.addEventListener('mouseleave', () => setNextPaused(false));
  nextCard.addEventListener('focusin', () => setNextPaused(true));
  nextCard.addEventListener('focusout', (event) => {
    if (!nextCard.contains(event.relatedTarget)) setNextPaused(false);
  });

  backBtn.addEventListener('click', () => toast('Volviendo a la ficha de la serie'));
  back10.addEventListener('click', () => { seekTo(state.t - 10); revealControls(); });
  fwd10.addEventListener('click', () => { seekTo(state.t + 10); revealControls(); });
  volumeBtn.addEventListener('click', () => {
    state.muted = !state.muted;
    volumeBtn.innerHTML = state.muted ? ICONS.muted : ICONS.volume;
    volumeBtn.setAttribute('aria-label', state.muted ? 'Activar sonido' : 'Silenciar');
    toast(state.muted ? 'Sonido silenciado' : 'Sonido activado');
  });
  fullscreenBtn.addEventListener('click', () => {
    state.fullscreen = !state.fullscreen;
    app.classList.toggle('is-player-full', state.fullscreen);
    fullscreenBtn.setAttribute('aria-label', state.fullscreen ? 'Salir de pantalla completa' : 'Pantalla completa');
    fullscreenBtn.title = state.fullscreen ? 'Salir de pantalla completa' : 'Pantalla completa';
    toast(state.fullscreen ? 'Pantalla completa' : 'Vista normal');
  });

  timelineTrack.addEventListener('pointerdown', () => timelineTrack.classList.add('is-scrubbing'));
  window.addEventListener('pointerup', () => timelineTrack.classList.remove('is-scrubbing'));
  timelineInput.addEventListener('input', () => {
    revealControls();
    seekTo(Number(timelineInput.value));
    state.lastActivity = performance.now();
  });

  document.addEventListener('keydown', (event) => {
    const tag = (event.target && event.target.tagName || '').toLowerCase();
    const interactive = ['input', 'select', 'textarea', 'button', 'a'].includes(tag);
    if (interactive) return;
    if (event.key === ' ' || event.key === 'k') {
      event.preventDefault();
      revealControls();
      togglePlay();
    } else if (event.key === 'ArrowLeft') {
      event.preventDefault();
      revealControls();
      seekTo(state.t - 10);
    } else if (event.key === 'ArrowRight') {
      event.preventDefault();
      revealControls();
      seekTo(state.t + 10);
    } else if (event.key === 'f' || event.key === 'F') {
      fullscreenBtn.click();
    }
  });

  /* ---------- Controles del prototipo ---------- */
  function syncSceneButtons() {
    document.querySelectorAll('[data-scene]').forEach((btn) => {
      btn.setAttribute('aria-pressed', String(btn.dataset.scene === state.scene));
    });
  }
  function clearSceneButtons() {
    document.querySelectorAll('[data-scene]').forEach((btn) => btn.setAttribute('aria-pressed', 'false'));
  }
  function syncProtoButtons() {
    document.querySelectorAll('[data-prompt]').forEach((btn) => btn.setAttribute('aria-pressed', String(Number(btn.dataset.prompt) === state.promptDuration)));
    document.querySelectorAll('[data-next]').forEach((btn) => btn.setAttribute('aria-pressed', String(Number(btn.dataset.next) === state.nextDuration)));
    document.querySelectorAll('[data-image]').forEach((btn) => btn.setAttribute('aria-pressed', String((btn.dataset.image === '0') === state.hideImage)));
    document.querySelectorAll('[data-view]').forEach((btn) => btn.setAttribute('aria-pressed', String(btn.dataset.view === state.view)));
    if (protoFrame) protoFrame.dataset.view = state.view;
  }
  function writeUrl() {
    try {
      const params = new URLSearchParams(window.location.search);
      params.set('scene', SCENES.includes(state.scene) ? state.scene : 'credits');
      params.set('prompt', String(state.promptDuration));
      params.set('next', String(state.nextDuration));
      params.set('image', state.hideImage ? '0' : '1');
      params.set('view', state.view);
      window.history.replaceState(null, '', `${window.location.pathname}?${params.toString()}`);
    } catch { /* file:// u orígenes restringidos */ }
  }
  function readUrl() {
    try {
      const params = new URLSearchParams(window.location.search);
      const prompt = Number(params.get('prompt'));
      if ([3, 5, 7, 10].includes(prompt)) state.promptDuration = prompt;
      const next = Number(params.get('next'));
      if ([5, 8, 12].includes(next)) state.nextDuration = next;
      const image = params.get('image');
      if (image === '0') state.hideImage = true;
      const view = params.get('view');
      if (VIEWS.includes(view)) state.view = view;
    } catch { /* nada */ }
  }
  function initialScene() {
    try {
      const scene = new URLSearchParams(window.location.search).get('scene');
      if (SCENES.includes(scene)) return scene;
    } catch { /* nada */ }
    return 'credits';
  }

  document.querySelectorAll('[data-scene]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const scene = btn.dataset.scene;
      loadScene(scene, { play: scene !== 'final' });
    });
  });
  document.querySelectorAll('[data-prompt]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.promptDuration = Number(btn.dataset.prompt);
      if (state.prompt.active) {
        state.prompt.remaining = state.promptDuration;
        skipPrompt.setAttribute('aria-label', `${state.prompt.kind === 'intro' ? 'Saltar intro' : 'Saltar resumen'}. El aviso se oculta en ${state.promptDuration} segundos.`);
        setPromptUI();
      }
      syncProtoButtons();
      writeUrl();
    });
  });
  document.querySelectorAll('[data-next]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.nextDuration = Number(btn.dataset.next);
      if (state.next.active && state.next.mode === 'next') {
        state.next.remaining = state.nextDuration;
        updateNextCountdownUI();
      }
      syncProtoButtons();
      writeUrl();
    });
  });
  document.querySelectorAll('[data-image]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.hideImage = btn.dataset.image === '0';
      if (state.next.active) {
        if (state.next.mode === 'next') renderNextContent();
        updateNextCountdownUI();
      }
      syncProtoButtons();
      writeUrl();
    });
  });
  document.querySelectorAll('[data-view]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.view = btn.dataset.view;
      syncProtoButtons();
      writeUrl();
    });
  });

  /* ---------- Arranque ---------- */
  readUrl();
  syncProtoButtons();
  loadScene(initialScene(), { play: false, silent: true });
  updatePlayState();
  updatePlaybackUI();

  if (protoShell) {
    const setShellHeight = () => {
      document.documentElement.style.setProperty('--shell-h', `${Math.ceil(protoShell.getBoundingClientRect().height)}px`);
    };
    setShellHeight();
    if (window.ResizeObserver) new ResizeObserver(setShellHeight).observe(protoShell);
    window.addEventListener('resize', setShellHeight);
  }

  requestAnimationFrame((now) => {
    lastFrame = now;
    requestAnimationFrame(tick);
  });
})();
