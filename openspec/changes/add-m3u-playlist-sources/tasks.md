# Tasks

## 1. Parser, URL y cifrado M3U

- [x] 1.1 Implementar validación/normalización de URL M3U, identidad de fuente, parser acotado `#EXTM3U/#EXTINF/#EXTGRP`, clasificación directo/película/serie e IDs/categorías numéricas deterministas.
- [x] 1.2 Añadir cifrado/descifrado AES-GCM de URLs de medios M3U y persistencia de `kind` en el secreto de fuente con compatibilidad para secretos Xtream existentes.

## 2. Persistencia, sincronización y reproducción

- [x] 2.1 Añadir migración aditiva `020_m3u_playlist_sources.sql` con `stream_ciphertext` y tabla de episodios M3U; integrar limpieza y publicación de generaciones.
- [x] 2.2 Implementar sincronización M3U en segundo plano, episodios persistidos, escaneo automático compatible, guía `unsupported` y reproducción M3U descifrada en memoria/DB.
- [x] 2.3 Añadir pruebas deterministas de parser/clasificación/SSRF/cifrado y prueba PostgreSQL aislada de sincronización, generaciones, restauración, episodios y playback.

## 3. Web y documentación

- [x] 3.1 Añadir selector Xtream / Lista M3U/M3U8, campo URL y textos de privacidad/eliminación; actualizar cliente API y build Angular.
- [x] 3.2 Actualizar README, contrato API, despliegue, `.env.example` y OpenSpec con alcance M3U, riesgos y límites; ejecutar build Go, pruebas con race, build web, Compose y `git diff --check` sin tocar producción ni borrar datos.
