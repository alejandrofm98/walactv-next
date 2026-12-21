# Spec Delta

## ADDED Requirements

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
