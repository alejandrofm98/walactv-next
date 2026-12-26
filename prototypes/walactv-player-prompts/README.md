# WalacTV · Reproductor · Avisos de episodio y siguiente episodio · 3 mockups HTML

Prototipo HTML autónomo para elegir cómo se comportan y se ven los avisos de **resumen / intro** y la tarjeta de **siguiente episodio** dentro del reproductor VOD de series. Se apoya en la dirección visual vigente **Coral editorial** (grafito cálido, coral para la acción, menta para créditos y directo, Instrument Serif / Instrument Sans / DM Mono) sin tocar `apps/web` ni la API.

Abre `index.html` para ver la portada comparativa o entra directamente en cada propuesta.

## Cómo abrirlo

```bash
cd prototypes/walactv-player-prompts
python3 -m http.server 8094
```

Abre `http://127.0.0.1:8094/index.html` (también funciona abriendo los HTML directamente). No hay build, ni peticiones de red, ni credenciales, ni imágenes externas: las fuentes OFL están en `assets/fonts/` y los stills son SVG procedurales propios de `assets/art.js`.

## Las tres propuestas

| | **1 · Píldora de sala** (`propuesta-1.html`) | **2 · Ficha editorial** (`propuesta-2.html`) | **3 · Riel de sala** (`propuesta-3.html`) |
|---|---|---|---|
| Idea | La lectura más familiar de Netflix y Nuvio | El siguiente episodio como ficha de revista | Pensada para pantalla grande, mando y foco visible |
| Aviso de salto | Píldora de cristal abajo a la derecha con **anillo de tiempo** y segundos | **Ticket** abajo a la izquierda con tramo (`Intro · 01:04`) y línea inferior que se agota | Píldora **centrada** sobre la isla de controles con barra de tiempo |
| Siguiente episodio | Tarjeta horizontal compacta: miniatura 16:9 a la izquierda, título, capítulo y línea de cuenta atrás | Ficha grande: still arriba, título serif, sinopsis, línea coral y botón coral | **Riel lateral** con still, sinopsis, **anillo de cuenta atrás** y acciones |
| Controles | Barra inferior clásica con degradado | Barra inferior con botón de reproducción coral | **Isla flotante** centrada con radio 22 px |
| Móvil 390 / 320 | La tarjeta se convierte en hoja inferior compacta; el aviso queda sobre los controles | Tarjeta inferior con still recortado y sin sinopsis para no tapar los controles | El riel pasa a hoja inferior y conserva el anillo |
| Cuándo encaja | Si buscas algo inmediato y discreto, muy cercano a lo que ya conoces | Si quieres que el siguiente episodio se lea como parte de la identidad editorial | Si el reproductor se usa mucho en televisor y te importa la jerarquía del episodio |

Las tres comparten el mismo comportamiento y los mismos datos de ejemplo (`Separación`, T02 E02 → T02 E03 → T02 E04 → T02 E05).

## Qué se puede probar en cada mockup

La barra superior de cada propuesta permite cambiar en caliente:

- **Escena**: `Resumen`, `Intro`, `Créditos` o `Fin de serie`. La demo arranca **pausada en Créditos** para inspeccionar la tarjeta; pulsa ▶ en el reproductor, `Espacio` o cambia de escena para reproducir la simulación.
- **Aviso**: duración visible del aviso de salto `3 s / 5 s / 7 s / 10 s` (por defecto **7 s**).
- **Siguiente**: duración de la cuenta atrás `5 s / 8 s / 12 s` (por defecto **8 s**; Netflix usa ~5 s y Nuvio lo hace configurable).
- **Imagen**: `Con imagen` o `Sin imagen`. También se ve el respaldo real al pasar del capítulo 3 al 4, que no trae still.
- **Vista**: escritorio, tablet 768, móvil 390 y móvil 320, con adaptación real por *container queries*.
- El estado se guarda en la URL: `?scene=intro&prompt=5&next=10&image=0&view=mobile`.

Comportamiento implementado en el mockup:

- **Aviso de resumen / intro**: aparece al entrar en el tramo, muestra cuánto dura y se agota solo. Se pausa al pasar el ratón o al enfocarlo con teclado, y se reactiva si se vuelve a entrar en el tramo (rebobinando o buscando en la línea de tiempo). `Saltar intro` avanza al final del segmento sin cambiar de reproducción.
- **Créditos y siguiente episodio**: al entrar en el tramo de créditos aparece la tarjeta con el still si el episodio siguiente lo tiene; si no, se muestra un **respaldo editorial** con `Temporada 2` y `E03` (nunca un hueco roto). Incluye título, código de capítulo (`T02 E03`), temporada y episodio, duración y valoración cuando existen.
- **Cuenta atrás**: se pausa al pasar el ratón o enfocar la tarjeta («En pausa»); al agotarse reproduce el siguiente episodio. `Ver ahora` / `Ver siguiente episodio` salta los créditos al instante; `Ahora no` descarta la oferta; `Volver a la serie` simula la salida.
- **Línea de tiempo**: marcas diferenciadas para resumen (arena), intro (coral) y créditos (menta). La marca de créditos solo aparece si el episodio tiene `outro`.
- **Controles**: se ocultan a los 3 s de inactividad mientras se reproduce y reaparecen al mover el ratón, tocar o enfocar; al pausar permanecen visibles. La barra de tiempo se puede arrastrar. `Espacio` reproduce/pausa, `←`/`→` mueven ±10 s y `F` alterna pantalla completa.
- **Fin de serie**: sin sucesor, al final aparece una tarjeta de cierre con «Volver a la serie» y «Reproducir de nuevo». No hay oferta temprana durante créditos del último episodio.

## Decisiones de diseño

- **Paleta y tipografía**: se reutilizan los tokens de `DESIGN.md` (`#101013`, `#18181e`, `#f6f1e9`, `#ff6f7d`, `#7fe0b8`, foco `#ffd5a8`). Instrument Serif queda para títulos de episodio y titulares; Instrument Sans para interfaz; DM Mono solo para tiempos, códigos y cuentas atrás. El color de acción es siempre coral; menta identifica créditos/señal.
- **Contenido real de ejemplo**: `Separación` T02 E02 «Adiós, Mrs. Selvig» → T02 E03 «¿Quién está viva?» → T02 E04 «Te extraño» (sin still) → T02 E05 «Niña de la granja». Los stills son ilustraciones SVG originales (pasillo frío, noche nevada, archivo rojo), no fotogramas ni recursos de terceros.
- **Tiempo como información, no decoración**: el anillo, la línea y la barra de la cuenta atrás son el único movimiento persistente; el resto de transiciones son cortas (`prefers-reduced-motion` las desactiva). El aviso se puede ignorar sin bloquear el vídeo.
- **Respaldo sin imagen**: se diseña como una pieza más de la identidad (gradiente ciruela/coral, código de episodio en serif y temporada en mono), no como un icono de imagen rota.
- **Accesibilidad**: botones de 44 px, foco visible, etiquetas accesibles en los avisos, resumen `aria-describedby` de las marcas de la línea de tiempo y pausa de cuentas atrás al enfocar con teclado. La etiqueta de la tarjeta anuncia el episodio y si no hay imagen.

## Archivos

```
prototypes/walactv-player-prompts/
├── index.html              # portada comparativa y explicación de tiempos
├── propuesta-1.html        # Píldora de sala
├── propuesta-2.html        # Ficha editorial
├── propuesta-3.html        # Riel de sala
├── README.md
└── assets/
    ├── fonts.css, fonts/   # Instrument Serif/Sans y DM Mono (OFL)
    ├── base.css            # tokens Coral editorial, barra del prototipo y marcos de vista
    ├── player.css          # estructura del reproductor y piezas comunes
    ├── p1.css / p2.css / p3.css
    ├── data.js             # serie, episodios, segmentos y valores por defecto
    ├── art.js              # stills SVG procedurales (corredor, noche nevada, archivo)
    ├── player.js           # simulación de tiempos, escenas, teclado y estado
    ├── logo.png, favicon.svg
```

## Notas para llevarlo a `apps/web`

- Los datos ya existen en la API: segmentos por episodio (`GET /sources/{id}/series/{seriesId}/episodes/{episodeId}/segments`) y continuación (`GET /sources/{id}/series/{seriesId}/continuation`). Para el **still** del siguiente episodio, el reproductor tendría que cruzar la continuación con la metadata de episodios ya disponible en la ficha (`MetadataEpisode.stillUrl`) o ampliar el contrato de continuación; el mockup asume que ese dato se resuelve antes de pintar la tarjeta.
- La spec vigente de `add-introdb-episode-segments` pide expresamente **sin autoplay ni cuenta atrás** y ofrece el siguiente episodio al entrar en créditos. Si se elige esta dirección con auto-avance, hay que actualizar la spec y `docs/api-contract.md` (y decidir si se guarda una preferencia de duración o si son valores fijos).
- El cambio real vive en `player.component.*`, `player-next-episode.component.*`, `player-controls.component.*` y el modelo/servicio de segmentos; no se ha modificado nada de `apps/web` en esta exploración.
