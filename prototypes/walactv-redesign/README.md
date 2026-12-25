# WalacTV · Rediseño visual (mockups exploratorios)

Prototipo HTML autónomo para elegir **dirección visual** y **paleta** antes de tocar `apps/web`.
No modifica Angular ni el API: todo vive en `prototypes/walactv-redesign/`, usa datos de ejemplo y arte SVG procedural propio (sin imágenes externas ni credenciales reales).

## Cómo abrirlo

```bash
cd prototypes/walactv-redesign
python3 -m http.server 8090
```

Abre `http://127.0.0.1:8090/index.html`.

La barra superior del prototipo permite cambiar en caliente:

- **Dirección**: A · Coral editorial / B · Señal cobalto / C · Cineclub.
- **Paleta**: dos paletas por dirección (ver tabla).
- **Pantalla**: las 14 vistas del mockup.
- **Vista**: escritorio, tablet 768, móvil 390 y móvil 320 (responsive real por *container queries*).
- **Pantalla completa**: oculta la barra del prototipo.

El estado queda en la URL: `?dir=a&pal=menta&screen=home&view=mobile`. Ejemplos:

- `?dir=a&pal=coral&screen=home&view=desktop`
- `?dir=b&pal=turquesa&screen=guide&view=tablet`
- `?dir=c&pal=cereza&screen=detail-series&view=mobile`

## Las tres direcciones

| | **A · Coral editorial** | **B · Señal cobalto** | **C · Cineclub Terciopelo** |
|---|---|---|---|
| Idea | Revista de cine y televisión, grafito cálido y coral | Sala de control de emisión, retícula y metadatos | Cine de barrio de noche, ciruela, lila y menta |
| Tipografía | Instrument Serif + Instrument Sans | Archivo + DM Mono | Fraunces + Manrope |
| Navegación | Riel lateral editorial con filetes | Masthead superior horizontal; barra inferior en móvil | Dock lateral flotante con píldoras; dock flotante inferior en móvil |
| Inicio | Hero cinematográfico + estanterías con filetes | Tablero «Ahora en directo» + «A continuación» + continuación | Bento: largometraje destacado + columna de seguir viendo/directo + series |
| Ficha | Hero a la izquierda, episodios/versiones en dos columnas | Panel técnico con pestañas de temporada y versiones | Ficha centrada tipo cartel de cineclub |
| Paletas | **Coral** (principal) · **Menta** | **Mantequilla** (principal) · **Turquesa** | **Lila** (principal) · **Cereza** |
| Principio de color | Coral = acción; menta = lo que ocurre ahora | Cobalto = navegar; mantequilla = señal y acción principal | Lila = acción; menta = lo que ocurre ahora |
| Evita | Píldoras por todas partes, brillos y mayúsculas decorativas | Tarjetas SaaS, serif decorativa, métricas sin contexto | Cajas duras, densidad de tabla y grises de servidor |

### Paletas (roles y hex)

| Dirección · paleta | Fondo | Superficie / panel | Texto | Marca / acción | Señal / en vivo | Línea |
|---|---|---|---|---|---|---|
| A · **Coral** | `#101013` | `#18181E` | `#F6F1E9` | `#FF6F7D` | `#7FE0B8` | `rgba(246,241,233,.11)` |
| A · **Menta** | `#0E1211` | `#161C1A` | `#F1F4EC` | `#86E3BF` | `#FF8E99` | `rgba(241,244,236,.11)` |
| B · **Mantequilla** | `#070B15` | `#0D1628` | `#EEF3FC` | Cobalto `#4D7CFA` (nav) · Mantequilla `#F6C453` (acción) | `#FF8B7B` | `rgba(146,169,214,.18)` |
| B · **Turquesa** | `#060D14` | `#0B1820` | `#EDF6F7` | Cielo `#4DB8E8` (nav) · Turquesa `#5ADAD0` (acción) | `#FFB36B` | `rgba(143,189,196,.18)` |
| C · **Lila** | `#130D19` | `#1D1427` | `#F8F1E7` | Lila `#C9A6FF` | Menta `#8FE3C0` | `rgba(248,241,231,.11)` |
| C · **Cereza** | `#160D15` | `#231320` | `#FAF1E8` | Cereza `#FF9FB2` | Salvia `#A8D8BE` | `rgba(250,241,232,.11)` |

Los textos sobre fondos y botones cumplen contraste AA en los pares principales (marca sobre fondo/superficie, texto principal, texto atenuado y tinta sobre botón).

## Pantallas incluidas

Inicio · En directo · Guía TV · Películas · Series · Ficha de serie · Ficha de película · Mi lista · Ajustes · Iniciar sesión · Conectar fuente · Reproductor VOD · Reproductor directo · Sistema visual.

La pantalla **Sistema visual** de cada dirección muestra su paleta activa con hex y tokens, muestras tipográficas, principios, componentes (botones, filtros, campos, progreso, logos de canal) y métricas de forma/movimiento.

## Decisiones de producto reflejadas

- **Inicio** más limpio: un destacado, seguir viendo y dos estanterías; sin carruseles infinitos ni ruido de tarjetas.
- **En directo** pierde el exceso de filtros: pestañas `Todos / Favoritos / Recientes`, búsqueda y conmutador `Cuadrícula / Guía TV`. La guía es una vista de primera clase.
- **Ajustes** pasa de tres tarjetas a cuatro secciones claras: Idioma, Navegación, Progreso (Trakt o solo WalacTV) y Fuente y sesión (reconectar, eliminar fuente y cerrar sesión).
- **Ficha**: versión de serie con episodios y progreso; versión de película con varias versiones (idioma, calidad, audio/subtítulos).
- **Reproductores**: VOD con siguiente episodio, barra de progreso, pista de audio/subtítulos y calidad; directo con «Emitiendo ahora», «A continuación» y cambio rápido de canal.
- **Conectar fuente**: mensaje explícito de que la fuente se guarda cifrada en el servidor y las credenciales solo se descifran en memoria, nunca se muestran en la interfaz.

## Interacciones que funcionan en el mockup

- Navegación entre pantallas, ficha de título, reproductores y vuelta atrás.
- Buscador (botón, `Ctrl/Cmd + K`, `Esc`): filtra canales, películas y series por nombre, género o programa actual; incluye estado vacío y sugerencias.
- Catálogo: filtros por género, cambio de orden (Popularidad → A → Z → Recientes) y recuento.
- Directo: pestañas de filtro, vista Cuadrícula/Guía, cambio de canal en el reproductor directo y botón de guía.
- Ajustes: vista de canales, origen del progreso (Trakt/WalacTV), avisos de guardado.
- Ficha: pestañas de temporada, selección de versión, botón de Mi lista (corazón).
- Acceso y fuente: mostrar/ocultar contraseña, tipo de fuente, envío simulado con aviso; los campos son de ejemplo (`alex` / `demodemo`, datos ficticios).
- Reproductor: play/pausa sincronizado entre botón central y controles.
- Cambio de dirección, paleta, pantalla y tamaño de vista desde la barra del prototipo.

## Accesibilidad y calidad

- Objetivos táctiles de 44 px en navegación, botones, pestañas, filtros, campos y controles del reproductor.
- Foco visible con `outline` propio (`--focus`) y anillo específico en campos de texto.
- `prefers-reduced-motion` desactiva animaciones y transiciones.
- Responsive real con `@container app` para 1440, 768, 390 y 320 px; los nombres largos se truncan con elipsis y la guía TV tiene desplazamiento horizontal.
- Sin dependencias externas en tiempo de ejecución: fuentes locales OFL en `assets/fonts/`, iconos SVG en línea e ilustraciones SVG procedurales.

## Archivos

```
prototypes/walactv-redesign/
├── index.html              # armazón del prototipo + sprite SVG inline
├── README.md
└── assets/
    ├── fonts.css, fonts/   # Instrument Serif/Sans, Archivo, Fraunces, Manrope, DM Mono
    ├── shell.css           # barra de control, marco y reset de la app
    ├── common.css          # piezas compartidas (buscador, logos, reproductores, sistema visual)
    ├── dir-a.css           # tokens y estilos de la dirección A + responsive
    ├── dir-b.css           # tokens y estilos de la dirección B + responsive
    ├── dir-c.css           # tokens y estilos de la dirección C + responsive
    ├── data.js             # datos de muestra (canales, EPG, películas, series, favoritos)
    ├── art.js              # ilustraciones SVG procedurales de pósters y escenas
    ├── ui.js               # helpers y parciales compartidos
    ├── screens-core.js     # Inicio A/B/C, catálogo, ficha, Mi lista
    ├── screens-live.js     # En directo, Guía TV, reproductor VOD y directo
    ├── screens-misc.js     # Ajustes, acceso, conectar fuente, sistema visual
    └── app.js              # estado, navegación, barra del prototipo y eventos
```

## Siguiente paso

Este prototipo es solo para decidir. Cuando elijas **dirección + paleta** (y cualquier ajuste de composición), se implementará en `apps/web` respetando la validación y autorización en Go, la carga diferida de rutas y el resto de reglas del proyecto. No hay cambios en `apps/web` todavía.
