# Design

## Context

Las sesiones se guardan en `sessions` con `token_hash`, `user_id`, `idle_expires_at`, `absolute_expires_at` y `created_at`. El middleware `auth` busca la cookie `walactv_session`, valida ambos vencimientos y deriva el CSRF con HMAC del token. Las mutaciones exigen `Origin` exacto a `APP_ORIGIN` y `X-CSRF-Token`. El logout actual borra la fila y limpia estado en memoria del usuario; el restablecimiento de contraseña ya borra todas las sesiones del usuario.

El cliente Android TV no conserva contraseña: necesita una sesión de larga duración y una forma de revocarla desde la web. La API seguirá siendo compatible con la web y con la imagen anterior durante un rollback.

## Goals / Non-Goals

**Goals:** login de dispositivo con caducidad larga, listado y revocación por sesión desde Cuenta, limpieza acotada de reproducciones de la sesión revocada, migración aditiva y compatibilidad con el login web.

**Non-Goals:** cambiar el esquema de autenticación por cookie/CSRF, añadir JWT, modificar la caducidad web, implementar la app Android TV o gestionar sesiones desde administración.

## Decisions

1. **Reutilizar `sessions` y la cookie existente.** No se añade una tabla de tokens paralela. La migración fina `034_device_sessions.sql` añade:
   - `id text NOT NULL DEFAULT gen_random_uuid()::text` con índice único, para que las filas existentes y las inserciones de la imagen anterior tengan identificador sin cambiar su SQL.
   - `session_kind text NOT NULL DEFAULT 'web' CHECK (session_kind IN ('web','device'))`.
   - `device_name text NOT NULL DEFAULT ''` (nombre saneado de 1–80 caracteres solo para `device`; vacío en `web`).

   El login web nuevo guarda `web` y el login de dispositivo `device`. La API vieja ignora las columnas nuevas y puede seguir insertando sesiones gracias a los valores por defecto.

2. **Login de dispositivo `POST /api/v1/auth/device`.** Acepta `{username,password,deviceName}`. `deviceName` se recorta y valida entre 1 y 80 caracteres sin caracteres de control; inválido responde 400. Aplica `validOrigin`, el mismo limitador de intentos y la misma comparación bcrypt con hash dummy que `POST /auth/login`. Crea la sesión con `kind='device'`, `idle_expires_at=now+30d` y `absolute_expires_at=now+180d`, y responde 200 con `{user,csrfToken,session:{id,kind:"device",deviceName,createdAt,expiresAt}}`. La cookie `walactv_session` mantiene `HttpOnly`, `SameSite=Strict`, `Path=/`, `Secure` con HTTPS y `Expires` igual al vencimiento absoluto. El cliente nativo envía `Origin` igual a `APP_ORIGIN` y conserva la cookie en su almacén cifrado; las mutaciones siguen usando `X-CSRF-Token`.

3. **TTL y renovación de sesión de dispositivo.** Las constantes `deviceSessionIdleDuration=30*24h` y `deviceSessionAbsoluteDuration=180*24h` viven en Go. El middleware renueva `idle_expires_at` sin superar el absoluto. Para evitar un `UPDATE` por petición en TV, la renovación de dispositivo solo escribe cuando el margen restante baja de 29 días (como máximo una escritura diaria por sesión activa); la sesión web conserva su comportamiento actual de 30 minutos/12 horas. `auth` pasa a seleccionar también `id` y `session_kind` para marcar la sesión actual y enrutar la lógica de vencimiento.

4. **Listado de sesiones `GET /api/v1/account/sessions`.** Requiere cookie. Devuelve solo sesiones propias no vencidas (`idle_expires_at > now()` y `absolute_expires_at > now()`): `{sessions:[{id,kind,deviceName?,createdAt,expiresAt,current}]}`. Omite `token_hash`, cookie y cualquier secreto; incluye sesiones web y de dispositivo, ordena primero las de dispositivo y luego por creación descendente, y limita la respuesta a 100 entradas. `current` compara el identificador con la sesión autenticada. No crea ni modifica filas.

5. **Revocación `DELETE /api/v1/account/sessions/{id}`.** Requiere cookie y CSRF/Origin. Borra por `id` y `user_id` de la sesión autenticada; si no existe responde 404 `SESSION_NOT_FOUND` sin distinguir sesiones ajenas. Al confirmar el borrado llama a una limpieza acotada por `token_hash` de la sesión revocada: purga la caché de guía de esa sesión, invalida sus contextos de exploración/versiones y cancela los playbacks creados por esa sesión (se guarda el hash de sesión en el playback en memoria al crearlo). No elimina fuentes, catálogo, progreso, favoritos ni otras sesiones del usuario. Si la sesión revocada es la actual, además borra la cookie. El logout existente y el restablecimiento de contraseña mantienen su comportamiento y siguen revocando todas las sesiones cuando corresponde.

6. **Cuenta web.** La sección Cuenta añade «Sesiones y dispositivos» con la sesión actual marcada y un botón para cerrar sesión en cada sesión ajena. Muestra nombre de dispositivo, tipo (dispositivo/navegador) y fecha de caducidad; no muestra tokens. Confirma antes de revocar, actualiza la lista tras éxito y muestra error con reintento si falla.

7. **Contrato y capacidad.** `GET /api/v1/version` añade `device-sessions`. `docs/api-contract.md` documenta login de dispositivo, listado, revocación y el patrón de cliente nativo (cabecera `Origin`, cookie persistente, CSRF en mutaciones, recarga de `/auth/me` al reanudar). El cliente Android TV comprobará la capacidad y solo usará `/auth/device` si está presente.

## Risks / Trade-offs

- Una sesión de dispositivo de 180 días amplía la ventana de un token robado; se compensa con nombre visible, revocación inmediata desde Cuenta, limpieza de playbacks y revocación total al cambiar contraseña. El token se guarda solo como hash en PostgreSQL y cifrado en el dispositivo.
- El rollback de imagen: la imagen anterior ignora las columnas nuevas y sigue validando sesiones de dispositivo por sus vencimientos largos. Antes de un rollback operativo debe revocarse la sesión de dispositivo o cambiarse la contraseña; no se ejecuta `DROP`.
- El limitador de login sigue siendo en memoria con `API_REPLICAS=1`; el login de dispositivo comparte ese limitador y no requiere Redis.
- La renovación diferida de inactividad puede alargar hasta un día el vencimiento efectivo; nunca supera el absoluto de 180 días.

## Migration Plan

1. Aplicar `034_device_sessions.sql` con `walactv migrate` antes de iniciar el API nuevo; no modifica filas existentes y usa valores por defecto compatibles con la imagen anterior.
2. Desplegar API Go con endpoints y middleware actualizados; la web sigue usando `/auth/login` sin cambios.
3. Añadir la sección de sesiones en Cuenta web.
4. Rollback de imagen: conservar columnas y filas; revocar sesiones de dispositivo activas si se vuelve a una versión que no conoce la limpieza acotada.

## Open Questions

Ninguna bloqueante. El nombre visible del dispositivo lo propone la app Android TV (por ejemplo «Android TV») y el usuario puede editarlo antes de iniciar sesión.
