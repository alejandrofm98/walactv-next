# Proposal

## Why

El reproductor VOD solo detecta el final de un episodio cuando el vídeo termina y, hasta entonces, no conoce dónde empiezan la intro o los créditos. La persona tiene que esperar a que terminen los créditos para ver la oferta de siguiente episodio y no puede saltar introducciones ni ver en la línea de tiempo qué tramos son intro o créditos.

## What Changes

- Integrar IntroDB desde la API Go para consultar bajo demanda los segmentos de un episodio (intro, recap, outro y post-créditos) usando el IMDb de la serie, temporada y episodio ya resueltos en el catálogo.
- Añadir un endpoint autenticado y privado por episodio que valida fuente, generación activa y pertenencia del episodio; responde una vista normalizada (`ready`, `empty` o `unavailable`) y nunca bloquea la reproducción.
- Persistir una caché global aditiva en PostgreSQL (migración 023) por IMDb/temporada/episodio con TTL diferenciado para datos encontrados, ausencia confirmada y desconocidos; sin claves, sin datos privados de la fuente y sin tráfico al navegador hacia terceros.
- En el reproductor VOD de episodios: marcar intro y créditos en la línea de tiempo, ofrecer «Saltar intro» mientras se reproduce la intro y resolver el siguiente episodio al entrar en los créditos para mostrar una acción explícita de siguiente episodio, conservando la oferta al final natural como respaldo.
- Mantener sin cambios Live, películas, reproducción automática (no se añade), peticiones de envío a IntroDB, preferencias persistentes, variables de entorno, CSP y Compose.

## Capabilities

### New Capabilities

- `episode-segments`: obtención acotada de segmentos de episodio desde IntroDB, resolución de identidad de serie, caché persistente, degradación aislada y contrato del endpoint autenticado.

### Modified Capabilities

- `vod-player-experience`: marcas de intro/créditos, salto de intro y oferta de siguiente episodio al entrar en los créditos con cierre y lease previos.

## Impact

API Go (adaptador IntroDB, endpoint, migración aditiva `023`), Angular (modelos, servicio y reproductor de episodios), documentación de contrato y despliegue, y pruebas deterministas con proveedor simulado. No requiere claves nuevas ni servicios/Compose adicionales. PostgreSQL productiva no se consulta ni se migra en esta tarea; no hay push ni despliegue.
