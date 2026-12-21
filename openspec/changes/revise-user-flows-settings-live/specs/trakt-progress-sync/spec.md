# Spec Delta

## ADDED Requirements

### Requirement: Elección persistente de progreso
Cada usuario SHALL poder elegir WalacTV o Trakt como proveedor de progreso. Elegir WalacTV SHALL conservar la vinculación Trakt y usar progreso local sin nuevas consultas ni envíos remotos de progreso o biblioteca. Elegir Trakt SHALL requerir vinculación válida y conservar el tratamiento local del contenido sin identidad externa. La preferencia SHALL validarse y aplicarse en el servidor.

#### Scenario: Cuenta vinculada usa progreso local
- **WHEN** una cuenta vinculada elige WalacTV y recarga la aplicación
- **THEN** mantiene su vinculación, lee y guarda su progreso local, y no genera nuevas acciones remotas
- **AND** las intenciones remotas aún no enviadas quedan canceladas de forma durable al cambiar de proveedor

#### Scenario: Activación de Trakt y fallo remoto
- **WHEN** una cuenta selecciona Trakt tras vincularse y falla una consulta remota
- **THEN** conserva la elección y muestra el fallo sin presentar progreso local identificado como respuesta Trakt
- **AND** puede elegir WalacTV para continuar usando progreso local

#### Scenario: Preferencias previas e aislamiento
- **WHEN** se actualiza una instalación existente o se consulta otra cuenta
- **THEN** los usuarios previamente vinculados conservan Trakt como proveedor y los demás usan WalacTV
- **AND** cada usuario solo puede consultar o modificar su propia preferencia
