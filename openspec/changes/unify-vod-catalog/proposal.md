# Proposal

## Why

La separación entre Cinemeta y el catálogo IPTV obliga a elegir dónde buscar y oculta contenido que todavía no tiene una identidad confirmada.

## What Changes

- Unificar la exploración y búsqueda de películas y series, agrupando versiones solo por identidad IMDb verificada.
- Mantener accesibles las entradas sin identificar y filtrar géneros únicamente cuando haya metadatos confirmados.
- Añadir carruseles de populares de Cinemeta y filas Netflix, HBO/Max y tendencias cuando el proveedor disponga de esas categorías.
- Presentar los nombres completos de idioma y centralizar los créditos de proveedores de metadatos fuera de la ficha de cada título.
- Conservar el procesamiento automático y el aislamiento de fuentes y usuarios.

## Capabilities

### New Capabilities

- `unified-vod-catalog`: catálogo unificado y búsqueda de películas y series con variantes verificadas.

### Modified Capabilities

Ninguna especificación base publicada.

## Impact

API Go, consultas PostgreSQL, interfaz Angular y pruebas. No se modifica la configuración de despliegue ni se requieren secretos nuevos.
