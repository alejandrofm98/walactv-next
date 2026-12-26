# WalacTV · Reproductor · Control de volumen · 3 mockups HTML

Tres mockups HTML autónomos para sustituir el botón de volumen actual del reproductor de WalacTV por la mecánica de **Nuvio**, sin popups ni capas flotantes sobre el vídeo: el altavoz silencia y recupera el nivel anterior, el ajuste se queda en la barra y **el porcentaje solo aparece mientras mueves el volumen**, en el propio control. Se conserva la dirección visual vigente **Coral editorial** sin tocar `apps/web`, la API ni el contrato de playback.

Abre `index.html` para ver la portada comparativa o entra directamente en cada propuesta.

## Cómo se abre

```bash
cd prototypes/walactv-player-volume
python3 -m http.server 8096
```

Abre `http://127.0.0.1:8096/index.html` (también funciona abriendo los HTML directamente). No hay build, ni peticiones de red, ni credenciales, ni imágenes externas: las fuentes OFL están en `assets/fonts/`, los stills son SVG procedurales propios de `assets/art.js` y el resto de iconos reutiliza los trazos de `apps/web/public/icons.svg`.

## Regla común: nada flota sobre el vídeo

Las tres propuestas eliminan el panel desplegable y cualquier píldora, cápsula, riel o tarjeta superpuesta al vídeo. El **porcentaje** aparece únicamente al mover el volumen, dentro de la propia fila de controles, y desaparece al dejar de interactuar (≈1–1,3 s). El icono del altavoz cambia entre volumen, volumen bajo y silenciado; clic en el altavoz silencia y el siguiente clic recupera el nivel anterior. Bajar a 0 arrastrando conserva el nivel audible para recuperarlo.

## Las tres propuestas

| | **1 · Riel en barra** (`propuesta-1.html`) | **2 · Riel al mover** (`propuesta-2.html`) | **3 · Gesto vertical** (`propuesta-3.html`) |
|---|---|---|---|
| Referencia Nuvio | Escritorio: altavoz + deslizador en la barra | Escritorio: mismo control sin ocupar sitio en reposo | Móvil: gesto vertical de volumen |
| En reposo | Altavoz + riel horizontal visible (104 px; 76/62/46 px en 680/420/380) | Solo el altavoz | Solo el altavoz |
| Al mover con ratón | Arrastrar el riel, rueda o `↑`/`↓` | Arrastrar en horizontal sobre el altavoz, rueda o `↑`/`↓`; el riel se despliega en la misma fila | Arrastrar en vertical sobre el altavoz o deslizar el borde derecho del vídeo; rueda o `↑`/`↓` |
| Al mover en táctil | Riel compacto siempre visible | Arrastrar en horizontal sobre el altavoz; el riel aparece en la fila mientras mueves | Deslizar en vertical el altavoz o el borde derecho del vídeo |
| Porcentaje | En línea, a la derecha del riel | Dentro del riel desplegado, a la derecha del deslizador | Sustituye al icono dentro del propio botón |
| Silenciar | Clic en el altavoz; guarda y recupera el nivel | Clic limpio en el altavoz (sin arrastre); guarda y recupera | Clic en el altavoz; guarda y recupera |
| Cuándo encaja | Volumen siempre visible y directo en escritorio | Barra limpia y el riel solo cuando lo necesitas | Uso táctil o gestos |

### Propuesta 1 · Riel en barra

- Altavoz y **deslizador horizontal fijo dentro de la fila de controles**, como el `volume-control` de Nuvio Desktop.
- El porcentaje ocupa un hueco fijo de `4ch` a la derecha del riel; está invisible en reposo y aparece en línea (`75%`) durante ~1,1 s tras cualquier ajuste. No tapa la línea de tiempo ni sale de la barra.
- Arrastrar el deslizador (paso de 1 % al arrastrar), rueda sobre el control y `↑`/`↓` (también con el deslizador enfocado) ajustan en directo. Clic en el altavoz silencia/recupera sin mostrar porcentaje; `M` silencia y oculta cualquier porcentaje visible.
- En móvil el riel se acorta (76 px en ≤680, 62 px en ≤420, 46 px en ≤380) y el porcentaje conserva su hueco para que la fila no se mueva. En directo comparte fila con play, PiP y pantalla completa.

### Propuesta 2 · Riel al mover

- En reposo la barra queda limpia: **solo el altavoz**, sin porcentaje permanente ni panel.
- Arrastrar en horizontal sobre el altavoz (umbral de 7 px, 150 px de recorrido completo) **despliega un riel inline en la misma fila** con deslizador y porcentaje; el botón se resalta mientras está abierto. Al soltar, el riel se recoge a los ~1,25 s.
- Rueda sobre el altavoz o `↑`/`↓` ajustan ±5 % y abren el mismo riel inline durante ~1,3 s. Con el riel abierto se puede arrastrar el deslizador (1 % de precisión); su `input` queda fuera del orden de tabulación mientras está cerrado y entra cuando se abre.
- **Clic limpio en el altavoz = silenciar / recuperar**; no abre el riel. Arrastrar no dispara el silencio. En táctil se arrastra en horizontal sobre el altavoz; el riel se abre en la fila sin tapar el vídeo.
- Anchos del riel desplegado: 130 px en escritorio, 108 px en ≤680, 96 px en ≤420 y 78 px en ≤380, suficiente para que quepa en la fila de 390 y 320 px sin desbordar ni mover los botones vecinos (el hueco lo absorbe el espaciador).

### Propuesta 3 · Gesto vertical

- Sin deslizador visible: el altavoz de la barra es el único control permanente.
- **Arrastrar en vertical sobre el altavoz** (6 px de umbral, 150 px de recorrido) o **deslizar en el borde derecho del vídeo** (`clamp(120px, 34%, 320px)`, 180 px de recorrido) ajusta el volumen. El botón cambia su icono por el porcentaje (`67%`) mientras se ajusta y vuelve al altavoz ≈1 s después de soltar.
- Clic/tap limpio en el altavoz silencia y recupera; `M` silencia y oculta el porcentaje; rueda y `↑`/`↓` ajustan y muestran el porcentaje en el botón.
- En el borde derecho del vídeo queda solo una manilla discreta (4 × 46 px) como pista del gesto, sin cápsula ni texto superpuesto. El botón «Simular gesto» de la barra del prototipo anima un deslizamiento de 20 % a 75 % para revisar el gesto sin arrastrar.
- En silencio el botón muestra el altavoz tachado en tono de alerta; si se llega a 0 arrastrando, el porcentaje `0%` aparece brevemente y luego queda el icono de silencio.

## Qué se puede probar en cada mockup

La barra superior de cada propuesta permite cambiar en caliente:

- **Contenido**: `Película / serie` (VOD, escena de `Separación`) o `Directo` (canal `WALAC CINE`, badge verde menta, posición y programa). El volumen se conserva al cambiar.
- **Vista**: `Escritorio`, `Tablet`, `Móvil 390` y `320`; el lienzo cambia de tamaño real y el reproductor adapta sus controles por *container queries*.
- **Volumen**: presets `Silencio`, `30%`, `70%` y `100%`. El chip de estado de la barra del prototipo (fuera del vídeo) muestra `Volumen N%` o `Silenciado · N%` (el N es el nivel que recupera al activar).
- **Atajos comunes**: `↑`/`↓` ±5 %; `M` silencia/recupera; rueda sobre el control de volumen ±5 %; `Espacio` reproduce/pausa la simulación; la línea de tiempo y los botones ±10 s mueven el tiempo simulado.
- **URL**: el estado se guarda con `history.replaceState` en `?content=vod|live&view=desktop|tablet|mobile|small&vol=70&muted=1&...`, de modo que se puede enlazar una vista concreta.

Decisiones de estado compartidas: `vol` guarda el nivel audible recordado y `muted` el silencio; bajar a 0 equivale a silenciar conservando el nivel anterior; subir desde 0 o reactivar con `M`/clic recupera; arrastrar el deslizador por encima de 0 desactiva el silencio. Los botones tienen 44 px (42 px a 320), foco visible `#ffd5a8`, etiquetas accesibles dinámicas (`Silenciar` / `Activar sonido (70%)`) y `aria-valuetext` en los deslizadores. `prefers-reduced-motion` elimina transiciones y el arrastre simulado salta directo al resultado. El porcentaje del reproductor es `aria-hidden`: el valor accesible vive en el control (`aria-valuetext`, `aria-valuenow`/`aria-label`) y en el chip de estado del prototipo.

## Referencia Nuvio consultada

Se contrastó el comportamiento público de Nuvio en escritorio, HTPC y móvil; se toma la lógica de interacción, no recursos ni marcas:

- **NuvioMedia/NuvioDesktop** (`composeApp/src/desktopMain/resources/player-ui/`):
  - `controls.html`: `.volume-control` con `#volumeButton` (altavoz) + `#volumeSlider` (`input[type=range]` horizontal); `#volumePill` (`.gesture-pill`) con icono y porcentaje.
  - `controls.css`: `.volume-control` en la fila de acciones, `.volume-slider` de 144 px, estilo de pista y pulgar.
  - `controls.js`: `syncVolumeControl()` sincroniza icono, etiqueta accesible y valor; `volumeToastLabel()` construye el texto de la píldora; el botón alterna `Mute`/`Unmute` y el icono cambia a `#icon-volume-muted`.
  - PR `NuvioMedia/NuvioDesktop#1449`: sincronización del indicador de volumen con cambios nativos (deslizador, icono de silencio y valor accesible).
- **UmbraProjects/Nuvio-HTPC** (variante adaptativa para TV/Windows):
  - `composeApp/src/desktopMain/resources/player-ui/controls.html`: `#volumePill` con icono y etiqueta.
  - `NativePlayerController.kt`: `showVolumePillFromNative()` mueve el deslizador del HUD al nivel actual y muestra la píldora; los atajos `[` `]` la encienden.
  - `MusicVideoControls.kt`: el altavoz guarda `unmutedVolume` antes de bajar a 0 y lo recupera al volver a pulsar.
  - `controls.css`: `.player-volume-control`, `.volume-mute-button`, `.player-volume-icon` y pista de 3 px con pulgar; ancho de 98–150 px según variante.
- **NuvioMedia/NuvioMobile** (rama `cmp-rewrite`):
  - `PlayerGestureOverlay.kt`: feedback de gesto con barra vertical en el borde (brillo a la izquierda, volumen a la derecha).
  - `PlayerScreenRuntimeGestureActions.kt`: `showVolumeFeedback()`, `changeVolumeBy()`, `PlayerKeyVolumeStep = 1f / 15f`; el silencio se marca como estado de alerta.
  - `PlayerScreenRuntimeUi.kt`: `ArrowUp`/`ArrowDown` cambian el volumen con `changeVolumeBy`.
  - `GestureControls.tsx` (app anterior): la mitad derecha del vídeo es la zona de volumen vertical (`rightVerticalPanRef`).
- **Decisión tras revisión del usuario**: se descartan la píldora flotante de volumen de Nuvio Desktop/HTPC y la cápsula periférica de Nuvio Mobile. Se conserva su lógica (altavoz con memoria, ajuste directo, gesto vertical, porcentaje temporal) pero el porcentaje se pinta **en línea o dentro del propio botón**, nunca en una capa encima del vídeo.
- **Límites**: no se copian logotipos, iconos, nombres ni textos de Nuvio. Tampoco se incluye el refuerzo por encima de 100 % («Volume Boost»), porque el `<video>` de WalacTV llega a 100 % y superarlo exigiría Web Audio y cambiar el pipeline de audio. No se usan addons, torrents, Debrid ni servicios externos.

## Decisiones de diseño

- **Paleta y tipografía**: tokens de `DESIGN.md` (grafito `#101013`/`#18181e`, coral `#ff6f7d`, menta `#7fe0b8` para directo, foco `#ffd5a8`, alerta `#ffb4b4`). `Instrument Serif` para titulares y el título de VOD; `Instrument Sans` para interfaz; `DM Mono` solo para porcentajes, tiempos y posición de canal.
- **Portada editorial**: titular serif «El volumen no necesita un panel.», texto que explica el problema actual, tres tarjetas con miniaturas de la UI real (sin capas flotantes: riel + % en línea, riel inline, botón con % dentro), comparativa por filas y fichas de referencia.
- **Porcentaje integrado**: en la propuesta 1 es texto mono `#fff` en un hueco fijo de `4ch` junto al riel; en la 2 vive dentro del riel desplegado con el mismo ancho fijo; en la 3 sustituye al glifo dentro del círculo de 44 px. En silencio pasa a `#ffc1c1`. No se usa ningún elemento `position:fixed/absolute` sobre el vídeo salvo la zona invisible de gesto de la propuesta 3 (con su manilla de 4 px).
- **Iconografía**: se reutilizan los trazos de `volume`, `volume-low`, `volume-off`, `subtitles`, `layers`, `pip`, `fullscreen`, etc. de `apps/web/public/icons.svg` en un sprite local; los stills (`corredor` para VOD, `archivo rojo` para directo) son los SVG procedurales ya usados en `prototypes/walactv-player-prompts/`.
- **Móvil**: en `≤680px` el vídeo llena el marco en vertical con arte desenfocado de fondo, como el reproductor real; se ocultan PiP/velocidad/versiones en ≤420 y subtítulos en ≤380 para que el control de volumen tenga aire. Todas las filas caben exactas en 390 y 320 sin scroll horizontal interno.
- **Barra del prototipo**: los grupos de controles no se encogen (`.pc-group { flex: 0 0 auto }`, `.seg { flex-wrap: nowrap }`), el chip de estado tiene ancho fijo y la pista de ayuda se recorta con elipsis si falta sitio, de modo que la cabecera mide siempre 102 px a 1440 y no cambia de alto al alternar estados.
- **Accesibilidad**: altavoz y deslizadores son controles nativos enfocables; el silencio se anuncia con `aria-pressed` y la etiqueta indica el nivel que recupera; `prefers-reduced-motion` elimina transiciones. El gesto de la propuesta 3 es un extra táctil y nunca sustituye al icono, al teclado ni al altavoz.

## Verificación realizada

- Comprobación en Chromium 161 (headless con CDP, caché desactivada) sobre los tres mockups y la portada: clic de altavoz, silencio/recuperación del nivel anterior, rueda, `↑`/`↓`, `M`, deslizador, arrastre horizontal sobre el altavoz (umbral de 7 px, sin silenciar), despliegue/recogida del riel inline, arrastre vertical sobre el altavoz y deslizamiento en el borde derecho, botón «Simular gesto», cambio VOD/directo, vistas 390/320 y persistencia de URL.
- Comprobado que no existe ningún elemento flotante de volumen en el DOM (`.vol-hud`, `.vol-pill`, `.vol-rail`, `.edge-hud`, `.gesture-teach` ausentes) y que el porcentaje solo se muestra tras un ajuste: P1 `75%`/`30%`/`35%` en línea y oculto a los 1,1 s; P2 valor `75%`/`95%`/`40%` dentro del riel y cierre a los ~1,25 s; P3 `100%`/`95%`/`67%` dentro del botón y vuelta al icono en ~1 s. Los clics de silencio no muestran porcentaje.
- Ajuste de filas comprobado: en 390 y 320 px `scrollWidth === clientWidth` en la fila de controles con el riel abierto (P1, P2) y en VOD/directo; el riel de P2 queda dentro del marco del vídeo en 320/390; la cabecera mide 102 px en los tres mockups; sin errores de consola ni desbordamiento horizontal del documento en la portada a 1440, 900, 768, 390 y 320 px.
- No se probó audio real (la simulación es visual), ni dispositivos táctiles físicos, ni lector de pantalla; el arrastre táctil se comprobó con eventos de puntero equivalentes. No se tocó `apps/web` ni la API.

## Notas para llevarlo a `apps/web`

- **Componente actual**: `apps/web/src/app/features/player/player-volume.component.{ts,html,css}` y su montaje en `player-controls.component.html` (VOD) y `player.component.html` (`.live-video-controls`, directo). El estado ya existe en `player.component.ts`: `volume`, `muted`, `volumeOff`, `volumePercentLabel`, `volumeIconHref`, `volumeControlLabel`, `toggleMute()`, `setVolume()`, `syncVolume()`; el elemento `<video>` conserva `video.volume` mientras `video.muted` es `true`, así que la memoria de nivel es natural. Si se elimina el `<details class="volume-picker">`, hay que retirar las referencias a `details.volume-picker` de `closeControlPickers()`, `onVolumeMenuToggle()`, los cierres por clic fuera/Escape y el foco al botón.
- **Propuesta 1**: el cambio más pequeño y directo; añade un `<input type="range">` en la barra, un `<span>` de porcentaje con hueco fijo y un temporizador de auto-ocultado, y los atajos de rueda/`↑`/`↓`/`M` en el manejador de teclado del reproductor. El porcentaje no necesita `aria-live` propio si el valor ya está en `aria-valuetext`.
- **Propuesta 2**: el altavoz absorbe clic y arrastre horizontal; implementar con `pointerdown/move/up` y captura de puntero, umbral de 7 px y supresión del clic tras arrastre. El riel inline se anima con `width` en la misma fila (sin `position:absolute`); al cerrarse hay que sacar el deslizador del orden de tabulación y devolver el foco si lo tuviera. En producción conviene ocultar el riel cerrado con `inert` o `visibility` controlada y respetar `prefers-reduced-motion`.
- **Propuesta 3**: el arrastre vertical sobre el altavoz se puede implementar con `pointerdown/move/up` y captura de puntero; el gesto del borde derecho debe escuchar solo `pointerType` táctil/lápiz en producción y limitarse a la zona derecha por debajo de la barra superior y por encima de los controles (en la demo se permite ratón para revisarlo). Mantener el botón y el teclado como vías accesibles; el porcentaje dentro del botón es feedback visual y el nombre accesible sigue siendo «Silenciar»/«Activar sonido». El desplazamiento debe ser relativo al nivel inicial y no entrar en conflicto con el seek horizontal.
- **Sin cambios de API**: el volumen es 100 % cliente; no hay peticiones, preferencias de servidor ni contrato nuevo. No se ha modificado ningún archivo de `apps/web` para esta exploración.

## Archivos

```
prototypes/walactv-player-volume/
├── index.html                 # portada comparativa y miniaturas
├── propuesta-1.html           # 1 · Riel en barra
├── propuesta-2.html           # 2 · Riel al mover
├── propuesta-3.html           # 3 · Gesto vertical
├── README.md
└── assets/
    ├── fonts.css, fonts/      # Instrument Serif/Sans y DM Mono (OFL)
    ├── base.css               # tokens Coral editorial, chrome del prototipo y chip de estado
    ├── player.css             # escena VOD/directo, controles, iconos y piezas comunes de volumen
    ├── p1.css / p1.js         # riel fijo en barra + porcentaje en línea
    ├── p2.css / p2.js         # riel inline que se despliega al mover + porcentaje
    ├── p3.css / p3.js         # gesto vertical, porcentaje dentro del botón y «Simular gesto»
    ├── vol-common.js          # escena, estado de volumen, teclado, contenido, vistas y URL
    ├── art.js                 # ilustraciones SVG procedurales propias
    ├── logo.png, favicon.svg
```
