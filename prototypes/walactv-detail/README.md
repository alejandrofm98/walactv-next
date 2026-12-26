# WalacTV · Ficha de película y serie · 3 propuestas

Prototipo HTML autónomo para elegir cómo mejorar la ficha de detalle de **Películas** y **Series**
dentro de la dirección visual ya elegida (**A · Coral editorial**: grafito cálido, coral, Instrument
Serif / Instrument Sans / DM Mono). No toca `apps/web` ni la API; usa datos de muestra y arte SVG
procedural local, sin peticiones externas.

## Cómo abrirlo

```sh
cd prototypes/walactv-detail
python3 -m http.server 8091
```

Abre `http://127.0.0.1:8091/index.html` (también funciona abriendo `index.html` directamente).

La barra superior permite cambiar en caliente:

- **Propuesta**: 1 · Sesión de cine · 2 · Doble página · 3 · Función continua.
- **Título**: Serie (`Separación`) o Película (`Dune: Parte dos`).
- **Vista**: Escritorio 1440, Tablet 768, Móvil 390 y Móvil 320 (responsive real por *container queries*).
- **Pantalla completa** y `Esc` para salir.

El estado se guarda en la URL: `?p=2&t=movie&v=mobile`.

## Las tres propuestas

| | **1 · Sesión de cine** | **2 · Doble página** | **3 · Función continua** |
|---|---|---|---|
| Idea | Ficha inmersiva a sangre con arte panorámico, póster flotante y bloque «Continuar viendo» | Revista de cine: placa de póster, entradilla serif grande y sumario de episodios numerado | Escenario cinematográfico centrado, episodio destacado y carril horizontal de episodios |
| Héroe | Backdrop oscurecido + póster + título serif + sinopsis + acciones | Placa de póster + título serif a gran escala + sinopsis como entradilla | Fondo a sangre + título centrado + acciones |
| Serie | Próximo episodio destacado y filas con miniatura, sinopsis, duración, fecha y nota | Índice editorial con número serif grande, miniatura a la derecha y estado siguiente/visto | Panel «spotlight» del episodio elegido + tarjetas horizontales con scroll-snap |
| Película | Lista grande de versiones en el cuerpo + ficha técnica y reparto al margen | Tabla editorial de versiones numeradas 01/02/03 + margen de ficha y reparto | Tres tarjetas grandes de versión + sinopsis, reparto y ficha |
| Cuándo encaja | Quien quiere ver rápido qué hay y continuar donde lo dejó | Identidad editorial más marcada y lectura tranquila | Explorar episodios como galería, más cerca de Nuvio / Apple TV |

## Qué información de episodio se muestra

En las tres propuestas cada episodio enseña, cuando existe el dato:

- Código de temporada y episodio (`T02 E03`) y título.
- Miniatura 16:9 (`stillUrl`), sinopsis (`overview`) y fecha de emisión (`airDate`).
- Duración (`runtime`) y valoración (`rating`) de TMDB.
- Estado: visto, en curso con barra de porcentaje y siguiente episodio.

Estado en la API tras esta revisión:

- `metadataEpisode` ya devolvía `name`, `overview`, `stillUrl` y `airDate` desde `/items/series/{id}/seasons/{season}/metadata`.
- Se añadieron `runtime` y `rating` al parseo de TMDB (`metadata.go`) y al modelo TypeScript (`models.ts`), con prueba en `metadata_test.go`.
- El host de Angular todavía no pinta la sinopsis ni la duración por episodio; eso se implementa al elegir propuesta.

## Resolución y formato: solo si se conocen

- **No existe** ningún texto «Resolución N/D», «Resolución sin indicar» ni «Formato sin indicar» en el prototipo.
- Una versión muestra solo los atributos disponibles: p. ej. `Español · 4K · .mkv`, `Español · 1080p · .mp4` o únicamente `Inglés`.
- Al seleccionar la versión `Inglés` (sin resolución ni formato), **desaparecen** las filas «Resolución» y «Formato» de la ficha técnica; no se rellenan con placeholders.
- Este mismo criterio ya se aplicó en `apps/web/src/app/features/library/library.component.ts` para las etiquetas y resúmenes de versión de la ficha actual.

## Referencia Nuvio

No hizo falta instalar Nuvio: se contrastó su arquitectura de detalle pública (`NuvioMedia/NuvioMobile`,
`tapframe/NuvioTV`, documentación de DeepWiki). Se toman decisiones de jerarquía e interacción —arte
inmersivo, acciones claras, pestañas de temporada, tarjetas de episodio con código, duración, fecha,
sinopsis corta, progreso y siguiente episodio— sin copiar recursos, iconografía, marcas ni motivos
reconocibles. La identidad Coral editorial de WalacTV se mantiene en las tres propuestas.

## Interacciones del prototipo

- Cambiar temporada (Serie) y ver las listas de episodios de T01 y T02.
- En la propuesta 3, elegir un episodio actualiza el panel destacado y el botón principal.
- Reproducir (botón principal, episodios y «Reanudar») muestra un aviso con el episodio o versión.
- Seleccionar versión actualiza la ficha técnica; favorito alterna «Mi lista / En mi lista».
- Navegación con teclado: botones nativos, foco visible, flechas izquierda/derecha en el carril de episodios.
- `prefers-reduced-motion` desactiva animaciones y scroll suave; sin desbordamiento horizontal a 320/390/768/1440.

## Archivos

```
prototypes/walactv-detail/
├── index.html
├── README.md
└── assets/
    ├── fonts.css / fonts/   # Instrument Serif, Instrument Sans, DM Mono (OFL)
    ├── logo.png, favicon.svg
    ├── art.js               # ilustraciones SVG procedurales
    ├── data.js              # serie y película de muestra, episodios y versiones
    ├── ui.js                # iconos, fechas, duración, fichas y etiquetas de versión
    ├── render.js            # plantillas de las tres propuestas
    ├── base.css             # tokens Coral editorial, barra del prototipo y piezas compartidas
    ├── p1.css / p2.css / p3.css
    └── app.js               # estado, URL, conmutadores, avisos y teclado
```

## Siguiente paso

Elegir una propuesta (o mezclar partes) y llevarla a `apps/web/src/app/features/library/library-detail.component.*`
conservando validación/autorización en Go, rutas diferidas, estado de versiones, favoritos, seguimiento de
serie y acciones de biblioteca.
