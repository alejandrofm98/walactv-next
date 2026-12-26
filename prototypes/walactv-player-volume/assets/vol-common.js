/* WalacTV · mockups de volumen · escena compartida, estado y barra de demostración
   Simulación local: sin vídeo real, sin red, sin API. */
(function () {
  'use strict';

  const CONTENT = {
    vod: {
      art: 'corridor',
      title: 'Separación',
      code: 'T02 E02',
      episode: 'Adiós, Mrs. Selvig',
      chips: ['1080p', '5.1', 'ES'],
      start: 432,
      duration: 2772,
      marks: [
        { kind: 'intro', start: 38, end: 102 },
        { kind: 'outro', start: 2638, end: 2772 },
      ],
    },
    live: {
      art: 'redArchive',
      channel: 'WALAC CINE',
      program: 'Noche de cine · El archivo rojo',
      position: 'Canal 4 de 46',
      chips: ['1080p', '5.1'],
    },
  };

  const SPRITE = `
    <svg xmlns="http://www.w3.org/2000/svg" aria-hidden="true" style="position:absolute;width:0;height:0;overflow:hidden">
      <symbol id="i-play" viewBox="0 0 24 24"><path d="m8 5 11 7-11 7z"/></symbol>
      <symbol id="i-pause" viewBox="0 0 24 24"><path d="M7 5h4v14H7zm6 0h4v14h-4z"/></symbol>
      <symbol id="i-volume" viewBox="0 0 24 24"><path d="M4 10v4h4l5 4V6l-5 4H4Z"/><path d="M16 9a5 5 0 0 1 0 6m2-9a9 9 0 0 1 0 12"/></symbol>
      <symbol id="i-volume-low" viewBox="0 0 24 24"><path d="M4 10v4h4l5 4V6l-5 4H4Z"/><path d="M16 9.5a4 4 0 0 1 0 5"/></symbol>
      <symbol id="i-volume-off" viewBox="0 0 24 24"><path d="M4 10v4h4l5 4V6l-5 4H4Z"/><path d="m17 9 4 6m0-6-4 6"/></symbol>
      <symbol id="i-fullscreen" viewBox="0 0 24 24"><path d="M8 4H4v4m12-4h4v4M4 16v4h4m12-4v4h-4"/></symbol>
      <symbol id="i-subtitles" viewBox="0 0 24 24"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="M6.5 10h5m-5 4h3m4-4h3m-3 4h5"/></symbol>
      <symbol id="i-layers" viewBox="0 0 24 24"><path d="m12 3.5 8.5 4.75L12 13 3.5 8.25z"/><path d="m3.5 12.25 8.5 4.75 8.5-4.75"/><path d="m3.5 16.25 8.5 4.75 8.5-4.75"/></symbol>
      <symbol id="i-pip" viewBox="0 0 24 24"><rect x="3" y="5" width="18" height="14" rx="2.4"/><rect x="12" y="11" width="6.5" height="4.8" rx="1"/></symbol>
      <symbol id="i-back" viewBox="0 0 24 24"><path d="M20 12H5m6 6-6-6 6-6"/></symbol>
    </svg>`;

  const SKIP_BACK = '<svg class="skip-icon" viewBox="0 0 32 32" aria-hidden="true"><path d="M10 6a11 11 0 1 1-3 17M10 6 4 6M10 6v6"/><text x="18" y="20">10</text></svg>';
  const SKIP_FWD = '<svg class="skip-icon" viewBox="0 0 32 32" aria-hidden="true"><path d="M22 6a11 11 0 1 0 3 17M22 6l6 0M22 6v6"/><text x="14" y="20">10</text></svg>';

  const clamp = (value, min, max) => Math.min(max, Math.max(min, value));
  const fmtTime = (seconds) => {
    const s = Math.max(0, Math.round(seconds));
    return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;
  };
  const glyphFor = (off, percent) => (off ? '#i-volume-off' : percent <= 50 ? '#i-volume-low' : '#i-volume');

  function sceneHTML() {
    const v = CONTENT.vod;
    const l = CONTENT.live;
    const marks = v.marks.map((m) => {
      const left = (m.start / v.duration) * 100;
      const width = ((m.end - m.start) / v.duration) * 100;
      return `<i class="seg-mark${m.kind === 'outro' ? ' seg-mark-outro' : ''}" style="left:${left.toFixed(2)}%;width:${width.toFixed(2)}%"></i>`;
    }).join('');
    const chipSet = (chips) => chips.map((chip) => `<span class="tech-chip">${chip}</span>`).join('');

    return `
      <div class="player-app" id="playerApp" data-content="vod">
        <div class="stage">
          <div class="video-frame" id="videoFrame">
            <div class="art-ambient" id="artAmbient" aria-hidden="true"></div>
            <div class="art-layer" id="artLayer" aria-hidden="true"></div>
            <div class="art-vignette" aria-hidden="true"></div>
            <div class="live-watermark" aria-hidden="true"><img src="assets/logo.png" alt=""><span>WALAC CINE</span></div>

            <header class="topbar">
              <button class="icon-circle" type="button" aria-label="Volver al catálogo"><svg aria-hidden="true"><use href="#i-back"/></svg></button>
              <div class="title-cluster">
                <div class="vod-only series-title">${v.title}</div>
                <div class="vod-only episode-line"><span class="mono">${v.code}</span><span aria-hidden="true">·</span><span class="ep-name">${v.episode}</span></div>
                <div class="live-only live-title">${l.channel}</div>
                <div class="live-only live-line">
                  <span class="live-badge"><i></i>En directo</span>
                  <span class="mono live-pos">${l.position}</span>
                  <span class="live-program">${l.program}</span>
                </div>
              </div>
              <div class="tech-chips vod-only" aria-label="Calidad y audio">${chipSet(v.chips)}</div>
              <div class="tech-chips live-only" aria-label="Calidad y audio">${chipSet(l.chips)}</div>
            </header>

            <div class="controls-dock" id="controlsDock">
              <div class="timeline-row vod-only">
                <span class="time" id="timeCurrent">${fmtTime(v.start)}</span>
                <div class="timeline-track">
                  <div class="timeline-rail">
                    <span class="timeline-played" id="timelinePlayed"></span>
                    ${marks}
                    <span class="timeline-knob" id="timelineKnob"></span>
                  </div>
                  <input id="timelineInput" type="range" min="0" max="1000" step="1" value="${Math.round((v.start / v.duration) * 1000)}" aria-label="Posición de reproducción" aria-valuetext="${fmtTime(v.start)} de ${fmtTime(v.duration)}">
                </div>
                <span class="time time-total" id="timeTotal">${fmtTime(v.duration)}</span>
              </div>
              <div class="control-row" id="controlRow">
                <button class="ctl-btn play-btn" id="playBtn" type="button" aria-label="Reproducir"><svg aria-hidden="true"><use href="#i-play"/></svg></button>
                <button class="ctl-btn skip-back vod-only" id="skipBack" type="button" aria-label="Retroceder 10 segundos">${SKIP_BACK}</button>
                <button class="ctl-btn skip-fwd vod-only" id="skipFwd" type="button" aria-label="Avanzar 10 segundos">${SKIP_FWD}</button>
                <div class="volume-mount" id="volumeMount"></div>
                <span class="dock-spacer"></span>
                <button class="ctl-btn speed-btn vod-only" type="button" aria-label="Velocidad de reproducción: 1x" title="Velocidad de reproducción"><span>1×</span></button>
                <button class="ctl-btn subtitles-btn vod-only" type="button" aria-label="Audio y subtítulos" title="Audio y subtítulos"><svg aria-hidden="true"><use href="#i-subtitles"/></svg></button>
                <button class="ctl-btn versions-btn vod-only" type="button" aria-label="Fuentes y versiones" title="Fuentes y versiones"><svg aria-hidden="true"><use href="#i-layers"/></svg></button>
                <button class="ctl-btn pip-btn" type="button" aria-label="Picture in Picture" title="Picture in Picture"><svg aria-hidden="true"><use href="#i-pip"/></svg></button>
                <button class="ctl-btn fullscreen-btn" type="button" aria-label="Pantalla completa" title="Pantalla completa"><svg aria-hidden="true"><use href="#i-fullscreen"/></svg></button>
              </div>
            </div>
          </div>
        </div>
      </div>`;
  }

  function init() {
    const mountRoot = document.getElementById('playerMount');
    if (!mountRoot) return;
    const proposal = Number(document.body.dataset.proposal || 1);
    const protoFrame = document.getElementById('protoFrame');

    document.body.insertAdjacentHTML('beforeend', SPRITE);
    mountRoot.innerHTML = sceneHTML();

    const $ = (id) => document.getElementById(id);
    const app = $('playerApp');
    const frame = $('videoFrame');
    const volumeMount = $('volumeMount');
    const artLayer = $('artLayer');
    const artAmbient = $('artAmbient');
    const playBtn = $('playBtn');
    const timelineInput = $('timelineInput');
    const timelinePlayed = $('timelinePlayed');
    const timelineKnob = $('timelineKnob');
    const timeCurrent = $('timeCurrent');
    const readout = $('demoState');
    const params = new URLSearchParams(location.search);

    /* ---------- Estado del volumen ---------- */
    const volState = { stored: 0.7, muted: false };
    const vol = {
      get stored() { return volState.stored; },
      get muted() { return volState.muted; },
      get effective() { return volState.muted ? 0 : volState.stored; },
      get percent() { return Math.round((volState.muted ? 0 : volState.stored) * 100); },
      get restorePercent() { return Math.round(volState.stored * 100); },
      get off() { return volState.muted; },
      glyph: () => glyphFor(volState.muted, Math.round((volState.muted ? 0 : volState.stored) * 100)),
      label: () => (volState.muted ? 'Silenciado' : `Volumen ${Math.round(volState.stored * 100)}%`),
    };

    if (params.has('vol')) {
      let raw = Number(params.get('vol'));
      if (Number.isFinite(raw)) {
        if (raw > 1) raw = raw / 100;
        raw = clamp(raw, 0, 1);
        if (raw <= 0.001) volState.muted = true;
        else volState.stored = raw;
      }
    }
    if (params.get('muted') === '1') volState.muted = true;
    if (volState.stored <= 0.001) volState.stored = 0.7;

    /* ---------- Suscriptores (propuesta + barra) ---------- */
    const subs = new Set();
    function subscribe(fn) {
      subs.add(fn);
      fn(vol, 'init');
      return () => subs.delete(fn);
    }
    function persist() {
      try {
        const q = new URLSearchParams(location.search);
        q.set('content', app.dataset.content);
        q.set('view', protoFrame?.dataset.view || 'desktop');
        q.set('vol', String(Math.round(volState.stored * 100)));
        if (volState.muted) q.set('muted', '1'); else q.delete('muted');
        history.replaceState(null, '', `${location.pathname}?${q.toString()}${location.hash}`);
      } catch (_) { /* file:// u otro contexto sin history */ }
    }
    function emit(source) {
      updateToolbar();
      subs.forEach((fn) => fn(vol, source));
      persist();
    }
    function setEffective(value, source = 'api') {
      const next = clamp(Number(value) || 0, 0, 1);
      if (next <= 0.001) {
        if (volState.stored <= 0.001) volState.stored = 0.5;
        volState.muted = true;
      } else {
        volState.stored = next;
        volState.muted = false;
      }
      emit(source);
    }
    function toggleMute(source = 'api') {
      if (!volState.muted) {
        volState.muted = true;
      } else {
        if (volState.stored <= 0.001) volState.stored = 0.5;
        volState.muted = false;
      }
      emit(source);
    }
    function step(delta, source = 'api') {
      const base = volState.muted ? 0 : volState.stored;
      setEffective(base + delta, source);
    }

    /* ---------- Barra de demostración ---------- */
    const presetButtons = Array.from(document.querySelectorAll('.proto-controls [data-vol]'));
    const contentButtons = Array.from(document.querySelectorAll('.proto-controls [data-content]'));
    const viewButtons = Array.from(document.querySelectorAll('.proto-controls [data-view]'));

    function updateToolbar() {
      const muted = volState.muted;
      const percent = Math.round((muted ? 0 : volState.stored) * 100);
      if (readout) {
        readout.textContent = muted
          ? `Silenciado · ${vol.restorePercent}%`
          : `Volumen ${percent}%`;
        readout.title = muted
          ? `Al activar el sonido vuelve al ${vol.restorePercent}%`
          : `Volumen ${percent}%`;
        readout.setAttribute('aria-label', muted
          ? `Silenciado; al activar vuelve al ${vol.restorePercent}%`
          : `Volumen ${percent}%`);
        readout.classList.toggle('is-muted', muted);
      }
      presetButtons.forEach((button) => {
        const value = Number(button.dataset.vol);
        const pressed = value === 0
          ? muted
          : !muted && Math.round(volState.stored * 100) === Math.round(value * 100);
        button.setAttribute('aria-pressed', String(pressed));
      });
    }

    presetButtons.forEach((button) => {
      button.addEventListener('click', () => {
        const value = Number(button.dataset.vol);
        setEffective(value, 'toolbar');
      });
    });

    /* ---------- Contenido (VOD / directo) ---------- */
    const ART = window.WTV_PLAYER_ART;
    let content = 'vod';

    function paintArt(kind) {
      const markup = ART ? ART.wideArt(CONTENT[kind].art) : '';
      artLayer.innerHTML = markup;
      artAmbient.innerHTML = markup;
    }

    let hooks = {};
    function setContent(kind, silent = false) {
      if (!CONTENT[kind]) return;
      content = kind;
      app.dataset.content = kind;
      paintArt(kind);
      contentButtons.forEach((button) => button.setAttribute('aria-pressed', String(button.dataset.content === kind)));
      if (!silent) {
        playing = false;
        renderPlay();
        hooks.onContentChange?.();
        persist();
      }
    }

    contentButtons.forEach((button) => {
      button.addEventListener('click', () => setContent(button.dataset.content));
    });

    /* ---------- Vista del lienzo ---------- */
    const VIEWS = ['desktop', 'tablet', 'mobile', 'small'];
    function setView(view, silent = false) {
      if (!VIEWS.includes(view) || !protoFrame) return;
      protoFrame.dataset.view = view;
      viewButtons.forEach((button) => button.setAttribute('aria-pressed', String(button.dataset.view === view)));
      if (!silent) {
        requestAnimationFrame(() => hooks.onViewChange?.(view));
        persist();
      }
    }
    viewButtons.forEach((button) => {
      button.addEventListener('click', () => setView(button.dataset.view));
    });

    /* ---------- Reproducción simulada ---------- */
    const VOD = CONTENT.vod;
    let progress = VOD.start / VOD.duration;
    let playing = false;

    function renderTimeline() {
      const pct = clamp(progress, 0, 1) * 100;
      timelinePlayed.style.width = `${pct}%`;
      timelineKnob.style.left = `${pct}%`;
      timelineInput.value = String(Math.round(pct * 10));
      const current = progress * VOD.duration;
      timeCurrent.textContent = fmtTime(current);
      timelineInput.setAttribute('aria-valuetext', `${fmtTime(current)} de ${fmtTime(VOD.duration)}`);
    }
    function renderPlay() {
      const use = playBtn.querySelector('use');
      if (use) use.setAttribute('href', playing ? '#i-pause' : '#i-play');
      playBtn.setAttribute('aria-label', playing ? 'Pausar' : 'Reproducir');
    }
    function togglePlay() {
      playing = !playing;
      renderPlay();
    }
    playBtn.addEventListener('click', togglePlay);
    timelineInput.addEventListener('input', () => {
      progress = clamp(Number(timelineInput.value) / 1000, 0, 1);
      renderTimeline();
    });
    $('skipBack').addEventListener('click', () => { progress = clamp(progress - 10 / VOD.duration, 0, 1); renderTimeline(); });
    $('skipFwd').addEventListener('click', () => { progress = clamp(progress + 10 / VOD.duration, 0, 1); renderTimeline(); });

    let tickCount = 0;
    setInterval(() => {
      if (!playing) return;
      tickCount += 1;
      if (content !== 'vod') return;
      progress = clamp(progress + 0.25 / VOD.duration, 0, 1);
      renderTimeline();
      if (progress >= 1) {
        playing = false;
        renderPlay();
      }
    }, 250);

    /* ---------- Teclado del reproductor ---------- */
    document.addEventListener('keydown', (event) => {
      if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.altKey) return;
      const target = event.target instanceof Element ? event.target : null;
      const isTextEntry = target && (target.matches('input:not([type="range"]), select, textarea') || target.isContentEditable);
      if (isTextEntry) return;
      if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
        event.preventDefault();
        step(event.key === 'ArrowUp' ? 0.05 : -0.05, 'key');
      } else if (event.key === 'm' || event.key === 'M') {
        event.preventDefault();
        toggleMute('mute-key');
      } else if ((event.key === ' ' || event.code === 'Space') && !(target && target.closest('button, a, input, select, textarea, summary'))) {
        event.preventDefault();
        togglePlay();
      }
    });

    /* ---------- Montaje de la propuesta ---------- */
    const api = {
      mount: volumeMount,
      frame,
      app,
      vol,
      actions: { setEffective, toggleMute, step },
      subscribe,
      glyphFor,
    };
    const module = window.WTV_VOL_PROPOSAL && window.WTV_VOL_PROPOSAL[proposal];
    if (module && typeof module.init === 'function') {
      hooks = module.init(api) || {};
    }

    /* ---------- Estado inicial desde URL ---------- */
    const initialContent = params.get('content');
    if (initialContent && CONTENT[initialContent]) setContent(initialContent, true);
    else setContent('vod', true);
    renderTimeline();
    renderPlay();
    const initialView = params.get('view');
    if (initialView && VIEWS.includes(initialView)) setView(initialView, true);
    updateToolbar();
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
