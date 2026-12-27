# Tasks

## 1. Contexto del evento

- [x] 1.1 Crear utilidades de construcción, validación, selección y etiquetas del contexto de evento en `core/live-event-context.ts`.
- [x] 1.2 Pasar el contexto al reproductor desde el sintonizador de Eventos y desde «Deportes ahora».
- [x] 1.3 Consumir y limpiar el contexto en el reproductor según la ruta y el zapping; conservar el retorno a `/eventos`.

## 2. Reproductor y panel

- [x] 2.1 Mostrar el evento como cabecera principal del directo y el canal como metadato secundario, con metadatos de Media Session.
- [x] 2.2 Añadir «Otros canales» / «Otras señales», panel con pestañas «Del evento» / «Todos los canales» y cambio de señal conservando el evento.
- [x] 2.3 Mejorar el sintonizador móvil de Eventos para quedar por encima de la barra inferior.

## 3. Verificación

- [x] 3.1 Añadir pruebas de navegador para abrir desde Deportes ahora, cambiar de canal y de señal, abandonar el evento con el zapping general, abrir desde Eventos y volver a la cartelera.
- [x] 3.2 Ejecutar `npm run build`, `tsc -p tsconfig.tests.json`, pruebas de Playwright afectadas en 320/375/390/1280 y `git diff --check`.
