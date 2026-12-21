# Proposal

## Why

WalacTV ya envía a Trakt los eventos de reproducción, pero Inicio y el reproductor leen solo el progreso local. Por eso no muestran ni reanudan lo que la persona ya tiene guardado en Trakt. Al vincular una cuenta, Trakt debe ser la fuente canónica del progreso de películas y episodios, tanto para leer como para guardar.

## What Changes

- Añadir conexión a Trakt mediante autorización por código de dispositivo, con estado visible y opción para desconectar.
- Enviar eventos de inicio, pausa y fin de reproducción a Trakt cuando la cuenta esté conectada y exista una identidad de contenido válida.
- Leer el progreso guardado en Trakt y relacionarlo con las versiones disponibles del catálogo mediante IDs IMDb/TMDB verificados; para episodios, usar la serie y sus coordenadas de temporada y episodio.
- Usar Trakt para mostrar y reanudar el progreso mientras la cuenta esté conectada; usar el progreso local cuando no lo esté.
- Cifrar tokens y códigos temporales de autorización en PostgreSQL y refrescar los tokens de forma segura.
- Si Trakt no responde mientras está conectado, informar el error sin sustituir silenciosamente sus datos por progreso local.

## Capabilities

### New Capabilities

- `trakt-progress-sync`: vinculación de cuenta Trakt y registro de progreso personal de películas y episodios.

### Modified Capabilities

Ninguna.

## Impact

API Go, migración aditiva PostgreSQL, interfaz Angular de cuenta, reproductor y configuración de `TRAKT_CLIENT_ID` y `TRAKT_ENCRYPTION_KEY`. No requiere dependencias externas ni llamadas a Trakt por cada guardado local de progreso.
