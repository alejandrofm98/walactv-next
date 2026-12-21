# Tasks

Las verificaciones de estas tareas se limitan a revisión de código y documentación, builds deterministas y validación estática de Compose/OpenSpec. No añadir ni ejecutar pruebas automatizadas, fixtures de prueba, benchmarks ni comprobaciones funcionales en ejecución salvo petición expresa del usuario. Los escenarios de la especificación conservan el contrato funcional y sirven como lista de revisión estática.

Las secciones 1–4 registran la implementación inicial por IMDb ya presente. La ampliación confirmada de identidad TMDB se aplica mediante las tareas pendientes 5–9; estas sustituyen las afirmaciones históricas sobre ausencia de migración/backfill sin desmarcar trabajo previamente entregado.

La sección 11 sustituye la presentación histórica de tarjetas separadas y la paginación por versiones: descubrimiento pasa a una tarjeta por obra IMDb/tipo, con elección local de versiones desde su ficha. Las entradas, rutas y playback IPTV siguen siendo independientes.

## 1. Adaptador público Cinemeta

- [x] 1.1 Implementar adaptador Go de `top` movie/series, query search/genre/skip y normalización IMDb/tipo/año; revisar código frente al contrato público documentado, etiquetas de géneros españolas y rechazo de entradas/payload inválidos; comprobar compilación Go sin ejecutar pruebas.
- [x] 1.2 Aplicar HTTPS/hosts fijos, redirects permitidos, 5 s/2 MiB, cancelación y límites globales de tasa/concurrencia/cola; revisar las rutas de redirect malicioso, cuerpo excesivo, timeout, saturación y arranque para confirmar sus límites y ausencia de llamadas externas automáticas.
- [x] 1.3 Añadir caché pública LRU/deduplicación y enfriamientos 429/5xx/transporte según diseño; revisar TTL, límites, Retry-After y tipos almacenados para confirmar que no contienen objetos IPTV o secretos.
- [x] 1.4 Documentar en `docs/cinemeta-research.md` la integración de catálogo y sus límites, manteniendo su conclusión sobre TMDB español; revisar correspondencia con el manifiesto público documentado y que la investigación histórica de IDs no se confunde con el esquema actual 004.

## 2. Intersección privada y endpoint

- [x] 2.1 Añadir consulta SQL parametrizada por fuente/generación/tipo y lote IMDb, categoría/idioma, conservando versiones; revisar predicados y orden para IMDb distinto, sin IMDb, tipo/año contradictorios, títulos traducidos y duplicados de calidad, y confirmar ausencia de llamadas TMDB.
- [x] 2.2 Implementar endpoint autenticado `/api/v1/sources/{id}/discovery`, validación previa y autorización antes de caché/red; revisar ramas 400/401/404, aislamiento entre dos usuarios, exclusión sin disponibilidad IPTV y cabecera `Cache-Control: private, no-store`.
- [x] 2.3 Implementar contextos/cursores privados, límites LRU/TTL/memoria, vinculación completa y cancelación de sesión/fuente; revisar expiración, cursor ajeno/manipulado, cambio de generación y eliminación durante una petición, incluida la reautorización antes de responder.
- [x] 2.4 Implementar paginación de hasta 40 versiones con máximo tres páginas externas, buffer, orden estable y avance idempotente; revisar transiciones para lotes con más de 40 versiones, tres páginas sin matches con continuación, fin real, duplicados, reintento de cursor y errores sin perder posición.
- [x] 2.5 Documentar contrato, disponibilidad frente a salud del stream, estados/cobertura y límites en `docs/catalog-contract.md`; revisar ejemplos contra handlers/modelos y confirmar ausencia de total externo presentado como IPTV.

## 3. Experiencia Angular

- [x] 3.1 Ampliar modelos/ApiService y estado de navegación para modo y cursores privados; revisar restauración usuario/fuente/generación y limpieza al cerrar sesión, expirar o eliminar/cambiar fuente; comprobar tipado mediante build Angular.
- [x] 3.2 Añadir entrada explícita a descubrimiento en Películas/Series y controles de género, búsqueda confirmada, categoría e idioma IPTV; revisar combinación/reset y disparadores de red para confirmar ausencia de llamadas desde Directos o catálogo habitual; comprobar build Angular.
- [x] 3.3 Añadir Anterior/Continuar, estados carga/vacío parcial/fallo/reinicio y atribución/cobertura IMDb; revisar plantilla y transiciones de estado para página dispersa, cursor caducado y fuente sin IMDb, manteniendo acceso al catálogo completo.
- [x] 3.4 Integrar apertura de fichas/rutas y conservación de foco/página al volver de playback, cancelando respuestas tardías; revisar que TMDB `es-ES` permanece bajo demanda, las versiones IPTV son independientes, una serie sin episodios no ofrece reproducción y Cinemeta no crea streams/episodios.

## 4. Integración y operación local

- [x] 4.1 Revisar el coste de intersección para el tamaño documentado de 210.381 películas y 45.620 series: confirmar consulta por lote, ausencia de N+1/lecturas completas en memoria y máximo tres consultas por tres lotes; registrar razonamiento de complejidad y límites sin benchmark ni promesa de latencia medida; si aparece un bloqueo estructural, comunicar un ajuste concreto de consulta/índice antes de ampliar esquema.
- [x] 4.2 Ejecutar compilación Go y build Angular sin pruebas y validar Compose local/productiva con `config --quiet`; revisar estáticamente arranque/salud para confirmar independencia de Cinemeta y recorridos de Directos, fuentes cifradas, catálogo habitual, favoritos y playback, sin iniciar servicios ni acceder a producción o imprimir secretos.
- [x] 4.3 Registrar evidencia de revisiones/builds y actualizar `docs/deployment.md` con la ausencia de variables/migraciones/servicios nuevos, límites de caché/cursores y rollback de imagen; revisar que migrador no añade versiones, no se modifica PostgreSQL y publicación/despliegue permanecen separados de implementación; identificar expresamente la verificación funcional y de rendimiento pendiente de solicitud del usuario.


## 5. Persistencia privada del enriquecimiento

- [x] 5.1 Añadir migración aditiva 005 con IMDb/año/search_key/external_ids_checked, consentimiento y revocación conservados, run/checkpoint y filas episódicas con padre/generación; revisar constraints/FK/índices y ausencia de HTTP, backfill y cambios Compose/variables.
- [x] 5.2 Implementar persistencia privada con run_id de fencing, hash de sesión solo en memoria, checkpoint/contadores y reemplazo de huella solo si catálogo activo concuerda; documentar aislamiento y recuperación en `docs/catalog-contract.md`.

## 6. Resolución de TMDB a IMDb

- [x] 6.1 Adaptar extracción conservadora de título/año/prefijos/calidad/extensiones; detectar contradicciones, conservar separadas identidad cruda/huella y consulta, sin importar código legacy. La reutilización entre títulos sin año se amplía en la sección 10 solo tras búsqueda completa con candidato exacto único.
- [x] 6.2 Ampliar resolución para título exacto único sin año con búsqueda completa, detalle verificado y external_ids del mismo TMDB/tipo; añadir endpoint de external IDs por serie TMDB+temporada+capítulo; revisar remakes, candidatos múltiples, años contradictorios, capítulo sin IMDb y errores sin cache negativo; comprobar compilación Go sin ejecutar pruebas.
- [x] 6.3 Persistir IMDb y año canónico en decisiones válidas, reutilizar search_key solo dentro de la fuente/tipo y permitir que una apertura individual de ficha guarde esos datos sin lanzar un barrido; revisar compatibilidad de cachés/fichas `es-ES`, precedencia de IMDb proveedor, TTL y ausencia de HTTP por versión ya resuelta; documentar algoritmo y límites en `docs/cinemeta-research.md`.

## 7. Trabajo consentido y reanudable

- [x] 7.1 Añadir GET/POST/DELETE autenticados con consentimiento explícito, progreso total/generación/fecha, cobertura episódica, revocación que conserva checkpoint y reconsentimiento; documentar contrato.
- [x] 7.2 Admitir globalmente un job con 409 si está ocupado, 8 solicitudes simultáneas, token bucket compartido 35/s, run_id y checkpoint por lote; verificar 429/cooldown sin benchmark.
- [x] 7.3 Ligar trabajo a la sesión que consintió (hash solo memoria), cancelar/revocar por ciclo de vida y cambio de generación; encolar lista de episodios pedida incluso antes de resolver el padre, y validar padre/temporada/capítulo sin alterar playback.
- [x] 7.4 Detener el trabajo ante token ausente/inválido, 429/5xx/transporte/payload inválido, conservar checkpoint y respetar cooldown/Retry-After al reanudar; revisar ausencia de reintentos en bucle o falsos negativos y documentar pausas/motivos en contrato operativo.

## 8. Cruce Cinemeta y experiencia Angular

- [x] 8.1 Ampliar consulta Cinemeta por lote para IDs del proveedor o resoluciones privadas verificadas, con comprobación de huella/tipo/año/TTL y corte de asociaciones por contexto; revisar versiones, IDs reutilizados, generación activa, mapeo paralelo a páginas y actualización explícita sin N+1 ni llamadas TMDB desde GET discovery; actualizar `docs/catalog-contract.md`.
- [x] 8.2 Añadir modelos/ApiService y UI española de consentimiento, progreso/cobertura y controles empezar/pausar/reanudar/actualizar, explicando el envío de títulos/años a TMDB y el mapeo de capítulos consultados; modelar IMDb opcional por episodio sin alterar reproducción; comprobar build Angular.
- [x] 8.3 Añadir sondeo de estado mínimo 2 s solo con discovery visible y trabajo activo, y cancelación por contexto/sesión/fuente; revisar que no acepta consentimiento por localStorage, no refresca Cinemeta en cada avance, conserva filtros/foco y descarta respuestas tardías.

## 9. Integración y operación de la ampliación

- [x] 9.1 Actualizar `docs/deployment.md` con ejecución de 005 antes de API, esquema aditivo compatible con imagen anterior, ausencia de nuevos servicios/variables, API_REPLICAS=1, costes/cooldown, consentimiento persistido y pausa tras reinicio; revisar recuperación sin DROP/down y distinguir actualización local, push y despliegue productivo.
- [x] 9.2 Ejecutar `go build ./...`, `npm run build`, validación Compose local/productiva con `config --quiet`, OpenSpec estricto y `git diff --check`; registrar resultados sin pruebas automatizadas, fixtures, benchmarks, tráfico real a proveedores ni acceso/migración de PostgreSQL productiva.
- [x] 9.3 Realizar revisión estática independiente contra escenarios de privacidad, huellas/generaciones, checkpoints, límites, paginación con mapeo concurrente y compatibilidad de migración; corregir hallazgos y registrar qué comprobaciones funcionales o de rendimiento continúan pendientes de solicitud expresa. Aprobada en la revisión independiente final del 2026-11-02; quedan pendientes únicamente la comprobación funcional local y mediciones con datos representativos.

## 10. Deduplicación segura de entradas IPTV

- [x] 10.1 Versionar `search_key` v2 con título/año efectivo; escribirla solo para resoluciones por búsqueda de título, reutilizar positivos y negativos por misma fuente/tipo/clave exacta, sin reutilizar asociaciones originadas en IDs estructurados; los positivos sin año requieren búsqueda completa y único candidato exacto. Reutilizar conserva el vencimiento original para no extender TTL.
- [x] 10.2 Agrupar entradas de igual clave dentro del lote para evitar búsquedas repetidas y persistir la asociación por cada ID IPTV/huella; añadir migración aditiva 006 para indexar decisiones negativas sin modificar 005 ya aplicada localmente.
- [x] 10.3 Actualizar contratos y documentación de despliegue para diferenciar variantes normalizadas de alias alternativos; conservar entradas IPTV, playback y permisos independientes y dejar explícito que alias diferentes no se fusionan por similitud.
- [x] 10.4 Realizar revisión estática independiente de deduplicación, remakes, títulos numéricos, privacidad, clave hash/índice 006, cooldown y versión anterior; validar builds/Compose/OpenSpec sin tests, migraciones de producción ni tráfico externo. Aprobada estáticamente el 2026-11-02; migración 006 aplicada solo al stack local.

## 11. Resultado único y elección de idioma/calidad

- [x] 11.1 Agrupar discovery por `(kind, externalId)` después de validar identidad y filtros privados; conservar representante IPTV estable y orden Cinemeta, pasar buffer/seen/límites a obras únicas y revisar duplicados entre páginas, versiones con títulos diferentes, remakes y corte de candidatos sin falso fin.
- [x] 11.2 Añadir migración aditiva 007 con índices parciales `entries(source_id,generation,kind,imdb_id,id) WHERE imdb_id IS NOT NULL` y `resolutions(user_id,source_id,kind,imdb_id,item_id) WHERE status='resolved' AND external_ids_checked=true AND imdb_id IS NOT NULL`; reescribir discovery/versiones como UNION ALL de proveedor/resolución con precedencia del proveedor, filtros y join catálogo por PK. No modificar 003–006 ni incluir `now()` en índices parciales.
- [x] 11.3 Añadir GET local `/sources/{id}/items/{kind}/{itemId}/versions` con ancla autorizada, IMDb vigente del servidor, filtros categoría/idioma, paginación keyset opaca y hasta 40 versiones válidas; revisar aislamiento de cursor, generación/huella/caducidad, singleton sin IMDb, ventanas SQL acotadas y ausencia de N+1/HTTP externo. Excluir variantes sin IMDb proveedor/asociación verificada sin resolver títulos al abrir la ficha.
- [x] 11.4 Ampliar modelos/ApiService y ficha Angular con lista paginada accesible de versiones, idioma aproximado, calidad inferida de etiquetas o desconocida y título IPTV; selección visible previa a playback, carga bajo demanda y estados de carga/vacío/reinicio/fallo sin inventar formatos ni calidades reales. Explicar cobertura de versiones identificadas sin afirmar que contiene todas las del proveedor.
- [x] 11.5 Conservar navegación/filtros/foco de la tarjeta agrupada y navegar a la ruta de la versión elegida; al cambiar serie cancelar peticiones, vaciar temporada/episodios y cargar solo su catálogo; revisar recarga/ruta directa, respuestas tardías, favoritos/contentKey y playback con el item seleccionado.
- [x] 11.6 Actualizar contratos y contexto de despliegue para distinguir 40 obras de 40 versiones, endpoint local/privado y cobertura pendiente; documentar migración 007 previa a API, bloqueo de escrituras durante CREATE INDEX transaccional, compatibilidad/rollback sin DROP y ausencia de Compose/variables nuevos. Mantener producción sin cambios.
- [x] 11.7 Ejecutar builds Go/Angular, Compose local/productivo `config --quiet`, OpenSpec estricto y diff-check; realizar revisión estática independiente de agrupación, índices/UNION, filtros, paginación, elección de series y autorización. Aplicar 007 únicamente al stack local tras aprobación independiente y registrar schema/salud; no añadir/ejecutar tests, tráfico real ni migraciones productivas.

## 12. Corrección de búsqueda sin categoría y paginación

- [x] 12.1 Aceptar categoría vacía como «todas» y rechazar categorías no numéricas; cubrir películas y series con pruebas de regresión.
- [x] 12.2 Avanzar Cinemeta en pasos de 50, preservar continuación en páginas cortas o totalmente filtradas y terminar al recibir una página externa vacía; comprobar continuidad y ausencia de duplicados con respuestas simuladas y consultas locales reales.
- [x] 12.3 Reconstruir únicamente la API local y comprobar resultados en la interfaz de películas y series; conservar la fuente y PostgreSQL y registrar que no se publicó a producción.
- [x] 12.4 Completar cada página con hasta tres lotes Cinemeta, deduplicar por IMDb entre lotes y aclarar que el número mostrado corresponde a la página; comprobar continuidad, orden y resultados en PostgreSQL aislada con proveedor simulado.

## Workflow follow-up

- La migración local 006 se aplicó después de la revisión estática; se conservó el volumen local. API/web saludables y schema version 6. No se realizó prueba funcional de discovery.
- La migración 007 del selector se implementó y recibió aprobación estática independiente; el job local `migrate` terminó con código 0 y `schema_migrations.version=7`. API saludable; completar comprobación del healthcheck web. No se realizó prueba funcional de discovery.
- Push y despliegue de producción requieren autorización y destino verificado; `origin/main` dispara Auto Deploy. No ejecutar migraciones o comprobaciones contra producción durante esta implementación.
