/* Propuesta 3 · Gesto vertical
   - Altavoz en la barra: clic silencia y recupera el nivel anterior
   - Arrastrar en vertical sobre el altavoz o deslizar en el borde derecho del vídeo
     ajusta el volumen sin deslizador visible
   - Mientras se ajusta (gesto, rueda, ↑/↓ o presets), el porcentaje sustituye al icono
     dentro del propio botón y vuelve el altavoz al soltar
   - Sin rieles, cápsulas, píldoras ni popups sobre el vídeo */
(function () {
  window.WTV_VOL_PROPOSAL = window.WTV_VOL_PROPOSAL || {};

  window.WTV_VOL_PROPOSAL[3] = {
    init(api) {
      const { mount, frame, actions, subscribe, vol } = api;

      mount.innerHTML = `
        <div class="vol-gesture" data-vol-widget data-muted="false">
          <button class="vol-btn" type="button" aria-label="Silenciar" aria-pressed="false" title="Silenciar">
            <svg class="vol-glyph" aria-hidden="true"><use class="js-glyph" href="#i-volume"/></svg>
            <span class="vol-btn-pct mono" aria-hidden="true">70%</span>
          </button>
        </div>`;

      frame.insertAdjacentHTML('beforeend', `
        <div class="swipe-zone" role="presentation"><span class="swipe-cue"></span></div>`);

      const cluster = mount.querySelector('.vol-gesture');
      const button = cluster.querySelector('.vol-btn');
      const btnGlyph = cluster.querySelector('.js-glyph');
      const btnPct = cluster.querySelector('.vol-btn-pct');
      const zone = frame.querySelector('.swipe-zone');
      const demoButton = document.querySelector('[data-demo="swipe"]');

      let press = null;
      let dragActive = false;
      let swipe = null;
      let pctTimer = 0;
      let simFrame = 0;

      /* ---------- Porcentaje dentro del botón ---------- */
      function showPct(percent) {
        btnPct.textContent = `${percent}%`;
        button.classList.add('is-pct');
        clearTimeout(pctTimer);
        pctTimer = setTimeout(() => button.classList.remove('is-pct'), 1000);
      }
      function hidePct() {
        clearTimeout(pctTimer);
        button.classList.remove('is-pct');
      }

      /* ---------- Arrastre vertical sobre el altavoz ---------- */
      const DRAG_TRAVEL = 150;
      button.addEventListener('pointerdown', (event) => {
        if (event.pointerType === 'mouse' && event.button !== 0) return;
        press = { id: event.pointerId, x: event.clientX, y: event.clientY, base: vol.effective, moved: false };
        try { button.setPointerCapture(event.pointerId); } catch (_) { /* sin captura */ }
      });
      button.addEventListener('pointermove', (event) => {
        if (!press || event.pointerId !== press.id) return;
        const dx = event.clientX - press.x;
        const dy = event.clientY - press.y;
        if (!press.moved && Math.hypot(dx, dy) > 6) {
          press.moved = true;
          dragActive = true;
          hidePct();
        }
        if (press.moved) {
          const next = Math.min(1, Math.max(0, press.base - dy / DRAG_TRAVEL));
          actions.setEffective(next, 'gesture');
          event.preventDefault();
        }
      });
      function releasePress(event, cancelled) {
        if (!press || event.pointerId !== press.id) return;
        const moved = press.moved;
        try { button.releasePointerCapture(event.pointerId); } catch (_) { /* sin captura */ }
        press = null;
        dragActive = false;
        if (!moved && !cancelled) actions.toggleMute('button');
      }
      button.addEventListener('pointerup', (event) => releasePress(event, false));
      button.addEventListener('pointercancel', (event) => releasePress(event, true));
      button.addEventListener('click', (event) => {
        if (event.detail === 0) actions.toggleMute('button');
      });

      /* ---------- Gesto vertical en el borde derecho del vídeo ---------- */
      const SWIPE_TRAVEL = 180;
      zone.addEventListener('pointerdown', (event) => {
        if (event.pointerType === 'mouse' && event.button !== 0) return;
        swipe = { id: event.pointerId, startY: event.clientY, base: vol.effective, moved: false };
        try { zone.setPointerCapture(event.pointerId); } catch (_) { /* sin captura */ }
      });
      zone.addEventListener('pointermove', (event) => {
        if (!swipe || event.pointerId !== swipe.id) return;
        const dy = event.clientY - swipe.startY;
        if (!swipe.moved) {
          if (Math.abs(dy) < 7) return;
          swipe.moved = true;
          zone.classList.add('is-swiping');
          hidePct();
        }
        const next = Math.min(1, Math.max(0, swipe.base - dy / SWIPE_TRAVEL));
        actions.setEffective(next, 'swipe');
        event.preventDefault();
      });
      function endSwipe(event) {
        if (!swipe || event.pointerId !== swipe.id) return;
        try { zone.releasePointerCapture(event.pointerId); } catch (_) { /* sin captura */ }
        swipe = null;
        zone.classList.remove('is-swiping');
      }
      zone.addEventListener('pointerup', endSwipe);
      zone.addEventListener('pointercancel', endSwipe);

      cluster.addEventListener('wheel', (event) => {
        event.preventDefault();
        actions.step(event.deltaY < 0 ? 0.05 : -0.05, 'wheel');
      }, { passive: false });

      /* ---------- Sincronización con el estado ---------- */
      subscribe((state, source) => {
        const percent = state.percent;
        const off = state.off;
        const glyph = state.glyph();

        btnGlyph.setAttribute('href', glyph);
        button.setAttribute('aria-pressed', String(off));
        button.setAttribute('aria-label', off ? `Activar sonido (${state.restorePercent}%)` : 'Silenciar');
        button.title = off ? 'Activar sonido' : 'Silenciar';
        cluster.dataset.muted = String(off);
        btnPct.textContent = `${percent}%`;

        if (source === 'init') return;
        if (source === 'button' || source === 'mute-key') hidePct();
        else showPct(percent);
      });

      /* ---------- Demostración: simular gesto ---------- */
      function cancelSimulation() {
        if (simFrame) cancelAnimationFrame(simFrame);
        simFrame = 0;
        zone.classList.remove('is-swiping');
      }
      function simulateSwipe() {
        cancelSimulation();
        zone.classList.add('is-swiping');
        hidePct();
        const reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        const target = 0.75;
        actions.setEffective(0.2, 'swipe');
        if (reduce) {
          actions.setEffective(target, 'swipe');
          zone.classList.remove('is-swiping');
          return;
        }
        const started = performance.now();
        const duration = 950;
        function step(now) {
          const t = Math.min(1, (now - started) / duration);
          const eased = 1 - Math.pow(1 - t, 3);
          actions.setEffective(0.2 + (target - 0.2) * eased, 'swipe');
          if (t < 1) {
            simFrame = requestAnimationFrame(step);
          } else {
            simFrame = 0;
            zone.classList.remove('is-swiping');
          }
        }
        simFrame = requestAnimationFrame(step);
      }
      if (demoButton) demoButton.addEventListener('click', simulateSwipe);

      return {
        onContentChange() {
          cancelSimulation();
          press = null;
          dragActive = false;
          swipe = null;
          zone.classList.remove('is-swiping');
          hidePct();
        },
        onViewChange() {
          cancelSimulation();
          press = null;
          dragActive = false;
          swipe = null;
          zone.classList.remove('is-swiping');
          hidePct();
        },
      };
    },
  };
})();
