# Spec Delta

## Purpose

Mantener un contrato de errores coherente en español, retirar contenido de ejemplo fabricado y evitar trabajo innecesario en operaciones de cuenta y administración.

## ADDED Requirements

### Requirement: Errores de API localizados y estables
Las respuestas de error del API SHALL incluir un código estable y un mensaje en español apto para la persona usuaria, sin exponer SQL, rutas internas, credenciales, URLs privadas ni mensajes remotos sin sanear. La interfaz SHALL mostrar mensajes localizados mediante el código o el mensaje del API y SHALL usar un fallback en español para errores desconocidos.

#### Scenario: Errores conocidos y desconocidos
- **WHEN** el API responde con error de autenticación, recurso inexistente, límite de tasa o fallo interno
- **THEN** el mensaje recibido es comprensible en español y el código se mantiene estable para la UI
- **AND** ante un error de red o un código desconocido la interfaz muestra un mensaje genérico en español sin copiar cuerpos internos

#### Scenario: Límite de login
- **WHEN** el API devuelve 429 por el limitador de login
- **THEN** conserva Retry-After y un mensaje en español que indica esperar antes de reintentar

### Requirement: Sin contenido de ejemplo fabricado
El API SHALL NOT exponer canales o catálogos de ejemplo inventados como si fueran datos reales. La ruta de ejemplo de Ace Stream SHALL retirarse o responder de forma explícita como no disponible, sin consumidores en la interfaz ni promesas en la documentación.

#### Scenario: Consulta de la ruta de ejemplo
- **WHEN** una persona o cliente solicita el antiguo endpoint de canales de ejemplo de Ace Stream
- **THEN** recibe una respuesta explícita de recurso no disponible o la ruta ya no existe
- **AND** ninguna respuesta contiene el canal de ejemplo fabricado

### Requirement: Operaciones de cuenta y administración acotadas
El restablecimiento administrativo de contraseña SHALL comprobar la existencia de la cuenta objetivo antes de calcular el hash bcrypt, conservando la autorización de administrador, el rechazo 404 y la revocación de sesiones. La lectura de preferencias de cuenta SHALL resolver idioma y fuente de progreso en una sola consulta, y la validación de actualización SHALL expresar sus reglas booleanas sin ambigüedad.

#### Scenario: Cuenta objetivo inexistente
- **WHEN** un administrador intenta restablecer la contraseña de una cuenta que no existe
- **THEN** no se calcula un hash bcrypt innecesario y se responde 404 sin revelar detalles a sesiones no administradoras

#### Scenario: Preferencias de cuenta
- **WHEN** se consultan o actualizan idioma y fuente de progreso
- **THEN** la lectura obtiene ambas preferencias en una consulta y la actualización acepta solo valores válidos sin cambiar el contrato de respuesta

#### Scenario: Revocación administrativa
- **WHEN** un administrador restablece correctamente la contraseña de una cuenta existente
- **THEN** se guarda solo el hash y se revocan sesiones y estado en memoria de esa cuenta
