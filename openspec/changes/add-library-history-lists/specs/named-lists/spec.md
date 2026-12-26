# Spec Delta

## ADDED Requirements

### Requirement: Biblioteca filtrable e historial privado
La biblioteca SHALL ofrecer Mi lista, Historial y Listas con filtros, orden y búsqueda; el historial SHALL derivarse del progreso autorizado y ocultar entradas mediante `hidden` sin borrar el historial de Trakt sin confirmación.

#### Scenario: Filtrar y quitar del historial
- **WHEN** el usuario filtra Mi lista o el historial y quita una entrada del historial
- **THEN** la vista refleja el filtro y la entrada desaparece de la lista sin exponer datos de otra cuenta

### Requirement: Listas privadas con nombre
El sistema SHALL permitir crear, editar, eliminar, añadir y quitar títulos en listas propias con límites y validación en Go; los elementos SHALL resolverse solo contra el catálogo activo autorizado.

#### Scenario: Crear y añadir título
- **WHEN** el usuario crea una lista y añade un título desde la ficha
- **THEN** la lista persiste tras recargar y resuelve su destino exacto sin guardar URLs del proveedor
