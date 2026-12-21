# Spec Delta

## ADDED Requirements

### Requirement: Alternativas de versión diferenciables
Las versiones SHALL usar idioma, calidad declarada, formato y categoría disponibles para distinguir alternativas. Si todos los atributos públicos coinciden, SHALL añadir un identificador legible y estable de alternativa sin inventar diferencias de códec, bitrate, audio o resolución.

#### Scenario: Dos opciones públicamente iguales
- **WHEN** dos versiones tienen el mismo nombre, idioma, formato y calidad desconocida
- **THEN** se distinguen como alternativas diferentes y la selección actual es inequívoca dentro y fuera del selector
- **AND** el usuario puede consultar el título original y categoría sin depender de hover
