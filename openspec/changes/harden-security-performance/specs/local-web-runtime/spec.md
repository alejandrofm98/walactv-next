# Spec Delta

## ADDED Requirements

### Requirement: Política de seguridad de contenido y cabeceras adicionales
La web SHALL enviar Content-Security-Policy y Permissions-Policy además de las cabeceras de seguridad existentes en documento, rutas SPA, recursos estáticos y respuestas de error, y Strict-Transport-Security cuando la entrega sea HTTPS. La CSP SHALL permitir únicamente los orígenes y esquemas necesarios para la aplicación y la reproducción (incluidos recursos propios y `blob:`/`data:` solo donde hagan falta) sin `unsafe-eval`, y SHALL verificarse contra la build real sin violaciones en consola. Las ubicaciones que definan `Cache-Control` SHALL conservar también todas las cabeceras de seguridad.

#### Scenario: Documento, SPA, assets y errores
- **WHEN** se solicitan `index.html`, una ruta SPA, assets versionados o un recurso inexistente
- **THEN** la respuesta incluye Content-Security-Policy, Permissions-Policy, X-Content-Type-Options, Referrer-Policy y X-Frame-Options
- **AND** las políticas de caché existentes para HTML y recursos versionados se conservan

#### Scenario: Reproductor y recursos propios
- **WHEN** la aplicación carga su bundle, estilos, imágenes y reproduce o convierte medios desde el propio origen
- **THEN** la CSP no bloquea los recursos necesarios ni requiere `unsafe-eval`
- **AND** cualquier excepción mínima de estilos o workers queda justificada y verificada en la build de producción

### Requirement: Proxy diferenciado para API JSON y medios
Nginx SHALL conservar buffering desactivado y timeouts de streaming para `/api/v1/media/`, y SHALL separar el tratamiento del resto de `/api/` con buffering para respuestas JSON y timeouts de lectura al menos iguales al máximo documentado de las peticiones del API. Los errores del proxy SHALL devolver JSON saneado y conservar Retry-After cuando corresponda.

#### Scenario: Streaming y JSON
- **WHEN** se reproduce un medio a través de `/api/v1/media/` mientras se consultan endpoints JSON de `/api/`
- **THEN** el medio se sigue sirviendo sin buffering de proxy y las respuestas JSON se pueden bufferizar
- **AND** un endpoint JSON cuyo tiempo máximo documentado supera 60 s no es cortado antes de ese máximo

#### Scenario: Límite del proxy
- **WHEN** Nginx rechaza una petición por límite de tasa o error de proxy
- **THEN** responde con el código adecuado, JSON saneado y Retry-After si es un 429
