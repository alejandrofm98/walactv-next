# Proposal

## Why

El usuario ha cambiado de proveedor IPTV y necesita conectar una cuenta Xtream nueva sin depender de una única variable de entorno fijada en el despliegue. Hoy la interfaz solo pide usuario y contraseña y la API construye el origen con `IPTV_PROVIDER_URL`; cambiar de proveedor exige editar el entorno y redesplegar. Además, el control del proveedor solo admite HTTP:80 y HTTPS:443, por lo que un panel Xtream en un puerto personalizado queda rechazado.

También se quiere reiniciar la instalación local y la de producción para descartar la fuente, el catálogo y los datos anteriores del proveedor. Ese reinicio es irreversible en producción porque no hay copias configuradas y requiere autorización y verificación de destino separadas.

## What Changes

- Añadir el campo «Servidor Xtream» al formulario de conexión y admitir `{serverUrl, username, password}` en el alta y la renovación de credenciales de la API.
- Validar y normalizar el origen del proveedor en el servidor, sin exponer ni registrar la URL con credenciales; conservar el cifrado y el almacenamiento actuales sin migración de esquema.
- Mantener compatibilidad con `IPTV_PROVIDER_URL` y `playlistUrl` para clientes existentes, dejando `IPTV_PROVIDER_URL` como configuración opcional y no necesaria para la web.
- Añadir la variable opcional `IPTV_PROVIDER_PORTS` para habilitar puertos TCP adicionales (1024–65535) del proveedor en control y medios; vacía conserva la política actual.
- Actualizar contrato, documentación, ejemplos y script local; preparar y ejecutar por separado el reinicio local y el de producción tras validar el cambio.

Fuera de alcance: M3U arbitraria sin API Xtream, proxy de URLs libres, destinos privados, cambio de cifrado o claves, migración de datos legacy, backups nuevos y borrado automático de producción desde el código.

## Capabilities

### New Capabilities

- `per-user-xtream-provider`: conexión y renovación de una fuente Xtream con servidor elegido por la cuenta, validación de red/origen y puertos opcionales.

### Modified Capabilities

Ninguna.

## Impact

API Go (`sources`, credenciales, persistencia y política de conexión), Angular (formulario de conexión y cliente API), variables de entorno, Compose, documentación y comprobaciones. No requiere migraciones de base de datos ni servicios nuevos. El reinicio de datos local y de `DB NEXT` es una operación separada, destructiva en producción y sujeta a autorización y destino verificado.
