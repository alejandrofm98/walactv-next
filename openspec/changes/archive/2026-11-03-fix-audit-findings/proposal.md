# Proposal

## Why

La auditoría confirmó pérdidas silenciosas de progreso, fallos de recuperación y carreras de interfaz que afectan a la reproducción y al catálogo. Este cambio convierte esos hallazgos en correcciones acotadas y criterios reproducibles, preservando el trabajo pendiente del repositorio.

## What Changes

- Conservar progreso local del contenido sin identidad verificable aunque Trakt esté conectado; persistir envíos remotos pendientes, distinguirlos de sincronizados y reintentarlos sin sobrescrituras obsoletas; mantener las coincidencias exactas durante la sincronización del catálogo.
- Limitar intentos de acceso y corregir la herencia de cabeceras de seguridad Nginx.
- Liberar medios y permitir salir sin esperar a la red; ordenar guardados y tolerar fallos temporales de heartbeat dentro del lease válido.
- Separar carga, vacío y error en categorías, favoritos y episodios; añadir acciones útiles a favoritos y reintento manual del catálogo.
- Anunciar la sección activa, permitir saltar al contenido con teclado y explicar el estado de Trakt con lenguaje de usuario.
- Ocultar controles de medios que ya no pueden actuar durante un fallo de reproducción, manteniendo las acciones de recuperación.
- Corregir el aislamiento del test de fuentes respecto al planificador automático. Diagnosticar T02/FFmpeg antes de atribuirle un defecto productivo.
- Ajustar densidad de filtros móviles y espacio de portada sin arte como mejoras visuales separadas de los defectos funcionales.

Fuera de alcance: vinculación aproximada de identidades, rediseño general, compatibilidad Android/legacy, importación de datos, cambios en otros proyectos y publicación/despliegue.

## Capabilities

### New Capabilities

No existen especificaciones canónicas en `openspec/specs` (inventario consultado el 2026-11-03). Se conservan los nombres usados por los cambios previos y se añaden únicamente requisitos complementarios; esos cambios y sus tareas no se editan.

- `trakt-progress-sync`: progreso local sin identidad, errores remotos observables y resolución durante actualización.
- `private-session-library`: limitación de login, favoritos navegables y estados de integración explicados sin jerga interna.
- `vod-player-experience`: salida inmediata, guardados ordenados, heartbeat recuperable y controles acordes con el estado del medio.
- `catalog-navigation`: finalización de cargas, errores de episodios y reintento de sincronización.
- `local-web-runtime`: cabeceras de seguridad en todas las rutas Nginx afectadas.
- `whole-web-visual-polish`: filtros móviles, portada proporcionada sin arte y navegación accesible por teclado.

### Modified Capabilities

Ninguna especificación canónica. Los contratos complementados están en los cambios previos referenciados en el diseño.

## Impact

API Go: autenticación, progreso, Trakt, lectura de generaciones y lifecycle de pruebas. Angular: biblioteca, reproductor y estilos. Nginx: cabeceras por ubicación. Tests: proveedores simulados, PostgreSQL local aislada y fixture FFmpeg. La cola Trakt requiere una migración aditiva posterior a 015; sin variables, servicios o puertos nuevos. Compose conserva PostgreSQL externa en producción, migrador/bootstrap y `API_REPLICAS=1`. Toda validación y eventual publicación se ejecutará en una fase posterior autorizada.
