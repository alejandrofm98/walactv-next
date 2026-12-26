# Spec Delta

## Purpose

Obtener de forma acotada y privada los segmentos de intro, recap, outro y post-créditos de episodios desde IntroDB para que el reproductor pueda marcar y saltar la intro y ofrecer el siguiente episodio al entrar en los créditos.

## ADDED Requirements

### Requirement: Consulta IntroDB acotada desde el servidor
El sistema SHALL consultar IntroDB solo desde la API Go, al host fijo `https://api.introdb.app` y a `GET /segments` con IMDb de la serie, temporada y episodio. SHALL aplicar timeout de 3 s, límite de 64 KiB, prohibición de redirecciones, una sola petición simultánea por clave y enfriamiento acotado ante 429, 5xx, red o timeout; SHALL ignorar segmentos inválidos y no enviar credenciales, sesiones, URLs IPTV ni títulos.

#### Scenario: Episodio con segmentos
- **WHEN** la API consulta un episodio identificado por IMDb de serie, temporada y episodio
- **THEN** envía una única petición GET a IntroDB con esos parámetros y normaliza intro, recap, outro y post-créditos a segundos
- **AND** usa milisegundos cuando están presentes y segundos como alternativa, y descarta cualquier segmento con inicio negativo o fin no posterior al inicio

#### Scenario: Respuesta ajena o excesiva
- **WHEN** IntroDB devuelve otro IMDb, temporada o episodio, marca la respuesta como película, supera 64 KiB o no es JSON válido
- **THEN** la respuesta se rechaza y se devuelve estado `unavailable` sin exponer el cuerpo ni provocar reintentos en bucle

### Requirement: Autorización e identidad de serie previas
El endpoint `GET /api/v1/sources/{id}/series/{seriesId}/episodes/{episodeId}/segments` SHALL exigir sesión autenticada, validar que la fuente pertenece a la sesión, que la serie existe en la generación activa y que el episodio pertenece a la lista de esa serie. SHALL resolver el IMDb de la serie con la identidad estructurada del proveedor o una resolución TMDB verificada y vigente, sin consultar TMDB ni asociar por título aproximado, y SHALL responder `Cache-Control: private, no-store`.

#### Scenario: Acceso ajeno o episodio inexistente
- **WHEN** se solicita otra fuente, una serie fuera de la generación activa o un episodio que no pertenece a la serie
- **THEN** la API rechaza la solicitud con el código de autorización o no encontrado correspondiente sin consultar IntroDB

#### Scenario: Serie sin identidad externa
- **WHEN** la serie activa no tiene IMDb válido ni resolución verificada vigente
- **THEN** la API responde 200 con `status:"unavailable"` sin tráfico a IntroDB ni TMDB

### Requirement: Respuesta normalizada y caché persistente
El sistema SHALL cachear en PostgreSQL los resultados por IMDb de serie, temporada y episodio con estados `ready` o `empty`, sin incluir datos privados de usuario o fuente. SHALL usar TTL de 7 días cuando hay segmentos o ausencia confirmada por IntroDB y de 6 horas cuando no hay información, SHALL servir solo entradas vigentes y con payload válido y SHALL responder `{status:"ready"|"empty"|"unavailable"}` con segmentos `{startSeconds,endSeconds}` válidos u omitidos. Un fallo del proveedor o del almacén SHALL degradar a `unavailable` o a datos cacheados sin afectar la reproducción.

#### Scenario: Segunda apertura del episodio
- **WHEN** un episodio ya cacheado y vigente se consulta de nuevo o desde otro usuario
- **THEN** la API responde con la caché sin llamar a IntroDB
- **AND** expira la entrada según haya segmentos, ausencia confirmada o desconocidos

#### Scenario: IntroDB no responde
- **WHEN** IntroDB devuelve error, timeout, 429 o 5xx
- **THEN** la API responde estado `unavailable` sin guardar un error definitivo como ausencia confirmada
- **AND** durante el enfriamiento no se repiten llamadas al proveedor

### Requirement: Degradación aislada de reproducción
La obtención de segmentos SHALL ser opcional y asíncrona respecto a la reproducción VOD; su ausencia, error, lentitud o estado vacío SHALL NOT impedir iniciar, continuar, buscar, cerrar o guardar el progreso de un episodio.

#### Scenario: Segmentos no disponibles durante reproducción
- **WHEN** el reproductor abre un episodio y la consulta de segmentos falla, agota el tiempo o devuelve `empty`/`unavailable`
- **THEN** el vídeo continúa sin cambio de estado ni mensaje bloqueante
- **AND** no se muestran marcas ni acciones de salto inventadas y el flujo de fin natural sigue disponible
