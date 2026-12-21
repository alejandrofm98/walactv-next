# Spec Delta

## ADDED Requirements

### Requirement: Ajustes esenciales
Ajustes SHALL presentar solo idioma y elección de progreso WalacTV o Trakt, incluyendo las acciones de vinculación y recuperación pertinentes. SHALL retirar de la interfaz los bloques de créditos, renovación de credenciales IPTV, herramientas Ace Stream y gestión de contraseñas pedidos por el usuario, y evitar explicaciones y diagnósticos repetidos.

#### Scenario: Abrir ajustes como usuario o administrador
- **WHEN** se abre Ajustes con cualquiera de los roles
- **THEN** se muestran idioma y proveedor de progreso sin los bloques retirados
- **AND** errores, etiquetas accesibles y acciones de recuperación siguen siendo comprensibles

### Requirement: Canales en cuadrícula con filtros operables
En directo SHALL presentar los canales en cuadrícula adaptable con nombre, imagen disponible y acción de reproducción. Búsqueda, categoría, idioma y selección Todos/Favoritos/Recientes SHALL poder activarse con ratón, tacto y teclado, reflejar resultados vigentes y conservar contexto al volver del reproductor.

#### Scenario: Filtrar y volver de un canal
- **WHEN** se elige categoría e idioma, se reproduce un resultado y se vuelve
- **THEN** se conservan los filtros y la cuadrícula correspondiente, con foco útil
- **AND** cambiar o limpiar filtros no deja controles bloqueados por una capa ni por una carga terminada

### Requirement: Recomendaciones de Inicio con frescura acotada
Inicio SHALL volver a consultar recomendaciones al entrar después de quince minutos desde su última carga correcta, al cambiar idioma o fuente y al publicarse una generación nueva conocida. SHALL conservar las filas disponibles durante la renovación, evitar solicitudes simultáneas duplicadas y permitir reintentar errores. La documentación SHALL distinguir esta renovación de las cachés públicas y de la sincronización IPTV.

#### Scenario: Volver a Inicio tras vencer la caché
- **WHEN** se vuelve a Inicio después de quince minutos sin cambiar la fuente
- **THEN** se solicitan recomendaciones actuales y se descartan respuestas de contexto anterior
- **AND** una navegación inmediata adicional reutiliza la solicitud vigente
