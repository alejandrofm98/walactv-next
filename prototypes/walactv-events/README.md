# WalacTV · Eventos · Mockups de selección de calidad y señal

> **Dirección elegida:** Propuesta 2 · Sintonizador. Implementada en `apps/web` junto con el desplazamiento automático al evento próximo o recién empezado.

Tres mockups HTML autónomos para revisar la pantalla de **Eventos** y, sobre todo, cómo se eligen **varias calidades del mismo canal o varias apariciones/señales del mismo canal** antes de reproducir. Comparten la identidad **Coral editorial** vigente de WalacTV (grafito cálido, coral para la acción, menta para directo, Instrument Serif / Instrument Sans / DM Mono) y no tocan `apps/web`.

Abre `index.html` para comparar las tres direcciones o entra directamente en cada propuesta.

## Cómo abrirlo

```bash
cd prototypes/walactv-events
python3 -m http.server 8095
```

Abre `http://127.0.0.1:8095/index.html` (también funciona abriendo los HTML directamente). No hay build, red, credenciales ni recursos externos: las fuentes OFL están en `assets/fonts/`, el logotipo en `assets/logo.png` y los iconos son SVG en línea. Los datos son ficticios (`assets/data.js`).

## Las tres propuestas

| | **1 · Cartelera editorial** (`propuesta-1.html`) | **2 · Sintonizador** (`propuesta-2.html`) | **3 · Taquilla** (`propuesta-3.html`) |
|---|---|---|---|
| Idea | Programa deportivo impreso: filas con hairlines, hora y equipos en serif, índice lateral de deportes | Mesa de control: lista de eventos a la izquierda y receptor de sintonía fijo a la derecha | Entradas de evento con talón de hora y selector de señal en hoja |
| Dónde se elige la señal | **Siempre visible**: bajo cada canal hay botones de calidad/nota (`4K Principal`, `FHD Español`, `FHD Opción 2`…) y la señal activa se resume debajo | Primero eliges canal en el sintonizador; debajo ves la matriz de señales con su calidad y una **escala SD → HD → FHD → 4K** | Cada canal abre una **hoja de señales** con radio-botones, calidad, nombre y nota; la fila resume la señal activa |
| Canales repetidos | Se numeran como `FHD²` / «Opción 2» y conservan su propia señal seleccionable | Aparecen como filas separadas en la matriz («Opción 2»), todas con la misma jerarquía | Aparecen en la hoja como «Opción 2» y actualizan la señal activa del talón |
| Días y filtros | Tira de días con número serif y subrayado coral; deportes en índice lateral; interruptor «Solo con señal» | Tira de días numerada; deportes compactos; búsqueda y casilla «Solo disponibles» | Tres fechas en caja; deportes con contador; búsqueda; botón «Solo disponibles» |
| Móvil | El índice pasa a fila horizontal; canales a ancho completo; filas apiladas | El sintonizador se convierte en **hoja inferior** con fondo atenuado | Entradas a una columna; la hoja de señales sube desde abajo |
| Cuándo encaja | Si quieres ver todas las opciones de un vistazo y comparar rápido | Si quieres una experiencia guiada canal → calidad → reproducir | Si el uso principal es móvil/táctil y prefieres no llenar la tarjeta de botones |

Los mockups incluyen interacciones reales de filtro: cambiar de día, filtrar por deporte, buscar por equipo/competición/canal, activar «Solo disponibles», seleccionar calidad/señal y pulsar **Ver** (muestra un aviso de reproducción simulada, sin abrir ningún stream).

## Decisiones de diseño (skill `frontend-design`)

- **Tema y paleta**: se conserva la dirección elegida por el usuario (`DESIGN.md`): `#101013` grafito cálido, `#18181E` superficie, `#F6F1E9` texto, `#FF6F7D` coral para acción/selección y `#7FE0B8` menta para señal/directo. No se introducen colores ajenos a la marca.
- **Tipografía**: Instrument Serif para titulares, horas y equipos; Instrument Sans para interfaz y controles; DM Mono solo para tiempos, contadores y etiquetas de calidad. La jerarquía se construye por tamaño, peso y familia, no por mayúsculas decorativas repetidas.
- **Tres composiciones, no tres temas**: cambia la estructura (filas editoriales / panel sintonizador / entradas en cuadrícula) y el mecanismo de selección (rail siempre visible / matriz con escala / hoja de selección) para que la comparación sea útil de verdad.
- **La selección de señal es el elemento protagonista**: los controles de calidad usan coral solo cuando están seleccionados; los estados no disponibles son discretos (borde discontinuo y opacidad reducida) y nunca ocultan el evento. Los canales repetidos se etiquetan como «Opción 2» en lugar de fusionarse.
- **Sin recursos ni datos reales**: todos los nombres de canales, calidades, señales y eventos son ficticios; no se incluyen capturas de proveedores ni peticiones de red.
- **Accesibilidad**: controles de 40–48 px, `:focus-visible` con foco cálido `#FFD5A8`, roles `tablist`/`radiogroup`/`dialog` con `aria-*`, y `prefers-reduced-motion` desactiva animaciones y transiciones. Los textos de calidad/nota no dependen solo del color.

## Archivos

```
prototypes/walactv-events/
├── index.html              # portada comparativa
├── propuesta-1.html        # Cartelera editorial
├── propuesta-2.html        # Sintonizador
├── propuesta-3.html        # Taquilla
├── README.md
└── assets/
    ├── base.css            # tokens Coral editorial, barra del prototipo, piezas comunes
    ├── p1.css / p2.css / p3.css
    ├── data.js             # días, eventos, canales, calidades y señales de ejemplo
    ├── events.js           # filtros, etiquetas de variante, logos, toast y utilidades
    ├── fonts/              # Instrument Serif/Sans y DM Mono (OFL)
    ├── logo.png, favicon.svg
```

## Notas para llevarlo a `apps/web`

- El contrato de la API ya devuelve `provider` (mejor variante) y se ampliará con `variants: Item[]` por canal de evento, ordenadas de mejor a peor coincidencia/calidad. Los mockups asumen ese listado y muestran las apariciones repetidas con identificadores distintos.
- La implementación real debe conservar las URLs opacas de `ContentRoutes`, el guard de salida del reproductor y la validación de fuente/sesión en Go; los mockups solo simulan la apertura con un toast.
- Para la propuesta elegida, el siguiente paso es aplicar su composición y su patrón de selección en `library-events.component.*` sin cambiar el resto de la aplicación.
