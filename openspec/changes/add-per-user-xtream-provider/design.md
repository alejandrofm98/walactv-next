# Design

## Context

La API ya consume la API Xtream (`player_api.php`) para validar la cuenta, obtener categorías, directo, películas, series y EPG. El alta web actual envía solo `{username,password}` y el servidor construye `/get.php` a partir de `IPTV_PROVIDER_URL`. El secreto cifrado ya guarda `OriginalURL`, `Base`, `Username` y `Password`, por lo que no se necesita migración de esquema para admitir un origen distinto por usuario. El control limita puertos a HTTP:80 y HTTPS:443, mantiene origen fijo en redirecciones y valida DNS/IP pública en cada conexión. Los medios tienen su propia lista de puertos y validación pública por procedencia.

El usuario eligió: servidor introducido desde la web por cuenta, reinicio de datos tanto local como de producción, y no sabe todavía si su nuevo proveedor usa un puerto distinto de 80/443.

## Goals / Non-Goals

**Goals:** permitir que cualquier cuenta autenticada conecte un proveedor Xtream público introduciendo servidor, usuario y contraseña; conservar cifrado, aislamiento, validación SSRF y compatibilidad de API; permitir puertos Xtream personalizados mediante configuración explícita sin ampliar la política por defecto; definir el reinicio local y productivo de forma reproducible y sin exponer secretos.

**Non-Goals:** aceptar M3U sin API Xtream; convertir la API en proxy libre; permitir hosts o IP privadas; cambiar el formato cifrado, las claves o el esquema; migrar usuarios/fuentes legacy; configurar backups o ejecutar por sí solo el borrado de producción.

## Decisions

1. **Contrato de alta y renovación.** `POST /sources` y `PUT /sources/{id}/credentials` aceptan `{serverUrl, username, password}`. El servidor valida el origen, lo normaliza y construye internamente la URL `/get.php` con las credenciales; nunca devuelve ni registra `serverUrl` ni credenciales. Si `serverUrl` falta, se conserva el contrato anterior `{username,password}` con `IPTV_PROVIDER_URL` y el contrato legacy `{playlistUrl}`. Mezclar campos de alta incompatibles produce 400 saneado. El secreto cifrado y el esquema existente se conservan sin cambios.
2. **Validación del servidor.** Se acepta solo HTTP o HTTPS, host no vacío, sin userinfo, ruta (salvo `/` final), query, fragmento ni zona IPv6. Se aplica `IPTV_ALLOWED_HOSTS` si contiene hosts y se mantienen la resolución DNS pública, conexión fijada a IP validada, proxy desactivado, redirecciones solo al mismo origen (esquema, host y puerto exactos) y límites de tiempo/tamaño. Se mantiene la identidad de cuenta actual (origen normalizado + usuario); cambiar servidor o usuario responde `409 SOURCE_ACCOUNT_CHANGED` y exige eliminación/sustitución explícita para no mezclar catálogos.
3. **Puertos opcionales del proveedor.** `IPTV_PROVIDER_PORTS` es una lista CSV opcional de puertos 1024–65535. Vacía conserva exactamente la política actual de control y medios. Con valores, cada puerto se suma a los puertos permitidos para control del proveedor y para medios/raíz derivados, con la misma validación pública y origen fijo. Un valor inválido impide arrancar la API con error saneado. Esto evita asumir el puerto del proveedor nuevo y deja la ampliación bajo control administrativo.
4. **Formulario web.** Añadir el campo obligatorio «Servidor Xtream» antes de usuario y contraseña, con ayuda breve para introducir el origen tal como lo da el proveedor, sin credenciales. La llamada web envía `serverUrl`; los errores se muestran con el contrato saneado existente, se limpia la contraseña tras fallo y no se conserva el servidor en almacenamiento local. Actualizar textos de privacidad y de eliminación de fuente para mencionar servidor y credenciales cifradas.
5. **Compatibilidad y rollback.** Las fuentes guardadas y sus secretos siguen siendo válidos; las que usaban el origen de entorno continúan funcionando. La imagen anterior puede ignorar el campo nuevo y usar su contrato previo; las fuentes en puerto personalizado requerirán la configuración nueva en la imagen nueva. No se ejecutan migraciones ni cambios de datos durante el despliegue.
6. **Reinicio de datos separado.** Primero se valida el cambio en local con base aislada. Para local: detener el stack, eliminar solo el volumen local con `down -v`, actualizar variables privadas sin exponerlas, reconstruir, ejecutar migraciones/bootstrap y conectar el proveedor nuevo desde la web. Para producción: tras autorización y verificación de destino (`WEB NEXT`/`DB NEXT`, sin backups), detener el servicio, vaciar o recrear únicamente `DB NEXT`, ajustar variables privadas, desplegar el commit validado, comprobar `migrate`/`bootstrap-admin`/salud/login y conectar el proveedor nuevo en una ventana controlada. No se documentan valores secretos. El borrado productivo no lo ejecuta este cambio por sí mismo.

## Risks / Trade-offs

- **Host aportado por el usuario:** amplía el conjunto de proveedores alcanzables, pero conserva validación pública por conexión, allowlist opcional, origen fijo y límites; no acepta redes privadas.
- **Puertos adicionales:** aumentan la superficie de conexión saliente; por eso son opt-in, se limitan a 1024–65535 y no cambian la política por defecto.
- **Cambio de proveedor con mismo usuario:** se trata como cuenta distinta si cambia el origen; la persona debe eliminar la fuente anterior explícitamente, evitando catálogos mezclados.
- **Reset de producción irreversible:** `DB NEXT` no tiene copias configuradas y se borrarán usuarios, catálogos, biblioteca y vínculos Trakt; se requiere confirmación específica antes de ejecutarlo.
- **Puerto desconocido del proveedor nuevo:** si la conexión falla por puerto, se activará `IPTV_PROVIDER_PORTS` con el puerto indicado en el panel del proveedor y se reintentará la conexión.

## Migration Plan

1. Implementar y probar API/web con proveedores simulados; no requiere migración de base de datos.
2. Reiniciar únicamente el entorno local con volumen nuevo y verificar conexión/catálogo/reproducción del proveedor nuevo de forma secuencial.
3. Con autorización y destino confirmados, publicar el commit validado y ejecutar el reinicio de `DB NEXT` en una ventana controlada, verificando migrador, bootstrap, salud, login y nueva fuente.
4. Rollback de imagen: conservar el esquema y los secretos; volver a la imagen anterior si se requiere, sin borrar tablas. Repetir el reset solo con autorización expresa.

## Open Questions

Ninguna bloqueante. El puerto real del proveedor nuevo se confirma al comprobar su panel o al primer intento de conexión; si es personalizado se configurará `IPTV_PROVIDER_PORTS` sin registrar la URL privada.
