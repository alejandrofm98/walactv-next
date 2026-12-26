/* Propuesta 2 · Riel al mover
   - Barra limpia: en reposo solo se ve el altavoz
   - Arrastrar en horizontal sobre el altavoz (o rueda / ↑/↓ / teclado) despliega
     un riel dentro de la misma fila con el porcentaje; se recoge solo al soltar
   - Clic limpio en el altavoz: silencia y recupera el nivel anterior
   - Sin píldoras, popups ni capas flotantes sobre el vídeo */
(function () {
  window.WTV_VOL_PROPOSAL = window.WTV_VOL_PROPOSAL || {};

  window.WTV_VOL_PROPOSAL[2] = {
    init(api) {
      const { mount, actions, subscribe, vol } = api;

      mount.innerHTML = `
        <div class="vol-expand" data-vol-widget data-muted="false">
          <button class="vol-btn" type="button" aria-label="Silenciar" aria-pressed="false" title="Silenciar">
            <svg class="vol-glyph" aria-hidden="true"><use class="js-glyph" href="#i-volume"/></svg>
          </button>
          <div class="vol-expand-drawer" role="group" aria-label="Ajustar volumen">
            <input class="vol-expand-range" type="range" min="0" max="100" step="1" value="70" aria-label="Volumen" tabindex="-1">
            <span class="vol-expand-value mono" aria-hidden="true">70%</span>
          </div>
        </div>`;

      const cluster = mount.querySelector('.vol-expand');
      const button = cluster.querySelector('.vol-btn');
      const btnGlyph = cluster.querySelector('.js-glyph');
      const drawer = cluster.querySelector('.vol-expand-drawer');
      const range = cluster.querySelector('.vol-expand-range');
      const value = cluster.querySelector('.vol-expand-value');

      let dragging = false;
      let sliderDown = false;
      let tempOpen = false;
      let tempTimer = 0;
      let press = null;

      const isOpen = () => dragging || sliderDown || tempOpen;
      function syncOpen() {
        const open = isOpen();
        cluster.classList.toggle('is-open', open);
        cluster.classList.toggle('is-dragging', dragging);
        range.tabIndex = open ? 0 : -1;
        if (!open && document.activeElement === range) range.blur();
        drawer.setAttribute('aria-hidden', String(!open));
      }
      function showTemp(delay = 1300) {
        tempOpen = true;
        clearTimeout(tempTimer);
        syncOpen();
        tempTimer = setTimeout(() => {
          tempOpen = false;
          syncOpen();
        }, delay);
      }
      function hideNow() {
        clearTimeout(tempTimer);
        tempOpen = false;
        dragging = false;
        sliderDown = false;
        press = null;
        syncOpen();
      }

      /* Arrastre horizontal sobre el altavoz: ajusta y despliega el riel */
      button.addEventListener('pointerdown', (event) => {
        if (event.pointerType === 'mouse' && event.button !== 0) return;
        press = { id: event.pointerId, x: event.clientX, y: event.clientY, base: vol.effective, moved: false };
        try { button.setPointerCapture(event.pointerId); } catch (_) { /* sin captura */ }
      });
      button.addEventListener('pointermove', (event) => {
        if (!press || event.pointerId !== press.id) return;
        const dx = event.clientX - press.x;
        const dy = event.clientY - press.y;
        if (!press.moved && Math.hypot(dx, dy) > 7) {
          press.moved = true;
          dragging = true;
          clearTimeout(tempTimer);
          syncOpen();
        }
        if (press.moved) {
          const next = Math.min(1, Math.max(0, press.base + dx / 150));
          actions.setEffective(next, 'drag');
          event.preventDefault();
        }
      });
      function releasePress(event, cancelled) {
        if (!press || event.pointerId !== press.id) return;
        const moved = press.moved;
        try { button.releasePointerCapture(event.pointerId); } catch (_) { /* sin captura */ }
        press = null;
        dragging = false;
        if (moved) {
          showTemp(1250);
        } else {
          syncOpen();
          if (!cancelled) actions.toggleMute('button');
        }
      }
      button.addEventListener('pointerup', (event) => releasePress(event, false));
      button.addEventListener('pointercancel', (event) => releasePress(event, true));
      /* Activación por teclado o lector de pantalla (detail === 0); el puntero ya se resolvió arriba */
      button.addEventListener('click', (event) => {
        if (event.detail === 0) actions.toggleMute('button');
      });

      range.addEventListener('pointerdown', () => {
        sliderDown = true;
        clearTimeout(tempTimer);
        syncOpen();
      });
      const endSliderDrag = () => {
        if (!sliderDown) return;
        sliderDown = false;
        showTemp(1250);
      };
      window.addEventListener('pointerup', endSliderDrag);
      window.addEventListener('pointercancel', endSliderDrag);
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

        btnGlyph.setAttribute('href', glyph);
        button.setAttribute('aria-pressed', String(off));
        button.setAttribute('aria-label', off ? `Activar sonido (${state.restorePercent}%)` : 'Silenciar');
        button.title = off ? 'Activar sonido' : 'Silenciar';

        range.value = String(percent);
        range.style.setProperty('--fill', `${percent}%`);
        range.setAttribute('aria-valuetext', off ? 'Silenciado' : `${percent}%`);
        cluster.dataset.muted = String(off);
        value.textContent = `${percent}%`;

        if (source === 'init') return;
        if (source === 'button' || source === 'mute-key') {
          hideNow();
        } else if (!dragging) {
          showTemp(1300);
        }
      });

      return {
        onContentChange: hideNow,
        onViewChange: hideNow,
      };
    },
  };
})();
