/* WalacTV · datos de muestra para los mockups de rediseño. Sin conexión a API ni IPTV. */
(function () {
  const movies = [
    {
      id: 'interstellar', art: 'space', artTitle: ['Interstellar'], title: 'Interstellar', year: 2014,
      genre: 'Ciencia ficción', rating: '8,7', duration: '2 h 49 min', versions: 3, versionLabel: 'Español · FHD · HLS',
      overview: 'Con la Tierra al borde del colapso, un piloto y un pequeño equipo cruzan un agujero de gusano en busca de un nuevo hogar para la humanidad.',
      cast: 'Matthew McConaughey, Anne Hathaway, Jessica Chastain', audio: 'Español · Inglés', subtitles: 'Español',
    },
    {
      id: 'la-llegada', art: 'fog', artTitle: ['La llegada'], title: 'La llegada', year: 2016,
      genre: 'Ciencia ficción', rating: '7,9', duration: '1 h 56 min', versions: 2, versionLabel: 'Español · FHD · HLS',
      overview: 'Una lingüista es reclutada por el ejército para descifrar el lenguaje de unas naves aparecidas en todo el mundo.',
      cast: 'Amy Adams, Jeremy Renner, Forest Whitaker', audio: 'Español · Inglés', subtitles: 'Español',
    },
    {
      id: 'her', art: 'warm', artTitle: ['Her'], title: 'Her', year: 2013,
      genre: 'Romance', rating: '8,0', duration: '2 h 6 min', versions: 1, versionLabel: 'Español · HD · HLS',
      overview: 'Un escritor solitario se enamora de un sistema operativo de voz avanzada.',
      cast: 'Joaquin Phoenix, Scarlett Johansson, Amy Adams', audio: 'Español', subtitles: 'Español',
    },
    {
      id: 'parasitos', art: 'stairs', artTitle: ['Parásitos'], title: 'Parásitos', year: 2019,
      genre: 'Drama', rating: '8,5', duration: '2 h 12 min', versions: 2, versionLabel: 'Coreano · FHD · HLS',
      overview: 'Una familia sin recursos se infiltra poco a poco en la vida de una familia acomodada.',
      cast: 'Song Kang-ho, Lee Sun-kyun, Cho Yeo-jeong', audio: 'Coreano · Español', subtitles: 'Español',
    },
    {
      id: 'moonlight', art: 'moon', artTitle: ['Moonlight'], title: 'Moonlight', year: 2016,
      genre: 'Drama', rating: '7,4', duration: '1 h 51 min', versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'La vida de un joven de Miami se cuenta en tres capítulos que trazan su identidad y sus afectos.',
      cast: 'Trevante Rhodes, Mahershala Ali, Naomie Harris', audio: 'Inglés · Español', subtitles: 'Español',
    },
    {
      id: 'dune-2', art: 'dunes', artTitle: ['Dune', 'Parte dos'], title: 'Dune: Parte dos', year: 2024,
      genre: 'Ciencia ficción', rating: '8,3', duration: '2 h 46 min', versions: 2, versionLabel: 'Español · 4K · HLS',
      overview: 'Paul Atreides se une a los Fremen para emprender un camino de venganza y de destino.',
      cast: 'Timothée Chalamet, Zendaya, Rebecca Ferguson', audio: 'Español · Inglés', subtitles: 'Español',
    },
    {
      id: 'blade-runner', art: 'neon', artTitle: ['Blade Runner', '2049'], title: 'Blade Runner 2049', year: 2017,
      genre: 'Ciencia ficción', rating: '8,0', duration: '2 h 44 min', versions: 1, versionLabel: 'Español · FHD · HLS',
      overview: 'Un blade runner descubre un secreto que puede cambiar el equilibrio entre humanos y replicantes.',
      cast: 'Ryan Gosling, Harrison Ford, Ana de Armas', audio: 'Español · Inglés', subtitles: 'Español',
    },
    {
      id: 'cinema-paradiso', art: 'cinema', artTitle: ['Cinema', 'Paradiso'], title: 'Cinema Paradiso', year: 1988,
      genre: 'Drama', rating: '8,5', duration: '2 h 35 min', versions: 1, versionLabel: 'Italiano · FHD · HLS',
      overview: 'Un director de cine recuerda su infancia en un pequeño pueblo italiano y su amistad con el proyeccionista del cine local.',
      cast: 'Philippe Noiret, Jacques Perrin, Salvatore Cascio', audio: 'Italiano · Español', subtitles: 'Español',
    },
    {
      id: 'whiplash', art: 'drums', artTitle: ['Whiplash'], title: 'Whiplash', year: 2014,
      genre: 'Drama', rating: '8,5', duration: '1 h 47 min', versions: 1, versionLabel: 'Español · FHD · HLS',
      overview: 'Un joven baterista sueña con ser el mejor músico de jazz bajo la tutela de un profesor implacable.',
      cast: 'Miles Teller, J.K. Simmons, Melissa Benoist', audio: 'Español · Inglés', subtitles: 'Español',
    },
    {
      id: 'perfect-days', art: 'window', artTitle: ['Perfect', 'Days'], title: 'Perfect Days', year: 2023,
      genre: 'Drama', rating: '7,9', duration: '2 h 4 min', versions: 1, versionLabel: 'Japonés · FHD · HLS',
      overview: 'La vida cotidiana y serena de un limpiador de baños de Tokio, entre rutinas, música y pequeños encuentros.',
      cast: 'Kōji Yakusho, Tokio Emoto, Arisa Nakano', audio: 'Japonés · Español', subtitles: 'Español',
    },
    {
      id: 'la-la-land', art: 'twilight', artTitle: ['La La Land'], title: 'La La Land', year: 2016,
      genre: 'Musical', rating: '8,0', duration: '2 h 8 min', versions: 2, versionLabel: 'Español · FHD · HLS',
      overview: 'Un pianista de jazz y una aspirante a actriz se enamoran en Los Ángeles mientras persiguen sus sueños.',
      cast: 'Ryan Gosling, Emma Stone, John Legend', audio: 'Español · Inglés', subtitles: 'Español',
    },
    {
      id: 'el-padrino', art: 'shadow', artTitle: ['El padrino'], title: 'El padrino', year: 1972,
      genre: 'Drama', rating: '9,2', duration: '2 h 55 min', versions: 1, versionLabel: 'Español · FHD · HLS',
      overview: 'El patriarca de una dinastía del crimen organizado decide transferir el control de su imperio a su hijo menor.',
      cast: 'Marlon Brando, Al Pacino, James Caan', audio: 'Español · Inglés', subtitles: 'Español',
    },
  ];

  const series = [
    {
      id: 'severance', art: 'office', artTitle: ['Separación'], title: 'Separación', year: 2022,
      genre: 'Ciencia ficción', rating: '8,7', seasons: '2 temporadas', seasonsCount: 2, versions: 2, versionLabel: 'Español · FHD · HLS',
      overview: 'Unos empleados de una misteriosa corporación aceptan separar sus recuerdos laborales de los personales.',
      cast: 'Adam Scott, Britt Lower, Patricia Arquette', audio: 'Español · Inglés', subtitles: 'Español',
      episodes: [
        { code: 'S02 E01', title: 'Hola, Ms. Cobel', duration: '48 min', progress: 35 },
        { code: 'S02 E02', title: 'Adiós, Mrs. Selvig', duration: '46 min', progress: 0 },
        { code: 'S02 E03', title: 'La frontera', duration: '52 min', progress: 0 },
        { code: 'S02 E04', title: 'El pasillo', duration: '47 min', progress: 0 },
      ],
    },
    {
      id: 'the-bear', art: 'kitchen', artTitle: ['The Bear'], title: 'The Bear', year: 2022,
      genre: 'Drama', rating: '8,6', seasons: '4 temporadas', seasonsCount: 4, versions: 1, versionLabel: 'Español · FHD · HLS',
      overview: 'Un prestigioso chef de alta cocina regresa a Chicago para hacerse cargo del pequeño restaurante de su familia.',
      cast: 'Jeremy Allen White, Ayo Edebiri, Ebon Moss-Bachrach', audio: 'Español · Inglés', subtitles: 'Español',
      episodes: [
        { code: 'S03 E01', title: 'Mañana', duration: '31 min', progress: 62 },
        { code: 'S03 E02', title: 'Siguiente', duration: '29 min', progress: 0 },
        { code: 'S03 E03', title: 'Puertas', duration: '34 min', progress: 0 },
        { code: 'S03 E04', title: 'Violeta', duration: '32 min', progress: 0 },
      ],
    },
    {
      id: 'dark', art: 'forest', artTitle: ['Dark'], title: 'Dark', year: 2017,
      genre: 'Misterio', rating: '8,7', seasons: '3 temporadas', seasonsCount: 3, versions: 2, versionLabel: 'Alemán · FHD · HLS',
      overview: 'La desaparición de un niño en un pueblo alemán destapa secretos que atraviesan varias generaciones.',
      cast: 'Louis Hofmann, Lisa Vicari, Oliver Masucci', audio: 'Alemán · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'Secretos', duration: '51 min', progress: 0 },
        { code: 'S01 E02', title: 'Mentiras', duration: '44 min', progress: 0 },
        { code: 'S01 E03', title: 'Pasado y presente', duration: '58 min', progress: 0 },
        { code: 'S01 E04', title: 'Dobles', duration: '52 min', progress: 0 },
      ],
    },
    {
      id: 'fleabag', art: 'arch', artTitle: ['Fleabag'], title: 'Fleabag', year: 2016,
      genre: 'Comedia', rating: '8,7', seasons: '2 temporadas', seasonsCount: 2, versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'Una mujer ingeniosa y algo perdida enfrenta el duelo, el deseo y los lazos familiares en Londres.',
      cast: 'Phoebe Waller-Bridge, Sian Clifford, Olivia Colman', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'Episodio 1', duration: '27 min', progress: 0 },
        { code: 'S01 E02', title: 'Episodio 2', duration: '27 min', progress: 0 },
        { code: 'S01 E03', title: 'Episodio 3', duration: '26 min', progress: 0 },
        { code: 'S01 E04', title: 'Episodio 4', duration: '27 min', progress: 0 },
      ],
    },
    {
      id: 'atlanta', art: 'sunset', artTitle: ['Atlanta'], title: 'Atlanta', year: 2016,
      genre: 'Comedia', rating: '8,6', seasons: '4 temporadas', seasonsCount: 4, versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'Un mánager intenta impulsar la carrera de su primo rapero en la escena de Atlanta.',
      cast: 'Donald Glover, Brian Tyree Henry, LaKeith Stanfield', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'The Big Bang', duration: '25 min', progress: 0 },
        { code: 'S01 E02', title: 'Streets on Lock', duration: '24 min', progress: 0 },
        { code: 'S01 E03', title: 'Go for Broke', duration: '26 min', progress: 0 },
        { code: 'S01 E04', title: 'The Streisand Effect', duration: '25 min', progress: 0 },
      ],
    },
    {
      id: 'chernobyl', art: 'reactor', artTitle: ['Chernóbil'], title: 'Chernóbil', year: 2019,
      genre: 'Drama', rating: '9,3', seasons: '1 temporada', seasonsCount: 1, versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'La reconstrucción del accidente nuclear de 1986 y de las personas que arriesgaron todo para contenerlo.',
      cast: 'Jared Harris, Stellan Skarsgård, Emily Watson', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: '1:23:45', duration: '65 min', progress: 0 },
        { code: 'S01 E02', title: 'Por favor, mantengan la calma', duration: '65 min', progress: 0 },
        { code: 'S01 E03', title: 'Abre y cierra', duration: '60 min', progress: 0 },
        { code: 'S01 E04', title: 'La felicidad de toda la humanidad', duration: '70 min', progress: 0 },
      ],
    },
    {
      id: 'mr-robot', art: 'terminal', artTitle: ['Mr. Robot'], title: 'Mr. Robot', year: 2015,
      genre: 'Drama', rating: '8,5', seasons: '4 temporadas', seasonsCount: 4, versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'Un ingeniero informático con ansiedad social se ve envuelto en un grupo de hackers que quiere cambiar el mundo.',
      cast: 'Rami Malek, Christian Slater, Carly Chaikin', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'hello, friend', duration: '65 min', progress: 0 },
        { code: 'S01 E02', title: 'ones-and-zer0es.mpeg', duration: '57 min', progress: 0 },
      ],
    },
    {
      id: 'succession', art: 'tower', artTitle: ['Succession'], title: 'Succession', year: 2018,
      genre: 'Drama', rating: '8,9', seasons: '4 temporadas', seasonsCount: 4, versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'Los hijos de un magnate de los medios compiten por el control del imperio familiar mientras su padre se resiste a cederlo.',
      cast: 'Brian Cox, Jeremy Strong, Sarah Snook', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'Celebration', duration: '58 min', progress: 0 },
        { code: 'S01 E02', title: 'Shit Show at the Fuck Factory', duration: '59 min', progress: 0 },
      ],
    },
    {
      id: 'the-leftovers', art: 'suburb', artTitle: ['The', 'Leftovers'], title: 'The Leftovers', year: 2014,
      genre: 'Drama', rating: '8,3', seasons: '3 temporadas', seasonsCount: 3, versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'Tras la desaparición repentina del 2 % de la población mundial, una familia intenta seguir adelante en un mundo quebrado.',
      cast: 'Justin Theroux, Amy Brenneman, Christopher Eccleston', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'Pilot', duration: '72 min', progress: 0 },
        { code: 'S01 E02', title: 'Penguin One, Us Zero', duration: '56 min', progress: 0 },
      ],
    },
    {
      id: 'fargo', art: 'snow', artTitle: ['Fargo'], title: 'Fargo', year: 2014,
      genre: 'Crimen', rating: '8,9', seasons: '5 temporadas', seasonsCount: 5, versions: 2, versionLabel: 'Inglés · FHD · HLS',
      overview: 'Un vendedor de seguros de Minnesota se ve envuelto en una serie de crímenes tras contratar a un sicario peculiar.',
      cast: 'Billy Bob Thornton, Martin Freeman, Allison Tolman', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'The Crocodile\'s Dilemma', duration: '69 min', progress: 0 },
        { code: 'S01 E02', title: 'The Rooster Prince', duration: '53 min', progress: 0 },
      ],
    },
    {
      id: 'better-call-saul', art: 'strip', artTitle: ['Better Call', 'Saul'], title: 'Better Call Saul', year: 2015,
      genre: 'Crimen', rating: '9,0', seasons: '6 temporadas', seasonsCount: 6, versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'El abogado Jimmy McGill empieza a construir la identidad de Saul Goodman antes de convertirse en el hombre que todos conocen.',
      cast: 'Bob Odenkirk, Rhea Seehorn, Jonathan Banks', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'Uno', duration: '53 min', progress: 0 },
        { code: 'S01 E02', title: 'Mijo', duration: '46 min', progress: 0 },
      ],
    },
    {
      id: 'the-last-of-us', art: 'ruins', artTitle: ['The Last', 'of Us'], title: 'The Last of Us', year: 2023,
      genre: 'Drama', rating: '8,7', seasons: '2 temporadas', seasonsCount: 2, versions: 1, versionLabel: 'Inglés · FHD · HLS',
      overview: 'En un mundo devastado por una pandemia fúngica, un hombre y una adolescente cruzan el país en busca de una cura.',
      cast: 'Pedro Pascal, Bella Ramsey, Anna Torv', audio: 'Inglés · Español', subtitles: 'Español',
      episodes: [
        { code: 'S01 E01', title: 'Cuando estés perdido en la oscuridad', duration: '81 min', progress: 0 },
        { code: 'S01 E02', title: 'Infectados', duration: '53 min', progress: 0 },
      ],
    },
  ];

  const channels = [
    { id: 'n24', name: 'Noticias 24', group: 'Noticias', lang: 'Español', favorite: true, logo: { mark: 'N24', sub: 'NOTICIAS', bg: '#1D4ED8', fg: '#FFFFFF', accent: '#93C5FD' }, now: { title: 'Telediario 2', start: '20:00', end: '21:00', progress: 62 } },
    { id: 'cine-norte', name: 'Cine Norte', group: 'Cine', lang: 'Español', favorite: true, logo: { mark: 'CN', sub: 'CINE NORTE', bg: '#7A1F2B', fg: '#FDE8D8', accent: '#F0A35E' }, now: { title: 'La llegada', start: '20:00', end: '21:45', progress: 38 } },
    { id: 'deportes-uno', name: 'Deportes Uno', group: 'Deportes', lang: 'Español', favorite: true, logo: { mark: 'D1', sub: 'DEPORTES', bg: '#166534', fg: '#F0FDF4', accent: '#86EFAC' }, now: { title: 'Liga Nacional · Jornada 14', start: '20:15', end: '22:15', progress: 26 } },
    { id: 'mundo-musica', name: 'Mundo Música', group: 'Música', lang: 'Inglés', favorite: false, logo: { mark: 'M', sub: 'MUNDO MÚSICA', bg: '#5B21B6', fg: '#F5F3FF', accent: '#F9A8D4' }, now: { title: 'Concierto en directo', start: '19:30', end: '21:30', progress: 55 } },
    { id: 'canal-familiar', name: 'Canal Familiar', group: 'Entretenimiento', lang: 'Español', favorite: false, logo: { mark: 'CF', sub: 'FAMILIAR', bg: '#B45309', fg: '#FFFBEB', accent: '#FDE68A' }, now: { title: 'Cine en familia', start: '19:00', end: '21:00', progress: 70 } },
    { id: 'cocina-tv', name: 'Cocina TV', group: 'Estilo de vida', lang: 'Español', favorite: false, logo: { mark: 'CT', sub: 'COCINA TV', bg: '#9A3412', fg: '#FFF7ED', accent: '#FDBA74' }, now: { title: 'Recetas de temporada', start: '20:00', end: '21:00', progress: 45 } },
    { id: 'cinema-classics', name: 'Cinema Classics', group: 'Cine clásico', lang: 'Inglés', favorite: true, logo: { mark: 'CC', sub: 'CLASSICS', bg: '#27272A', fg: '#F4F4F5', accent: '#D4D4D8' }, now: { title: 'Ciclo Hitchcock', start: '20:00', end: '22:00', progress: 22 } },
    { id: 'ciencia-mas', name: 'Ciencia y Más', group: 'Documentales', lang: 'Español', favorite: false, logo: { mark: 'C+', sub: 'CIENCIA', bg: '#0E7490', fg: '#ECFEFF', accent: '#67E8F9' }, now: { title: 'El universo visible', start: '20:30', end: '21:30', progress: 40 } },
    { id: 'la-isla', name: 'La Isla', group: 'Series', lang: 'Español', favorite: false, logo: { mark: 'LI', sub: 'LA ISLA', bg: '#0F766E', fg: '#F0FDFA', accent: '#5EEAD4' }, now: { title: 'Noche de series', start: '20:00', end: '22:00', progress: 38 } },
    { id: 'infantil-tv', name: 'Infantil TV', group: 'Infantil', lang: 'Español', favorite: false, logo: { mark: 'IT', sub: 'INFANTIL', bg: '#0369A1', fg: '#F0F9FF', accent: '#7DD3FC' }, now: { title: 'Aventuras animadas', start: '19:30', end: '20:30', progress: 85 } },
    { id: 'euro-newsroom', name: 'Euro Newsroom', group: 'Noticias', lang: 'Inglés', favorite: false, logo: { mark: 'EU', sub: 'NEWSROOM', bg: '#1E293B', fg: '#F8FAFC', accent: '#FACC15' }, now: { title: 'Edición europea', start: '20:00', end: '20:30', progress: 66 } },
    { id: 'bollywood-mix', name: 'Bollywood Mix', group: 'Cine', lang: 'Hindi', favorite: false, logo: { mark: 'BM', sub: 'BOLLYWOOD', bg: '#9D174D', fg: '#FDF2F8', accent: '#FDA4AF' }, now: null },
  ];

  const guideChannels = ['n24', 'cine-norte', 'deportes-uno', 'mundo-musica', 'la-isla', 'cinema-classics'];
  const guide = {
    slots: ['20:00', '20:30', '21:00', '21:30', '22:00', '22:30'],
    rows: {
      n24: [
        { col: 1, span: 2, title: 'Telediario 2', current: true, meta: '20:00 – 21:00' },
        { col: 3, span: 2, title: 'La noche en 24', meta: '21:00 – 22:00' },
        { col: 5, span: 2, title: 'Debate abierto', meta: '22:00 – 23:00' },
      ],
      'cine-norte': [
        { col: 1, span: 3, title: 'La llegada', current: true, meta: '20:00 – 21:45' },
        { col: 4, span: 2, title: 'El gran hotel Budapest', meta: '21:45 – 23:00' },
        { col: 6, span: 1, title: 'Cortos', meta: '23:00 – 23:30' },
      ],
      'deportes-uno': [
        { col: 1, span: 1, title: 'Previa', meta: '20:00 – 20:30' },
        { col: 2, span: 4, title: 'Liga Nacional · Jornada 14', current: true, meta: '20:30 – 22:30' },
        { col: 6, span: 1, title: 'Resumen', meta: '22:30 – 23:00' },
      ],
      'mundo-musica': [
        { col: 1, span: 3, title: 'Concierto en directo', current: true, meta: '19:30 – 21:30' },
        { col: 4, span: 3, title: 'Sesión DJ', meta: '21:30 – 23:30' },
      ],
      'la-isla': [
        { col: 1, span: 2, title: 'Noche de series', current: true, meta: '20:00 – 21:00' },
        { col: 3, span: 2, title: 'Episodio doble', meta: '21:00 – 22:00' },
        { col: 5, span: 2, title: 'Maratón', meta: '22:00 – 23:00' },
      ],
      'cinema-classics': [
        { col: 1, span: 4, title: 'Ciclo Hitchcock', current: true, meta: '20:00 – 22:00' },
        { col: 5, span: 2, title: 'Clásicos restaurados', meta: '22:00 – 23:00' },
      ],
    },
  };

  const continueWatching = [
    { id: 'severance', kind: 'Serie', context: 'T02 E01 · Hola, Ms. Cobel', progress: 35, art: 'office' },
    { id: 'dune-2', kind: 'Película', context: 'Quedan 2 h 27 min', progress: 11, art: 'dunes' },
    { id: 'the-bear', kind: 'Serie', context: 'T03 E01 · Mañana', progress: 62, art: 'kitchen' },
    { id: 'la-llegada', kind: 'Película', context: 'Quedan 58 min', progress: 48, art: 'fog' },
  ];

  const shelves = [
    { title: 'Películas para esta noche', link: 'movies', items: ['interstellar', 'la-llegada', 'dune-2', 'her', 'blade-runner', 'moonlight'] },
    { title: 'Series que enganchan', link: 'series', items: ['severance', 'the-bear', 'dark', 'succession', 'fleabag', 'chernobyl'] },
    { title: 'Joyas de la biblioteca', link: 'movies', items: ['parasitos', 'cinema-paradiso', 'perfect-days', 'la-la-land', 'whiplash', 'el-padrino'] },
  ];

  const favorites = {
    items: ['la-llegada', 'severance', 'her', 'the-bear', 'moonlight', 'dark'],
    channels: ['n24', 'cine-norte', 'cinema-classics'],
  };

  const searchResults = {
    channels: ['cine-norte', 'cinema-classics'],
    movies: ['cinema-paradiso'],
  };

  window.WTV_DATA = { user: { name: 'Alex', initials: 'AL' }, movies, series, channels, guideChannels, guide, continueWatching, shelves, favorites, searchResults };
})();
