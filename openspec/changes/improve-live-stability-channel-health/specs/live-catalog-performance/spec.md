# Spec Delta

## Purpose

Reducir el coste de navegar y cambiar de canal en catálogos grandes sin alterar el orden estable, la paginación ni la compatibilidad de datos.

## ADDED Requirements

### Requirement: Navegación de canales por clave con caché acotada
La API SHALL calcular vecinos de directo con consultas de clave sobre `(title_search,id)` y un índice compuesto aditivo, y SHALL cachear de forma acotada el total visible por fuente, generación y conjunto de canales ocultos durante 30 segundos. El canal actual SHALL conservarse aunque esté en cuarentena y los vecinos SHALL excluir canales ocultos.

#### Scenario: Zapping en catálogo grande
- **WHEN** se abre o cambia de canal en una fuente con decenas de miles de canales
- **THEN** los vecinos se resuelven con límites por clave y no con una ventana global ordenada por petición
- **AND** el orden, la numeración, el salto circular y la exclusión de ocultos se conservan

### Requirement: Caché acotada de guía agrupada
La guía agrupada SHALL reutilizar páginas ya calculadas durante 15 segundos con un máximo de 64 entradas, separando por fuente, generación, filtros, ocultos e `includeHidden`, y SHALL invalidarse al olvidar la fuente.

#### Scenario: Repetición de página o cambio de filtros
- **WHEN** se repite la misma página de guía dentro de la vigencia
- **THEN** se responde desde la caché acotada sin escanear de nuevo el catálogo
- **AND** un cambio de generación, filtros o canales ocultos no reutiliza una página de otra clave

### Requirement: Selector de Multivista consciente de salud
El selector de canales de Multivista SHALL ocultar por defecto los canales en cuarentena y SHALL ofrecer «Mostrar con problemas» para consultarlos marcados. Cada recuadro SHALL usar la configuración HLS compartida y recuperación acotada propia.

#### Scenario: Elegir canal en Multivista
- **WHEN** la persona abre el selector con canales sanos y en cuarentena
- **THEN** solo ve los sanos salvo que active mostrar problemas, que los muestra marcados
- **AND** un recuadro con error fatal temporal reintenta de forma acotada
