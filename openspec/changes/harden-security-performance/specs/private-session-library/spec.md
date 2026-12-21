# Spec Delta

## MODIFIED Requirements

### Requirement: Intentos de acceso acotados
El sistema SHALL limitar en servidor los intentos repetidos de login por combinación de cliente confiable y nombre de usuario normalizado, sin revelar existencia de cuentas. El presupuesto SHALL contabilizar intentos antes de verificar la contraseña para evitar carreras concurrentes, SHALL responder 429 con Retry-After al superar el presupuesto temporal y SHALL recuperar el acceso tras su vencimiento sin bloqueo permanente. La identidad del cliente SHALL derivarse de la conexión o de proxies confiables; las cabeceras no confiables SHALL ignorarse. Un login correcto SHALL limpiar el presupuesto de esa combinación y los intentos de otros clientes SHALL NOT consumir el presupuesto de la persona titular en su propio cliente.

#### Scenario: Intentos excesivos
- **WHEN** un cliente confiable o nombre de usuario normalizado supera el presupuesto de login
- **THEN** los intentos siguientes de esa combinación reciben 429 y Retry-After antes de comprobar contraseñas
- **AND** la interfaz explica cuándo reintentar sin bucle automático

#### Scenario: Aislamiento y recuperación
- **WHEN** vence la ventana de limitación
- **THEN** se vuelve a permitir login para la combinación
- **AND** cambiar una cabecera de IP no confiable no permite eludir el límite por cliente
- **AND** varios intentos fallidos desde otro cliente con el mismo nombre de usuario no bloquean a la persona titular en su cliente
- **AND** un login correcto limpia el presupuesto restante de esa combinación

## ADDED Requirements

### Requirement: Validación de sesión con coste acotado
Cada petición autenticada SHALL validar sesión y usuario con una lectura acotada y SHALL realizar la renovación deslizante de `idle_expires_at` solo cuando corresponda para mantener la ventana inactiva, no en cada petición. Las verificaciones de fuente y reproducción SHALL reutilizar la sesión ya validada en la misma petición sin repetir la consulta de sesión. El sistema SHALL conservar la inactividad de 30 minutos, el límite absoluto de 12 horas y la revocación inmediata por logout o cambio de contraseña, invalidando el estado en memoria correspondiente.

#### Scenario: Ráfaga de peticiones autenticadas
- **WHEN** una persona realiza varias peticiones autenticadas seguidas dentro de la ventana deslizante
- **THEN** cada petición valida la sesión y como máximo se ejecuta una renovación de expiración acotada, no una escritura por petición
- **AND** las rutas de fuentes y reproducción no repiten la consulta de sesión ya resuelta

#### Scenario: Expiración y revocación inmediata
- **WHEN** una sesión alcanza su inactividad o límite absoluto, se cierra sesión o un administrador restablece la contraseña
- **THEN** las peticiones posteriores de esa sesión son rechazadas también en fuentes y playback
- **AND** la comprobación no depende de una caché obsoleta

### Requirement: Favoritos resueltos en lote
La consulta de favoritos SHALL resolver los destinos de todos los elementos con un número de consultas independiente del número de favoritos, sin N+1. SHALL conservar el orden de creación, los campos actuales, la resolución de episodios y obras, los favoritos no resolubles sin destino y el aislamiento por propietario.

#### Scenario: Lista grande y mixta
- **WHEN** una cuenta tiene muchos favoritos de películas, series y episodios
- **THEN** la respuesta conserva los mismos destinos y orden con un número acotado de consultas
- **AND** los favoritos cuyo contenido ya no está activo se devuelven sin inventar otro destino

#### Scenario: Error de resolución
- **WHEN** falla el almacén al resolver favoritos
- **THEN** se devuelve el error diferenciado existente y no una lista vacía confirmada
