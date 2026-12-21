# Private Session Library Specification

## Purpose

Proteger el acceso cerrado frente a intentos repetidos y permitir usar la biblioteca privada con estados de error y recuperación explícitos.

## Requirements

### Requirement: Intentos de acceso acotados
El sistema SHALL limitar en servidor los intentos repetidos de login por cliente y nombre de usuario normalizado, sin revelar existencia de cuentas. SHALL responder 429 con Retry-After al superar el presupuesto temporal y recuperar el acceso tras su vencimiento sin bloqueo permanente.

#### Scenario: Intentos excesivos
- **WHEN** un cliente o nombre de usuario supera el presupuesto de login
- **THEN** los intentos siguientes reciben 429 y Retry-After antes de comprobar contraseñas
- **AND** la interfaz explica cuándo reintentar sin bucle automático

#### Scenario: Aislamiento y recuperación
- **WHEN** vence la ventana de limitación
- **THEN** se vuelve a permitir login
- **AND** cambiar una cabecera de IP no confiable no permite eludir el límite por cliente

### Requirement: Favoritos con destino útil
La biblioteca SHALL ofrecer una acción de apertura para favoritos resolubles del usuario. Para favoritos no resolubles SHALL ofrecer búsqueda o explicación de indisponibilidad y eliminación. SHALL validar propietario y contenido antes de abrir medios.

#### Scenario: Favorito disponible
- **WHEN** se activa un favorito de película, canal o episodio resoluble
- **THEN** se abre su ficha o reproducción correspondiente con contexto de retorno a Mi lista

#### Scenario: Favorito no resoluble
- **WHEN** un favorito ya no puede relacionarse con el catálogo activo
- **THEN** se explica su indisponibilidad y se permite buscar su título o eliminarlo
- **AND** no se reproduce otro título por semejanza de nombre

### Requirement: Errores de favoritos diferenciados de lista vacía
La biblioteca SHALL distinguir carga, lista vacía confirmada y error al obtener favoritos. SHALL permitir reintentar una consulta fallida y conservar los datos visibles previamente confirmados.

#### Scenario: Consulta fallida
- **WHEN** falla la carga de favoritos
- **THEN** se muestra error con reintento y no el mensaje de lista vacía
- **AND** reintentar correctamente reemplaza el estado de error por el resultado confirmado

### Requirement: Estado de integración explicado al usuario
La cuenta SHALL describir las integraciones no disponibles con lenguaje de usuario y SHALL omitir nombres de variables y detalles internos de configuración.

#### Scenario: Trakt no configurado
- **WHEN** una persona consulta Cuenta y el servidor indica que Trakt no está configurado
- **THEN** la interfaz explica que Trakt no está habilitado en esa instalación
- **AND** no muestra nombres de variables de entorno ni instrucciones internas del API

### Requirement: Contraseña controlable durante el acceso
El acceso SHALL permitir mostrar u ocultar la contraseña mediante un control accesible y anunciar Bloq Mayús cuando pueda detectarlo. SHALL conservar autocompletado, envío por teclado y el contenido introducido sin registrar ni persistir la contraseña fuera de su uso de autenticación.

#### Scenario: Alternar visibilidad y enviar
- **WHEN** se alterna visibilidad con teclado o puntero y se envía el formulario
- **THEN** el control comunica su estado, conserva el valor y la autenticación funciona con el mismo contrato

#### Scenario: Bloq Mayús
- **WHEN** el navegador informa Bloq Mayús durante la entrada de contraseña
- **THEN** se muestra un aviso accesible sin bloquear el envío ni afirmar una detección que el navegador no soporta

### Requirement: Contraseñas administradas desde Cuenta
Cuenta SHALL permitir que un administrador autenticado restablezca la contraseña de una cuenta sin recuperación autónoma ni correo. La API SHALL validar el rol, aplicar las reglas de contraseña, guardar solo el hash y revocar las sesiones de la cuenta afectada. Ninguna respuesta ni log SHALL incluir la contraseña o su hash.

#### Scenario: Administrador restablece otra cuenta
- **WHEN** un administrador confirma una contraseña nueva y válida para una cuenta
- **THEN** la contraseña queda almacenada con hash y las sesiones anteriores de esa cuenta dejan de ser válidas
- **AND** la interfaz informa el resultado sin mostrar ni conservar la contraseña después del envío

#### Scenario: Acceso no administrador
- **WHEN** una sesión sin rol administrador consulta cuentas o intenta cambiar una contraseña
- **THEN** la API rechaza la operación y no revela si una cuenta objetivo existe
