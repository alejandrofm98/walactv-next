# Proposal

## Why

Los subtítulos embebidos podían desfasarse o parpadear al convertir y no había forma de usar subtítulos externos cuando el archivo no traía una pista utilizable o el usuario prefería otra fuente.

## What Changes

- Corregir la línea de tiempo de los subtítulos embebidos en conversión: marcas WebVTT absolutas sin desplazar el reloj del HLS A/V, reconciliación estable de la pista sintética, actualización incremental de cues, cancelación de fetches obsoletos y conservación de la selección al cambiar audio, buscar o desactivar/reactivar.
- Añadir disposición real (`forced`/`default`) al inventario FFprobe y mostrar y preferir pistas forzadas con etiquetas claras.
- Integrar OpenSubtitles REST v1 de forma opcional y solo desde la API Go, con búsqueda por IDs/título, descarga SRT/WebVTT acotada, WebVTT normalizado, límites de tamaño, caducidad efímera y sin persistir archivos ni exponer credenciales.
- Permitir superponer subtítulos externos sobre reproducción directa, HLS o conversión sin abrir otra conexión al proveedor IPTV.

## Capabilities

### New Capabilities

- `vod-player-experience` (delta): subtítulos embebidos estables y subtítulos externos opcionales.

## Impact

API Go y web Angular; variables opcionales `OPENSUBTITLES_API_KEY`, `OPENSUBTITLES_USERNAME`, `OPENSUBTITLES_PASSWORD`; sin migraciones, servicios, puertos ni recursos nuevos. No se autoriza push ni despliegue.
