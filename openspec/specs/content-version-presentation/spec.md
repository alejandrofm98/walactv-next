# Content Version Presentation Specification

## Purpose

Ayudar a elegir una versión IPTV mediante atributos legibles, sin atribuir a un archivo una calidad o idioma que no haya sido declarado o verificado.

## Requirements

### Requirement: Atributos honestos de versión
Las opciones de versión SHALL mostrar en la ficha y en el reproductor solo idioma y calidad declarada o inferida de una etiqueta explícita del título, separados por `·`; el formato, la extensión y el título original SHALL quedar en la información técnica de la ficha y no en la elección. Dos versiones con los mismos atributos visibles SHALL distinguirse con `· Opción N` estable por identificador. Si no consta ningún atributo, la opción SHALL mostrarse como `Versión N`. SHALL evitarse inventar calidad, códec, pistas internas o deducir atributos por la extensión.

#### Scenario: Versión con datos parciales
- **WHEN** solo se conoce el idioma de una versión
- **THEN** la opción muestra solo ese idioma y la calidad desconocida no se rellena ni se infiere por la extensión

#### Scenario: Varias versiones equivalentes
- **WHEN** dos fuentes comparten idioma y calidad visibles
- **THEN** se etiquetan como `Opción 1`, `Opción 2`, etc. y la etiqueta se mantiene estable en ficha y reproductor

#### Scenario: Versión sin datos
- **WHEN** una versión no declara idioma ni calidad reconocible
- **THEN** se muestra como `Versión N` y el detalle técnico indica que los datos no están disponibles

#### Scenario: Nombre largo y pantalla estrecha
- **WHEN** se elige una versión en móvil o con teclado
- **THEN** las opciones se leen sin depender de hover ni de un texto cortado dentro del selector y la hoja admite búsqueda por idioma o calidad

### Requirement: Preferencia conservada sin selección ambigua
La selección de versión SHALL conservarse durante la ficha y el retorno desde su reproducción. La última preferencia de idioma/calidad SHALL recordarse por usuario en el mismo dispositivo y orientar la presentación sin sustituir silenciosamente una elección explícita por otra versión.

#### Scenario: Actualización de versiones
- **WHEN** cambia el inventario de versiones mientras una está seleccionada
- **THEN** se conserva si sigue disponible o se comunica su ausencia y se exige nueva elección antes de reproducir
