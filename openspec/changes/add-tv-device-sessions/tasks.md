# Tasks

## 1. Esquema y modelo de sesión

- [x] 1.1 Añadir migración aditiva `034_device_sessions.sql` con `id` único por defecto, `session_kind` (`web|device`) y `device_name`, compatible con filas existentes e inserciones de la imagen anterior.
- [x] 1.2 Extender el modelo `session` y el middleware `auth` con id, tipo, nombre de dispositivo y renovación de inactividad de 30 días/180 días para `device`, manteniendo 30 minutos/12 horas para `web`.

## 2. Endpoints de dispositivo y revocación

- [x] 2.1 Implementar `POST /api/v1/auth/device` con validación de nombre, origen, bcrypt, limitación de intentos compartida, cookie de 180 días y respuesta con `csrfToken` y sesión saneada.
- [x] 2.2 Implementar `GET /api/v1/account/sessions` y `DELETE /api/v1/account/sessions/{id}` con propiedad, CSRF, 404 para ajenas y limpieza acotada por sesión de playbacks, guía y contextos en memoria.
- [x] 2.3 Guardar el hash de sesión en cada playback en memoria y centralizar la revocación de una sesión sin borrar fuentes, catálogo, progreso ni otras sesiones; conservar logout y restablecimiento de contraseña.
- [x] 2.4 Añadir `device-sessions` a las capacidades de `/api/v1/version`.

## 3. Web y documentación

- [x] 3.1 Añadir «Sesiones y dispositivos» en Cuenta web con sesión actual marcada, lista sin secretos, confirmación y cierre de sesiones ajenas y manejo de errores.
- [x] 3.2 Actualizar `docs/api-contract.md` con los endpoints, TTL, modelos y patrón de cliente nativo (Origin, cookie persistente, CSRF y `/auth/me`); actualizar `docs/deployment.md` con la nota de migración/rollback.

## 4. Verificación

- [x] 4.1 Añadir pruebas Go de login de dispositivo (TTL, cookie, validación, límite), listado, revocación propia/ajena/actual, limpieza acotada, restablecimiento de contraseña y compatibilidad de esquema.
- [x] 4.2 Ejecutar pruebas Go con `-race`, build web, migraciones locales aisladas y `git diff --check`; no tocar producción ni datos reales.
