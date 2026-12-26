# WalacTV · Mockups de Guía TV

Tres mockups HTML autónomos para revisar la mejora de la guía EPG antes de tocar `apps/web`:

- [`index.html`](index.html) — portada comparativa.
- [`propuesta-1.html`](propuesta-1.html) — **Coral 4 h**: parrilla con ventana de 4 horas, navegación `‹ 4 h ›` / `Ahora`, barra de recorrido del día, arrastre con ratón sobre la parrilla (y `Shift` + rueda), canales agrupados por calidades y ficha lateral con sinopsis.
- [`propuesta-2.html`](propuesta-2.html) — **Parrilla por canal**: fichas de canal con «Ahora», sinopsis, próximos programas y resto del día.
- [`propuesta-3.html`](propuesta-3.html) — **Radar temporal**: línea de tiempo arrastrable con saltos rápidos y tres programas por canal alrededor de la hora elegida.

## Cómo abrirlos

```bash
cd prototypes/walactv-guide
python3 -m http.server 8090
```

Abre `http://127.0.0.1:8090/` o directamente los HTML. No necesitan build ni red: las fuentes locales están en `assets/fonts/` y los datos de ejemplo en `assets/data.js`.

Los datos de programación salen de canales españoles del feed XMLTV local; las sinopsis son textos de muestra para enseñar la ficha de programa. Los tres mockups comparten la paleta y tipografías **Coral editorial** actuales de WalacTV.
