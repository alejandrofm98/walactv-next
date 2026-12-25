# Spec Delta

## Purpose

Permite conectar una lista IPTV M3U/M3U8 pública como alternativa a Xtream, conservando cifrado de URLs, catálogo con directo/películas/series best-effort, búsqueda, episodios y reproducción autorizada.

## ADDED Requirements

### Requirement: Alta de fuente M3U/M3U8
El sistema SHALL permitir a un usuario autenticado conectar una lista pública mediante `sourceType:"m3u"` y `playlistUrl`, validando URL HTTP(S), allowlist opcional, puerto permitido, DNS/IP pública, redirecciones de mismo origen y cabecera `#EXTM3U` con al menos una entrada válida. SHALL cifrar la URL de la lista y no exponerla en respuestas, logs ni catálogo.

#### Scenario: Lista válida desde la web
- **WHEN** el usuario elige «Lista M3U/M3U8» e introduce una URL pública que devuelve una playlist con cabecera y entradas
- **THEN** la API valida la lista, guarda la fuente cifrada con tipo M3U y responde 201 sin incluir la URL ni tokens

#### Scenario: URL o contenido rechazado
- **WHEN** la URL usa esquema no permitido, userinfo, fragmento, host privado/excluido, puerto no habilitado o contenido sin cabecera/entradas
- **THEN** la API rechaza el alta con error saneado sin abrir destinos prohibidos ni reflejar la URL o credenciales

### Requirement: Catálogo M3U clasificado
El sistema SHALL sincronizar la playlist completa en generaciones, parsear `#EXTINF`/`#EXTGRP`, crear categorías por `group-title` y clasificar directo, películas y series best-effort por grupo, extensión y patrones de temporada/episodio. SHALL mantener límites de tamaño/entradas y conservar la última generación completa si falla una actualización.

#### Scenario: Lista con directo, película y serie
- **WHEN** la lista contiene canales en grupos de directo, películas con extensión/año y episodios `S01E02` o `1x02`
- **THEN** el catálogo publicado separa directo, película y series/episodios con IDs numéricos estables y permite búsqueda/filtros por categoría

#### Scenario: Lista inválida o demasiado grande
- **WHEN** la descarga falla, la cabecera es inválida o se superan los límites de respuesta/entradas
- **THEN** el estado queda en error saneado y no se publica una generación parcial

### Requirement: Secretos y reproducción M3U
El sistema SHALL cifrar cada URL de streaming en PostgreSQL y SHALL permitir reproducir entradas y episodios M3U solo tras autorizar cookie, usuario, catálogo vigente y reglas de medios existentes, sin exponer la URL upstream.

#### Scenario: Reproducción de película/episodio M3U
- **WHEN** el propietario abre una película o episodio de su fuente M3U vigente
- **THEN** la API descifra la URL, valida destino público/puertos y devuelve una URL opaca `/api/v1/media/...` que sirve el medio y oculta el origen

#### Scenario: Reinicio y restauración
- **WHEN** la API se reinicia con la clave original y una fuente M3U guardada
- **THEN** la fuente y su generación activa se restauran solo para el propietario y las URLs de medios siguen protegidas

#### Scenario: Eliminación o renovación de fuente
- **WHEN** el propietario elimina la fuente M3U
- **THEN** se borran secreto, catálogo y episodios asociados y no reaparecen al iniciar sesión

### Requirement: Compatibilidad con Xtream y funciones no aplicables
El sistema SHALL mantener el alta, catálogo y reproducción Xtream sin cambios de contrato y SHALL devolver guía `unsupported` para M3U sin llamar a la API Xtream.

#### Scenario: Xtream existente
- **WHEN** una cuenta Xtream se conecta con `serverUrl`/usuario/contraseña o con el contrato legacy
- **THEN** su comportamiento de catálogo, episodios, metadatos y playback permanece igual

#### Scenario: Guía de canal M3U
- **WHEN** el usuario solicita la guía de un canal de una fuente M3U
- **THEN** responde `status:"unsupported"` sin contactar con `player_api.php`
