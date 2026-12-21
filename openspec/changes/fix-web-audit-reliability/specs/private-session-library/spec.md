# Spec Delta

## ADDED Requirements

### Requirement: Errores de acceso localizados y seguros
El acceso SHALL traducir códigos de error conocidos a mensajes españoles genéricos y accionables. Los errores desconocidos SHALL usar una alternativa local segura en vez de mostrar mensajes internos o remotos. SHALL conservar alertas accesibles y el tratamiento de Retry-After.

#### Scenario: Datos de acceso incorrectos
- **WHEN** la API devuelve INVALID_CREDENTIALS con un mensaje en otro idioma
- **THEN** el formulario muestra un mensaje español que no revela si existe la cuenta
- **AND** limpia la contraseña y permite otro intento conforme al límite del servidor

#### Scenario: Error desconocido
- **WHEN** la API devuelve un código o cuerpo no reconocido
- **THEN** se muestra una alternativa española sin copiar mensajes internos del servidor
