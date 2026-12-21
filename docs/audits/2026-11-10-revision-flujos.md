# Revisión de flujos · 10 de noviembre de 2026

Entorno: instalación local en 127.0.0.1:8081, con catálogo propio existente. No se consultaron servicios ni bases de datos de producción. Esta primera observación corresponde a la imagen local anterior a los cambios de esta revisión.

## Observaciones iniciales

- Inicio mostró recomendaciones y «Seguir viendo». La inspección del código mostró que las estanterías podían conservarse indefinidamente durante la vida del componente. La caché Cinemeta dura 15 minutos; el planificador revisa el catálogo cada minuto y programa su actualización aproximadamente cada hora, con reintento normal de cinco minutos tras fallos.
- En directo mostró canales en filas; Favoritos permitió consultar el canal guardado y los filtros se abrieron desde su desplegable. La opción Cuenta quedaba fuera de la zona visible del menú lateral a 1280 × 577 y hubo que desplazar ese menú para acceder.
- Cuenta mostró contraseña, Ace Stream, renovación de credenciales y créditos, además de idioma y Trakt. Trakt figuraba como vinculado y sin errores recientes: no se reprodujo en ese momento el aviso de reautorización comunicado por el usuario.
- Películas permitió buscar un título y abrir su ficha. Mi lista mostró el canal favorito. Se abrió un canal real y se observó la reproducción; el cambio de canal quedaba por debajo del vídeo.
- La consola no mostró errores en las comprobaciones puntuales realizadas. No se han probado todas las combinaciones, dispositivos ni proveedores.

## Migración de preferencias

La migración 018 se ejecutó en PostgreSQL 17 temporal y aislada con dos cuentas simuladas. Se comprobaron el valor Trakt para una cuenta vinculada, el valor local para una cuenta sin vínculo, el valor predeterminado para una cuenta nueva y la restricción de valores admitidos. La instancia temporal se eliminó después de la prueba; no se usó la base de datos de la aplicación.

## Comprobaciones posteriores

- El stack local se reconstruyó sin borrar el volumen. El migrador y bootstrap terminaron correctamente y el API quedó saludable. Se aplicó la migración 018 en la base local existente; no se aplicó en producción.
- A 1280 × 577, Ajustes mostró idioma y elección entre progreso WalacTV y Trakt. Se abrió el filtro de idioma en directo y al escoger una opción cambió el conjunto de resultados; se observó la cuadrícula. A 390 × 844 se comprobó visualmente el menú, los controles y las dos columnas de canales.
- En el reproductor local de un canal se abrió el panel, se buscó otro canal, se seleccionó y se comprobó el cambio de ruta y título. El panel también se abrió en pantalla completa. Estas acciones actualizaron la navegación y los canales recientes locales.
- Las pruebas Go incluyen PostgreSQL 17 desechable con esquema aislado para carreras, cancelación y rollback de desconexión. El build Angular y la validación estricta del cambio OpenSpec pasaron.
- No se verificó el error original contra Trakt en el momento en que ocurrió, ni se probaron todos los proveedores, navegadores, dispositivos o combinaciones. No se reprodujeron películas o episodios reales durante esta comprobación para evitar modificar el historial externo del usuario.
