## ADDED Requirements

### Requirement: Reproductor de directo centrado en el evento
Cuando el usuario abra un canal desde un evento de la cartelera o de «Deportes ahora», el reproductor SHALL conservar el contexto validado del evento (usuario, fuente, señal actual y canales/señales disponibles) y mostrar los equipos, deporte, competición, fase y horario como información principal, dejando el canal como dato secundario. Si el contexto no coincide con la fuente, la cuenta o la señal solicitada, SHALL ignorarlo y mostrar el reproductor de canal habitual. Las señales del evento SHALL seguir autorizándose en el servidor en cada reproducción y el contexto no SHALL contener URLs ni credenciales.

#### Scenario: Abrir un evento desde la cartelera o Inicio
- **WHEN** el usuario elige una señal de un evento en Eventos o pulsa un evento en «Deportes ahora»
- **THEN** el reproductor muestra los equipos del evento como título principal, su deporte/competición/fase/horario y el canal actual como dato secundario
- **AND** conserva el evento tras canonicalizar la URL o recargar la entrada

#### Scenario: Contexto ausente o no válido
- **WHEN** se abre un canal directamente, tras cambiar de fuente/cuenta o con un contexto manipulado que no coincide con la señal actual
- **THEN** se ignora el contexto y se muestra la cabecera de canal existente sin atribuir el evento a otro canal

### Requirement: Cambio entre canales y señales del mismo evento
En un evento en reproducción, la web SHALL ofrecer un acceso visible a otros canales o señales disponibles y un panel accesible agrupado por canal con calidad, título, opción para duplicados y marca de emisión actual. Al elegir otra señal del mismo evento SHALL conservar el evento como contexto; al usar el zapping general o la lista completa de canales SHALL abandonar el contexto del evento. El panel SHALL caber en móvil por encima de la navegación inferior y cerrarse con Escape devolviendo el foco a su disparador.

#### Scenario: Cambiar de canal o de calidad del evento
- **WHEN** el usuario abre «Otros canales» o «Otras señales» y elige otra señal disponible del evento
- **THEN** se abre una nueva reproducción autorizada de esa señal y la cabecera mantiene el mismo evento con el nuevo canal
- **AND** el panel indica qué señal está en emisión y desactiva su repetición

#### Scenario: Salir del evento con el zapping general
- **WHEN** el usuario cambia mediante los botones anterior/siguiente o la pestaña «Todos los canales» a un canal ajeno al evento
- **THEN** se limpia el contexto del evento y la cabecera vuelve a mostrar el canal como título principal

#### Scenario: Volver a Eventos
- **WHEN** el usuario entró desde `/eventos` y pulsa volver en el reproductor
- **THEN** regresa a `/eventos` conservando la sección de origen
