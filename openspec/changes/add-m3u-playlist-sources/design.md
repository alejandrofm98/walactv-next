# Design

## Context

Las fuentes Xtream usan `player_api.php` para categorías y elementos y construyen la URL de medios con origen, usuario y contraseña. La persistencia Xtream guarda un secreto cifrado y publica generaciones en `source_catalog_entries`, pero no guarda la URL concreta de cada medio. Los episodios Xtream se consultan bajo demanda y se indexan en `source_catalogs` para resolver destinos de biblioteca.

Una lista M3U/M3U8 no tiene IDs de proveedor ni una API de episodios: cada entrada contiene una URL privada y su clasificación depende de la etiqueta `group-title` y del título. Por eso el diseño mantiene Xtream intacto y añade un camino M3U con almacenamiento propio.

## Goals / Non-Goals

**Goals:** conectar una lista pública M3U/M3U8 desde la web, sincronizarla en segundo plano, clasificar directo/películas/series best-effort, guardar URLs de medios cifradas y permitir catálogo, episodios y reproducción con las mismas garantías de aislamiento y SSRF.

**Non-Goals:** soporte perfecto de cualquier variante M3U, subida de archivos, EPG XMLTV, parseo de listas HLS de un solo título como catálogo, redirecciones de control entre orígenes o cambios de facturación/proveedor.

## Decisions

1. **Tipo de fuente y secreto compatible.** `CreateSource` acepta `sourceType: "xtream" | "m3u"`; omitido equivale a Xtream y conserva `playlistUrl` legacy. El secreto cifrado añade `kind` opcional: los secretos antiguos sin `kind` se interpretan como Xtream. `source.PlaylistURL` guarda la URL canónica M3U; `Base` guarda su origen y usuario/contraseña quedan vacíos. La identidad y huella M3U se derivan con HMAC del origen y hash de la URL canónica; nunca se guarda la URL en claro ni se devuelve en `Source`.
2. **Validación y límites.** La URL M3U debe ser HTTP(S) pública, sin userinfo, fragmento ni zona IPv6, con puerto de control permitido (`IPTV_PROVIDER_PORTS` opcional). El alta hace una sonda acotada (256 KiB) con el cliente de control: cabecera `#EXTM3U` y al menos una entrada con URL de medios sintácticamente válida. La sincronización usa el cliente de catálogo con límite de 256 MiB, 500.000 entradas, 120 s por petición y 10 min de trabajo; las entradas con URL inválida se omiten. Se conservan allowlist opcional, DNS/IP pública, conexión fijada, proxy desactivado y redirección solo al mismo origen.
3. **Parser y clasificación best-effort.** Se soportan `#EXTM3U`, `#EXTINF` (título tras la coma, atributos `tvg-id`, `tvg-name`, `tvg-logo`, `group-title`), `#EXTGRP` y líneas de URL. Una entrada con patrón de episodio (`S01E02`, `1x02`, `Temporada 1 Capítulo 2`, `T1 E2`) se convierte en episodio de una serie agrupada por título limpio y coordenadas temporada/episodio; grupo de directo o ausencia de señales VOD la clasifica como directo; grupo de películas/VOD, extensión `mp4`/`mkv`/`avi` o año/calidad visible la clasifica como película. Si no hay patrón de episodio, una entrada de grupo «Series» no inventa coordenadas y cae a la clasificación de vídeo/directo.
4. **IDs estables y categorías numéricas.** Los IDs de catálogo y categorías se derivan de SHA-256 truncado a decimal (≤29 dígitos) para cumplir la validación numérica existente. Categorías por `group-title` y tipo; IDs de película/directo por título/grupo/año (o `tvg-id` en directo) con hash de URL solo como desempate de colisiones; series por título normalizado; episodios por serie+temporada+episodio con desempate por URL. Así los `contentKey` sobreviven a cambios de orden de la lista.
5. **Persistencia aditiva.** La migración `020` añade `stream_ciphertext` a `source_catalog_entries` y crea `source_catalog_episodes` (por generación, serie, temporada y episodio). Las URLs se cifran con AES-256-GCM usando AAD de usuario/fuente/tipo/ID; el catálogo público y `source_catalogs` no contienen URLs ni tokens. La sincronización M3U publica generaciones completas, conserva la generación anterior ante fallo y limpia generaciones viejas; los episodios se sirven desde la tabla y se indexan para biblioteca/progreso.
6. **Reproducción y funciones no aplicables.** Playback M3U usa la URL descifrada de la entrada o episodio y valida origen, puertos y proxy igual que Xtream; no fuerza `m3u8` en directo si la URL declara otra extensión. La guía de directo M3U responde `unsupported` sin llamar al proveedor. El escaneo automático de episodios de series M3U lee los episodios guardados en lugar de `player_api.php`. La renovación de credenciales M3U no se expone: se elimina y conecta otra lista.

## Risks / Trade-offs

- La clasificación M3U es heurística y puede fallar en listas con nombres atípicos; se documentan patrones y se prefiere no inventar episodios.
- Un título/URL de lista puede contener tokens privados; se cifra en secreto y en URLs de medios, se excluye de respuestas/catálogo/logs y las pruebas revisan que no aparezca en claro.
- La tabla de episodios M3U añade datos; la migración es aditiva y un rollback de imagen la ignora.
- Una lista enorme puede tardar; se aplican los límites de catálogo existentes y el estado queda en `syncing`/`error` saneado.

## Migration Plan

1. Aplicar `020_m3u_playlist_sources.sql` con `walactv migrate` antes de iniciar el API nuevo; no modifica filas existentes.
2. Las fuentes Xtream guardadas siguen descifrándose (kind vacío) y funcionando; las M3U nuevas usan el mismo secreto cifrado con `kind:"m3u"`.
3. Rollback de imagen: conservar tablas/columnas; la imagen anterior ignora las fuentes M3U y sigue sirviendo Xtream. No ejecutar `DROP` ni reset de datos.

## Open Questions

Ninguna bloqueante. El formato exacto de la lista del proveedor se confirmará al probar en local; si usa puerto personalizado se configurará `IPTV_PROVIDER_PORTS`.
