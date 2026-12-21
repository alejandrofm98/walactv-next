# Proposal

## Why

Inicio y las recomendaciones usan español fijo, aunque cada cuenta puede necesitar otro idioma. Una preferencia por cuenta permitirá adaptar esa pantalla y la metadata de recomendaciones sin confundir el idioma de la interfaz con los filtros de idioma del catálogo IPTV.

## What Changes

- Añadir un idioma de cuenta persistente, con Español (España) como valor inicial y opciones para Español (Latinoamérica) e Inglés.
- Permitir consultar y guardar la preferencia desde Cuenta.
- Usar la preferencia en los textos de Inicio y en las solicitudes de metadata de películas y series mostradas como recomendaciones.
- Mantener intacto el filtro de idioma IPTV y aplicar la preferencia sin cambios a otras secciones.

## Capabilities

### New Capabilities

- `account-language-preference`: selección y persistencia del idioma de cuenta para Inicio y recomendaciones.

### Modified Capabilities

Ninguna.

## Impact

- API Go: endpoints autenticados de preferencias por usuario; validación del locale antes de guardarlo.
- PostgreSQL: migración aditiva `015` para guardar la preferencia con valor predeterminado compatible `es-ES`; el migrador Compose la aplica antes del API.
- Angular: selector en Cuenta, textos de Inicio y recarga de Inicio al cambiar la preferencia.
- Metadata: enviar el locale permitido a TMDB y separar cachés públicas por idioma; no añade dependencias ni variables de entorno.
- Documentación de contrato y despliegue. No requiere acceso a PostgreSQL de producción ni llamadas a proveedores durante la migración.
