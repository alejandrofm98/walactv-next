# Auditoría de WalacTV Next · 9 de noviembre de 2026

Se reprodujo una parada real de LA 1 HD dentro del intervalo de 5–10 minutos descrito por el usuario. También se confirmaron fallos de búsqueda/navegación y un desfase entre web y API locales. **13 hallazgos: 7 P1 y 6 P2; ninguno clasificado P0.** No todos los fallos comparten causa.

La resolución local del 2026-11-10, con resultados de reproducción y límites de producción, está en [resolucion-2026-11-10.md](resolucion-2026-11-10.md). Este informe conserva el estado y la evidencia capturados antes de las correcciones.

## Resultado principal

1. **Directo:** LA 1 falla de forma persistente tras un 502 de medios, con heartbeats 204. ANTENA 3 HD falla en dos aperturas alrededor de los 26 s con error de decodificación. Hay además una fragilidad separada ante pérdida prolongada de heartbeats.
2. **Cinemeta:** al escribir, el buscador deja discovery y pasa al catálogo local sin comunicarlo. Si discovery no está disponible, Películas queda sin mostrar la biblioteca local. Las versiones y títulos sin identificar fragmentan resultados.
3. **Filtros:** Idioma y Categoría quedan inaccesibles en escritorio/tablet porque details está cerrado y su summary oculto.
4. **Instalación local:** endpoints nuevos responden 404; API creada el 2/11, web el 3/11, BD con 15 migraciones frente a 17 en el código. El error de Trakt es otra incidencia y bloquea la lectura de progreso.

## Alcance y límites

- Se auditó la web real local `http://127.0.0.1:8081`, con su catálogo existente, y el código actual de `/home/alejandro/Proyectos/walactv-next` (HEAD `f158d3a`, árbol con cambios previos no publicados). El workspace inicial Android no es el frontend web.
- Producción: se comprobó la pantalla pública de WalacTV y `/api/v1/health` con HTTP 200. **No había sesión autenticada de producción; no se probaron allí canales ni catálogo privado.** El usuario confirma que observa cortes tanto allí como en local. No se atribuyen a producción los 404 locales sin comprobarlos.
- Navegador: Chromium 156 headless en Linux. Vistas de 320, 390, 768 y 1440 px. No se probaron Safari/iOS, un móvil físico, un mando TV ni zoom real 200%. No es una certificación de accesibilidad, seguridad o carga.
- Recorrido: Inicio, directo/búsqueda, películas, series, versiones/fichas/episodios, Mi lista, Cuenta, Ace Stream y acceso. Las pruebas reales de canales fueron secuenciales y se salió del reproductor antes de abrir otro. No se editaron favoritos, credenciales, cuentas, Trakt ni fuente IPTV.
- Consultas PostgreSQL solo en la base **local**, de lectura y para conteos/migraciones. No se consultó ni cambió la base de Dokploy.
- Cambios entregados: únicamente informe, evidencias saneadas y maqueta de propuesta; sin implementar correcciones, migrar, reiniciar servicios, hacer commit/push ni desplegar.

## Propuesta visual

[Maqueta navegable](propuesta.html) con datos ficticios: Biblioteca, Explorar, Directo, búsqueda tolerante a acentos, género, ficha de versiones y simulación de pérdida/recuperación. No abre medios ni escribe en cuentas. Las opciones complementarias de idioma/año/orden y grupos ilustran la estructura; no equivalen a una integración real.

![Propuesta de biblioteca](screenshots/proposal-library.png)

## Hallazgos priorizados

### ISSUE-009 · P1 · El directo se para a los 6–7 minutos y no se recupera

**Reproducido sin fallos inducidos en LA 1 HD [ES].** La petición de medios responde 502 aproximadamente seis minutos después de abrir el canal. Después el vídeo entra en espera, su currentTime retrocede de 399,93 a 339,14 s y vuelve a reproducir brevemente. Al alcanzar de nuevo el final del buffer, queda esperando y aparece error HLS. Los heartbeats siguen devolviendo **204**, por lo que este caso no corresponde a la caducidad de sesión.

| Desde abrir el canal | Observación |
|---|---|
| 00:00 | Apertura del canal, 22:46:10 hora de Madrid |
| 06:00 | HTTP 502 en una petición del proxy de medios |
| 06:12 | Primer evento waiting |
| 06:13 | Retroceso de unos 60,8 s del reloj de vídeo y playing |
| 07:14 | Nueva espera; el reloj queda en 399,93 s y readyState=2 |
| 07:24 | UI «No se pudo reproducir el flujo HLS» |
| 08:39 | Sigue bloqueado; se termina la observación al haber reproducido el fallo |

La prueba estaba prevista para 15 minutos y se interrumpió tras confirmar el bloqueo persistente. No se presenta como 15 minutos de reproducción correcta. Se tomaron 100 muestras durante 495 s, además de eventos de vídeo y estados HTTP. El diagnóstico seguro consultado después devolvió cause=none; no se pudo conservar la causa original del 502. Dos consultas manuales posteriores a referencias antiguas produjeron 404; están identificadas como sondas del auditor y excluidas del análisis causal.

Evidencia: [telemetría saneada](live-soak.json), [captura del bloqueo](screenshots/live-natural-failure-final.png). No se registraron URLs, cookies ni cuerpos de medios.

**Código actual:** player.component.ts:1195–1203 termina el intento ante HLS fatal. waiting solo activa carga; no existe un watchdog propio de avance ni recuperación de directo validada. HLS.js ya tiene reintentos internos para errores no fatales, como ilustra la recuperación breve observada. La API conserva un diagnóstico que una petición posterior puede restablecer; se necesita historial acotado del último fallo.

**Recomendación:** conservar último fallo de transporte con hora y código saneados; medir secuencia/avance del manifiesto y del buffer; distinguir manifiesto estancado, fallo de segmento, sesión y decodificador. Recuperación limitada con recarga al borde de directo y, cuando proceda, reapertura validada de playback. Confirmar cierre antes de crear otro stream y respetar los límites de cuenta. No basta con aumentar el timeout o el buffer sin identificar el fallo original.

**Prueba separada de resiliencia:** bloquear solo heartbeats durante 40 s tras unos siete minutos estables provoca caducidad y ausencia de recuperación automática al restablecerlos. Al reintentar manualmente, la reproducción vuelve a avanzar. Es un caso inducido distinto del fallo natural anterior. Evidencia: [interrupción controlada](heartbeat-interruption.json), [sesión caducada](screenshots/live-expired-after-heartbeat-gap.png). El código actual renueva cada 10 s y caduca a los 30 s; falta timeout de aplicación para el único heartbeat en vuelo y recuperación al volver de suspensión/red, sin ignorar revocación o logout.

### ISSUE-012 · P1 · ANTENA 3 HD se detiene espontáneamente a los 26,84 segundos
Segundo canal real probado, tras cerrar LA 1 mediante la UI. ANTENA 3 HD [ES] inicia, avanza y se detiene sin inyección de fallos: video.error.code=3 (MEDIA_ERR_DECODE), currentTime=26,842, readyState=1, paused=true. La UI indica «El navegador no pudo decodificar el flujo recibido. No se ha identificado un códec concreto». Captura antena3-natural-error.png. La segunda apertura volvió a fallar a los 26,295 s con el mismo código. Vídeo: [reproducción del fallo](videos/antena3-natural-error-repro.webm).

El código 3 prueba que el navegador notificó un error de decodificación; no demuestra por sí solo HEVC/AC3 ni identifica el códec. No se debe atribuir este fallo a los heartbeats. Investigar segmentos y discontinuidades de ese canal, diagnóstico saneado de transporte, navegador/códecs y comparación con otra variante, sin mostrar la URL privada ni abrir múltiples streams de la cuenta.

### ISSUE-001 · P1 · Filtros inaccesibles en escritorio
En Películas a 1440×900, `details.catalog-filters` está cerrado. CSS oculta su summary en escritorio y aplica display:contents. Los selects Idioma y Categoría dan checkVisibility=false y no aparecen en el árbol accesible. Captura: screenshots/filters-desktop.png. Código: styles.css:614-616 y library.component.ts:441. Impide seleccionar idioma/categoría, especialmente grave en un catálogo internacional de 302.369 entradas. Propuesta: toolbar visible en escritorio y disclosure real en móvil, con estado abierto coherente al cambiar breakpoint.

### ISSUE-002 · P1 · Buscar cambia de catálogo sin hacerlo explícito
Películas sin consulta usa descubrimiento Cinemeta; al escribir «El padrino», cambia a búsqueda local de títulos/metadatos. Resultado observado: 7 títulos, varias versiones de Parte II/III por separado. «Godfather» ofrece otro conjunto multilingüe. Código loadItems, línea 2067. No es prueba de caída de Cinemeta: la UI deja de consultarlo al escribir en el buscador principal. Vídeo: videos/catalog-search.webm. Capturas: search-before.png y search-padrino-real.png. Propuesta: un buscador de biblioteca consistente y un modo Explorar claramente nombrado; no hacer depender la existencia de un título de la selección popular de un servicio externo.

### ISSUE-011 · P1 · Cinemeta caído deja la pantalla principal sin biblioteca
Prueba inducida aislada: se bloqueó en el navegador únicamente el endpoint de discovery y se abrió Películas. Resultado: «Resultados no disponibles» y «Cinemeta no está disponible temporalmente. El catálogo IPTV sigue disponible», con «Reintentar» y «Volver a Inicio»; no muestra los títulos guardados ni una acción explícita «Ver toda mi biblioteca». «Otros contenidos del proveedor» conduce a pendientes de identificar, no equivale a toda la biblioteca. Captura cinemeta-blocked.png. Se retiró el bloqueo. La búsqueda local es otra vía de acceso, pero no está explicada como recuperación. Propuesta: fallback a biblioteca local conservando filtros y aviso de que recomendaciones no pudieron cargarse.

### ISSUE-005 · P1 · Web y API locales de distintas versiones
La web solicita GET /api/v1/series-follows, /api/v1/library/items/{key}/state y /api/v1/admin/users; los tres responden 404. La ficha dice «No se pudo leer el estado de visionado» y Cuenta «No se pudieron cargar las cuentas». Capturas: movie-detail.png, account.png. Contenedor API creado el 2/11, web el 3/11; BD local: 15 migraciones, código actual: 17. Diagnóstico de incompatibilidad local confirmado, no atribuir esos fallos a producción sin comprobarla. Propuesta: preparar y validar una versión coherente web/API/migraciones; endpoint de versión y comprobación de compatibilidad al arrancar. No se ha reconstruido/reiniciado la API ni migrado la base durante la auditoría.

### ISSUE-006 · P1 · El progreso remoto falla y contamina flujos principales
GET /api/v1/progress responde 502 en Inicio, catálogo y Cuenta. Inicio muestra advertencia de Trakt. No se ha inspeccionado ni modificado el token ni la cuenta remota. Separar disponibilidad de Trakt de lectura de progreso local, mantener la reproducción utilizable y ofrecer estado/reintento centralizado. Es distinta de los 404 por desfase local; falta confirmar la respuesta remota de Trakt y el despliegue actualizado.

### ISSUE-003 · P2 · Resultados y versiones siguen fragmentados
«El padrino» devuelve entradas de Parte II por separado con diferencias de puntuación/UHD. La biblioteca alterna nombres canónicos y etiquetas ES/EN/LAT del proveedor. La verificación de la BD local confirma 210.898 entradas movie y 45.791 series, ninguna con imdb_id del proveedor; hay 31.451 resoluciones TMDB resolved, 37.693 unresolved y 109 ambiguous. No se debe agrupar por similitud a ciegas. Mejorar cobertura/normalización de identidad y mostrar una ficha por obra confirmada con versiones; conservar pendientes como accesibles y distinguibles.

### ISSUE-007 · P2 · Dos versiones indistinguibles en la ficha
El padrino ofrece dos opciones idénticas: Castellano, resolución no indicada, .mkv, mismo nombre IPTV. La UI permite elegir pero no comprender la diferencia. Captura movie-detail.png. Mostrar origen/categoría y calidad declarada si existen; si todos los atributos públicos son iguales, distinguir alternativas sin inventar propiedades del vídeo.

### ISSUE-004 · P2 · Catálogo y controles ocupan casi toda la primera pantalla móvil
A 390×844 la primera fila de carteles empieza alrededor de y=758. Navegación de dos filas, título, estado técnico extenso, botón «Otros contenidos», contador, búsqueda, filtros, género y nota desplazan el contenido. Captura: screenshots/movies-mobile.png. No hay desbordamiento horizontal en esa captura. Propuesta: barra compacta de búsqueda y filtros, estado de sincronización secundario en Cuenta, chips de filtros activos y acceso de un toque a castellano.

Comprobación adicional de ISSUE-001: abrir Filtros en móvil y volver a escritorio permite ver los selects. Elegir la opción real `es-es` funciona y reduce «El padrino» de 7 a 6 resultados. El problema inicial es el disclosure cerrado con summary oculto, no la inexistencia del filtro.

Validación del código local: go test ./... -count=1 pasa, 112 pruebas en dos paquetes. npm run build pasa; bundle inicial 393,94 kB (97,33 kB estimados transferencia), library lazy 246,54 kB, HLS lazy 586,35 kB. Estas pruebas no acreditan estabilidad de streams reales ni flujos UI.

### ISSUE-008 · P2 · La ficha móvil prioriza demasiada información secundaria
Breaking Bad a 320×720 mantiene una columna de texto estrecha junto al póster. La explicación TMDB, cobertura y selector de versión abierto desplazan episodios fuera de la primera pantalla. La versión muestra casi todos los atributos «no indicados». Captura series-320.png. No hay overflow; cierre fijo 48×48 y Escape funcionan. Propuesta: encabezado compacto, versiones plegadas con resumen útil, sinopsis colapsable y temporadas/episodios antes de los datos técnicos.

### ISSUE-013 · P2 · Errores de acceso en inglés en una interfaz española
En una sesión invitada local, se envió una sola vez un usuario inexistente y una clave ficticia. La UI mostró «Username or password is incorrect» bajo el formulario español. El error tiene role=alert, una práctica que conviene conservar. Captura login-error-language.png. No se intentó autenticar cuentas reales ni probar contraseñas de producción. Propuesta: traducir por código de error y mantener mensajes genéricos seguros; no mostrar directamente mensajes internos/remotos.

### ISSUE-010 · P2 técnico · CSS y componentes hacen frágiles las iteraciones
styles.css contiene 1.351 !important y 117 colores hexadecimales en 722 líneas. Biblioteca tiene 3.250 líneas y Player 1.770. Hay tokens cálidos bien definidos, pero capas heredadas compiten con ellos. El fallo de details es un ejemplo de interacción entre estilo y estado HTML. Propuesta: dividir por funcionalidad, retirar overrides al migrar componentes y mantener una sola fuente de tokens. No hacer una reescritura completa junto con la reparación de streams.

## Propuesta de producto y rediseño

Mantener la identidad cálida y oscura actual: el problema principal es la estructura y la confianza en lo que muestra, no la paleta.

### Biblioteca y Cinemeta

- Una biblioteca reproducible como base. Cinemeta aporta descubrimiento, orden y metadata; una caída externa no debe vaciar las películas/series disponibles.
- Dos destinos claros: «Biblioteca» para todo lo disponible y «Explorar» para recomendaciones. Evitar «Otros contenidos del proveedor»: no comunica qué falta ni por qué.
- Buscador persistente con un alcance visible. En búsqueda de biblioteca usar título localizado, original y alias; ignorar diferencias de acentos/puntuación al buscar, sin fusionar identidades por similitud.
- Una ficha por obra cuando la identidad esté confirmada; versiones con idioma/calidad declarados y un acceso a «ver todas». Las entradas sin identificar siguen buscables y reproducibles.
- No afirmar disponibilidad por una coincidencia de nombre. Relacionar identidad confirmada con fuente vigente; «en tu IPTV» no significa stream comprobado.
- Toolbar única: buscar, idioma, género, ordenar; categoría del proveedor dentro de filtros avanzados. Mostrar chips activos y «Limpiar filtros». Recordar idioma habitual sin esconder contenido automáticamente.
- Paginación consistente: posición o «Cargar más» para descubrimiento parcial; total solo cuando se conozca. Conservar posición, filtros y foco al regresar de la ficha.
- Estado de carga con espacio reservado; error externo con acción «Ver mi biblioteca»; vacío distingue falta de contenido, filtros restrictivos y cobertura parcial.

### Televisión en directo

- Favoritos y recientes primero; países y grupos accesibles; un canal lógico con selector de variantes HD/FHD/4K cuando exista identidad fiable.
- Lista compacta con logo, nombre, programa actual y siguiente. Evitar tarjetas de póster grandes para 45.680 canales.
- Búsqueda por relevancia: coincidencia completa «LA 1» antes de subcadenas como Fórmula 1. No ordenar solo alfabéticamente.
- Reproductor con lista de canales/guía lateral opcional, cambio de canal sin regresar al grid, botón volver y estado real de conexión.
- Estados claros: conectando, reproduciendo, recuperando, sin señal. Si no avanza el tiempo de reproducción, recuperar con presupuesto limitado y mostrar una salida útil, nunca spinner indefinido.
- Recuperación que cierre/confirme la sesión anterior antes de abrir otra, respete límite de proveedor y diferencie credenciales revocadas de desconexión temporal.

### Inicio

- Prioridad: seguir viendo, directos recientes/favoritos y recomendaciones en el idioma elegido.
- Hero basado en título limpio y arte; acción explícita «Ver opciones» cuando deba elegirse versión.
- Reducir rótulos técnicos repetidos. Mover estado de catálogo y mantenimiento a Cuenta; en Inicio solo alertas accionables que afecten al uso.
- Renombrar «Categoría verificada del proveedor»: verifica la etiqueta del proveedor, no una pertenencia oficial a Netflix/HBO. Usar «De tu lista: Netflix», por ejemplo.

### Ficha y VOD

- Título, año, sinopsis breve y acción principal; versiones como detalle compacto. Evitar que «no indicado» domine la pantalla.
- Series: temporada y episodios visibles pronto, avance por episodio y siguiente episodio explícito como ya está previsto.
- Mantener cierre fijo, Escape, navegación por teclado, restauración de foco y una sola zona de scroll.
- Reanudación, errores de códec y selección de pistas deben probarse con archivos reales además de fixtures. No atribuir fallos de red a códec sin diagnóstico.

### Mi lista, Cuenta y Ace Stream

- Mi lista: separar canales, películas y series seguidas; resolver favoritos guardados contra el catálogo actual y ofrecer recuperación si ya no existen.
- Cuenta: separar preferencias, integraciones, fuente IPTV y administración. Acciones destructivas con confirmación y explicación concreta.
- Trakt: última sincronización, causa saneada, reintento y datos locales disponibles; la integración no debe bloquear biblioteca/playback.
- Ace Stream muestra hoy «CATÁLOGO DE PRUEBA / Canal de ejemplo». Ocultar del menú principal hasta que haya catálogo útil o presentarlo como «Abrir enlace Ace Stream» dentro de herramientas. No se lanzó un handler externo ni se instaló ninguna app.

## Orden recomendado

1. **Estabilidad y coherencia de versión:** alinear web/API/migraciones en un entorno local verificable; corregir filtros de escritorio; añadir telemetría saneada de reproducción y recuperación limitada.
2. **Búsqueda y catálogo:** decidir Biblioteca/Explorar, mantener catálogo local ante fallos externos, aliases y relevancia, cobertura y agrupación confirmada de versiones.
3. **Directo:** favoritos/recientes/grupos, EPG útil y cambio de canal, pruebas largas de estabilidad.
4. **Polish general:** compacto móvil/fichas, estados de sincronización, Cuenta, etiquetas y legibilidad; consolidar componentes y tokens.

Cada fase debe ser revisable por separado. No mezclar el rediseño completo con cambios del protocolo de reproducción o migraciones sin criterios de aceptación.

## Criterios de aceptación propuestos

- Tres canales representativos, uno de ellos deportivo, al menos 30 minutos por canal, de uno en uno, midiendo primer frame, rebuffering, mayor congelación, recuperación y tiempo total. Red doméstica, móvil real y navegadores de uso habitual.
- Interrupciones controladas de red de 10/40/90 segundos, pausa larga, cambio de pestaña, pantalla bloqueada/reanudación móvil y credenciales revocadas. Diferenciar recuperaciones permitidas de cierres definitivos.
- Cambiar diez veces de canal conserva máximo un stream/lease por cuenta; salir detiene peticiones y libera recursos.
- Cinemeta caído/lento/429: biblioteca local y búsqueda siguen funcionando; la UI explica qué parte no pudo actualizarse.
- Buscar títulos localizados/originales, con/sin acentos y signos; resultados coherentes con la fuente. Ejemplos de regresión: El padrino/Godfather, Breaking Bad, LA 1.
- Filtros accesibles con teclado y touch a 320, 390, 768, 1440 px y zoom 200%; filtros activos visibles y navegación Atrás conserva estado/foco.
- Web y API anuncian versión/compatibilidad; aceptación comprueba los endpoints nuevos tras migrar localmente. Un contenedor healthy no acredita compatibilidad funcional.
- No almacenar credenciales, tokens, cookies, URLs IPTV ni cuerpos remotos sensibles en telemetría, vídeo, capturas o fixtures.

## Aspectos que conviene conservar

- Tokens cálidos, carteles reales, secciones lazy y HLS cargado solo al usarlo.
- Calles de retorno canónicas, conservación de filtros en URL, foco y cierre con Escape.
- Pósters lazy, controles táctiles principales de 44–48 px, pantalla móvil sin overflow en las vistas comprobadas.
- Credenciales IPTV cifradas y medios pasando por API, sin exponer la URL del proveedor en las capturas.
- Suite Go y compilación Angular actuales correctas; el problema de runtime demuestra la necesidad de una aceptación integrada adicional.

## Qué comprobar para el corte de 5–10 minutos

No asumir una única causa. Relacionar en una misma línea temporal: último heartbeat recibido, estado HTTP del siguiente manifiesto/segmento, error HLS con tipo y detalle saneados, currentTime/readyState, estado visible/oculto, conexión online/offline y buffers. Registrar solo códigos y tiempos, nunca URLs/cookies.

- Si aparece NOT_FOUND tras un hueco de heartbeat >30 s: caducidad de sesión. Revisar suspensión del navegador y latido atascado; la prueba inducida confirma ese camino.
- Si heartbeat sigue bien y aparecen 4xx/5xx o segmentos que no llegan: transporte/proveedor. Comprobar límites de conexión y otras reproducciones de la misma cuenta, probando local y producción de uno en uno.
- Si error.code=3 con datos recibidos: decodificación/stream; inspeccionar discontinuidad, parámetros del stream y capacidades reales del navegador antes de nombrar un códec.
- Si no aparece error pero currentTime no avanza: bloqueo de reproducción; el watchdog debe diferenciar pausa voluntaria, buffer vacío y decodificador sin avance.
- No interpretar proxy_read_timeout=60s como un límite total del canal: es espera entre lecturas. Subirlo sin medir no resuelve automáticamente un fallo a los 5–10 minutos.

La documentación de Chrome confirma que algunos temporizadores de pestañas ocultas se limitan tras cinco minutos bajo condiciones concretas, con excepciones para audio audible. Esto hace relevante comprobarlo si el fallo coincide con pestaña oculta/silenciada; no demuestra que haya ocurrido aquí. Fuente: [temporizadores en Chrome](https://developer.chrome.com/blog/timer-throttling-in-chrome-88).

HLS.js ofrece recuperación de medios y controles de recarga, además de sus reintentos internos. Su existencia no garantiza que un stream corrupto sea recuperable. Fuentes: [recoverMediaError](https://hlsjs.video-dev.org/api-docs/hls.js.hls.recovermediaerror), [API oficial](https://github.com/video-dev/hls.js/blob/master/docs/API.md).

Cinemeta utiliza el contrato de catálogos con parámetros search/genre/skip. No se debe confundir ese catálogo público con los streams de la cuenta IPTV. Fuente: [protocolo oficial de addons Stremio](https://github.com/Stremio/stremio-addon-sdk/blob/master/docs/protocol.md).

## Lectura orientativa de calidad

| Dimensión | Puntuación /4 | Evidencia principal |
|---|---:|---|
| Accesibilidad | 2 | Filtros cerrados sin control alcanzable en escritorio; foco/Escape y controles principales bien resueltos |
| Rendimiento | 3 | Lazy loading y build razonables; no se ejecutó Lighthouse ni carga concurrente |
| Adaptación | 2 | Sin overflow en 320/390/768/1440 observados, pero móvil demora demasiado el acceso al contenido y filtros fallan en tablet/escritorio |
| Consistencia del tema | 2 | Tokens existentes compiten con 1.351 !important y colores heredados |
| Claridad visual y patrones | 3 | Identidad cálida coherente; exceso de bloques/etiquetas técnicas y selección de versiones poco clara |
| **Total orientativo** | **12/20** | Mejora funcional y de estructura antes de pulir |

No es una certificación WCAG ni una medición de Core Web Vitals. La apariencia tiene dirección propia; no hace falta sustituirla por otra estética. La prioridad es reducir fricción y recuperar confianza en catálogo/reproducción.

## Comprobaciones realizadas y cierre

| Comprobación | Resultado |
|---|---|
| `go test ./... -count=1` | Correcto; 112 pruebas reportadas en 2 paquetes, sin activar integración PostgreSQL/proveedores externos |
| `go vet ./...` | Correcto |
| `npm run build` | Correcto; inicial 393,94 kB / transferencia estimada 97,33 kB; Biblioteca y HLS lazy |
| LA 1 HD, prueba natural | 502 a ~6 min, espera y error persistente a ~7 min; heartbeats 204 |
| ANTENA 3 HD, dos aperturas | MEDIA_ERR_DECODE a 26,842 y 26,295 s |
| Heartbeat cortado 40 s | Caducidad reproducida; sin recuperación automática; Reintentar sí funciona |
| Discovery bloqueado, sesión aislada | Biblioteca no aparece como fallback; búsqueda local Matrix sigue devolviendo resultados tras retirar bloqueo |
| Datos de catálogo local | 45.680 live, 210.898 movie, 45.791 series; ninguna entrada con IMDb del proveedor; 31.451 resoluciones resolved en el conteo realizado |
| Búsquedas | LA 1: 23; El padrino: 7, o 6 con castellano; Breaking Bad: 14; Matrix: 87. Son conteos de esta instantánea, no promesas de catálogo |
| Layout | Sin overflow horizontal observado en vistas revisadas; cierre de ficha 48×48, Escape operativo; filtros fallan a 768/1440 si cerrados |
| Acceso invitado | Una autenticación con datos ficticios; error genérico accesible, pero en inglés |
| Producción pública | Login accesible y health 200; pruebas privadas no realizadas |
| Maqueta | Búsqueda «orbita», filtro Drama, ficha/Escape, navegación y simulación de recuperación comprobados; sin overflow a 320/390 |

No se ejecutó una prueba VOD real completa, ni un test de carga ni un análisis de códecs con ffprobe. Las recomendaciones de VOD se basan en recorrido de ficha, código y limitaciones observadas, no en una reproducción larga acreditada.

Las reproducciones y sesiones temporales del auditor se cerraron al terminar. El informe no contiene contraseñas, tokens, cookies ni URLs privadas de streams. Las capturas muestran la interfaz y nombres del catálogo; las ilustraciones de la maqueta son ficticias.
