# Proposal

## Why

La aplicación ya conecta proveedores mediante la API Xtream y reproduce HLS `.m3u8`, pero no acepta una lista M3U/M3U8 como fuente independiente. Muchos proveedores ofrecen una URL de lista (`#EXTM3U`) con canales, películas y series; el usuario quiere poder elegir entre Xtream y lista M3U sin depender de convertir o mantener otra aplicación.

## What Changes

- Añadir selector «Xtream» / «Lista M3U/M3U8» en el formulario de conexión y enviar `{sourceType:"m3u", playlistUrl}` al API.
- Validar la URL pública de la lista con la misma política SSRF, allowlist opcional, redirecciones de mismo origen y límites; obtener la playlist completa solo en segundo plano.
- Parsear `#EXTM3U`, `#EXTINF`, `#EXTGRP`, `tvg-id`, `tvg-name`, `tvg-logo` y `group-title`; clasificar directo, películas y series de forma best-effort por grupo, extensión y patrones de temporada/episodio.
- Guardar las URLs de streaming cifradas por entrada y los episodios M3U en PostgreSQL mediante la migración aditiva 020; publicar generaciones completas y conservar búsqueda, biblioteca, metadatos y reproducción.
- Mantener Xtream sin regresiones y no usar la API `player_api.php` para fuentes M3U; la guía de directo de M3U responde `unsupported`.

Fuera de alcance: subir archivos de lista, M3U sin cabecera/extensión reconocible, agrupación perfecta de series sin patrón de episodio, EPG XMLTV, M3U arbitraria con redirecciones entre orígenes, reconexión/actualización de credenciales M3U desde la UI.

## Capabilities

### New Capabilities

- `m3u-playlist-sources`: fuentes de lista M3U/M3U8 con catálogo clasificado best-effort, secretos cifrados y reproducción autorizada.

### Modified Capabilities

Ninguna.

## Impact

API Go (parser M3U, sincronización, persistencia, playback y episodios), migración PostgreSQL aditiva `020`, Angular (selector y formulario), documentación y pruebas. No cambia el esquema Xtream ni requiere servicios o variables obligatorias nuevas. No se ejecuta borrado/reset de datos ni despliegue.
