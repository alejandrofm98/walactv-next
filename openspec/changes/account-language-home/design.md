# Design

## Context

La API devuelve detalles TMDB con el locale fijo `es-ES`; Inicio consulta descubrimiento y categorías sin filtrar por idioma IPTV. La categoría `Cuenta` ya aloja integraciones. El filtro IPTV pertenece al estado del catálogo y no debe reutilizarse como preferencia de interfaz.

## Goals / Non-Goals

**Goals:** persistir el locale de Inicio por usuario, usarlo para el texto, la selección de recomendaciones y las solicitudes de metadata, y conservar `es-ES` para cuentas existentes.

**Non-Goals:** traducir las pantallas fuera de Inicio en esta entrega, cambiar la clasificación o los filtros manuales del catálogo, añadir peticiones de metadata por cada tarjeta o migrar datos de usuarios legacy.

## Decisions

- Guardar `preferred_language` en `users`, con `NOT NULL`, valor predeterminado `es-ES` y una restricción de valores admitidos. Una sola columna mantiene la preferencia junto al perfil y la migración es aditiva.
- Exponer `GET` y `PUT /api/v1/account/preferences`. El API valida el locale contra una lista cerrada y siempre limita la lectura/escritura al usuario de sesión.
- Ofrecer inicialmente `es-ES`, `es-MX` (etiqueta Español latino) y `en-US`. TMDB recibe códigos con idioma y país; los idiomas de catálogo asociados son `es-es`, `es-419` y `en`, respectivamente. La ausencia de coincidencia en una de esas variantes no cambia los filtros de Películas/Series.
- Aplicar el locale a las llamadas de metadata TMDB del título destacado de Inicio mediante una ruta específica y a las claves de caché que ya incluyen `language`. Las fichas generales y de temporada permanecen en `es-ES`. La identidad de una obra permanece independiente del locale. Las tarjetas conservan el título IPTV cuando no hay traducción local disponible; no se hacen consultas TMDB individuales por cada tarjeta.
- En Angular, mantener la preferencia en un servicio/estado de cuenta y ofrecer el selector en Cuenta. Al guardar, Inicio vuelve a pedir sus catálogos y metadata; el cambio no borra favoritos, progreso ni filtros de IPTV.

## Risks / Trade-offs

- [TMDB no tiene traducción en el locale solicitado] → Mantener la recomendación y recurrir al título de la fuente IPTV.
- [Locale cambiado mientras Inicio está cargando] → Cancelar la generación anterior y aceptar respuestas solo de la petición vigente.
- [La clasificación IPTV no detecta el idioma seleccionado] → Las recomendaciones quedan vacías para ese idioma; mostrar el estado vacío y permitir volver a Cuenta para cambiar la preferencia.

## Migration Plan

1. El migrador aplica `015_account_language.sql` antes de arrancar el API. La columna aditiva inicializa cuentas existentes en `es-ES`.
2. Desplegar la API y la web que leen/escriben la columna.
3. En rollback de imagen, conservar el esquema: la imagen anterior ignora la columna. No ejecutar `DROP`; no hay transformación de datos que revertir.

## Open Questions

Ninguna para la primera entrega. Se pueden añadir más locales con una ampliación validada de la lista y traducciones de Inicio.
