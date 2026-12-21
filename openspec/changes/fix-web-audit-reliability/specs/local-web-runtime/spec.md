# Spec Delta

## ADDED Requirements

### Requirement: Compatibilidad de web y API observable
La instalación SHALL exponer versión de contrato y capacidades disponibles mediante una respuesta saneada. La web SHALL comprobar las capacidades que necesita antes de presentar funciones nuevas y explicar una incompatibilidad de versión sin confundirla con falta de datos de la cuenta.

#### Scenario: API antigua con web nueva
- **WHEN** faltan la versión o capacidades que requieren estado de visionado, series seguidas o administración
- **THEN** la interfaz informa de la actualización pendiente y evita presentar los 404 como listas vacías o errores de credenciales
- **AND** la respuesta no incluye secretos, origen del proveedor ni información de otras cuentas

### Requirement: Actualización local coherente y conservadora
El procedimiento local SHALL actualizar web, API y migraciones pendientes como una unidad verificable, conservando volumen, cuentas, fuente cifrada y clave de cifrado. SHALL comprobar compatibilidad funcional además de healthchecks y distinguir este resultado de una publicación o despliegue remoto.

#### Scenario: Actualizar una base local con esquema anterior
- **WHEN** se reconstruye el stack local existente
- **THEN** los jobs de migración y bootstrap terminan correctamente antes de servir la API, se verifica el esquema esperado y responden los endpoints nuevos
- **AND** no se restablece el catálogo ni se usan bases de datos de otros proyectos
