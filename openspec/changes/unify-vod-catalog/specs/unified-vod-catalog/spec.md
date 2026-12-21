# Spec Delta

## Purpose

Permitir explorar y buscar películas y series del proveedor desde una experiencia común enriquecida con identidades verificadas.

## ADDED Requirements

### Requirement: Catálogo único

El sistema SHALL ofrecer una sola búsqueda por nombre para películas y series que incluya obras identificadas y entradas del proveedor sin identificar.

#### Scenario: Resultado sin identificar
- **WHEN** una entrada sin identidad confirmada coincide con el nombre buscado
- **THEN** aparece junto a los resultados identificados sin confundirse con otra obra

### Requirement: Agrupación segura de versiones

El sistema SHALL agrupar las versiones solo cuando tengan la misma identidad IMDb verificada y permitir elegir una versión disponible en la ficha.

#### Scenario: Nombres diferentes de la misma obra
- **WHEN** dos entradas tienen la misma identidad IMDb verificada
- **THEN** se muestran como una obra con sus versiones

#### Scenario: Nombres similares sin identidad confirmada
- **WHEN** dos entradas tienen nombres similares pero no una identidad IMDb verificada común
- **THEN** no se agrupan automáticamente

### Requirement: Filtros y acceso a otros contenidos

El sistema SHALL aplicar el filtro de género solo a obras con género confirmado y proporcionar acceso directo a las entradas todavía no identificadas sin recorrer todo el catálogo.

#### Scenario: Género desconocido
- **WHEN** se selecciona un género
- **THEN** se excluyen las entradas sin ese género confirmado

### Requirement: Datos privados y procesamiento acotado

El sistema SHALL limitar los resultados a la fuente autorizada, paginarlos y evitar depender de llamadas externas para cada entrada del catálogo.

#### Scenario: Catálogo grande
- **WHEN** se consulta un catálogo con cientos de miles de entradas
- **THEN** la aplicación devuelve una página acotada sin cargar todo el catálogo en el navegador

### Requirement: Variantes regionales del español

El sistema SHALL diferenciar castellano y español latino cuando el proveedor indique la variante, conservando una opción separada para español sin región confirmada. SHALL aplicar el idioma a categorías, resultados y versiones sin consultar pistas de reproducción.

#### Scenario: Etiquetas regionales
- **WHEN** una entrada indica LAT, latino o LATAM
- **THEN** puede filtrarse por español latino y no se presenta como castellano
- **WHEN** una entrada indica castellano, España o la etiqueta IPTV ES
- **THEN** puede filtrarse por castellano
- **WHEN** una entrada indica solo español sin variante
- **THEN** permanece en español sin especificar

### Requirement: Carátulas del catálogo

El sistema SHALL reutilizar la carátula TMDB guardada para la identidad verificada y vigente del contenido, con alternativa IPTV cuando exista.

#### Scenario: Imagen disponible en la ficha
- **WHEN** los metadatos guardados de la entrada incluyen una carátula válida
- **THEN** el catálogo puede mostrarla sin consultar TMDB por cada tarjeta

### Requirement: Filas de recomendaciones verificables
El sistema SHALL mostrar populares de Cinemeta y SHALL mostrar filas de plataforma o tendencias solo cuando existan categorías correspondientes en el catálogo del proveedor.

#### Scenario: Populares de Cinemeta
- **WHEN** se muestra la página inicial de películas o series
- **THEN** la aplicación presenta títulos populares disponibles en el proveedor y los separa del resto del catálogo

#### Scenario: Categoría de plataforma disponible
- **WHEN** el proveedor contiene una categoría Netflix, HBO/Max o de tendencias
- **THEN** la fila correspondiente muestra títulos de esa categoría y permite abrir su ficha

#### Scenario: No existe una categoría de plataforma
- **WHEN** no hay una categoría coincidente en el proveedor
- **THEN** la aplicación omite esa fila sin clasificar títulos por conjetura

### Requirement: Nombres completos de idioma
El sistema SHALL mostrar el idioma con su nombre legible en la ficha y en los filtros, manteniendo separadas las variantes regionales identificadas.

#### Scenario: Idioma castellano
- **WHEN** el catálogo etiqueta un título como `es-es`
- **THEN** la interfaz muestra «Castellano» y el rótulo «Idioma»

#### Scenario: Idioma español latino
- **WHEN** el catálogo etiqueta un título como `es-419`
- **THEN** la interfaz muestra «Español latino» en vez del código regional

### Requirement: Créditos globales de metadatos
El sistema SHALL mostrar los créditos de TMDB en una sección global de créditos y SHALL evitar repetir el aviso en cada ficha de contenido.

#### Scenario: Ficha de contenido
- **WHEN** se abre el detalle de una película o serie
- **THEN** la ficha no muestra el bloque de marca y aviso de TMDB

#### Scenario: Sección de créditos
- **WHEN** el usuario abre Cuenta/Créditos
- **THEN** ve el logotipo oficial de TMDB y el aviso de atribución requerido
