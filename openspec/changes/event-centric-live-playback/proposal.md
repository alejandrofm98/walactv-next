# Proposal

## Why

La cartelera de Eventos ya resuelve varios canales y señales para un mismo evento, pero al entrar al reproductor de directo se pierde ese contexto: la cabecera muestra solo el canal y el zapping recorre todos los canales. El usuario quiere seguir un evento concreto, verlo como protagonista y poder cambiar a otros canales o señales que lo emiten sin salir de la reproducción.

## What Changes

- Conservar en la navegación al reproductor el evento seleccionado y sus canales/señales disponibles, validados contra la cuenta y la fuente activas.
- Mostrar en el reproductor de directo el evento como título principal (equipos, deporte, competición, fase y horario) y el canal como dato secundario.
- Añadir «Otros canales» / «Otras señales» en la cabecera del directo y un panel accesible con pestañas «Del evento» y «Todos los canales»; cambiar de señal dentro del evento conserva el contexto del evento.
- Al usar el zapping general o el listado completo de canales, abandonar el contexto del evento para no atribuir otro canal al evento.
- Hacer que «Volver» desde un evento abierto en Eventos regrese a `/eventos`, y elevar el sintonizador móvil por encima de la barra inferior para que el CTA sea pulsable.

Fuera de alcance: cambios en la API Go, persistencia de eventos, emparejamiento por título de la guía EPG general o reproducción automática de otra señal.

## Capabilities

### New Capabilities

Ninguna.

### Modified Capabilities

- `sports-events`: contexto de evento en el reproductor de directo, cambio entre canales/señales del mismo evento y retorno a Eventos.

## Impact

Solo web Angular: utilidad de contexto de evento validada, navegación desde Eventos y Deportes ahora, reproductor de directo y estilos asociados. Sin migraciones, dependencias, variables de entorno ni cambios de contrato API.
