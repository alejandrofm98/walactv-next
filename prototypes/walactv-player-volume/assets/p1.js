/* Propuesta 1 · Riel en barra
   - Altavoz y deslizador horizontal siempre presentes en la barra de controles
   - Clic en el altavoz silencia y el siguiente clic recupera el nivel anterior
   - Rueda, ↑/↓ o el deslizador ajustan en directo; el porcentaje aparece en línea
     junto al riel mientras se mueve y se desvanece solo. Nada flota sobre el vídeo. */
(function () {
  window.WTV_VOL_PROPOSAL = window.WTV_VOL_PROPOSAL || {};

  window.WTV_VOL_PROPOSAL[1] = {
    init(api) {
      const { mount, actions, subscribe } = api;

      mount.innerHTML = `
        <div class="vol-inline" data-vol-widget data-muted="false">
          <button class="vol-btn" type="button" aria-label="Silenciar" aria-pressed="false" title="Silenciar">
            <svg class="vol-glyph" aria-hidden="true"><use class="js-glyph" href="#i-volume"/></svg>
          </button>
          <div class="vol-inline-rail">
            <input class="vol-range" type="range" min="0" max="100" step="1" value="70" aria-label="Volumen">
          </div>
          <span class="vol-inline-pct mono" aria-hidden="true"></span>
        </div>`;

      const cluster = mount.querySelector('.vol-inline');
      const button = cluster.querySelector('.vol-btn');
      const buttonGlyph = cluster.querySelector('.js-glyph');
      const range = cluster.querySelector('.vol-range');
      const pct = cluster.querySelector('.vol-inline-pct');

      let hideTimer = 0;
      function showPct(percent) {
        pct.textContent = `${percent}%`;
        pct.classList.add('is-on');
        clearTimeout(hideTimer);
        hideTimer = setTimeout(() => pct.classList.remove('is-on'), 1100);
      }
      function hidePct() {
        clearTimeout(hideTimer);
        pct.classList.remove('is-on');
      }

      button.addEventListener('click', () => actions.toggleMute('button'));

      range.addEventListener('input', () => {
        actions.setEffective(Number(range.value) / 100, 'slider');
      });

      cluster.addEventListener('wheel', (event) => {
        event.preventDefault();
        actions.step(event.deltaY < 0 ? 0.05 : -0.05, 'wheel');
      }, { passive: false });

      subscribe((state, source) => {
        const percent = state.percent;
        const off = state.off;
        const glyph = state.glyph();

        buttonGlyph.setAttribute('href', glyph);
        button.setAttribute('aria-pressed', String(off));
        button.setAttribute('aria-label', off ? `Activar sonido (${state.restorePercent}%)` : 'Silenciar');
        button.title = off ? 'Activar sonido' : 'Silenciar';

        range.value = String(percent);
        range.style.setProperty('--fill', `${percent}%`);
        range.setAttribute('aria-valuetext', off ? 'Silenciado' : `${percent}%`);

        cluster.dataset.muted = String(off);

        if (source === 'init') return;
        if (source === 'button' || source === 'mute-key') hidePct();
        else showPct(percent);
      });

      return {
        onContentChange: hidePct,
        onViewChange: hidePct,
      };
    },
  };
})();
