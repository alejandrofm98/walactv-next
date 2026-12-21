# Local Web Runtime Specification

## Purpose

Entregar los recursos web con las cabeceras de seguridad previstas conservando las políticas de caché y transporte de la aplicación.

## Requirements

### Requirement: Cabeceras consistentes por ubicación
La web SHALL devolver X-Content-Type-Options nosniff, Referrer-Policy no-referrer y X-Frame-Options DENY también en ubicaciones que definen Cache-Control. SHALL conservar las políticas actuales de caché del HTML y recursos versionados y el transporte privado de medios.

#### Scenario: Documento y recursos estáticos
- **WHEN** se solicitan index.html, una ruta SPA, assets y bundles JS/CSS versionados, con resultado correcto o 404
- **THEN** la respuesta incluye las tres cabeceras de seguridad
- **AND** las respuestas correctas mantienen no-cache para index.html e immutable para recursos versionados
