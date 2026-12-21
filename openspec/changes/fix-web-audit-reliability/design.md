# Design

## Context

Ver `proposal.md` y el informe `docs/audits/2026-11-09-web/informe.md`. El árbol actual ya contiene implementaciones no publicadas de catálogo unificado, estados de visionado, series seguidas, Trakt, pistas y rediseño. Es la base que se conserva.

Los puntos observados siguen presentes en el código: `loadItems()` fuerza discovery con una búsqueda vacía; `details.catalog-filters` queda cerrado con `summary` oculto en escritorio; `listProgress` devuelve 502 antes de leer local si falla Trakt; un error HLS fatal cierra el intento; el heartbeat admite una única petición sin timeout; y la petición de manifiesto raíz restablece el diagnóstico. El stack local usa imágenes anteriores y esquema 15 frente a 17 en el código.

## Goals / Non-Goals

**Goals:** reparar los fallos observados con cambios independientes de la reconstrucción local, conservar los contratos y cambios presentes, y hacer medible la recuperación del directo. Mantener el tema cálido, navegación por URL, límites de cuenta y datos privados.

**Non-Goals:** declarar recuperable cualquier stream defectuoso, deducir un códec a partir de MEDIA_ERR_DECODE, crear conversión de directo, ampliar conexiones del proveedor o resolver identidades por parecido. No se incluye completar indiscriminadamente todos los cambios OpenSpec históricos, publicar, alterar Dokploy ni usar PostgreSQL de producción.

## Decisions

### 1. Estados y diagnóstico del directo independientes del reproductor VOD

Añadir un helper acotado de recuperación live que reciba eventos saneados de medios, heartbeat y conectividad, sin mover ni reescribir el reproductor existente. VOD conserva su flujo de pistas, conversión y progreso. El helper mantiene el intento vigente y cancela timers/acciones al salir o cambiar canal; sus callbacks no actúan si cambia la selección. Así la lógica nueva queda contenida sin abrir una refactorización estructural.

La API conserva por playback `lastFailure` con causa enumerada, fecha, estado HTTP y clase de recurso conocida, y un contador acotado; el estado actual puede actualizarse sin borrar el último fallo. Mantener la comprobación de propietario, puntero de playback e intento para evitar escrituras tardías. No registrar URLs, IDs externos del proveedor, cabeceras, cuerpos ni texto remoto. La información vive como máximo lo que el playback. El formato actual de diagnóstico permanece compatible mediante campos opcionales.

No aumentar globalmente timeouts ni buffers: el 502 natural no quedó identificado y un timeout de inactividad no es un límite total de seis minutos. El primer cambio debe permitir conservar y correlacionar la siguiente evidencia.

### 2. Recuperación con presupuesto y cierre seguro

Observar avance de `currentTime`, eventos de reproducción y disponibilidad de buffer con reloj monotónico. Una pausa voluntaria, reproducción finalizada o salida no se consideran stall. Tras 12 s sin avance cuando se espera reproducción, pasar a Recuperando. Una desconexión conocida espera el retorno de red y evita solicitudes en bucle.

Presupuesto inicial: hasta tres operaciones de recuperación en 120 s, reiniciado solo tras 60 s de avance sostenido. Para red HLS se intenta reanudar carga y recuperar el borde live; para un error de medios se permite una recuperación del decodificador por intento y se verifica avance. Si hace falta recargar el manifiesto, se recrea el motor sobre el mismo playback, sin forzar una posición antigua. Si persiste el fallo, mostrar Sin señal y Reintentar/Volver; no mantener un spinner indefinido. La alternativa de reintentos ilimitados ocultaría un stream roto y consumiría conexiones.

Cada heartbeat termina en un máximo de 5 s. Un intento pendiente se cancela antes del siguiente; los fallos temporales usan retroceso acotado dentro del lease confirmado. `online`, `pageshow` y el retorno a visible fuerzan reconciliación inmediata sin asumir que los timers de fondo fueron la causa del corte natural.

Si el lease ya desapareció, validar sesión y fuente mediante los contratos existentes y cerrar idempotentemente el playback anterior antes de crear otro. Solo se reabre mientras la misma selección siga activa. 401/403, logout, fuente eliminada, salida o límite de cuenta terminan el proceso; 409 no sustituye otro stream. Un cierre no confirmado impide abrir otro medio y conserva salida disponible. No se aumenta el lease de 30 s para disimular el problema.

MEDIA_ERR_DECODE permite identificar decodificación, nunca HEVC/AC3 u otro códec sin inspección válida. La regresión sintética incluirá discontinuidad HLS y fallo de decodificación; el principal repetirá el canal real. Si la fuente sigue entregando datos que el navegador no puede procesar, se comunica ese límite y se ofrecen variantes realmente disponibles o reintento explícito. Una necesidad de conversión live exigiría una decisión y propuesta aparte, porque el conversor existente solo admite VOD.

### 3. Modo de catálogo explícito, persistido y sin inferencia por consulta vacía

Representar Biblioteca y Explorar con el estado de ruta ya disponible. `loadItems` obedece ese modo y no lo recalcula por búsqueda. Biblioteca es la entrada predeterminada de Películas/Series; usa la consulta unificada existente con identificados y pendientes. Explorar conserva su buscador Cinemeta, cursores privados y orden público, con un alcance visible. Un enlace antiguo sin modo se normaliza a Biblioteca; las URLs explícitas de discovery siguen abriendo Explorar.

Ante 429, timeout o estado unavailable de Cinemeta, mantener filtros y ofrecer Ver mi biblioteca con una sola acción. La consulta local se ejecuta al activar esa acción y puede mostrar resultados aunque discovery siga fallando. No se reutiliza «Otros contenidos» como si fuera la biblioteca completa: se llama «Sin identificar» y funciona como filtro opcional dentro de Biblioteca.

Conservar la agrupación por IMDb verificado y los guards de generación/huella/año de `queryUnifiedCatalog`; no repetir la implementación del cambio `unify-vod-catalog`. Normalizar consulta y campos de título disponibles con una función compartida, y puntuar título completo, prefijo/palabras y subcadena antes del orden alfabético estable. Usar títulos localizado y original del cache vigente, sin consultas TMDB por resultado ni asociaciones nuevas por semejanza. Medir el plan sobre el catálogo local antes de añadir índices: no se propone otro esquema por adelantado. Si la medición exige una columna o índice nuevo, actualizar el diseño y describir una migración aditiva antes de implementarla.

### 4. Componentes compactos y accesibles

Corregir la toolbar y presentación de versiones existentes, retirando únicamente los selectores y overrides que causen el defecto o compitan con el resultado revisado. En escritorio los filtros son controles visibles; en móvil se usa botón/disclosure accesible con estado controlado, chips activos y Limpiar. El cambio de breakpoint no puede ocultar el único control de apertura. Género comparte el panel secundario y desaparecen la banda técnica normal y notas repetidas de la primera pantalla; Cuenta conserva el detalle de sincronización. Los avisos de error accionables siguen visibles.

Las versiones priorizan idioma y calidad conocida; categoría y título IPTV quedan consultables. Si los atributos públicos coinciden, usar «Alternativa 1/2» con orden determinista por ID dentro de la obra. Es una distinción de opciones, no una afirmación sobre su contenido. La ficha móvil coloca título y acción en ancho legible, versiones plegadas y sinopsis expandible; temporadas/episodios aparecen antes de la información técnica. Mantener el cierre fijo y una zona de scroll.

Directo usa filas compactas con logo, nombre y guía consultada bajo demanda. Favoritos reutilizan el contrato de cuenta. Recientes guardan únicamente una lista acotada de IDs y fechas, ligada a usuario/fuente, resuelta contra el catálogo actual y sin URLs. La lista opcional del reproductor reutiliza búsqueda/filtros y el coordinador de cierre anterior. No se agrupan variantes de canal por nombres parecidos.

### 5. Datos locales utilizables durante fallos de Trakt

Leer progreso local independientemente de la consulta remota. La respuesta conserva `progress`, `source` y `unmatchedCount` y añade estado remoto opcional saneado para mostrar degradación. Si Trakt falla, devolver los registros locales como locales; un fallo del almacenamiento local sí produce un error. Cuando Trakt responde, mantener su precedencia canónica y la combinación actual por identidad exacta, incluyendo avance local durable pendiente. No convertir una caída remota en éxito de sincronización ni alterar tokens/autorización.

Inicio conserva lo disponible con un aviso compacto y reintento; Cuenta centraliza fecha/causa/estado. Esta decisión sustituye expresamente la tarea histórica de devolver error sin lectura local en `trakt-progress-sync`, pero conserva sus restricciones de origen y precedencia.

### 6. Contrato de runtime y acceso

Añadir un endpoint de runtime sin información privada con versión de contrato y capacidades implementadas. Angular declara sus capacidades requeridas y comprueba el runtime tras autenticar, antes de cargar estados nuevos. Si el endpoint falta o una capacidad es anterior, mostrar actualización pendiente y evitar llamadas repetidas que se traducen en 404; el resto de funciones compatibles siguen utilizables. El healthcheck de liveness continúa simple. La versión de contrato es del software, no se infiere de la fecha del contenedor ni de la rama.

Login traduce códigos conocidos y usa una alternativa española para errores desconocidos; mantiene Retry-After y no copia `error.message` remoto. Cuenta organiza preferencias, integraciones, fuente y administración; los rótulos de recomendaciones indican «De tu lista». Ace Stream queda en herramientas con su función real, sin un canal de ejemplo en la navegación principal.

### 7. Relación con el trabajo existente y responsabilidades

`unify-vod-catalog` conserva las consultas, identidades y versiones ya creadas; se completa su integración desde este cambio. `refine-navigation-series-player` y `redesign-immersive-web` conservan el diseño y controles presentes; se corrigen los defectos reales del informe sin rehacer las pistas VOD. No marcar sus tareas antiguas por inferencia: el coordinador comprueba su aceptación por separado.

Separar implementación en: diagnóstico/contrato Go; recuperación del player; biblioteca/búsqueda/presentación; progreso/acceso/runtime; y aceptación local. `models.ts` y `ApiService` se actualizan antes de consumidores o tienen un único propietario coordinado. Evitar dos agentes editando simultáneamente `PlayerComponent`, `LibraryComponent` o `styles.css`. Retirar reglas antiguas de las zonas corregidas en lugar de añadir otro override global. La división general de componentes, estilos y tokens es una fase posterior; no mover grandes archivos ni reformatearlos como parte de reparar Directo.

## Risks / Trade-offs

- [Un stream corrupto puede seguir siendo irrecuperable] → presupuesto finito, diagnóstico retenido, error honesto y variantes verificables; no prometer que la UI repara el proveedor.
- [Reapertura tras suspensión crea conexiones superpuestas] → cierre confirmado/idempotente, validación de sesión y selección, guard de intento, rechazo de cuenta ocupada y prueba de diez cambios.
- [Normalizar SQL degrada búsquedas del catálogo grande] → medir EXPLAIN/latencia local y conservar paginación/índices; cualquier cambio de esquema se diseña antes de ejecutarse.
- [Respuestas de integraciones mezclan datos antiguos con el estado actual] → origen por registro, fecha/estado explícitos y aplicación solo a fuente/generación vigentes.
- [El gran diff previo dificulta atribuir regresiones] → inventario previo, propiedad por archivo y cambios pequeños verificables; sin limpieza ajena ni reformateo masivo.
- [Las pruebas de Chromium no cubren Safari, TV o móvil real] → matriz y límites documentados; separar fixtures, prueba real y observación de producción.

## Migration Plan

No se añade migración en este diseño. La corrección de runtime reconstruye API y web locales del mismo checkout y ejecuta los jobs existentes de migración y bootstrap antes de servir. Las migraciones aditivas 016/017 ya presentes añaden cola/estado de visionado y no requieren borrar catálogo, cuentas o fuente; el coordinador revisa su compatibilidad antes de aplicarlas solo a PostgreSQL local. Registrar versión de esquema, jobs, contrato de runtime y endpoints de series seguidas, estado de visionado y administración según rol.

Guardar una copia privada recuperable de la base local antes del avance de esquema cuando esté disponible, sin imprimir conexión ni claves. Conservar `.env`, volumen y clave de cifrado; nunca usar `down -v`, reset o una fuente de producción. Una imagen anterior ignora los objetos aditivos; rollback de imagen no revierte ni elimina datos del esquema.

La implementación y aceptación locales no implican push ni despliegue. `origin/main` activa producción según el contexto documentado; cualquier publicación posterior requiere autorización y revalidación del destino.
