# Resolución de auditoría web · 10 de noviembre de 2026

Este documento complementa el [informe del 9 de noviembre](informe.md), que conserva la evidencia original de los fallos antes de corregirlos. Se implementaron los cambios en el checkout local y se reconstruyó el stack local. **No se publicó ni desplegó esta versión**; por tanto, la web publicada no queda corregida ni validada por estas comprobaciones.

## Hallazgos atendidos

| Hallazgo | Cambio local |
|---|---|
| ISSUE-009 / ISSUE-012 · paradas de directo | El player diagnostica el último fallo sin incluir URLs o mensajes del proveedor, vigila el avance y aplica recuperación Live limitada. Se acotó el heartbeat y la reapertura usa el coordinador que cierra el lease anterior. La ficha conserva reintentar y salir. |
| ISSUE-001 · filtros inaccesibles | Idioma, categoría y género están en un disclosure visible y accesible, con chips para retirar filtros y acción Limpiar. |
| ISSUE-002 · búsqueda que cambiaba de catálogo | Películas y series abren en Biblioteca. Explorar Cinemeta es un modo explícito, conservado en la ruta. La búsqueda de biblioteca sigue consultando el catálogo IPTV. |
| ISSUE-011 · Cinemeta indisponible | La pantalla muestra una recuperación «Ver mi biblioteca» cuando falla Explorar y mantiene disponibles los filtros IPTV aplicables. La recuperación se comprobó con una petición de discovery fallida en el navegador local. |
| ISSUE-005 · API local desfasada | La web consulta `/api/v1/version` y capacidades antes de activar funciones nuevas; la versión incompatible produce un estado accionable y no se presenta como catálogo vacío. El stack local volvió a ejecutar las migraciones 016/017. |
| ISSUE-006 · progreso dependiente de Trakt | Se mantiene el progreso local si Trakt no responde, con estado de integración degradada. El fallback usa un contexto con plazo nuevo cuando vence la consulta remota. |
| ISSUE-003 / ISSUE-007 · resultados y versiones fragmentados | La búsqueda normaliza acentos, signos y espacios, ordena coincidencias y agrupa solo identidades confirmadas. La ficha diferencia versiones por datos disponibles y mantiene la elección de cada entrada IPTV. |
| ISSUE-004 / ISSUE-008 · jerarquía móvil | Se compactó el catálogo móvil y la ficha de series: versiones y sinopsis extensas se pliegan y los episodios aparecen antes que la información técnica. Se corrigió también la restauración de foco al cerrar una ficha. |
| ISSUE-013 · errores de acceso en inglés | El login presenta errores conocidos en español y un fallback seguro para respuestas inesperadas. La comprobación con credenciales inventadas mostró un aviso genérico accesible en español. |
| ISSUE-010 · estilos y estructura frágiles | Se limitaron los overrides a las superficies corregidas. La extracción estructural de componentes grandes queda como trabajo posterior, sin ampliar este arreglo a una refactorización general. |
| Ace Stream de ejemplo | Se retiró de la navegación principal. Cuenta abre una herramienta manual que no inventa canales ni invoca una aplicación al entrar; solo ofrece Abrir canal con un ID hexadecimal válido de 40 caracteres. Se comprobó el regreso a Cuenta y un ID inválido sin abrir un handler externo. |

## Comprobaciones locales

- Go: `env -u WALACTV_QUEUE_TEST_DSN go test ./... -count=1` y `go vet ./...` finalizaron correctamente.
- Web: `docker compose -f compose.yml -f compose.local.yml up --build --force-recreate -d web` completó la compilación Angular de producción. El bundle inicial quedó en 402,14 kB sin comprimir (98,44 kB de transferencia estimada); Biblioteca, Player y HLS siguen en chunks diferidos.
- Integración: `openspec validate fix-web-audit-reliability --strict`, `git diff --check` y `docker compose -f compose.yml -f compose.local.yml config --quiet` finalizaron correctamente.
- Runtime: `/api/v1/version` respondió 200, contrato 1 y las seis capacidades esperadas; `/healthz` respondió `ok`. API, web y PostgreSQL local están saludables; `migrate` y `bootstrap-admin` finalizaron con código 0. PostgreSQL local confirma 17 migraciones aplicadas de 17 disponibles. Los endpoints protegidos de seguimientos, estado de biblioteca y administración respondieron 401 sin sesión, como corresponde.
- Antes de migrar se creó `artifacts/backups/before-web-audit-20261109.dump` con modo 0600; `pg_restore --list` pasó. SHA-256: `34e23650835b4049ee23f848f4f57156fbf492a952b6149721b270678a611a4a`. Se conservó el volumen PostgreSQL local; no se usó ni se modificó la base de Dokploy.
- Búsqueda: Cinemeta devolvió cinco resultados para «Matrix» en Explorar. La misma consulta en Biblioteca usó el catálogo IPTV y devolvió 87 resultados en esta instantánea local. Una petición de discovery fallida mostró la recuperación hacia Biblioteca.
- Interfaz: a 320, 390, 768 y 1440 px no se observó overflow horizontal del documento. En 320 px el primer resultado aparece alrededor de y=407 px. Los controles interactivos de la ficha móvil midieron al menos 44×44 px en la revisión anterior; al cerrar la ficha, el foco volvió al resultado seleccionado tras terminar la recarga de la lista.
- Live: pruebas secuenciales en Chromium headless, Linux, con la fuente IPTV local. Cada canal alcanzó y completó una observación de diez minutos; se salió de cada reproducción antes de abrir la siguiente. LA 1 HD: 10:14, dos esperas breves recuperadas, cero errores de vídeo. ANTENA 3 HD: 10:18, cinco esperas breves recuperadas, cero errores de vídeo. Un canal deportivo: 10:21, sin eventos waiting/stalled/error. Una selección adicional confirmó el cierre HTTP 204 del playback anterior antes de abrir el siguiente y un solo elemento de vídeo activo. Al salir de cada prueba se confirmó el cierre del playback y que no quedaba un elemento de vídeo.

Las pruebas Live cubren el intervalo de corte de 5–10 minutos comunicado por el usuario, pero no equivalen a una sesión de 30 minutos. En estos recorridos el fallo natural anterior no se reprodujo. La recuperación ante segmentos fallidos, manifiestos estancados y heartbeat perdido no se indujo aquí; tampoco se hicieron diez cambios rápidos de canal.

## Alcance pendiente

- No hubo sesión autenticada del usuario en producción. La prueba pública anterior solo confirmó que el sitio y health eran accesibles. Los canales y catálogo de producción no se probaron; el despliegue publicado sigue en la versión anterior hasta que se autorice una publicación y se verifique allí la salud.
- No se ejecutó zoom real del navegador al 200 %, Safari/iOS, dispositivo móvil físico ni Android TV con mando. 720 px se usó solo como aproximación de espacio reducido, no como sustituto de zoom real.
- La caída de Cinemeta fue simulada en el navegador local, no observada en el proveedor externo durante esta resolución.
- No se comprobó una interrupción controlada de 10/40/90 segundos, un timeout de heartbeat que nunca responda, recuperación por lease vencido ni diez cambios secuenciales.
- La estructura de Library/Player/CSS sigue teniendo deuda técnica documentada; se corrigieron las superficies auditadas sin refactorizar todos los componentes.
- No se hizo commit, push, merge, cambio en Dokploy ni despliegue. `origin/main` tiene Auto Deploy de producción según `docs/deployment.md`; el árbol de trabajo contiene cambios locales preexistentes y no se publicó.
