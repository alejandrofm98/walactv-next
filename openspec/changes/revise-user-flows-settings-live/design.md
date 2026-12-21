# Design

## Context

Ver la motivación en proposal.md. El checkout contiene cambios anteriores extensos que deben conservarse. `LibraryComponent` concentra Inicio, Ajustes y catálogos; `PlayerComponent` reúne los reproductores. `account_language.go` guarda solo idioma; la existencia de `trakt_accounts` decide actualmente usar Trakt. El estado de salud Trakt se conserva en memoria y `classifyTraktHealth` trata cualquier 401 o 403 como nueva autorización. Esto es un riesgo identificado en código, no la causa demostrada del caso real: el coordinador deberá observar respuestas saneadas y la renovación antes de afirmar el diagnóstico.

`loadHome` reutiliza `homeLoadedSourceId` durante toda la vida del componente y no tiene TTL. Cinemeta conserva cada lote público quince minutos; el planificador del catálogo revisa vencimientos cada minuto, programa cada fuente a una hora y reintenta fallos a cinco minutos. Estas son capas distintas; ningún plazo garantiza contenido nuevo si el proveedor no cambió.

## Goals / Non-Goals

**Goals:** decisiones comprobables de progreso, controles operables, menos texto y navegación audiovisual propia de WalacTV. La escena es una persona eligiendo qué ver en una habitación tenue desde ordenador o móvil; se conserva el tema oscuro cálido existente, sus tokens y recursos.

**Non-Goals:** sustituir proveedores, copiar marcas de referencias, cambiar la importación IPTV, ampliar administración, borrar fuentes, modificar servicios antiguos o publicar. Las API retiradas de la interfaz no necesitan eliminarse: conservar contratos evita regresiones ajenas a esta petición.

## Decisions

1. Añadir a preferencias por usuario `progressSource: local|trakt`, persistido y validado en Go. La migración 018 añade una columna con valor inicial `local` y cambia a `trakt` solo usuarios ya vinculados durante la migración. Nuevos usuarios parten de WalacTV; completar una vinculación solicitada desde la elección Trakt activa Trakt. No usar solo almacenamiento del navegador ni hacer que elegir WalacTV borre la vinculación: el usuario pidió elegir proveedor, y ambos atajos producen un comportamiento distinto entre dispositivos o pierden una autorización útil.
2. Centralizar la consulta de proveedor y aplicarla a progreso, scrobble, acciones de biblioteca y trabajadores de sus colas. Al elegir WalacTV cancelar intenciones remotas todavía no enviadas mediante un estado terminal ya soportado, reteniendo registros y datos locales; no reactivar intenciones antiguas al volver a Trakt. Serializar la elección con las operaciones remotas por usuario, o documentar y probar el límite de operaciones ya aceptadas antes del cambio. No prometer que se revierte una petición ya procesada por Trakt. Ningún error de preferencia permite inferir conexión o enviar al proveedor equivocado.
3. La selección Trakt exige vínculo utilizable. Si falta vínculo, abrir autorización y persistir la elección tras éxito; cancelarla conserva la preferencia anterior. En errores de red mantener último estado confirmado y recuperación explícita. Usar comprobación remota acotada al actualizar estado, sin crear un ping continuo por cada render ni por cada navegación.
4. Corregir la clasificación de salud según contexto OAuth y operación: expiración renovable requiere refresco; 403 de una operación no demuestra por sí solo credenciales revocadas. Un rechazo definitivo del refresco permite pedir autorización. Una operación satisfactoria reemplaza la observación previa. Probar renovación, respuesta 403 no OAuth, 429, 5xx y recuperación con transporte simulado.
5. Simplificar Ajustes a dos áreas: idioma y progreso, con controles de vinculación dentro de esta última. Retirar los bloques pedidos y el acceso de herramientas Ace Stream. Mantener login, alta de fuente y acciones de recuperación necesarias fuera de Ajustes; la eliminación de UI no significa borrar datos o claves. No trasladar créditos a un nuevo bloque visible que contradiga la petición; conservar procedencia en documentación y revisar requisitos de atribución del proveedor antes de publicar.
6. Reutilizar cuadrícula, imágenes contenidas y títulos de canal del catálogo; no convertir directo en una tabla/guía densa. Investigar con clicks reales qué capa o estado bloquea filtros y corregir su causa; evitar simplemente suprimir `disabled` cuando hay una dependencia real. Conservar URL y cancelación de respuestas obsoletas existentes.
7. En directo abrir panel lateral o superpuesto de canales desde un botón dentro del vídeo, con búsqueda, canal activo, cierre, Escape y foco restaurado. Montarlo dentro del contenedor fullscreen, acotar alto y anchura y conservar cierre/lease al cambiar canal. En móvil puede ocupar el ancho disponible dentro del reproductor. No mostrar selector permanente debajo. VOD mantiene controles superpuestos y panel de pistas con espacio acotado; referencias funcionales de Nuvio/Stremio/Netflix sin copiar recursos.
8. Registrar instante de carga correcta de Inicio; renovar al entrar después de quince minutos o ante idioma, fuente o generación nueva conocida. Mantener filas anteriores durante carga y cancelación por contexto. Sin timer permanente ni polling de recomendaciones; la consulta Trakt/progreso conserva su política independiente. No declarar que las recomendaciones públicas se actualizan exactamente cada quince minutos: ese es un TTL de reutilización, no un reloj editorial remoto.

## File Ownership

- Implementador API: `apps/api/internal/api/account_language.go`, archivos `trakt*.go`, `library_progress.go`, `library_state.go`, `series_follows.go` cuando consuman proveedor, migración 018 y pruebas Go. Puede añadir módulo de preferencia para centralizar comprobación. No editar Angular ni estilos.
- Implementador interfaz: `apps/web/src/app/features/library/library.component.ts`, `features/player/player.component.ts`, `core/api.service.ts`, `models.ts`, `styles.css` e iconos si son necesarios. Este conjunto pertenece a un único implementador porque estilos, biblioteca y reproductor tienen dependencias compartidas; no asignarlos simultáneamente a otros agentes.
- Coordinador: revisión como usuario, documentación de evidencias en `docs/audits/`/`docs/local-verification.md`, coordinación de contratos y comprobación del stack local. Contrato API y despliegue se actualizan al integrar o mediante tarea explícita con propietario único.

## Risks / Trade-offs

- [El estado real de Trakt no se puede reproducir con proveedor simulado] → Separar verificación determinista de observación real; esta última la coordina el agente principal y nunca registra tokens, códigos o cookies.
- [El selector afecta varios caminos de progreso] → Probar lectura, pausa/fin, biblioteca y trabajador diferido; no limitarse al aspecto del selector.
- [Cambiar de proveedor no importa todo el historial] → Conservar los registros de ambos proveedores y no afirmar migración o mezcla automática; mostrar el proveedor elegido en Seguir viendo cuando haga falta.
- [Quitar paneles deja código sin uso] → Eliminar llamadas iniciales de administración/herramientas que ya no alimentan interfaz, conservando contratos backend existentes.
- [Una auditoría completa no garantiza todas las combinaciones] → Registrar rutas, tamaños, acciones ejecutadas y límites de reproducción real de forma explícita, distinguiendo mock y proveedor real.

## Migration Plan

La migración aditiva 018 se aplica mediante el job `migrate` existente, antes del API; mantener PostgreSQL externa a Compose en producción. Añadir columna/constraint y backfill de cuentas vinculadas puede requerir bloqueo breve de `users`; ejecutar con margen y recuperación preparados. Para la prueba usar únicamente PostgreSQL local independiente, conservar volumen y crear respaldo local privado si se actualiza el stack de usuario. Verificar valores iniciales, aislamiento, restricciones y reinicio del migrador.

La imagen anterior ignora la columna y usa Trakt cuando existe vínculo; por tanto un rollback de imagen conserva datos pero vuelve al comportamiento anterior de selección implícita. Documentar esa diferencia, no borrar columna ni ejecutar migraciones inversas. Si falla la migración transaccional, corregir y reintentar sin reset. No hay variables, dependencias, servicios o puertos nuevos. No ejecutar migraciones ni despliegues productivos; `origin/main` activa producción según la lectura Dokploy del 2026-11-01 y debe revalidarse antes de cualquier publicación autorizada.
