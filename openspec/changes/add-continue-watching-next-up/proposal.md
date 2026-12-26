# Propuesta: siguiente episodio en «Seguir viendo»

## Problema

Al salir de una película o episodio al 95–99 % sin llegar al evento `ended`, el reproductor solo guarda la posición. El episodio sigue apareciendo en «Seguir viendo» casi al final, la ficha y el historial lo consideran visto con otro umbral distinto y no se prepara el siguiente episodio. Al terminar de verdad, el episodio desaparece pero el siguiente no aparece hasta iniciarlo manualmente.

## Alcance

- Unificar el umbral de finalización en el 95 % (y el inicio del segmento `outro` fiable) entre reproductor, API, ficha, historial y continuación de series.
- Al salir cerca del final o finalizar un episodio, marcar el actual como visto y persistir una referencia validada al siguiente episodio regular de la misma serie.
- Devolver ese siguiente episodio en `GET /api/v1/progress` como entrada `nextUp` de «Seguir viendo», sin crear progreso falso.
- Invalidar la referencia al ocultar, reiniciar, marcar no visto, iniciar el episodio ofrecido o cambiar el catálogo activo.
- Para películas, marcar visto cerca del final y retirarlas de «Seguir viendo»; no hay siguiente.

## Fuera de alcance

- Cambiar el valor por defecto de `autoplayNext` o el comportamiento de su cuenta atrás.
- Abrir automáticamente el reproductor al cargar Inicio.
- Reproducir variantes, idiomas, especiales o episodios ambiguos sin validación exacta.
