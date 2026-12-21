# Spec Delta

## ADDED Requirements

### Requirement: Diálogos accesibles y estados anunciados
Las confirmaciones del reproductor SHALL usar un diálogo accesible propio en lugar de `window.confirm`, con rol adecuado, nombre, foco inicial y atrapado, cierre con Escape cuando la operación lo permita y retorno de foco al control de origen. Los estados asíncronos relevantes de carga, error y guardado SHALL anunciarse con `aria-live`, `role="status"`, `role="alert"` o `aria-busy` según corresponda. Los textos del reproductor SHALL mantener tamaño y contraste legibles sin depender de hover.

#### Scenario: Confirmar conversión con teclado
- **WHEN** se abre la confirmación de conversión de audio o subtítulos desde el reproductor
- **THEN** el foco entra en un diálogo identificado, Escape cancela y el foco vuelve al control que lo abrió
- **AND** la operación se puede completar o cancelar sin ratón y sin `window.confirm`

#### Scenario: Error o guardado asíncrono
- **WHEN** falla una petición o termina un guardado de progreso/preferencia
- **THEN** el estado se muestra y se anuncia a tecnologías asistivas sin mover el foco fuera del diálogo o control activo
- **AND** el texto sigue siendo legible en móvil y con zoom 200 %
