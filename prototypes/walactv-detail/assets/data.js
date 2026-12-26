/* WalacTV · ficha de película y serie · datos de muestra (sin API ni IPTV real) */
(function () {
  const series = {
    id: 'severance', kind: 'series', kindLabel: 'Serie', category: 'Series',
    title: 'Separación', originalTitle: 'Severance', art: 'office', artTitle: ['Separación'],
    year: 2022, genres: ['Ciencia ficción', 'Drama'], rating: 8.7, creator: 'Dan Erickson',
    overview: 'Mark lidera un equipo en Lumon Industries cuyos empleados aceptan separar quirúrgicamente sus recuerdos laborales de los personales. Cuando una grieta aparece en el sistema, la frontera entre sus dos vidas empieza a romperse.',
    cast: [
      { name: 'Adam Scott', role: 'Mark S.' },
      { name: 'Britt Lower', role: 'Helly R.' },
      { name: 'Patricia Arquette', role: 'Harmony Cobel' },
      { name: 'John Turturro', role: 'Irving B.' },
      { name: 'Christopher Walken', role: 'Burt G.' },
      { name: 'Zach Cherry', role: 'Dylan G.' },
    ],
    versions: [
      { id: 'es-1080-mkv', language: 'Español', resolution: '1080p', format: 'mkv' },
      { id: 'es-720-mp4', language: 'Español', resolution: '720p', format: 'mp4' },
      { id: 'en', language: 'Inglés', resolution: '', format: '' },
    ],
    seasons: [
      {
        number: 1, name: 'Temporada 1', year: 2022,
        overview: 'Cuatro empleados de Lumon Industries descubren que su trabajo en el piso segregado esconde algo más grande que un simple horario de oficina.',
        episodes: [
          { id: 's1e1', number: 1, art: 'office', code: 'T01 E01', title: 'El primer día', runtime: 49, airDate: '2022-02-18', rating: 8.3, progress: 100, watched: true,
            overview: 'Mark empieza su primer día en Lumon Industries y conoce al resto del equipo de Refinamiento de Macrodatos. Fuera, una decisión reciente lo acompaña a todas partes.' },
          { id: 's1e2', number: 2, art: 'tower', code: 'T01 E02', title: 'Medio bucle', runtime: 46, airDate: '2022-02-25', rating: 8.4, progress: 100, watched: true,
            overview: 'La rutina del equipo se rompe cuando Helly intenta entender por qué no recuerda nada de su vida fuera de la oficina.' },
          { id: 's1e3', number: 3, art: 'arch', code: 'T01 E03', title: 'En perpetua', runtime: 51, airDate: '2022-03-04', rating: 8.5, progress: 100, watched: true,
            overview: 'Mark recibe una visita inesperada en casa mientras el departamento de Bienestar sigue de cerca sus progresos.' },
          { id: 's1e4', number: 4, art: 'forest', code: 'T01 E04', title: 'Lo que hay dentro', runtime: 48, airDate: '2022-03-11', rating: 8.6, progress: 100, watched: true,
            overview: 'Irving encuentra pistas sobre el pasado de Lumon y Burt lo invita a recorrer un departamento que no aparece en el organigrama.' },
          { id: 's1e5', number: 5, art: 'terminal', code: 'T01 E05', title: 'El libro de Mark', runtime: 50, airDate: '2022-03-18', rating: 8.5, progress: 100, watched: true,
            overview: 'Un descubrimiento en casa obliga a Mark a mirar con otros ojos su vida exterior y el tiempo que pasa en Lumon.' },
        ],
      },
      {
        number: 2, name: 'Temporada 2', year: 2025,
        overview: 'Tras descubrir la verdad sobre el piso segregado, el equipo regresa a Lumon mientras la frontera entre sus dos vidas se vuelve cada vez más frágil.',
        episodes: [
          { id: 's2e1', number: 1, art: 'office', code: 'T02 E01', title: 'Hola, Ms. Cobel', runtime: 48, airDate: '2025-01-17', rating: 8.4, progress: 100, watched: true,
            overview: 'Mark vuelve a Lumon después de descubrir la verdad sobre el piso segregado. El equipo intenta recomponerse mientras Harmony Cobel ocupa un lugar inesperado.' },
          { id: 's2e2', number: 2, art: 'arch', code: 'T02 E02', title: 'Adiós, Mrs. Selvig', runtime: 46, airDate: '2025-01-24', rating: 8.1, progress: 35, watched: false,
            overview: 'La vida de Mark fuera de la oficina se tambalea cuando una figura cercana desaparece sin avisar. En Lumon, las reglas del refinamiento empiezan a cambiar.' },
          { id: 's2e3', number: 3, art: 'terminal', code: 'T02 E03', title: '¿Quién está viva?', runtime: 52, airDate: '2025-01-31', rating: 8.5, progress: 0, watched: false,
            overview: 'Irving y Burt emprenden un viaje incierto por la ciudad mientras Helly busca respuestas en los pasillos más profundos de Lumon.' },
          { id: 's2e4', number: 4, art: 'snow', code: 'T02 E04', title: 'Te extraño', runtime: 47, airDate: '2025-02-07', rating: 8.2, progress: 0, watched: false,
            overview: 'Una excursión del equipo a un paisaje nevado pone a prueba la confianza entre los cuatro refinadores y revela secretos del pasado de Irving.' },
          { id: 's2e5', number: 5, art: 'forest', code: 'T02 E05', title: 'Niña de la granja', runtime: 45, airDate: '2025-02-14', rating: 8.0, progress: 0, watched: false,
            overview: 'Mark y Helly llegan a una granja de cabras gestionada por Mammalians Nurturable, un departamento que no aparece en ningún plano de Lumon.' },
        ],
      },
    ],
  };

  const movie = {
    id: 'dune-2', kind: 'movie', kindLabel: 'Película', category: 'Películas',
    title: 'Dune: Parte dos', originalTitle: 'Dune: Part Two', art: 'dunes', artTitle: ['Dune', 'Parte dos'],
    year: 2024, genres: ['Ciencia ficción', 'Aventura'], rating: 8.3, runtime: 166, director: 'Denis Villeneuve',
    overview: 'Paul Atreides se une a Chani y a los Fremen para emprender un camino de venganza contra los conspiradores que destruyeron a su familia. Entre el amor de su vida y el destino del universo, deberá evitar un futuro terrible que solo él puede prever.',
    cast: [
      { name: 'Timothée Chalamet', role: 'Paul Atreides' },
      { name: 'Zendaya', role: 'Chani' },
      { name: 'Rebecca Ferguson', role: 'Lady Jessica' },
      { name: 'Javier Bardem', role: 'Stilgar' },
      { name: 'Austin Butler', role: 'Feyd-Rautha' },
      { name: 'Florence Pugh', role: 'Princesa Irulan' },
    ],
    versions: [
      { id: 'es-4k-mkv', language: 'Español', resolution: '4K', format: 'mkv' },
      { id: 'es-1080-mp4', language: 'Español', resolution: '1080p', format: 'mp4' },
      { id: 'en', language: 'Inglés', resolution: '', format: '' },
    ],
  };

  window.WTV_DETAIL_DATA = { series, movie };
})();
