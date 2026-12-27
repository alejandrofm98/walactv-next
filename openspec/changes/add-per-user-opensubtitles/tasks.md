# Tasks

- [x] 1.1 Migraciones 035/036 y almacén PostgreSQL de credenciales por usuario (incluida clave API personal opcional) con cifrado/AAD y aislamiento.
- [x] 1.2 Endpoints `GET/POST/DELETE /integrations/opensubtitles`, verificación de login, tokens en memoria, errores sanitizados.
- [x] 1.3 Refactorizar búsqueda/descarga para usar solo cuenta conectada y eliminar credenciales globales.
- [x] 2.1 Caché acotada por identidad/idioma y endpoint de carga automática con selección por preferencia.
- [x] 2.2 Reproducción automática en cliente y conservación entre versiones/cambios de audio.
- [x] 2.3 Tarjeta de conexión OpenSubtitles en Ajustes → Cuenta con estado, formulario y desconexión.
- [x] 3.1 Pruebas Go deterministas, build/typecheck web, arnés Chromium de ajustes y reproducción automática, migración local y documentación.
