# Propuesta: sesiones persistentes para Android TV

## Problema

La sesión web caduca a los 30 minutos de inactividad y 12 horas absolutas. Un cliente Android TV nativo necesita conservar la sesión entre usos sin guardar la contraseña en el dispositivo y el usuario debe poder revocar un televisor perdido o compartido desde Cuenta. El contrato actual exige `Origin` exacto en login y mutaciones, por lo que el cliente nativo enviará el origen configurado de la aplicación.

## Alcance

- Añadir `POST /api/v1/auth/device` para iniciar sesión desde Android TV con `username`, `password` y `deviceName`. Reutiliza la validación, bcrypt y limitación de intentos del login, crea una sesión de tipo `device` con inactividad de 30 días y caducidad absoluta de 180 días, y entrega la misma cookie `walactv_session` y `csrfToken`.
- Mantener `POST /api/v1/auth/login` sin cambios para la web: sesión de 30 minutos de inactividad y 12 horas absolutas.
- Migración aditiva `034_device_sessions.sql`: identificador opaco único por sesión, tipo `web|device` y nombre de dispositivo saneado. Las sesiones existentes y las inserciones de la imagen anterior siguen siendo válidas mediante valores por defecto.
- Añadir `GET /api/v1/account/sessions` para listar las sesiones activas propias sin exponer tokens ni cookies y marcar la sesión actual.
- Añadir `DELETE /api/v1/account/sessions/{id}` para revocar una sesión propia de inmediato. La revocación cancela streams, playbacks y trabajo en memoria asociado a esa sesión, sin afectar a otras sesiones, fuentes ni catálogo; una sesión ajena responde 404.
- Añadir «Sesiones y dispositivos» en Cuenta web para ver las sesiones activas y cerrar otras sesiones.
- Anunciar la capacidad `device-sessions` en `GET /api/v1/version`, documentar el uso nativo de cookie, `Origin` y CSRF en `docs/api-contract.md`, y cubrir el flujo con pruebas deterministas.

## Fuera de alcance

- La app Android TV y su interfaz, que viven en un repositorio nuevo.
- «Recordarme» o sesiones persistentes para navegadores web.
- Tokens JWT/OAuth, registro público, recuperación de contraseña o administración de dispositivos de otros usuarios por un administrador.
- Cambiar la caducidad de las sesiones web existentes.
- Publicación, despliegue o migración de producción.
