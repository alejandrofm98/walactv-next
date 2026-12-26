/* Utilidades compartidas por los mockups de Eventos */
(() => {
  const DATA = window.WALAC_EVENTS;
  const normalize = value => String(value || '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().trim();
  const qualityRank = quality => ({ '8K': 6, '4K': 5, 'UHD': 5, 'FHD': 4, 'HD': 3, 'SD': 2 })[String(quality || '').toUpperCase()] || 1;
  const eventAvailable = event => event.channels.some(channel => channel.available && channel.variants.length > 0);
  const channelVariantKey = (eventId, channelId) => `${eventId}:${channelId}`;
  const variantByKey = (channel, selectedId) => channel.variants.find(v => v.id === selectedId) || channel.variants[0] || null;
  const duplicateOccurrence = (variants, variant) => {
    const matches = variants.filter(candidate => candidate.title === variant.title);
    return matches.length > 1 ? matches.findIndex(candidate => candidate.id === variant.id) + 1 : 0;
  };
  const variantLabel = (variants, variant) => {
    const occurrence = duplicateOccurrence(variants, variant);
    return occurrence > 1 ? `${variant.title} · Opción ${occurrence}` : variant.title;
  };
  const uniqueSports = events => [...new Set(events.map(event => event.sport))].sort((a, b) => a.localeCompare(b, 'es', { sensitivity: 'base' }));
  const matchesFilters = (event, state) => {
    if (state.sport && event.sport !== state.sport) return false;
    if (state.onlyAvailable && !eventAvailable(event)) return false;
    const query = normalize(state.query);
    if (!query) return true;
    const haystack = normalize([
      event.teams, event.competition, event.stage, event.sport,
      ...event.channels.flatMap(channel => [channel.name, ...channel.variants.map(v => `${v.title} ${v.quality}`)])
    ].join(' '));
    return haystack.includes(query);
  };
  const filterEvents = (events, state) => events
    .filter(event => matchesFilters(event, state))
    .sort((a, b) => a.time.localeCompare(b.time) || a.id.localeCompare(b.id));

  let toastTimer;
  function toast(message) {
    let node = document.querySelector('.mock-toast');
    if (!node) {
      node = document.createElement('div');
      node.className = 'mock-toast';
      node.setAttribute('role', 'status');
      document.body.appendChild(node);
    }
    node.innerHTML = `<i class="live-dot" aria-hidden="true"></i><span>${message}</span>`;
    requestAnimationFrame(() => node.classList.add('is-visible'));
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => node.classList.remove('is-visible'), 2300);
  }
  function simulatePlay(channel, variant) {
    const quality = variant && variant.quality ? ` · ${variant.quality}` : '';
    toast(`Abriendo ${channel.name}${quality} en el reproductor…`);
  }
  function icon(name, className = '') {
    const paths = {
      calendar: '<rect x="3.5" y="5" width="17" height="15" rx="2.6"/><path d="M3.5 9.5h17M8 3.5v3M16 3.5v3"/>',
      clock: '<circle cx="12" cy="12" r="8.75"/><path d="M12 7v5l3.25 2"/>',
      search: '<circle cx="10.8" cy="10.8" r="6.3"/><path d="m15.5 15.5 4.2 4.2"/>',
      refresh: '<path d="M20 7v5h-5M4.7 9A7.5 7.5 0 0 1 18 6l2 2m-16 9v-5h5m10.3 3A7.5 7.5 0 0 1 6 18l-2-2"/>',
      play: '<path d="m8 5 11 7-11 7z" fill="currentColor" stroke="none"/>',
      chevron: '<path d="m6 9 6 6 6-6"/>',
      close: '<path d="m6 6 12 12M18 6 6 18"/>',
      check: '<path d="m5 12.5 4.5 4.5L19 6.5"/>',
      live: '<rect x="3.25" y="5.25" width="17.5" height="13.5" rx="2.5"/><path d="m10 9 5 3-5 3z"/><path d="M7 21h10"/>',
      info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5"/><circle cx="12" cy="7.6" r=".9" fill="currentColor" stroke="none"/>',
      arrow: '<path d="M4 12h15m-6-6 6 6-6 6"/>',
      signal: '<path d="M5 19v-4m4.5 4V9m4.5 10V5m4.5 14v-7"/>'
    };
    return `<svg class="${className}" viewBox="0 0 24 24" aria-hidden="true">${paths[name] || ''}</svg>`;
  }
  const LOGOS = {
    'M+ LALIGA': ['ML', '#1f5c98', '#eef6ff'],
    'LALIGA TV HYPERMOTION': ['HYP', '#276e72', '#effcfc'],
    'LALIGA TV BAR': ['BAR', '#8e334f', '#fff4f8'],
    'DAZN 1': ['D1', '#d0b23e', '#201b08'],
    'DAZN 1 BAR': ['D1B', '#c85a32', '#fff5ec'],
    'DAZN 2': ['D2', '#276e72', '#effcfc'],
    'DAZN 2 BAR': ['D2B', '#b63632', '#fff3f2'],
    'DAZN 3': ['D3', '#8e334f', '#fff4f8'],
    'DAZN 4': ['D4', '#7c4a2c', '#fff3e4'],
    'DAZN LALIGA': ['DL', '#d0b23e', '#201b08'],
    'M+ LIGA DE CAMPEONES': ['CHP', '#1f5c98', '#eef6ff'],
    'M+ PLUS': ['M+', '#7c4a2c', '#fff3e4'],
    'M+ VAMOS': ['VAM', '#1f6f78', '#eefcff'],
    'M+ GOLF': ['GOL', '#2d7a46', '#f0fff4'],
    'TNT SPORTS': ['TNT', '#b63632', '#fff3f2'],
    'PARAMOUNT PRELIMS ES': ['P ES', '#1f5c98', '#eef6ff'],
    'PARAMOUNT PRELIMS EN': ['P EN', '#276e72', '#effcfc'],
    'EUROSPORT 1': ['ES1', '#7c4a2c', '#fff3e4']
  };
  const logoFor = name => {
    const [label, bg, ink] = LOGOS[name] || [name.replace(/[^A-Z0-9+]/gi, '').slice(0, 3) || 'TV', '#3a3a44', '#f6f1e9'];
    return { label, bg, ink };
  };
  const logoMarkup = (name, sizeClass = '') => {
    const logo = logoFor(name);
    return `<span class="channel-logo${sizeClass ? ` ${sizeClass}` : ''}" style="--logo-bg:${logo.bg};--logo-ink:${logo.ink}" aria-hidden="true">${logo.label}</span>`;
  };
  window.EventsUI = { DATA, normalize, qualityRank, eventAvailable, channelVariantKey, variantByKey, variantLabel, uniqueSports, filterEvents, toast, simulatePlay, icon, logoFor, logoMarkup };
})();
