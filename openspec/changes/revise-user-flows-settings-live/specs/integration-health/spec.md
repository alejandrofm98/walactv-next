# Spec Delta

## ADDED Requirements

### Requirement: Recuperación comprobada de autorización
Una vinculación almacenada SHALL solicitar nueva autorización solo tras un rechazo definitivo de credenciales. Un token renovable, errores temporales y rechazos de una operación por permisos o límites SHALL conservar la vinculación sin afirmar revocación. Una comprobación o renovación correcta SHALL sustituir el estado de fallo anterior; la consulta manual SHALL permitir una observación actual acotada.

#### Scenario: Token vencido renovable
- **WHEN** vence el acceso y una renovación válida permite consultar Trakt
- **THEN** se muestra la cuenta vinculada sin exigir nueva autorización

#### Scenario: Rechazo recuperable y renovación rechazada
- **WHEN** una operación recibe un rechazo ajeno a las credenciales o falla temporalmente
- **THEN** se informa una degradación recuperable sin pedir volver a vincular
- **AND** si la renovación confirma un rechazo definitivo se ofrece autorización de nuevo

#### Scenario: Estado obsoleto tras recuperación
- **WHEN** una observación correcta sigue a un estado de autorización requerida
- **THEN** el estado mostrado se recupera y descarta el error anterior
