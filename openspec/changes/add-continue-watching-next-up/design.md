# Diseño

## Finalización

`progressCompleted(position, duration)` usa el 95 % como umbral común en Go y en la web. En el reproductor, al cerrar o destruir una reproducción VOD cerca del final, se captura la posición final antes de soltar el vídeo y se ejecuta la misma secuencia que en el final natural: guardado final, `stop` de Trakt y acción `watched` de biblioteca. Si el episodio tiene un segmento `outro` fiable que empieza en la segunda mitad, entrar en créditos también cuenta como finalización al salir.

El cierre de navegación sigue esperando como máximo el presupuesto existente; si la red tarda, la finalización continúa en segundo plano sin bloquear la salida. Las películas solo se marcan vistas.

## Persistencia del siguiente episodio

La migración `033_series_next_up.sql` añade `series_next_up`, una fila por usuario/fuente/serie con la clave de contenido y coordenadas del siguiente episodio regular validado. `PUT /api/v1/library/items/{contentKey}/next-up` valida en Go que ambos episodios resuelven al mismo origen, serie y generación activa y que el siguiente es posterior. No se guarda una fila falsa en `progress`.

`PUT /progress` y los scrobbles eliminan la referencia cuando empieza una reproducción real del episodio ofrecido. Las acciones `watched`, `hidden`, `restart` y `unwatched` de biblioteca invalidan las referencias relacionadas con la clave afectada. Borrar la fuente elimina las filas por clave foránea.

## Lectura en «Seguir viendo»

`GET /progress` añade las filas `series_next_up` a la lista antes de enriquecerlas. Cada entrada lleva `nextUp: true`, destino exacto, título de serie/episodio y arte de la serie; solo se conserva si el destino exacto sigue resolviendo en la generación activa y no existe progreso real de la misma serie o episodio. La deduplicación existente prioriza el progreso real.

El reproductor llama a la continuación autorizada existente (`afterEpisodeId`) para obtener el sucesor antes de guardar la referencia. La continuación sin `afterEpisodeId` consulta primero `series_next_up` y el umbral del 95 %, de modo que las series seguidas también ofrecen el episodio correcto.

## Interfaz

La fila «Seguir viendo» excluye progreso ya completado (≥95 %) y muestra la tarjeta `nextUp` con chip y acción «Siguiente episodio», sin porcentaje ni barra de progreso falsos. Al pulsarla se reutiliza la validación exacta de destino y se abre el episodio desde cero. La ficha prioriza ese episodio como acción principal y el historial no mezcla las tarjetas sintéticas con el progreso real.
