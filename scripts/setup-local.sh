#!/bin/sh
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
env_file="$repo_root/.env"

env_value() {
    awk -v key="$1" 'BEGIN { FS="=" } $1 == key { sub(/^[^=]*=/, ""); print; exit }' "$env_file"
}

env_has_key() {
    awk -v key="$1" 'BEGIN { FS="=" } $1 == key { found=1 } END { exit !found }' "$env_file"
}

ensure_env_key() {
    key=$1
    default_value=$2
    if ! env_has_key "$key"; then
        printf '\n%s=%s\n' "$key" "$default_value" >> "$env_file"
    fi
}

valid_encryption_key() {
    [ "$(printf '%s' "$1" | openssl base64 -d -A 2>/dev/null | wc -c | tr -d ' ')" = "32" ]
}

if [ -e "$env_file" ]; then
    chmod 600 "$env_file"
    iptv_key=$(env_value IPTV_ENCRYPTION_KEY)
    if [ -z "$iptv_key" ]; then
        printf '%s\n' 'Falta IPTV_ENCRYPTION_KEY. Recupera la clave original de una copia privada si ya hay fuentes guardadas.' >&2
        printf '%s\n' 'No se genera otra clave automáticamente: una clave distinta no puede descifrar las fuentes existentes.' >&2
        exit 1
    fi
    if ! valid_encryption_key "$iptv_key"; then
        printf '%s\n' 'IPTV_ENCRYPTION_KEY no es base64 válido de exactamente 32 bytes. Conserva la clave original.' >&2
        exit 1
    fi
    trakt_key=$(env_value TRAKT_ENCRYPTION_KEY)
    if [ -n "$trakt_key" ] && ! valid_encryption_key "$trakt_key"; then
        printf '%s\n' 'TRAKT_ENCRYPTION_KEY existe pero no es base64 válido de exactamente 32 bytes.' >&2
        exit 1
    fi
    ensure_env_key IPTV_ALLOWED_HOSTS ""
    ensure_env_key IPTV_EPG_URLS ""
    ensure_env_key IPTV_PROVIDER_PORTS ""
    ensure_env_key IPTV_PROVIDER_URL ""
    ensure_env_key TMDB_API_TOKEN ""
    ensure_env_key VOD_TRANSCODING_ENABLED "false"
    ensure_env_key TRAKT_CLIENT_ID ""
    if [ -z "$trakt_key" ]; then
        trakt_encryption_key=$(openssl rand -base64 32)
        if env_has_key TRAKT_ENCRYPTION_KEY; then
            sed -i "s|^TRAKT_ENCRYPTION_KEY=$|TRAKT_ENCRYPTION_KEY=$trakt_encryption_key|" "$env_file"
        else
            printf '\nTRAKT_ENCRYPTION_KEY=%s\n' "$trakt_encryption_key" >> "$env_file"
        fi
    fi
    chmod 600 "$env_file"
    printf '%s\n' 'La configuración de .env existente se conserva (permisos ajustados a 600).'
    printf '%s\n' 'La web pide el servidor Xtream por cuenta; IPTV_PROVIDER_URL solo es compatibilidad opcional. Configura IPTV_PROVIDER_PORTS solo si tu proveedor usa un puerto personalizado.'
    exit 0
fi

random_hex() {
    openssl rand -hex "$1"
}

local_db_password=$(random_hex 24)
session_secret=$(random_hex 48)
identity_key=$(random_hex 48)
iptv_encryption_key=$(openssl rand -base64 32)
trakt_encryption_key=$(openssl rand -base64 32)
bootstrap_password=$(random_hex 18)

umask 077
cat > "$env_file" <<EOF
LOCAL_POSTGRES_DB=walactv
LOCAL_POSTGRES_USER=walactv
LOCAL_POSTGRES_PASSWORD=$local_db_password
DATABASE_URL=postgres://walactv:$local_db_password@postgres:5432/walactv?sslmode=disable
APP_ORIGIN=http://127.0.0.1:8081
SESSION_SECRET=$session_secret
PROVIDER_IDENTITY_KEY=$identity_key
IPTV_ENCRYPTION_KEY=$iptv_encryption_key
TRAKT_CLIENT_ID=
TRAKT_ENCRYPTION_KEY=$trakt_encryption_key
IPTV_ALLOWED_HOSTS=
# Opcional: URLs XMLTV/XTV (.xml o .xml.gz) separadas por comas para la guía externa de directo.
IPTV_EPG_URLS=
# Puertos TCP adicionales (1024-65535) solo si el panel Xtream usa un puerto personalizado.
IPTV_PROVIDER_PORTS=
# Compatibilidad opcional; la web pide el servidor Xtream por cuenta.
IPTV_PROVIDER_URL=
TMDB_API_TOKEN=
VOD_TRANSCODING_ENABLED=false
API_REPLICAS=1
BOOTSTRAP_ADMIN_USERNAME=admin
BOOTSTRAP_ADMIN_PASSWORD=$bootstrap_password
EOF
chmod 600 "$env_file"

printf '%s\n' 'Entorno local creado con permisos 600 en .env.'
printf '%s\n' 'Usuario inicial: admin. La contraseña se encuentra en .env; no se muestra aquí.'
printf '%s\n' 'IPTV_ALLOWED_HOSTS vacío permite proveedores públicos; puedes restringirlo en .env.'
printf '%s\n' 'La interfaz pide el servidor Xtream y las credenciales al conectar; IPTV_PROVIDER_PORTS solo es necesario para puertos personalizados.'
