# Content Version Presentation Specification

## Purpose

Ayudar a elegir una versión IPTV mediante atributos legibles, sin atribuir a un archivo una calidad o idioma que no haya sido declarado o verificado.

## Requirements

### Requirement: Atributos honestos de versión
Las opciones de versión SHALL mostrar nombre completo de idioma, resolución declarada o inferida de una etiqueta explícita y formato disponible. SHALL diferenciar valores desconocidos y conservar el nombre original consultable sin inventar calidad, códec ni pistas internas.

#### Scenario: Versión con datos parciales
- **WHEN** solo se conocen idioma y extensión de una versión
- **THEN** se muestran esos atributos y se identifica la resolución como desconocida sin asumirla por la extensión

#### Scenario: Nombre largo y pantalla estrecha
- **WHEN** se elige una versión con nombre largo en móvil o con teclado
- **THEN** los atributos y la selección actual se pueden leer sin depender de hover ni de un texto cortado dentro del selector

### Requirement: Preferencia conservada sin selección ambigua
La selección de versión SHALL conservarse durante la ficha y el retorno desde su reproducción. La última preferencia de idioma/calidad SHALL recordarse por usuario en el mismo dispositivo y orientar la presentación sin sustituir silenciosamente una elección explícita por otra versión.

#### Scenario: Actualización de versiones
- **WHEN** cambia el inventario de versiones mientras una está seleccionada
- **THEN** se conserva si sigue disponible o se comunica su ausencia y se exige nueva elección antes de reproducir
