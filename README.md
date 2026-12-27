# WalacTV Next

Aplicación nueva con web Angular y API Go. La IPTV privada se introduce en la sesión de la aplicación; no se guarda en el repositorio ni se incluye en las imágenes.

## Arranque local

Requisitos: Docker Engine con Compose v2 y OpenSSL.

```sh
./scripts/setup-local.sh
```

El script crea `.env` con permisos privados, genera los secretos locales y conserva cualquier `.env` que ya exista. Abre el archivo localmente para consultar la contraseña del usuario inicial `admin`. En la interfaz elige **Xtream** e introduce servidor, usuario y contraseña, o **Lista M3U/M3U8** e introduce la URL de la lista de tu proveedor. `IPTV_PROVIDER_URL` queda como compatibilidad opcional para clientes de API. Si el proveedor o la lista usa un puerto distinto de 80/443, añade ese puerto a `IPTV_PROVIDER_PORTS` en `.env` (lista CSV, por ejemplo `8080`). `IPTV_ALLOWED_HOSTS` es opcional: vacío permite proveedores públicos; una lista separada por comas restringe los hosts. Para completar la guía de directo cuando el proveedor no la sirve, `IPTV_EPG_URLS` acepta una lista CSV de fuentes XMLTV públicas (por ejemplo `https://iptv-epg.org/files/epg-es.xml.gz`); vacío la desactiva. No compartas ni pegues el contenido completo del archivo.

```sh
docker compose -f compose.yml -f compose.local.yml up --build -d
```

La aplicación estará en <http://127.0.0.1:8081>. Compose espera a que PostgreSQL esté saludable, ejecuta migraciones y crea el usuario inicial antes de arrancar la API. El usuario de inicio es `admin`; su contraseña aleatoria está en `.env` y no se imprime durante el arranque.

```sh
docker compose -f compose.yml -f compose.local.yml ps
docker compose -f compose.yml -f compose.local.yml down
```

`down` conserva el volumen PostgreSQL. Para borrar también los datos locales de esta instalación, ejecuta `docker compose -f compose.yml -f compose.local.yml down -v`; esto elimina la base local y no afecta a PostgreSQL externo.

La web se publica únicamente en loopback, en el puerto 8081. La API y PostgreSQL no publican puertos del host. Los vídeos pasan por el proxy sin buffering para conservar streaming y solicitudes Range.

## Configuración de producción

Para Dokploy usa `compose.dokploy.yml`, que conecta la aplicación a la red externa de Dokploy y a PostgreSQL. La instancia de base de datos vive fuera del ciclo de vida de Compose. Configura los secretos enumerados en `.env.example` mediante el gestor de secretos del entorno. No uses `compose.local.yml` en Dokploy. Revisa [docs/deployment.md](docs/deployment.md) y el [runbook de publicación](docs/dokploy-release.md) antes de configurar un destino.

## Arquitectura y límites de esta versión

- `apps/api`: API Go, sesiones y biblioteca en PostgreSQL, catálogos Xtream y M3U/M3U8, cartelera de eventos deportivos con mapeo a canales del proveedor y proxy de vídeo autenticado.
- `apps/web`: Angular standalone con rutas independientes (Inicio, Directo, Eventos, Películas, Series y Mi lista) y HLS descargado al reproducir.
- El formulario web permite conectar una cuenta Xtream (`get.php` y `player_api.php`) o una lista M3U/M3U8 con cabecera `#EXTM3U` y entradas `#EXTINF`. En M3U la clasificación de directo, películas y series es best-effort por grupo, extensión y patrones de temporada/episodio; una lista M3U sin patrón de episodio no inventa series ni ofrece EPG XMLTV.
- La fuente privada (servidor Xtream o URL M3U/M3U8, credenciales y URLs de medios) se guarda cifrada en PostgreSQL y se recupera automáticamente al iniciar sesión o reiniciar. Cerrar sesión conserva la fuente; «Eliminar fuente guardada» la borra junto con su catálogo. Favoritos y progreso se conservan. La migración aditiva `020` añade el almacenamiento de URLs M3U cifradas y episodios de serie.
- `IPTV_ALLOWED_HOSTS` puede quedar vacío para permitir cualquier proveedor Xtream con direcciones públicas; una lista separada por comas restringe los hosts de alta y control. Alta y control admiten HTTP:80 y HTTPS:443 por defecto; `IPTV_PROVIDER_PORTS` puede habilitar puertos TCP adicionales 1024–65535 (CSV) para paneles Xtream personalizados en control y medios. Durante una reproducción autorizada, el proxy sigue redirecciones y referencias HLS hacia destinos públicos sin inscribir cada servidor; valida cada conexión y bloquea redes privadas y puertos no permitidos. El proveedor puede dirigir medios a cualquier destino público permitido por estas reglas.
- HLS, MP4 y MKV se entregan en su formato original. La compatibilidad depende también del códec y del navegador. La imagen de la API incluye FFmpeg para la conversión VOD opcional (hasta 720p y extracción de subtítulos de texto), desactivada por defecto con `VOD_TRANSCODING_ENABLED=false`. Con `OPENSUBTITLES_API_KEY` opcional en el servidor, cada usuario puede conectar su cuenta de OpenSubtitles en Ajustes → Cuenta para buscar y superponer subtítulos externos automáticamente (o a mano) sin convertir el vídeo ni abrir otra conexión al proveedor; el mismo episodio reutiliza su subtítulo entre versiones y pistas de audio.
- Ace Stream abre la aplicación instalada en Windows/Linux o Android desde una pulsación. El navegador puede pedir confirmación; iPhone/iPad no ejecutan ese motor local.
- La sección **Eventos** (`/eventos`) consulta la cartelera pública de Fútbol en la TV desde la API Go y mapea sus canales principales a los canales `live` de la fuente activa mediante el mapeo histórico embebido de `walactv-scrapper`; los canales no disponibles se marcan sin ocultar el evento.
- Una réplica de API: los leases, streams y caché de eventos activos siguen en memoria. Redis/coordinación compartida serían necesarios antes de escalarlos. No se incluye Torrentio ni migración de usuarios anteriores.

Consulta [las comprobaciones locales](docs/local-verification.md) para distinguir lo probado de los pendientes de producción.

## Fuente guardada y clave de cifrado

PostgreSQL guarda una fuente por usuario con su URL original, usuario y contraseña cifrados en Go mediante AES-256-GCM. El navegador recibe solo metadatos; el formulario no vuelve a mostrar las credenciales. Se conserva únicamente el catálogo solicitado (categorías, canales, películas y episodios), sin URLs privadas de reproducción; su caché dura 60 segundos y después se refresca automáticamente con el proveedor. No se precarga todo el servicio.

`IPTV_ENCRYPTION_KEY` es base64 de 32 bytes aleatorios. `scripts/setup-local.sh` la genera **una vez** al crear una instalación nueva, junto con los demás secretos. Si `.env` ya existe, se conserva: una clave ausente se considera un error que requiere recuperar la original. Nunca se reemplaza automáticamente una clave perdida. El servidor recibe esta variable únicamente en ejecución, fuera de la base de datos y de las imágenes.

Conserva una copia privada recuperable de la clave en un gestor de secretos y un backup independiente de PostgreSQL. **El backup de la base no basta sin la clave original.** Cambiarla sin migrar los datos impide descifrar las fuentes; la rotación automática no está implementada. En una instalación anterior a esta función, se debe crear una clave inicial antes de guardar la primera fuente, sin reutilizar otras claves del proyecto.

La migración `002` añade tablas y conserva usuarios/favoritos/progreso. `walactv migrate` recorre las versiones pendientes bajo lock, antes de iniciar la API. Un rollback de imagen conserva las tablas: la imagen anterior solo ofrece su comportamiento antiguo; volver a una imagen compatible y conservar la clave permite recuperar las fuentes guardadas. No se ejecutan borrados de esquema automáticamente.

Resultados de esta ampliación: [verificación de fuentes guardadas](docs/source-persistence-verification.md).
