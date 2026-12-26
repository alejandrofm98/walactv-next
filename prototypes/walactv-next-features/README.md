# WalacTV · Próximas funciones · Mockups interactivos

Prototipo HTML autónomo para revisar **todo lo que se va a crear o modificar visualmente** antes de implementar las próximas funciones de WalacTV, salvo el control parental/PIN (descartado por el usuario).

No toca `apps/web` ni la API. No hay build, red, credenciales ni datos reales: las fuentes OFL están en `assets/fonts/`, las ilustraciones son SVG procedurales locales (`assets/art.js`) y los datos son ficticios (`assets/data.js`, `assets/feature-data.js`).

## Cómo abrirlo

```bash
cd prototypes/walactv-next-features
python3 -m http.server 8096
```

Abre `http://127.0.0.1:8096/index.html`. También funciona abriendo `index.html` directamente.

La barra superior permite cambiar en caliente:

- **Pantalla**: las 21 superficies nuevas o modificadas (ver tabla).
- **Vista**: Escritorio 1440, Tablet 768, Móvil 390 y Móvil 320 (responsive real por *container queries*).
- **Pantalla completa** y `Esc` para cerrar capas/diálogos.

El estado se guarda en la URL: `?screen=reproductor&view=mobile`.

## Dirección de diseño (skill `frontend-design`)

Se mantiene exactamente la dirección vigente **A · Coral editorial** de `DESIGN.md`: no se inventa una estética paralela porque el brief ya fijó paleta, tipografía y principios.

**Plan de diseño**

- **Idea**: *sala, archivo y programa de mano*. Las funciones nuevas extienden la revista de cine y televisión: Inicio es un programa que se puede editar; Biblioteca es un archivo con índice, filtros y fichas; Ajustes es una mesa de proyección con vista previa real; Avisos es un boletín con fechas; Listas son cuadernos de sala.
- **Color**: solo tokens existentes de Coral editorial: `#101013` fondo, `#19191F`/`#18181E` superficies, `#F6F1E9` texto, `#ABA49C` apoyo, `#FF6F7D` coral para acción/selección, `#7FE0B8` menta para estado correcto/directo, `#FFD5A8` foco y `#FF9A9A` destructivo. El arte de los pósters aporta el resto del color. El coral se reserva para lo accionable o seleccionado; la menta para lo confirmado/disponible.
- **Tipografía**: `Instrument Serif` para titulares de página, títulos de sección, cifras/temas y títulos de listas; `Instrument Sans` para interfaz, cuerpo y controles; `DM Mono` solo para tiempos, fechas, códigos de episodio, contadores y etiquetas técnicas. Sin mayúsculas decorativas repetidas.
- **Composición**: filetes de 1 px y grupos en lugar de tarjetas dentro de tarjetas; el espacio en blanco separa secciones; las tarjetas solo aparecen cuando son un objeto real (póster, tráiler, ajuste agrupado, diálogo). En escritorio se conserva el rail de 244 px y el contenido editorial; en móvil, cabecera compacta + barra inferior de 6 destinos.
- **Momento protagonista por pantalla**:
  - Ajustes de reproducción: **vista previa real de subtítulos** sobre un fotograma, con tamaño/color/fondo/contorno/posición aplicados en vivo.
  - Inicio: portada cinematográfica + «Seguir viendo» + filas personalizables y menú de tarjeta (`Me gusta`, `Ya la vi`, `No me interesa`).
  - ¿Qué te apetece?: **taquilla de antojos** con temas ilustrados con arte del catálogo, duración y resultados reales del catálogo de ejemplo.
  - Biblioteca: pestañas editoriales `Mi lista / Historial / Listas`, filtros en píldora y filas de historial con estética de archivo.
  - Ficha: banda de **próximo episodio** con recordatorio y `.ics`, tráiler como objeto cinematográfico y «Más como esto» al final.
  - Reproductor: controles discretos sobre el vídeo, subtítulos con el estilo elegido, píldora de salto con anillo de tiempo, tarjeta de siguiente episodio y diálogo «¿Sigues viendo?».
- **Movimiento**: solo el que responde a una acción (apertura de diálogo, cambio de estado, toast); `prefers-reduced-motion` desactiva animaciones y transiciones.
- **Accesibilidad**: controles táctiles de 44 px en acciones principales, foco visible `#FFD5A8`, `role="switch"`/`aria-checked`, `role="dialog"` con `aria-modal` y `aria-labelledby`, etiquetas accesibles en botones de icono, foco de teclado y sin dependencia exclusiva del color.
- **Copy**: español, frases cortas y verbos de acción; estados vacíos que orientan; sin promesas de disponibilidad que dependan del proveedor.

## Pantallas incluidas

| Selector | Qué revisa | Fase del plan |
|---|---|---|
| `Inicio · personalizada` | Entrada a «¿Qué te apetece?» y «Personalizar Inicio», filas personalizadas y «Porque te gustó…» | 3 |
| `Inicio · menú de tarjeta` | Menú de tarjeta abierto: `Me gusta`, `Ya la vi`, `No me interesa` | 3 |
| `Inicio · personalizar` | Reordenar, ocultar y fijar filas; contador de visibles; restablecer | 3 |
| `Inicio · ¿Qué te apetece?` | Diálogo de ánimo, duración y resultados filtrados del catálogo | 3 |
| `Mi lista · filtros` | Pestañas Biblioteca, chips por tipo/estado, búsqueda, orden y tarjetas con estado | 2 |
| `Historial` | Historial por grupos, filtros, búsqueda, progreso, continuar/volver a ver y quitar | 2 |
| `Listas · todas` | Tarjetas de colecciones con portada compuesta y crear lista | 2 |
| `Lista · detalle` | Cabecera de lista, añadir títulos, editar y quitar elementos | 2 |
| `Ficha · serie` | Próximo episodio con recordatorio y `.ics`, reacciones, tráiler, añadir a lista, «Más como esto» | 3 |
| `Ficha · película` | Tráiler, versiones, añadir a lista, reacciones, descargar (experimental) y «Más como esto» | 3 / 5 |
| `Reproductor · VOD` | Subtítulos con estilo, velocidad en controles, saltar resumen, pistas y menús | 1 |
| `Reproductor · siguiente` | Tarjeta de siguiente episodio al entrar en créditos con autoplay/cuenta atrás | 1 |
| `Reproductor · ¿Sigues viendo?` | Pausa de seguridad tras varios episodios seguidos | 1 |
| `Ajustes · Reproducción` | Idioma de audio/subtítulos, forced, solo preferidas, estilo de subtítulos y vista previa, velocidad | 1 |
| `Ajustes · Maratón` | Auto-skip de intro/resumen, autoplay siguiente, cuándo empezar, «¿Sigues viendo?» y spoilers | 1 |
| `Ajustes · Avisos` | Qué recibir, push en el dispositivo, probar aviso y no molestar | 4 |
| `Ajustes · Aplicación` | Instalar app, controles en pantalla de bloqueo y entrada a descargas | 4 / 5 |
| `Ajustes · Cuenta y fuente` | Las secciones actuales (Idioma, Navegación, Progreso, Fuente y sesión) dentro de la nueva navegación por secciones | 1 |
| `Avisos · centro` | Campana con contador, grupos Hoy/Esta semana, filtros y acciones por aviso | 4 |
| `Eventos · recordatorios` | Recordármelo por evento, contador de activos y `.ics` | 4 |
| `Descargas offline` | Almacenamiento, descargas completas, descarga en curso y aviso experimental | 5 (exploratoria) |

## Interacciones que funcionan

- **Navegación**: rail/bottom nav, campana → Avisos, tarjetas → ficha, ficha → reproductor, lista → detalle de lista, botón atrás de ficha y reproductor.
- **Inicio**: abrir menú de tarjeta (`...` o botón superpuesto), marcar `Me gusta` / `Ya la vi` / `No me interesa` (la tarjeta desaparece de la fila), personalizar filas con interruptores y flechas, restablecer, abrir «¿Qué te apetece?», cambiar ánimo/duración y abrir una ficha de resultado.
- **Biblioteca**: cambiar entre pestañas, filtrar por tipo/estado, ordenar, buscar en vivo (oculta filas), quitar de Mi lista, eliminar del historial, crear lista, editar lista, añadir/quitar títulos de una lista.
- **Ficha**: abrir tráiler y reproducir/pausar la simulación, abrir «Añadir a lista» y marcar listas, alternar corazón, `Me gusta` / `No me interesa`, activar/desactivar recordatorio de próximo episodio y `.ics`.
- **Reproductor**: play/pausa, saltar resumen, cambiar velocidad en caliente (ciclo), abrir pistas y elegir audio/subtítulos, enlazar a Estilo de subtítulos; «Ver ahora» / «Ahora no» en siguiente episodio; «Seguir viendo» / «Salir» en «¿Sigues viendo?».
- **Ajustes**: cambiar secciones reproducción/maratón/avisos/aplicación/cuenta, alternar switches, cambiar selects y estilos de subtítulos (la vista previa se actualiza al instante), activar notificaciones/probar aviso, instalar app.
- **Avisos y Eventos**: filtrar, marcar todo como leído, abrir destino de un aviso, alternar recordatorio de evento y ver el contador.
- **Descargas**: cancelar la descarga en curso y borrar descargas completadas.
- **Buscador**: botón de buscar o `Ctrl/⌘ K`, overlay reutilizado del proyecto con búsqueda en vivo; `Esc` cierra capa, diálogo o búsqueda.
- **Teclado**: `Esc`, `Ctrl/⌘ K`, foco visible en controles; los menús y diálogos se cierran pulsando fuera.

## Decisiones para la implementación

- Este prototipo **no implementa nada**: el plan está en [`docs/next-features-plan.md`](../../docs/next-features-plan.md). Ninguna fase debe empezar sin aprobar su mockup y abrir su cambio OpenSpec.
- **Autoplay**: en el mockup está activado para poder enseñar la tarjeta de siguiente episodio. En producto se propone **desactivado por defecto** para conservar la regla actual de elección explícita y proteger el lease/cierre de reproducción.
- **Ajustes**: la página pasa de rejilla de tarjetas a navegación por secciones; `Cuenta y fuente` conserva los controles actuales sin cambiar su comportamiento.
- **Subtítulos**: la primera versión usa propiedades CSS `::cue`/estilo propio equivalente sobre el texto ya extraído; no requiere descargar subtítulos externos. El estilo se guarda por cuenta.
- **«Más como esto» y próximo episodio** dependen de identidad TMDB verificada; si falta, la sección no se pinta y nunca bloquea la ficha ni la reproducción. El tráiler se muestra bajo demanda (la CSP actual solo permite imágenes de TMDB: hay que decidir entre abrir en pestaña o incrustar solo tras clic).
- **Listas**: se mantiene el corazón de Mi lista (favoritos) y se añaden listas con nombre independientes. Toda mutación exige cookie+CSRF, propiedad en Go y límites de tamaño/cantidad; no se guardan URLs ni credenciales.
- **Historial**: se apoya en progreso/estado de biblioteca existente; quitar del historial debe definirse en la spec como ocultar localmente, sin borrar historial de Trakt sin confirmación explícita.
- **Avisos**: primero centro de avisos en la app + recordatorios de eventos + `.ics`; Web Push llega después de PWA/Media Session. El service worker nunca cachea `/api/` ni medios, solo assets estáticos.
- **Descargas**: fase 5 exploratoria, solo con decisión explícita tras validar límites del proveedor, almacenamiento del navegador, expiración y protección del contenido. No es parte del primer ciclo.
- **Excluido**: control parental/PIN (descartado expresamente), addons/plugins, torrents/Debrid/Usenet/P2P, juegos, planes/facturación.

## Verificación del prototipo

- Sin errores de consola en Chromium al recorrer las 21 pantallas.
- Sin desbordamiento horizontal del documento ni de la vista en escritorio/tablet/móvil 390/320 en las 21 pantallas.
- Interacciones principales probadas por script: valoración/dismiss de tarjetas, personalizar Inicio, ánimo→ficha, filtros/búsqueda de biblioteca, crear lista, añadir títulos a lista, recordatorio de serie/evento, tráiler, pistas, velocidad, subtítulos, avisos, descargas y buscador.
- `prefers-reduced-motion` respetado por las animaciones base del prototipo.

## Archivos

```
prototypes/walactv-next-features/
├── index.html                  # armazón, sprite de iconos y carga de scripts
├── README.md
└── assets/
    ├── fonts.css, fonts/       # Instrument Serif/Sans y DM Mono (OFL)
    ├── shell.css               # marco del prototipo y resets (copia adaptada)
    ├── dir-a.css, common.css   # base reutilizada de Coral editorial
    ├── features.css            # estilos de todas las piezas y pantallas nuevas
    ├── art.js                  # ilustraciones SVG procedurales (copia local)
    ├── data.js                 # catálogo, canales y guías de ejemplo (copia local)
    ├── feature-data.js         # filas, ánimos, listas, historial, avisos, eventos, descargas
    ├── ui.js                   # utilidades de render y buscador (copia local)
    ├── app.js                  # estado, pantallas, acciones y modales del prototipo
    ├── logo.png, favicon.*     # marca local
```

## Notas para `apps/web`

- **Reutilizar tokens y clases**: los estilos nuevos se apoyan en las variables y componentes existentes (`--bg`, `--surface`, `--brand`, `--line`, `.btn`, `.filter-row`, `.poster-grid`, `.detail-*`, `.ep-row`, `.setting-*`, etc.). Al pasarlo a Angular conviene extraer componentes standalone por superficie: `playback-settings`, `library-history`, `named-lists`, `notifications-center`, `home-customize`, `mood-picker`, `trailer-dialog`, `pwa-install-card`, etc.
- **Estados reales**: cargas, errores accionables, vacíos, sincronización pendiente con Trakt, ausencia de TMDB y `source` no conectada ya existen en la app; los mockups muestran el estado feliz. Cada nuevo componente debe conservar esos estados y el foco/retorno al disparador.
- **Acciones sensibles**: las mutaciones nuevas (preferencias, listas, reacciones, recordatorios, leídos, push) deben ser cookie+CSRF, idempotentes y validadas en Go. El cliente no decide permisos ni pertenencia.
- **Rendimiento**: no recorrer el catálogo global para listas, historial ni recomendaciones; paginar, filtrar en SQL y reutilizar las cachés existentes de identidad/TMDB/guía. Las imágenes nuevas de tráiler/miniaturas deben respetar CSP y no pedir recursos externos decorativos.
- **Accesibilidad y móvil**: conservar los 44 px en controles principales, textos alternativos/etiquetas en botones de icono, foco visible `#FFD5A8`, `prefers-reduced-motion`, 320/390/768/1440 sin scroll horizontal y `safe-area` en hojas inferiores.
