# Spec Delta

## Purpose

Reducir el tamaño y la complejidad de las pantallas principales, eliminar cargas duplicadas y hacer que la persistencia local y los estilos sean tolerantes y medibles dentro de los presupuestos de producción.

## ADDED Requirements

### Requirement: Resolución única de rutas de contenido
Cada navegación o cambio de parámetros de ruta SHALL ejecutar una sola resolución de contenido y como máximo una carga de datos por recurso, aunque cambien simultáneamente parámetros y query. SHALL conservarse el foco, los filtros, el historial, las URLs canónicas y el comportamiento de Atrás/Adelante.

#### Scenario: Cambio simultáneo de parámetros y query
- **WHEN** se navega a una ficha o episodio cambiando a la vez el parámetro de ruta y los query params
- **THEN** `handleContentRoute` se resuelve una vez por navegación y no se duplican peticiones de catálogo/ficha
- **AND** se conservan foco, filtros y retorno al contexto anterior

#### Scenario: URL directa y navegación atrás
- **WHEN** se abre una URL directa o se usa Atrás/Adelante entre catálogo, ficha y reproductor
- **THEN** la resolución y las cargas siguen siendo únicas y los parámetros inválidos se normalizan como hasta ahora
- **AND** no se pierde el estado de filtros/contexto al volver

### Requirement: Persistencia local encapsulada
El acceso a `localStorage` SHALL centralizarse en un servicio que capture errores de almacenamiento, valide JSON y forma, use claves con ámbito de usuario/fuente y no guarde secretos ni URLs privadas. Un fallo o datos corruptos SHALL degradar a valores por defecto sin romper la interfaz.

#### Scenario: Almacenamiento no disponible o corrupto
- **WHEN** `localStorage` lanza excepción por modo privado/cuota o contiene JSON inválido
- **THEN** la aplicación sigue funcionando con valores por defecto seguros
- **AND** no se muestra un error técnico ni se bloquea la navegación

#### Scenario: Cambio de cuenta o fuente
- **WHEN** cambia la cuenta o la fuente activa
- **THEN** recientes y preferencias locales no se mezclan entre cuentas/fuentes
- **AND** las claves no contienen secretos, tokens ni URLs de medios

### Requirement: Componentes y estilos dentro de presupuestos
Library y Player SHALL dividirse en componentes independientes por dominio y sus estilos SHALL residir en archivos por componente/subcomponente, sin superar el budget configurado de estilos por componente sin relajar ese budget. La hoja global SHALL reducir selectores duplicados y usos de `!important`, y la build de producción SHALL mantener las rutas lazy y pasar los presupuestos.

#### Scenario: Build de producción
- **WHEN** se ejecuta la build de producción de Angular con los budgets actuales
- **THEN** ningún componente supera el máximo de `anyComponentStyle` y el bundle inicial cumple el budget configurado
- **AND** Library y Player siguen cargándose de forma perezosa y las pantallas mantienen su comportamiento

#### Scenario: Estilos mantenibles
- **WHEN** se comparan los estilos antes y después
- **THEN** disminuyen los selectores duplicados y los `!important` sin cambiar la apariencia acordada en escritorio y móvil
- **AND** los estilos de cada componente se pueden mantener sin editar miles de líneas inline
