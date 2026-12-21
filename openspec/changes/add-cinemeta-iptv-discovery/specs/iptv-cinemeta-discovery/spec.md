# Spec Delta

## Purpose

Permitir descubrir películas y series mediante Cinemeta mostrando correspondencias verificadas con el catálogo IPTV privado del usuario, incluida la identificación progresiva y consentida de títulos sin IDs mediante TMDB.

## ADDED Requirements

### Requirement: Descubrimiento explícito solo para VOD
La aplicación SHALL ofrecer «Descubrir con Cinemeta» en Películas y Series, separado del catálogo IPTV completo. SHALL conservar Directos, favoritos, rutas de ficha y reproducción existentes sin filtros Cinemeta.

#### Scenario: Entrada voluntaria y exclusión de Directos
- **WHEN** se inicia sesión, sincroniza IPTV, abre el catálogo habitual o navega por Directos
- **THEN** no se consulta Cinemeta y el catálogo conserva su comportamiento actual
- **WHEN** el usuario activa descubrimiento de películas o series
- **THEN** ve atribución Cinemeta y una explicación de la cobertura por IMDb; puede regresar al catálogo completo

### Requirement: Identidad IMDb conservadora
El sistema SHALL unir exclusivamente IMDb IDs válidos e iguales del mismo tipo entre Cinemeta y el catálogo IPTV activo, procedentes del proveedor o de una asociación privada verificada mediante TMDB. SHALL excluir contradicciones conocidas de año/tipo y asociaciones caducadas o que ya no describan el elemento actual. El GET de descubrimiento SHALL no resolver títulos ni iniciar trabajo de fondo.

#### Scenario: Identidad frente a remakes y títulos localizados
- **WHEN** Cinemeta e IPTV tienen el mismo IMDb y tipo, títulos en idiomas distintos y ningún año conocido contradictorio
- **THEN** se admite la correspondencia
- **WHEN** solo coincide el título y aún no hay asociación verificada, falta IMDb, difiere el IMDb, el tipo o el año conocido
- **THEN** no aparece en descubrimiento y permanece disponible en el catálogo IPTV habitual, con explicación de la cobertura y acceso al enriquecimiento voluntario

#### Scenario: Varias versiones IPTV
- **WHEN** dos películas IPTV con distintas calidades comparten IMDb válido
- **THEN** se presenta una sola tarjeta de la obra y sus versiones quedan disponibles en la ficha con identidad IPTV diferenciada y acceso a cada recurso original

### Requirement: Resultado único por obra verificada
El descubrimiento SHALL agrupar por tipo e IMDb verificado después de aplicar categoría e idioma IPTV, mostrar una tarjeta por grupo y conservar un representante IPTV estable. SHALL no usar título, calidad o parecido como autoridad de agrupación ni repetir el grupo en páginas sucesivas. El catálogo IPTV completo SHALL conservar sus entradas originales.

#### Scenario: Variantes y nombres diferentes
- **WHEN** varias entradas cumplen los filtros y comparten tipo/IMDb válido, aunque sus títulos, idiomas o etiquetas de calidad sean diferentes
- **THEN** aparece una sola tarjeta que permite abrir la selección de versiones del grupo
- **WHEN** dos entradas tienen el mismo título pero distintos IMDb o tipos
- **THEN** no se fusionan por semejanza de nombre

#### Scenario: Filtros antes de agrupar
- **WHEN** una obra tiene versiones ES y EN y el filtro privado selecciona ES
- **THEN** la tarjeta se representa con una versión ES y el selector conserva ese filtro; no se envía el idioma a Cinemeta
- **WHEN** ninguna versión cumple categoría/idioma
- **THEN** la obra no aparece en esa consulta

### Requirement: Elección local de versión IPTV
La ficha SHALL ofrecer las versiones IPTV autorizadas de la obra mediante una lectura local paginada, con idioma aproximado y calidad indicada por el proveedor cuando exista. SHALL mantener la identidad de cada versión y reproducir solo la seleccionada, sin iniciar playback al cambiarla. El listado de versiones SHALL no consultar Cinemeta ni TMDB.

#### Scenario: Idioma y calidad indicados
- **WHEN** se abre una obra con varias versiones
- **THEN** se puede elegir una versión por su idioma aproximado, etiqueta de calidad y título IPTV; las calidades desconocidas se indican como tales y no se confunde formato con resolución
- **WHEN** se elige una película
- **THEN** la ruta, favorito, progreso y reproducción corresponden a su item/contentKey IPTV, conservando el regreso a la tarjeta agrupada

#### Scenario: Serie con catálogos de episodios distintos
- **WHEN** se cambia de una versión de serie a otra
- **THEN** se cancelan y descartan peticiones anteriores, se vacían temporada/episodios y se consulta solo la serie IPTV seleccionada; no se mezclan episodios de ambas versiones

#### Scenario: Más versiones y contexto cambiado
- **WHEN** hay más de 40 versiones válidas o se agota una ventana acotada de candidatos
- **THEN** el listado permite continuar sin omitir ni repetir versiones y no presenta un total no calculado
- **WHEN** cambia la generación, la identidad del ancla, fuente o sesión, o expira su cursor
- **THEN** se invalida la continuación y se ofrece reiniciar, sin usar versiones del contexto anterior

#### Scenario: Ruta directa y ancla sin IMDb
- **WHEN** se abre o recarga la ruta de un item IPTV
- **THEN** el backend reconstruye su grupo desde la identidad actual autorizada; si carece de IMDb utilizable, el selector solo contiene ese item sin intentar resolver títulos
- **WHEN** otra persona intenta usar el ancla o cursor de versiones
- **THEN** no recibe títulos, versiones ni señales privadas y no se realiza tráfico externo

#### Scenario: Versiones pendientes de identificar
- **WHEN** una entrada comparte título/calidad aparente pero no tiene IMDb del proveedor ni asociación privada vigente y verificada
- **THEN** no se incorpora al grupo por parecido; el selector explica que puede haber otras versiones pendientes de identificar y no inicia búsquedas TMDB
- **WHEN** una versión tiene IMDb estructurado válido del proveedor y su trabajo de enriquecimiento aún está pendiente
- **THEN** puede incluirse por ese IMDb, aplicando las mismas comprobaciones de tipo, año, propiedad y generación

### Requirement: Lectura por identidad con coste acotado
Las lecturas de descubrimiento y versiones SHALL localizar candidatos mediante índices por IMDb y consultas por lote, antes de validar huellas. SHALL mantener ramas de proveedor y resolución privadas con precedencia del proveedor, sin recorrer el catálogo completo por ficha ni hacer N+1 por variante. Los índices SHALL añadirse mediante migración aditiva compatible con la imagen anterior.

#### Scenario: Fuente con catálogo grande
- **WHEN** se consulta una obra en una fuente con más de 250k entradas
- **THEN** ambas procedencias de IMDb disponen de índices por su ámbito privado e identidad; las consultas separan las ramas sin un OR entre tablas que obligue a recorrer la fuente
- **WHEN** se instala la migración 007
- **THEN** solo añade índices, no modifica 003–006 ni datos, no hace HTTP y el rollback de imagen conserva los índices

### Requirement: Disponibilidad y reproducción exclusivamente IPTV
Cada resultado SHALL pertenecer a la generación activa de la fuente autorizada y tener identidad IPTV utilizable por el flujo de reproducción vigente. Cinemeta SHALL no crear películas, episodios, URLs de vídeo ni permisos. La disponibilidad SHALL significar presencia IPTV, sin garantizar que el proveedor entregue el flujo en ese momento.

#### Scenario: Obra externa ausente y serie propia
- **WHEN** Cinemeta devuelve una obra ausente del catálogo IPTV del usuario
- **THEN** la obra no se muestra ni ofrece reproducción
- **WHEN** una serie propia aparece en descubrimiento
- **THEN** abre sus temporadas y episodios IPTV mediante el flujo existente; solo los episodios IPTV autorizados pueden reproducirse y Cinemeta no añade episodios

#### Scenario: Catálogo modificado antes de reproducir
- **WHEN** una obra previamente mostrada desaparece de la generación activa o se elimina su fuente
- **THEN** una nueva consulta la excluye y el flujo de reproducción vuelve a autorizarla, sin usar disponibilidad externa ni permisos de una página antigua

### Requirement: Búsqueda y filtros con procedencia
El descubrimiento SHALL admitir catálogo Popular, género y búsqueda explícita Cinemeta, combinables con categoría e idioma aproximado IPTV mediante intersección en Go. SHALL validar filtros y tipos antes de red, mostrar etiquetas españolas y conservar los identificadores externos sin inferir idioma de audio desde Cinemeta.

#### Scenario: Combinación y validación
- **WHEN** se solicita una película de género Drama con búsqueda y categoría/idioma IPTV
- **THEN** solo se muestran correspondencias que cumplen los filtros externos y privados; categoría e idioma privados no se envían a Cinemeta
- **WHEN** se solicita un tipo live, género no permitido, búsqueda de más de 150 caracteres o cursor manipulado
- **THEN** se devuelve 400 sin petición externa

### Requirement: Paginación incremental honesta y acotada
El sistema SHALL paginar después de intersectar y agrupar, conservando orden Cinemeta y continuidad sin omisiones por cortar una página externa. SHALL devolver como máximo 40 obras únicas por respuesta y un cursor de continuación privado. SHALL distinguir fin externo, exploración parcial y fallo temporal sin presentar el total Cinemeta como total IPTV.

#### Scenario: Página dispersa y buffer pendiente
- **WHEN** tres páginas externas consecutivas no contienen correspondencias
- **THEN** la respuesta puede estar vacía pero indica exploración parcial y permite continuar mientras exista continuidad externa
- **WHEN** una página externa produce más de 40 obras únicas coincidentes
- **THEN** las restantes se conservan para la siguiente página sin saltarlas ni repetir obras ya entregadas; las variantes adicionales de una obra no consumen tarjetas de la página

#### Scenario: Cambio de consulta o catálogo
- **WHEN** cambian filtros o tipo
- **THEN** se reinicia la continuación
- **WHEN** cambia la generación activa, expira el cursor o reinicia API
- **THEN** se indica reinicio requerido y la UI ofrece recomenzar sin mezclar resultados de generaciones distintas

### Requirement: Aislamiento privado previo a caché y red
El sistema SHALL autorizar sesión y propiedad de fuente antes de cualquier consulta o acceso a caché. SHALL vincular cursores y resultados a usuario, sesión, fuente, generación y filtros. SHALL no compartir respuestas privadas, credenciales, catálogo IPTV ni asociaciones entre usuarios.

#### Scenario: Dos usuarios y sesión revocada
- **WHEN** B usa una fuente o cursor de A
- **THEN** no recibe títulos, conteos ni señales de caché privados de A; fuente ajena responde 404 y cursor ajeno se rechaza sin red
- **WHEN** se cierra sesión o elimina la fuente con una petición en curso
- **THEN** se descarta su respuesta y los cursores privados quedan inutilizables

#### Scenario: Privacidad de solicitudes externas
- **WHEN** el usuario escribe y envía una búsqueda de descubrimiento
- **THEN** Cinemeta recibe solo tipo, búsqueda explícita, género público y desplazamiento; nunca IDs IPTV, usuario, fuente, categoría privada, idioma privado, credenciales ni historial

### Requirement: TMDB español y degradación independiente
Las fichas SHALL seguir usando TMDB `es-ES` bajo demanda y fallback IPTV según el contrato vigente. Cinemeta SHALL aportar clasificación y descubrimiento con atribución, sin sustituir detalles españoles ni hacer que playback dependa de metadata externa. Fallos externos SHALL preservar el catálogo habitual y mensajes españoles recuperables.

#### Scenario: Fallo de Cinemeta y detalles localizados
- **WHEN** Cinemeta falla o no cubre una obra
- **THEN** se ofrece volver al catálogo IPTV sin borrar filtros de este, sin impedir reproducción y sin confundir fallo con ausencia de obras
- **WHEN** se abre una ficha encontrada
- **THEN** se utiliza su identidad IPTV para pedir los detalles TMDB existentes; sinopsis inglesa Cinemeta no sustituye sinopsis española

### Requirement: Límites externos y operación compatible
El adaptador SHALL usar HTTPS y hosts Cinemeta fijos permitidos, timeout máximo 5 segundos, respuesta máxima 2 MiB, dos solicitudes simultáneas y cuatro solicitudes por segundo globales. SHALL limitar a tres páginas externas por respuesta y diez solicitudes de descubrimiento por minuto por usuario, sin colas ilimitadas ni reintentos automáticos.

#### Scenario: Saturación y enfriamiento
- **WHEN** hay timeout, exceso de límites, JSON inválido o 5xx
- **THEN** se devuelve indisponibilidad temporal saneada y no se consume una continuación irrecuperable; errores de transporte se enfrían 30 segundos
- **WHEN** se recibe 429
- **THEN** se respeta Retry-After válido sin acortarlo, o 60 segundos si falta, y no se reintenta en bucle

#### Scenario: Compatibilidad operativa
- **WHEN** se actualiza la imagen del cambio
- **THEN** el migrador existente aplica una migración aditiva antes de API, sin backfill HTTP ni nuevos secretos, variables, servicios o volúmenes
- **WHEN** se revierte a la imagen anterior
- **THEN** esta ignora los datos aditivos conservados; la reversión de imagen no ejecuta una reversión destructiva del esquema y cualquier trabajo requiere reanudación explícita al volver
- **WHEN** se ejecutan comprobaciones de salud sin conectividad Cinemeta
- **THEN** el arranque y health siguen correctos; se conserva API_REPLICAS=1 y PostgreSQL productiva externa a Compose

### Requirement: Estado de navegación privado
La web SHALL conservar modo, tipo, filtros, páginas ya visitadas y foco al volver de ficha o playback en la misma sesión/fuente. SHALL cancelar peticiones anteriores al cambiar de contexto y limpiar estado privado al terminar sesión o cambiar/eliminar fuente.

#### Scenario: Regreso y respuesta tardía
- **WHEN** se vuelve de una ficha o reproducción en la misma sesión/fuente
- **THEN** se restaura descubrimiento con sus filtros y página, revalidando la generación antes de usar una continuación
- **WHEN** llega una respuesta de la búsqueda anterior después de cambiar filtros o usuario
- **THEN** no reemplaza resultados ni estado del contexto nuevo


### Requirement: Consentimiento de enriquecimiento por fuente
El sistema SHALL exigir aceptación explícita y persistida por fuente y tipo antes de enviar títulos/años IPTV a TMDB en segundo plano. SHALL informar qué datos y destino se usan. Leer el estado, activar Cinemeta, importar catálogo, iniciar API o visitar Directos SHALL no aceptar consentimiento ni iniciar solicitudes TMDB de fondo.

#### Scenario: Fuente sin consentimiento
- **WHEN** una fuente sin IDs se abre en descubrimiento sin haber aceptado el aviso
- **THEN** se muestran cobertura y acción voluntaria; no se envían títulos del catálogo a TMDB
- **WHEN** su propietario confirma el inicio para películas o series
- **THEN** se registra la aceptación y comienza solo el tipo de esa fuente y generación activa

#### Scenario: Acceso ajeno y datos externos
- **WHEN** otra persona intenta leer, iniciar o pausar el enriquecimiento de la fuente
- **THEN** no recibe estado ni contenido privado y no se inicia red
- **WHEN** el trabajo consulta TMDB
- **THEN** transmite solo título normalizado/año o ID externo necesarios; nunca credenciales, URLs IPTV, categoría, fuente, propietario o historial, y no envía títulos importados a Cinemeta

### Requirement: Resolución TMDB verificada sin año obligatorio
El sistema SHALL usar el tipo y título normalizado para buscar identidad cuando faltan IDs; SHALL exigir año coincidente cuando se conoce y permitir ausencia de año solo con un único candidato de título exacto localizado u original en una búsqueda completa. SHALL verificar el detalle del mismo TMDB y tipo antes de aceptar su IMDb. SHALL conservar ambiguos, ausencia de IMDb y fallos como estados diferentes, sin escoger por popularidad o posición.

#### Scenario: Catálogo sin IDs ni año
- **WHEN** una entrada consentida sin IDs ni año tiene un único candidato exacto en una respuesta completa y su detalle devuelve un IMDb válido
- **THEN** se guarda su asociación privada TMDB/IMDb y puede participar en descubrimiento del mismo tipo
- **WHEN** hay dos candidatos exactos, búsqueda truncada o contradicción de año/tipo
- **THEN** no se asigna automáticamente un IMDb a esa entrada

#### Scenario: Fallo y ausencia de IMDb
- **WHEN** el detalle de una obra identificada no contiene IMDb
- **THEN** se conserva la identidad TMDB pero se informa de que aún no está vinculada con IMDb
- **WHEN** TMDB falla o limita solicitudes
- **THEN** no se guarda una decisión de ausencia de obra y el trabajo se presenta como temporalmente detenido

### Requirement: Asociaciones privadas duraderas y actuales
El sistema SHALL vincular cada decisión a usuario, fuente, tipo, elemento y huella de su identidad de origen. SHALL reutilizar decisiones válidas para versiones equivalentes dentro de la misma fuente y conservarlas a través de generaciones solo si la identidad continúa coincidiendo. SHALL no compartir asociaciones privadas de títulos entre usuarios ni modificar la identidad IPTV de reproducción.

#### Scenario: Rotación y reutilización de ID IPTV
- **WHEN** una generación nueva conserva el elemento con la misma identidad
- **THEN** su asociación verificada se puede reutilizar sin repetir la consulta TMDB
- **WHEN** el proveedor reutiliza su ID para otro título o identidad
- **THEN** la asociación anterior no se usa para mostrarlo o enriquecerlo como si fuese la obra anterior

#### Scenario: Prioridad de datos y eliminación
- **WHEN** el proveedor aporta un IMDb estructurado válido que contradice una decisión previa
- **THEN** la decisión previa no sustituye ese IMDb ni añade otra disponibilidad
- **WHEN** se elimina la fuente o el usuario
- **THEN** desaparecen sus trabajos y asociaciones privadas junto con la fuente

### Requirement: Reutilización conservadora de búsquedas para entradas repetidas
El sistema SHALL reutilizar resultados de búsqueda de título solo dentro de la misma fuente/tipo y con la misma clave hash v2 de título normalizado y año efectivo. Decisiones positivas sin año requieren una búsqueda completa con un candidato exacto y external IDs verificados; decisiones negativas solo se reutilizan durante su TTL. SHALL mantener independientes cada entrada IPTV/playback y no fusionar alias por similitud.

#### Scenario: Versiones con calidad/idioma diferentes
- **WHEN** dos entradas de una fuente solo difieren en prefijos de idioma, calidad, códec o extensión, y generan el mismo título normalizado y año
- **THEN** comparten una búsqueda TMDB ya verificada, pero cada elemento conserva su asociación IPTV e identidad de playback

#### Scenario: Duplicados sin año
- **WHEN** varias entradas tienen la misma clave de título y no tienen año
- **THEN** reutilizan una resolución positiva solo si una búsqueda completa confirmó un candidato exacto único; si hay varios candidatos, todas quedan ambiguas sin escoger un remake

#### Scenario: Alias no normalizado
- **WHEN** dos títulos alternativos diferentes no comparten clave normalizada ni IMDb/TMDB estructurado
- **THEN** no se fusionan por parecido; cada búsqueda debe verificarse independientemente contra TMDB

### Requirement: Trabajo de identidad progresivo y reanudable
El gestor SHALL limitar cada lote a 25 elementos, usar hasta ocho solicitudes concurrentes y una tasa global máxima de 35 llamadas TMDB/s compartida por todas las rutas TMDB. SHALL persistir progreso/checkpoint por fuente/tipo y exigir reanudación explícita tras pausa, reinicio, logout o cambio de generación. SHALL respetar 429/Retry-After sin SLA de duración.

#### Scenario: Catálogo grande y pausa
- **WHEN** se inicia la identificación de cientos de miles de entradas
- **THEN** la petición devuelve el estado sin resolverlas todas, el catálogo/reproducción siguen disponibles y se informa de total, procesadas, vinculadas, ambiguas y sin IMDb sin promesa de duración
- **WHEN** se pausa y después se confirma reanudar
- **THEN** se conserva lo ya decidido y el trabajo continúa desde su checkpoint reutilizando decisiones válidas

#### Scenario: Interrupciones y trabajo simultáneo
- **WHEN** caduca o se cierra la sesión, se reinicia API, cambia la generación o se elimina la fuente
- **THEN** se cancela el ejecutor, se descartan resultados tardíos y el trabajo necesita acción explícita para volver a enviar datos
- **WHEN** ya corre otro trabajo global distinto
- **THEN** el nuevo inicio indica ocupado y no crea una cola ilimitada

#### Scenario: Enfriamiento externo
- **WHEN** TMDB devuelve 429, token ausente/inválido, fallo de transporte, 5xx o payload inválido
- **THEN** se conserva checkpoint y cobertura válidos, se detiene el trabajo con motivo saneado y una reanudación respeta el cooldown/Retry-After

#### Scenario: Ritmo global TMDB
- **WHEN** hay fichas, películas/series y episodios esperando solicitudes TMDB
- **THEN** todas comparten un límite de 35 llamadas/s y ocho solicitudes simultáneas como máximo; concurrencia no puede saltarse el límite de tasa
- **WHEN** TMDB devuelve 429 antes de alcanzar el límite local
- **THEN** se respeta Retry-After y se pausa/reduce la tasa, sin repetir en bucle

### Requirement: Identidad IMDb por episodio IPTV
Al cargar episodios IPTV para una serie consentida, el sistema SHALL resolver cada episodio con el TMDB ID verificado del padre y su temporada/número. SHALL obtener IDs externos por episodio y guardar IMDb/TMDB privado por fuente/serie/episodio/huella, separado del IMDb del padre. SHALL no enviar títulos de episodios a TMDB ni recorrer automáticamente todo el catálogo IPTV.

#### Scenario: Episodios recibidos con padre vinculado
- **WHEN** se carga una lista de episodios IPTV para una serie con TMDB ID verificado y consentimiento
- **THEN** esos capítulos se encolan en segundo plano mediante serie TMDB + temporada/capítulo, y el estado informa episodios observados, procesados y vinculados
- **WHEN** el padre aún no tiene TMDB ID verificado
- **THEN** los capítulos quedan pendientes sin inventar una identidad y pueden procesarse después de validar el padre

#### Scenario: Episodio obsoleto o sin IMDb
- **WHEN** cambia la identidad del padre, temporada/número o huella del episodio
- **THEN** no se reutiliza el IMDb anterior
- **WHEN** TMDB no devuelve IMDb de capítulo
- **THEN** se conserva la identidad IPTV y se informa que el capítulo no quedó enlazado, sin afectar su reproducción

#### Scenario: IMDb de capítulo disponible
- **WHEN** una persona autorizada carga episodios de la misma serie y huella
- **THEN** el DTO del episodio expone el IMDb validado como `externalId` opcional, sin cambiar su ID de playback ni `contentKey`

### Requirement: Cobertura visible y resultados actualizables
La web SHALL mostrar estado y cobertura privada por tipo con acción explícita de inicio, pausa/reanudación y actualización de resultados. SHALL distinguir cobertura nula, mapeo en curso, ausencia de coincidencias y fallo externo. Las páginas Cinemeta iniciadas SHALL mantener un corte de asociaciones conocidas, y las asociaciones creadas después SHALL aparecer al reiniciar o actualizar resultados.

#### Scenario: Mapeo paralelo a navegación
- **WHEN** se guardan nuevas asociaciones mientras se pagina Cinemeta
- **THEN** la navegación en curso no salta a una cobertura distinta silenciosamente; se ofrece actualizar para ver las nuevas coincidencias
- **WHEN** el usuario actualiza resultados
- **THEN** comienza una consulta nueva con las asociaciones verificadas disponibles, conservando filtros y acceso al catálogo completo

#### Scenario: Sondeo y estado tardío
- **WHEN** se muestra el enriquecimiento activo en descubrimiento
- **THEN** la web actualiza progreso sin iniciar trabajos adicionales ni refrescar automáticamente el catálogo externo en cada avance
- **WHEN** se sale, cambia fuente o termina sesión
- **THEN** cesa el sondeo y las respuestas tardías no modifican el estado del nuevo contexto
