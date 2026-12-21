# Proposal

## Why

El usuario observa una solicitud de autorización Trakt pese a tener la cuenta vinculada, filtros de directo que no puede activar y una navegación de canales incómoda. Ajustes expone herramientas, credenciales, contraseñas y textos que distraen de elegir idioma y fuente de progreso; Inicio puede mantener recomendaciones indefinidamente en memoria.

## What Changes

- Reducir Ajustes a idioma y selección persistente entre progreso WalacTV y Trakt, conservando la vinculación cuando se elige el modo local.
- Corregir la clasificación y recuperación de la autorización Trakt a partir de respuestas reales saneadas; distinguir expiración renovable, rechazo definitivo y fallo temporal.
- Restaurar En directo en cuadrícula y corregir interacción, aplicación y recuperación de filtros.
- Integrar la selección de canales en el reproductor como panel accesible, sin una fila de cambio de canal debajo del vídeo; mantener controles VOD dentro del vídeo.
- Retirar de la interfaz los bloques de créditos, renovación de credenciales, herramientas Ace Stream y contraseñas pedidos por el usuario, además de textos redundantes.
- Documentar las cadencias de Inicio, Cinemeta y catálogo, y refrescar recomendaciones vencidas al volver a Inicio sin duplicar solicitudes.
- Verificar recorridos reales de acceso, Inicio, catálogos, filtros, fichas, favoritos, progreso y reproducción en escritorio y móvil con evidencias y límites explícitos.

## Capabilities

### New Capabilities

Ninguna.

### Modified Capabilities

- `trakt-progress-sync`: elección explícita de fuente de progreso conservando la vinculación.
- `integration-health`: autorización veraz y recuperación de observaciones obsoletas.
- `whole-web-visual-polish`: ajustes mínimos, cuadrícula de canales, filtros operables y frescura de Inicio.
- `live-program-guide`: selección de canal integrada y programación ligada al canal vigente.
- `vod-player-experience`: controles superpuestos y textos concisos.

## Impact

Angular, Go, contratos y documentación. Migración aditiva 018 para preferencia de progreso por usuario, compatible con vinculaciones existentes y con la imagen anterior. No requiere nuevas variables, dependencias ni cambios de Compose. PostgreSQL productiva y publicación quedan fuera del alcance autorizado.
