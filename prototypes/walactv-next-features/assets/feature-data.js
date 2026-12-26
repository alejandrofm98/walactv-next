/* WalacTV · Próximas funciones · datos de muestra para los mockups.
   Nada de esto se conecta a la API ni a un proveedor real: títulos, fechas, listas y avisos son ficticios. */
(function () {
  const D = window.WTV_DATA;

  const homeRows = [
    { id: 'continue', title: 'Seguir viendo', kind: 'sistema', visible: true, pinned: true, note: 'Tu progreso en curso' },
    { id: 'for-you', title: 'Porque te gustó Separación', kind: 'recomendación', visible: true, pinned: false, note: 'Según lo que ves y te gusta' },
    { id: 'popular-movies', title: 'Películas populares', kind: 'catálogo', visible: true, pinned: false, note: 'Cinemeta · disponibles en tu IPTV' },
    { id: 'popular-series', title: 'Series populares', kind: 'catálogo', visible: true, pinned: false, note: 'Cinemeta · disponibles en tu IPTV' },
    { id: 'netflix', title: 'Netflix', kind: 'categoría del proveedor', visible: true, pinned: false, note: 'Grupo de tu lista' },
    { id: 'hbo-max', title: 'HBO / Max', kind: 'categoría del proveedor', visible: false, pinned: false, note: 'Grupo de tu lista' },
    { id: 'trending', title: 'Tendencias', kind: 'categoría del proveedor', visible: true, pinned: false, note: 'Grupo de tu lista' },
  ];

  const forYou = {
    rowTitle: 'Porque te gustó Separación',
    reason: 'Ciencia ficción y dramas con misterio',
    items: ['the-bear', 'dark', 'succession', 'dune-2', 'chernobyl', 'fargo'],
  };

  const moods = [
    { id: 'ligero', label: 'Algo ligero', note: 'Comedia o romance para desconectar', results: ['fleabag', 'her', 'la-la-land', 'atlanta'] },
    { id: 'intenso', label: 'Algo intenso', note: 'Drama o thriller que te deje pensando', results: ['parasitos', 'whiplash', 'dune-2', 'dark'] },
    { id: 'familia', label: 'En familia', note: 'Para ver acompañado, sin sustos', results: ['interstellar', 'la-llegada', 'perfect-days', 'cinema-paradiso'] },
    { id: 'poco', label: 'Tengo poco tiempo', note: 'Película o episodio de menos de dos horas', results: ['whiplash', 'moonlight', 'fleabag', 'the-bear'] },
    { id: 'nostalgia', label: 'Con nostalgia', note: 'Clásicos y títulos que dejaste pasar', results: ['el-padrino', 'cinema-paradiso', 'la-la-land', 'the-leftovers'] },
  ];

  const lists = [
    {
      id: 'sabado-terror', title: 'Sábado de terror', note: 'Para cuando la casa duerme', createdLabel: 'Creada el 12 dic',
      cover: ['dark', 'fargo', 'chernobyl'], items: ['dark', 'fargo', 'chernobyl', 'mr-robot', 'severance', 'the-leftovers'],
    },
    {
      id: 'para-dos', title: 'Para ver en pareja', note: 'Nada de elegir con prisa', createdLabel: 'Creada el 3 dic',
      cover: ['la-llegada', 'her', 'perfect-days'], items: ['la-llegada', 'her', 'perfect-days', 'la-la-land'],
    },
    {
      id: 'clasicos', title: 'Clásicos pendientes', note: 'Siempre hay uno que se escapa', createdLabel: 'Creada el 28 nov',
      cover: ['el-padrino', 'cinema-paradiso', 'moonlight'], items: ['el-padrino', 'cinema-paradiso', 'moonlight', 'whiplash'],
    },
  ];

  const history = [
    { id: 'severance', kind: 'series', code: 'T02 E02', context: 'Adiós, Mrs. Selvig', dateLabel: 'Hoy · 14:20', progress: 62, status: 'in_progress', action: 'Continuar' },
    { id: 'la-llegada', kind: 'movie', code: '', context: 'Película', dateLabel: 'Ayer · 22:10', progress: 48, status: 'in_progress', action: 'Continuar' },
    { id: 'the-bear', kind: 'series', code: 'T03 E01', context: 'Mañana', dateLabel: 'Ayer · 20:05', progress: 100, status: 'watched', action: 'Volver a ver' },
    { id: 'dune-2', kind: 'movie', code: '', context: 'Película', dateLabel: 'Lun 22 · 21:30', progress: 15, status: 'in_progress', action: 'Continuar' },
    { id: 'fleabag', kind: 'series', code: 'S02 E01', context: 'Temporada 2', dateLabel: 'Dom 21 · 19:45', progress: 100, status: 'watched', action: 'Volver a ver' },
    { id: 'parasitos', kind: 'movie', code: '', context: 'Película', dateLabel: 'Sáb 20 · 23:10', progress: 100, status: 'watched', action: 'Volver a ver' },
    { id: 'dark', kind: 'series', code: 'S01 E03', context: 'Pasado y presente', dateLabel: 'Vie 19 · 18:15', progress: 100, status: 'watched', action: 'Volver a ver' },
  ];

  const notifications = [
    {
      id: 'n1', type: 'episode', group: 'Hoy', time: 'Hace 12 min', unread: true,
      title: 'Nuevo episodio de Separación',
      body: 'T02 E03 · «La frontera» ya está en tu fuente.',
      action: 'Ver episodio', target: { screen: 'detalle-serie', id: 'severance' },
    },
    {
      id: 'n2', type: 'event', group: 'Hoy', time: 'Hace 1 h', unread: true,
      title: 'Fútbol en directo esta noche',
      body: 'Madrid vs Barcelona · 21:00 · M+ LALIGA 4K.',
      action: 'Ver evento', target: { screen: 'eventos' },
    },
    {
      id: 'n3', type: 'release', group: 'Esta semana', time: 'Ayer', unread: false,
      title: 'Próximo episodio de The Bear',
      body: 'T03 E04 · jueves 8 de enero · 21:00. Te avisaremos cuando esté.',
      action: 'Ver ficha', target: { screen: 'detalle-serie', id: 'the-bear' },
    },
    {
      id: 'n4', type: 'episode', group: 'Esta semana', time: 'Ayer', unread: false,
      title: 'Nuevo episodio de Dark',
      body: 'S03 E01 · «Deja vu» añadido a tu fuente.',
      action: 'Ver episodio', target: { screen: 'detalle-serie', id: 'dark' },
    },
    {
      id: 'n5', type: 'event', group: 'Esta semana', time: 'Vie', unread: false,
      title: 'Recordatorio guardado',
      body: 'Baloncesto · Real Madrid vs Panathinaikos · domingo 18:30.',
      action: 'Ver evento', target: { screen: 'eventos' },
    },
  ];

  const events = [
    { id: 'ev1', day: 'Hoy', time: '21:00', sport: 'Fútbol', competition: 'LaLiga · Jornada 18', teams: 'Madrid vs Barcelona', channel: 'M+ LALIGA 4K', quality: '4K', reminded: false },
    { id: 'ev2', day: 'Hoy', time: '23:30', sport: 'Baloncesto', competition: 'Euroliga', teams: 'Real Madrid vs Panathinaikos', channel: 'M+ DEPORTES 2', quality: 'FHD', reminded: true },
    { id: 'ev3', day: 'Mañana', time: '13:30', sport: 'Fútbol', competition: 'Premier League', teams: 'Fulham vs Brighton', channel: 'DAZN 1 FHD', quality: 'FHD', reminded: false },
    { id: 'ev4', day: 'Mañana', time: '16:00', sport: 'Motor', competition: 'Fórmula 1 · GP de Abu Dabi', teams: 'Carrera · Yas Marina', channel: 'DAZN F1 FHD', quality: 'FHD', reminded: false },
  ];

  const downloads = [
    { id: 'dl1', itemId: 'severance', kind: 'series', title: 'Separación', context: 'T02 E02 · Adiós, Mrs. Selvig', quality: 'FHD', size: '1,1 GB', status: 'done' },
    { id: 'dl2', itemId: 'dune-2', kind: 'movie', title: 'Dune: Parte dos', context: 'Película', quality: 'FHD', size: '1,4 GB', status: 'done' },
    { id: 'dl3', itemId: 'the-bear', kind: 'series', title: 'The Bear', context: 'T03 E01 · Mañana', quality: 'FHD', size: '0,7 GB', status: 'done' },
    { id: 'dl4', itemId: 'interstellar', kind: 'movie', title: 'Interstellar', context: 'Película', quality: '4K', size: '4,4 GB', status: 'downloading', progress: 62, paused: false },
  ];

  const nextEpisode = {
    severance: { code: 'T03 E01', title: 'La próxima temporada', date: 'jueves 8 de enero', time: '21:00', note: 'Aún no está en tu fuente' },
    'the-bear': { code: 'T03 E04', title: 'Puertas', date: 'jueves 8 de enero', time: '21:00', note: 'Aún no está en tu fuente' },
    dark: { code: 'S03 E02', title: 'Los supervivientes', date: 'viernes 9 de enero', time: '10:00', note: 'Aún no está en tu fuente' },
  };

  const trailer = {
    series: { title: 'Separación · Tráiler oficial', duration: '1:42', source: 'TMDB · vídeo oficial', note: 'Se carga solo al pulsar; no hay reproducción automática.' },
    movie: { title: 'Interstellar · Tráiler oficial', duration: '2:24', source: 'TMDB · vídeo oficial', note: 'Se carga solo al pulsar; no hay reproducción automática.' },
  };

  const moreLikeThis = {
    severance: ['dark', 'mr-robot', 'succession', 'the-leftovers', 'westworld' /* se omite si no existe */, 'fargo'],
    'the-bear': ['severance', 'fleabag', 'atlanta', 'succession'],
    dark: ['severance', 'fargo', 'the-leftovers', 'mr-robot'],
    interstellar: ['la-llegada', 'dune-2', 'blade-runner', 'moonlight', 'perfect-days'],
    'la-llegada': ['interstellar', 'moonlight', 'her', 'blade-runner', 'parasitos'],
    'dune-2': ['interstellar', 'blade-runner', 'la-llegada', 'parasitos'],
  };

  window.WTV_FEATURES = {
    homeRows, forYou, moods, lists, history, notifications, events, downloads, nextEpisode, trailer, moreLikeThis,
    storage: { used: '3,2 GB', total: '8 GB', percent: 40 },
    unread: { count: 2 },
  };
})();
