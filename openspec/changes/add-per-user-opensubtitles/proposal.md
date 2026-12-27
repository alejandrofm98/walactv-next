# Proposal

## Why

La integración con OpenSubtitles se configuraba con credenciales globales del servidor y exigía buscar y elegir subtítulos manualmente en cada reproducción. Debe funcionar como Trakt: cada usuario conecta su cuenta desde Ajustes y el reproductor obtiene automáticamente el subtítulo adecuado para el capítulo.

## What Changes

- Añadir conexión/desconexión por usuario con `GET/POST/DELETE /api/v1/integrations/opensubtitles`, migración aditiva `035_opensubtitles_accounts.sql`, cifrado AES-256-GCM por usuario con `IPTV_ENCRYPTION_KEY`, verificación de login y tokens solo en memoria.
- Eliminar por completo las credenciales globales de servidor: cada usuario introduce su clave API, usuario y contraseña en Ajustes, cifrados por usuario.
- Añadir `POST /api/v1/playbacks/{id}/subtitles/auto`: elige un subtítulo del idioma preferido y reutiliza una caché acotada por usuario+identidad de película/episodio+idioma para versiones o pistas de audio del mismo capítulo.
- El reproductor intenta la carga automática al iniciar una película o episodio sin subtítulo activo y conserva la búsqueda manual en el menú de pistas.
- Añadir la tarjeta de conexión OpenSubtitles en Ajustes → Cuenta similar a Trakt.

## Impact

API Go, web Angular y migración aditiva 035; sin servicios, puertos ni recursos nuevos. Los subtítulos externos siguen sin persistirse en disco/PostgreSQL. No se autoriza push ni despliegue.
