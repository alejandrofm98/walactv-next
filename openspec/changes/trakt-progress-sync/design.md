# Design

## Context

El reproductor guarda el avance cada 15 segundos mediante `PUT /api/v1/progress`. Las películas y series están en `source_catalog_entries`; las identidades IMDb/TMDB y las coordenadas de episodio ya se resuelven y persisten por usuario. La API usa una réplica y ejecuta migraciones aditivas antes de arrancar.

## Goals / Non-Goals

**Goals:** enlazar una cuenta Trakt por usuario; usar su lista de reproducción pausada para mostrar y reanudar películas y episodios; escribir allí los eventos de reproducción; mantener el progreso local como fuente cuando Trakt no está conectado.

**Non-Goals:** importar todo el historial de Trakt, buscar IDs de forma aproximada, compartir cuentas Trakt entre usuarios o convertir Trakt en requisito para ver contenido.

## Decisions

- Usar el flujo OAuth de código de dispositivo: permite probar en `localhost` y encaja con una aplicación de reproducción. El navegador abre la página de verificación y muestra el código; el servidor espera autorización respetando el intervalo de Trakt.
- Configurar solo `TRAKT_CLIENT_ID` en la aplicación. Los tokens de acceso, refresco y códigos de dispositivo se cifran con AES-GCM usando `TRAKT_ENCRYPTION_KEY`, distinta de la clave IPTV. PostgreSQL guarda una fila por cuenta y una autorización temporal por usuario.
- Vincular la identidad durante la creación del playback consultando las resoluciones vigentes del catálogo. Películas usan IMDb/TMDB; episodios usan la identidad verificada de la serie más temporada y número. El nombre por sí solo nunca crea una coincidencia.
- Emitir `start`, `pause` y `stop` desde los eventos del reproductor hacia la API propia. La API aplica el token del propietario, renueva tokens caducados (los refresh tokens son de un solo uso) y envía el scrobble.
- Cuando hay una fila de cuenta Trakt, `GET /progress` consulta `/sync/playback` y devuelve solo elementos que puedan relacionarse con la generación activa de la fuente del usuario mediante IMDb/TMDB verificados. Las series se relacionan por su identidad y los episodios por temporada y número; el título no se usa como identidad.
- El mismo endpoint conserva la lectura local cuando no existe una cuenta Trakt. Si hay una cuenta conectada pero falta configuración o Trakt no responde, devuelve un error visible y no presenta el progreso local como si fuera el de Trakt.
- `PUT /progress` valida el contenido como hasta ahora, pero no guarda en local mientras Trakt está conectado; las pausas y salidas del reproductor escriben el progreso remoto mediante los scrobbles existentes.
- El progreso Trakt está expresado en porcentaje. La API devuelve ese porcentaje directamente y, si conoce la duración, también lo convierte a segundos. El reproductor puede calcular el punto de reanudación cuando el elemento HTML expone su duración.
- Añadir la migración 013 con tablas nuevas y referencias `ON DELETE CASCADE`; una imagen anterior puede seguir arrancando y la recuperación de imagen no elimina ni revierte el esquema.

## Risks / Trade-offs

- [Trakt o el token no responde al consultar progreso] → Mostrar un error de sincronización; no degradar silenciosamente a progreso local mientras la cuenta siga conectada. El vídeo puede reproducirse desde el inicio.
- [El registro de Trakt no tiene identidad vinculable o el catálogo no ofrece la obra] → Omitirlo y contar el elemento como no vinculado; no crear una coincidencia por título aproximado.
- [Trakt solo proporciona porcentaje y no hay duración conocida] → Mostrar el porcentaje y resolver el segundo de reanudación cuando el reproductor conozca la duración.
- [Una identidad no está resuelta o caducó] → Se omite el scrobble; el usuario puede continuar viendo y reanudar localmente.
- [El proveedor rota el refresh token] → Actualizar ambos tokens cifrados en una operación serializada por usuario antes de repetir solicitudes.
- [Clave de cifrado ausente] → Mostrar integración no configurada y rechazar nuevas autorizaciones; no guardar tokens sin cifrar.

## Migration Plan

La migración aditiva 013 se ejecuta en el trabajo `migrate` antes de API. La ampliación añade la migración aditiva 014 con índices de búsqueda para IDs TMDB y coordenadas de episodio; el mismo trabajo la ejecuta antes de API. En producción la aplicarían juntos los trabajos de migración del Compose al publicar una imagen futura; no se consultan ni modifican las bases de Dokploy en desarrollo. Si falla, PostgreSQL conserva las tablas previas y el job aborta; una imagen anterior ignora las tablas e índices nuevos. No se ejecutan migraciones down ni `DROP`.
