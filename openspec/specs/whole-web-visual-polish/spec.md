# Whole Web Visual Polish Specification

## Purpose

Mantener accesibles los filtros del catálogo y proporcionar una portada adaptable cuando no existe arte disponible.

## Requirements

### Requirement: Filtros móviles compactos y accesibles
El catálogo SHALL presentar búsqueda y filtros a 320–390 px CSS sin desbordamiento horizontal, recortes ni dependencia de hover. Los controles secundarios podrán agruparse en un panel accesible con indicación de filtros activos y acción de limpiar.

#### Scenario: Catálogo móvil con filtros
- **WHEN** se consulta el catálogo a 320, 375 y 390 px CSS con idioma y categoría activos
- **THEN** búsqueda, filtros activos, limpiar y primer resultado se pueden alcanzar sin una pila de controles que ocupe toda la primera pantalla de 740 px de alto
- **AND** teclado y lector de pantalla pueden abrir, usar y cerrar cualquier panel de filtros

### Requirement: Portada proporcionada sin arte
Inicio SHALL adaptar la portada destacada cuando faltan o fallan póster y fondo, conservando título y acción principal sin reservar columnas o altura vacías propias de una imagen ausente.

#### Scenario: Arte ausente o fallido
- **WHEN** el destacado no tiene imágenes o ambas fallan al cargar
- **THEN** usa una composición compacta con título, texto y acción legibles
- **AND** no conserva un bloque vacío del tamaño del póster ni retrasa Seguir viendo con una altura fija de portada ilustrada

### Requirement: Navegación de secciones accesible por teclado
La navegación principal SHALL anunciar la sección activa a tecnologías asistivas y ofrecer un enlace visible al recibir foco que salte al contenido principal.

#### Scenario: Navegar con teclado
- **WHEN** una persona tabula desde el inicio de una sección de biblioteca
- **THEN** el primer enlace permite saltar la navegación y enfoca el contenido principal
- **AND** la sección activa se identifica con `aria-current="page"` en las navegaciones de escritorio y móvil
