# Proposal

## Why

La portada mostraba filas de estreno y categorías con contenido de varios idiomas aunque Ajustes tuviera un idioma configurado, y no permitía elegir uno o varios idiomas solo para Inicio. Además, el catálogo clasificaba como `und` miles de títulos con prefijos de país/idioma del proveedor (`EN -`, `DE  -`, `4K-AR -`, `PT/BR -`), y el usuario quiere ver la calidad del canal, los fps y el formato de vídeo/audio en canales, películas y series.

## What Changes

- Añadir a Inicio un selector de idioma de portada con opción «Usar idioma de Ajustes» (incluye la variante genérica `es` en cuentas españolas) o selección múltiple de idiomas del catálogo, persistida por usuario. Todas las filas (Cinemeta, estrenos y categorías del proveedor) se consultan y filtran por los idiomas activos.
- Mejorar la inferencia de idioma del catálogo: prefijos de título y categoría con espacios (`EN  - `, `4K-FR-HDR - `, `PT/BR - `, `AF-EN - `), códigos de país/idioma (`DE`, `FR`, `GR`, `IR`, `IN`, `AL`, `NL`, `SE`, `IT`, `TR`, `PL`, `RU`, `KU`, `AR`, `RO`, `IL`, `PH`, `DK`, `PK`, `BG`, `QC`, `LA`, `BR`, `JP`, `NO`, `IS`, `BN`, `MT`...) y nombres completos en categorías (`SVENSKA`, `KURDISH`, `FRANÇAIS`...), sin confundir prefijos de calidad/plataforma ni palabras normales del título.
- Mostrar calidad inferida (8K/4K/FHD/HD/SD) en carteles de canales y VOD, guía TV y ficha; y chips técnicos en el reproductor (calidad, resolución, fps medidos, códec de vídeo/audio y contenedor), con `video` opcional en la inspección FFprobe de pistas.

Fuera de alcance: re-sincronizar automáticamente catálogos ya guardados (el cambio de inferencia se aplica en la próxima sincronización/actualización del catálogo); codecs de audio de archivos locales sin inspección FFprobe habilitada.

## Capabilities

### New Capabilities

- `home-language-filter`: selección única o múltiple de idiomas para las filas de Inicio.
- `media-technical-info`: calidad, resolución, fps, códecs y contenedor visibles en catálogo y reproductor.

### Modified Capabilities

- `catalog-navigation`: inferencia de idioma desde prefijos de país/idioma del proveedor.

## Impact

API Go: `discovery_catalog.go` (inferencia de idioma), `vod_tracks.go` (resumen de vídeo FFprobe). Web Angular: `library.component.ts` (carga de Inicio multi-idioma), `library-home-languages.component.*`, `library.component.html`, `library-catalog`, `library-live-guide`, `library-detail`, `media-info.ts`, `player.component.*`. Documentación: `DESIGN.md`, `docs/api-contract.md`. Sin migraciones.
