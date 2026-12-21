# Proposal

## Why

La identificación de contenido requiere una acción manual y se detiene al terminar la sesión. El proveedor es común y el contenido nuevo debe identificarse automáticamente para que Cinemeta encuentre películas y series sin intervención del usuario.

## What Changes

- Sincronizar periódicamente las fuentes guardadas y encolar el mapeo pendiente de películas y series tras publicar el catálogo.
- Ejecutar y reanudar el trabajo automáticamente sin depender de una sesión web, con límites y recuperación ante errores y reinicios.
- Reutilizar identidades verificadas y conservar la disponibilidad y credenciales de cada cuenta. Procesar episodios de las series disponibles sin repetir trabajo completado.
- Configurar la dirección del proveedor una vez y solicitar al usuario solo sus credenciales IPTV.
- Sustituir el control manual de mapeo por estados claros de sincronización.

## Capabilities

### New Capabilities

- `automatic-provider-mapping`: sincronización e identificación automática del contenido accesible de cada cuenta del proveedor.

### Modified Capabilities

## Impact

API Go, trabajo de catálogo y metadatos, persistencia PostgreSQL, configuración de proveedor y formulario Angular. El esquema puede requerir una migración aditiva ejecutada antes de la API; producción utiliza PostgreSQL externa y no se modifica durante el desarrollo. El proceso envía títulos y años a TMDB y mantiene separados los permisos de las cuentas.
