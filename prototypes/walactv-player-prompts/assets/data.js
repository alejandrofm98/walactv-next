/* WalacTV · mockups de avisos de episodio y siguiente episodio · datos de ejemplo */
(function () {
  const series = {
    id: 'severance',
    title: 'Separación',
    originalTitle: 'Severance',
    season: 2,
  };

  // Todas las duraciones están en segundos. Los tramos imitan la respuesta
  // normalizada de IntroDB: recap, intro y outro/credits son opcionales.
  const episodes = [
    {
      id: 's2e2',
      code: 'T02 E02',
      season: 2,
      number: 2,
      title: 'Adiós, Mrs. Selvig',
      duration: 2772,
      runtime: 46,
      rating: 8.1,
      stillKey: 'corridor',
      overview: 'La vida de Mark fuera de la oficina se tambalea cuando una figura cercana desaparece sin avisar. En Lumon, las reglas del refinamiento empiezan a cambiar.',
      segments: {
        recap: { start: 0, end: 38 },
        intro: { start: 38, end: 102 },
        outro: { start: 2638, end: 2772 },
      },
    },
    {
      id: 's2e3',
      code: 'T02 E03',
      season: 2,
      number: 3,
      title: '¿Quién está viva?',
      duration: 3120,
      runtime: 52,
      rating: 8.5,
      stillKey: 'snowNight',
      overview: 'Irving y Burt emprenden un viaje incierto por la ciudad mientras Helly busca respuestas en los pasillos más profundos de Lumon.',
      segments: {
        recap: { start: 0, end: 32 },
        intro: { start: 32, end: 96 },
        outro: { start: 2990, end: 3120 },
      },
    },
    {
      id: 's2e4',
      code: 'T02 E04',
      season: 2,
      number: 4,
      title: 'Te extraño',
      duration: 2820,
      runtime: 47,
      rating: 8.2,
      // Sin stillUrl: sirve para comprobar el respaldo cuando la fuente no trae imagen.
      stillKey: null,
      overview: 'Una excursión del equipo a un paisaje nevado pone a prueba la confianza entre los cuatro refinadores y revela secretos del pasado de Irving.',
      segments: {
        intro: { start: 26, end: 88 },
        outro: { start: 2704, end: 2820 },
      },
    },
    {
      id: 's2e5',
      code: 'T02 E05',
      season: 2,
      number: 5,
      title: 'Niña de la granja',
      duration: 2700,
      runtime: 45,
      rating: 8.0,
      stillKey: 'redArchive',
      overview: 'Mark y Helly llegan a una granja de cabras gestionada por Mammalians Nurturable, un departamento que no aparece en ningún plano de Lumon.',
      segments: {
        intro: { start: 22, end: 80 },
        outro: { start: 2588, end: 2700 },
      },
    },
  ];

  episodes.forEach((episode, index) => {
    episode.nextId = episodes[index + 1] ? episodes[index + 1].id : null;
  });

  window.WTV_PLAYER_DATA = {
    series,
    episodes,
    defaults: {
      promptDuration: 7,
      nextDuration: 8,
    },
  };
})();
