/* Utilidades compartidas por los mockups de Guía TV */
(() => {
  const G = window.WALAC_GUIDE;
  const pad = n => String(n).padStart(2, '0');
  const fmt = minute => {
    const m = ((Math.round(minute) % 1440) + 1440) % 1440;
    return `${pad(Math.floor(m / 60))}:${pad(m % 60)}`;
  };
  const fmtWithDay = minute => {
    if (minute >= 1440) return `${fmt(minute)} (+1)`;
    return fmt(minute);
  };
  const dayLabelFor = minute => (minute >= 1440 ? 'Mañana' : 'Hoy');
  const durationLabel = (start, end) => {
    const mins = Math.max(0, end - start);
    const h = Math.floor(mins / 60), m = mins % 60;
    if (!h) return `${m} min`;
    return m ? `${h} h ${m} min` : `${h} h`;
  };
  const programsFor = group => (G.schedules[group.scheduleId] || []).slice().sort((a, b) => a.start - b.start);
  const programAt = (group, minute) => programsFor(group).find(p => p.start <= minute && minute < p.end) || null;
  const upcoming = (group, minute, count = 4) => programsFor(group).filter(p => p.end > minute).slice(0, count);
  const synopsis = (title, group) => G.synopses[title] || `Programa de ${group.category.split('·')[0].trim().toLowerCase()} en ${group.name}: ${title}. Sinopsis de muestra para el mockup; el texto real llegará desde la descripción del feed.`;
  const groupById = id => G.groups.find(g => g.id === id);
  const logoMarkup = (group, small = false) => `<span class="channel-logo${small ? ' is-small' : ''}" style="--logo-bg:${group.logoBg};--logo-ink:${group.logoInk}" aria-hidden="true">${group.logo}</span>`;

  // Ficha lateral reutilizable. Cada mockup llama a GuideDrawer.open(programa, grupo, { current, minute, variants })
  let drawer, backdrop, lastFocus;
  const ensureDrawer = () => {
    if (drawer) return;
    backdrop = document.createElement('div');
    backdrop.className = 'program-drawer-backdrop';
    backdrop.addEventListener('click', GuideDrawer.close);
    drawer = document.createElement('aside');
    drawer.className = 'program-drawer';
    drawer.setAttribute('role', 'dialog');
    drawer.setAttribute('aria-modal', 'true');
    drawer.setAttribute('aria-label', 'Detalles del programa');
    document.body.append(backdrop, drawer);
    document.addEventListener('keydown', e => { if (e.key === 'Escape' && drawer.classList.contains('is-open')) GuideDrawer.close(); });
  };
  const GuideDrawer = {
    open(program, group, options = {}) {
      ensureDrawer();
      lastFocus = document.activeElement;
      const active = options.current || (options.minute >= program.start && options.minute < program.end);
      const progress = active && options.minute != null
        ? Math.max(0, Math.min(100, Math.round((options.minute - program.start) * 100 / (program.end - program.start))))
        : null;
      const variants = options.variants || group.variants || [];
      const selected = options.selectedVariant ?? 0;
      drawer.innerHTML = `
        <div class="drawer-scroll">
          <div class="drawer-top">
            <span class="drawer-channel">${logoMarkup(group, true)} ${group.name}</span>
            <button class="icon-btn" type="button" data-close aria-label="Cerrar ficha"><svg viewBox="0 0 24 24"><path d="m6 6 12 12M18 6 6 18"/></svg></button>
          </div>
          <div class="drawer-kicker">${active ? '<i class="live-dot" aria-hidden="true"></i> En emisión' : 'A continuación'}${options.daySuffix ? ` · ${options.daySuffix}` : ''}</div>
          <h2>${program.title}</h2>
          <div class="drawer-time">
            <span class="mono">${fmtWithDay(program.start)} – ${fmtWithDay(program.end)}</span>
            <span class="duration">${durationLabel(program.start, program.end)}</span>
            <span class="quality-badge">${group.quality}</span>
          </div>
          ${progress != null ? `<div class="drawer-progress" aria-label="Progreso del programa"><i style="width:${progress}%"></i></div>` : ''}
          <p class="drawer-label">Sinopsis</p>
          <p class="drawer-synopsis">${synopsis(program.title, group)}</p>
          <p class="drawer-label">${variants.length > 1 ? `${variants.length} calidades del mismo canal` : 'Canal'}</p>
          <div class="drawer-variants">${variants.map((v, i) => `<span class="drawer-variant${i === selected ? ' is-selected' : ''}">${v}</span>`).join('')}</div>
          <p class="drawer-label">Grupo</p>
          <p class="drawer-synopsis" style="font-size:.8125rem;color:var(--text-muted)">${group.category}</p>
        </div>
        <div class="drawer-actions">
          <button class="pill-btn" type="button" data-close>Cerrar</button>
          <button class="pill-btn accent" type="button" data-play><svg viewBox="0 0 24 24"><path d="m8 5 11 7-11 7z" fill="currentColor" stroke="none"/></svg>Ver canal</button>
        </div>`;
      drawer.querySelectorAll('[data-close]').forEach(btn => btn.addEventListener('click', GuideDrawer.close));
      drawer.querySelector('[data-play]')?.addEventListener('click', () => {
        const btn = drawer.querySelector('[data-play]');
        btn.innerHTML = 'Abriendo directo…';
        btn.disabled = true;
        setTimeout(() => { btn.disabled = false; btn.innerHTML = '<svg viewBox="0 0 24 24"><path d="m8 5 11 7-11 7z" fill="currentColor" stroke="none"/></svg>Ver canal'; }, 900);
      });
      backdrop.classList.add('is-open');
      drawer.classList.add('is-open');
      requestAnimationFrame(() => drawer.querySelector('[data-close]')?.focus());
    },
    close() {
      if (!drawer) return;
      drawer.classList.remove('is-open');
      backdrop.classList.remove('is-open');
      if (lastFocus && typeof lastFocus.focus === 'function') lastFocus.focus();
    }
  };

  // Mini menú de calidades para filas agrupadas
  const VariantMenu = {
    open(trigger, group, selectedIndex, onSelect) {
      document.querySelectorAll('.variant-menu').forEach(el => el.remove());
      const rect = trigger.getBoundingClientRect();
      const menu = document.createElement('div');
      menu.className = 'variant-menu';
      menu.setAttribute('role', 'menu');
      menu.innerHTML = `<p class="variant-menu-title">${group.name} · elige calidad</p>` + group.variants.map((v, i) => `<button type="button" role="menuitemradio" aria-checked="${i === selectedIndex}" class="variant-option${i === selectedIndex ? ' is-selected' : ''}" data-index="${i}"><span>${v}</span><span class="quality-badge">${v.split(' ')[0]}</span></button>`).join('');
      document.body.appendChild(menu);
      const width = 248;
      menu.style.top = `${rect.bottom + 8 + window.scrollY}px`;
      menu.style.left = `${Math.max(10, Math.min(window.innerWidth - width - 10, rect.left)) + window.scrollX}px`;
      menu.querySelectorAll('.variant-option').forEach(btn => btn.addEventListener('click', () => {
        const i = Number(btn.dataset.index);
        menu.remove();
        onSelect(i);
      }));
      const close = e => {
        if (menu.contains(e.target) || trigger.contains(e.target)) return;
        menu.remove();
        document.removeEventListener('pointerdown', close);
        document.removeEventListener('keydown', onKey);
      };
      const onKey = e => { if (e.key === 'Escape') { menu.remove(); trigger.focus(); document.removeEventListener('pointerdown', close); document.removeEventListener('keydown', onKey); } };
      setTimeout(() => document.addEventListener('pointerdown', close), 0);
      document.addEventListener('keydown', onKey);
      menu.querySelector('.variant-option.is-selected')?.focus();
    }
  };

  window.GuideUI = { G, fmt, fmtWithDay, dayLabelFor, durationLabel, programsFor, programAt, upcoming, synopsis, groupById, logoMarkup, GuideDrawer, VariantMenu };
})();
