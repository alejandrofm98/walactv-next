/* WalacTV · rediseño · Ajustes, acceso, conexión de fuente y sistema visual */
(function () {
  const D = window.WTV_DATA, U = window.WTV_UI, A = window.WTV_ART;
  const { esc, ic, brand, bar, logoPlate, livePill } = U;

  /* ---------- piezas de formulario ---------- */
  function pwField(id, label, value) {
    return `<div class="form-field">
      <label for="${id}">${label}</label>
      <div class="pw-wrap"><input id="${id}" name="${id}" type="password" value="${esc(value)}" autocomplete="current-password" spellcheck="false"><button class="pw-toggle tap" type="button" data-action="toggle-pw" aria-label="Mostrar contraseña" aria-pressed="false">${ic('eye')}</button></div>
    </div>`;
  }
  function userField(id, value, label) {
    return `<div class="form-field"><label for="${id}">${label || 'Usuario'}</label><input id="${id}" name="${id}" type="text" value="${esc(value)}" autocomplete="username" spellcheck="false"></div>`;
  }
  function eyeToggle() { return ic('eye'); }

  /* ============================ AJUSTES ============================ */
  function settingsScreen(dir, opts) {
    const navView = opts.settingsNav || 'grid';
    const progress = opts.progressSource || 'trakt';
    const navOpts = [['grid', 'grid', 'Cuadrícula'], ['list', 'list', 'Lista'], ['guide', 'calendar', 'Guía TV']];
    const navButtons = navOpts.map(([id, icon, label]) => `<button type="button" class="seg-card press${navView === id ? ' is-active' : ''}" data-action="setting-nav:${id}" aria-pressed="${navView === id}">${ic(icon)}<span>${label}</span></button>`).join('');
    const radio = (id, title, desc) => `<button type="button" class="radio-row press${progress === id ? ' is-active' : ''}" role="radio" aria-checked="${progress === id}" data-action="progress-source:${id}">
      <span class="radio-dot" aria-hidden="true"></span><span class="radio-copy"><strong>${title}</strong><small>${desc}</small></span></button>`;
    return `<div class="page settings-page settings-${dir}">
      <header class="page-head">
        <div class="page-head-copy">
          ${dir === 'b' ? '<p class="b-overline">Cuenta <span>·</span> Configuración</p>' : ''}
          <h1 class="page-title">Ajustes</h1>
          <p class="page-sub">Preferencias de la cuenta, la biblioteca y la fuente</p>
        </div>
        <div class="page-head-tools"><span class="saved-note">${ic('check')} Todo guardado</span></div>
      </header>

      <div class="settings-grid">
        <section class="setting-card setting-lang">
          <header class="setting-head"><span class="setting-ic">${ic('globe')}</span><div><h2>Idioma</h2><p>Idioma de la interfaz y de los metadatos.</p></div></header>
          <div class="setting-body">
            <div class="form-field"><label for="lang-select">Idioma de la cuenta</label><div class="select-wrap"><select id="lang-select"><option>Español (España)</option><option>Español (Latinoamérica)</option><option>English</option></select>${ic('chevron-down')}</div></div>
            <button class="btn btn-primary btn-sm press" type="button" data-action="toast:Idioma guardado">Guardar idioma ${ic('arrow-right')}</button>
          </div>
        </section>

        <section class="setting-card setting-nav">
          <header class="setting-head"><span class="setting-ic">${ic('layers')}</span><div><h2>Navegación</h2><p>Cómo se muestran los canales y dónde empieza la app.</p></div></header>
          <div class="setting-body">
            <div class="field-group"><span class="field-label" id="nav-view-label">Vista de canales</span><div class="seg-cards" role="group" aria-labelledby="nav-view-label">${navButtons}</div></div>
            <div class="form-field"><label for="start-select">Sección inicial</label><div class="select-wrap"><select id="start-select"><option>Inicio</option><option>En directo</option><option>Películas</option><option>Series</option><option>Mi lista</option></select>${ic('chevron-down')}</div></div>
          </div>
        </section>

        <section class="setting-card setting-progress">
          <header class="setting-head"><span class="setting-ic">${ic('clock')}</span><div><h2>Progreso</h2><p>Elige dónde se guarda lo que ves.</p></div></header>
          <div class="setting-body">
            <div class="radio-group" role="radiogroup" aria-label="Dónde guardar el progreso">
              ${radio('trakt', 'Trakt', 'Sincroniza tu historial con Trakt')}
              ${radio('walac', 'WalacTV', 'Solo en esta cuenta, sin servicios externos')}
            </div>
            ${progress === 'trakt'
              ? `<div class="subpanel"><div class="subpanel-row"><span class="status-pill is-ok"><span class="live-dot"></span> Vinculado</span><span>Cuenta de Trakt conectada</span></div><div class="subpanel-actions"><button class="btn btn-ghost btn-sm press" type="button" data-action="toast:Comprobando Trakt…">Comprobar Trakt</button><button class="link-btn" type="button" data-action="toast:Trakt desconectado">Desconectar</button></div></div>`
              : `<div class="subpanel"><div class="subpanel-row"><span class="status-pill"><span class="live-dot"></span> Solo WalacTV</span><span>El progreso viaja con tu cuenta.</span></div></div>`}
          </div>
        </section>

        <section class="setting-card setting-source">
          <header class="setting-head"><span class="setting-ic">${ic('shield')}</span><div><h2>Fuente y sesión</h2><p>Tu lista privada se guarda cifrada en el servidor.</p></div></header>
          <div class="setting-body">
            <div class="source-row">
              <span class="source-mark" aria-hidden="true">${ic('layers')}</span>
              <div class="source-copy"><strong>Lista privada</strong><small>Fuente guardada y cifrada · Solo visible para tu cuenta</small></div>
              <span class="status-pill is-ok"><span class="live-dot"></span> Conectada</span>
            </div>
            <div class="source-actions">
              <button class="btn btn-ghost btn-sm press" type="button" data-action="toast:Reconectando fuente…">${ic('refresh')} Reconectar</button>
              <button class="btn btn-danger btn-sm press" type="button" data-action="toast:Eliminar fuente pide confirmación">${ic('trash')} Eliminar fuente</button>
            </div>
            <div class="session-row">
              <span class="avatar" aria-hidden="true">AL</span>
              <div class="session-copy"><strong>Alex</strong><small>Sesión iniciada en este dispositivo</small></div>
              <button class="btn btn-ghost btn-sm press" type="button" data-nav="login">${ic('logout')} Cerrar sesión</button>
            </div>
          </div>
        </section>
      </div>
    </div>`;
  }

  /* ============================ LOGIN · A ============================ */
  function loginA() {
    return `<div class="screen no-gutter auth-screen auth-a">
      <div class="auth-a-art" aria-hidden="true">${A.wideArt(D.movies[0])}</div>
      <div class="auth-a-veil" aria-hidden="true"></div>
      <section class="auth-a-brandside">
        <a class="auth-logo" href="#inicio" data-nav="home" aria-label="WalacTV">${brand()}</a>
        <div class="auth-a-quote">
          <p class="auth-a-eyebrow">Tu cine en casa</p>
          <h1>Tu contenido,<br><em>en un solo lugar.</em></h1>
          <p class="auth-a-lead">Tus canales, tus películas y tus series, con tu progreso siempre a mano. Sin ruido.</p>
        </div>
        <p class="auth-a-foot">${ic('shield')} Acceso privado · Solo para tu hogar</p>
      </section>
      <section class="auth-a-formside">
        <form class="auth-form auth-a-form" data-form="login" novalidate>
          <h2>Iniciar sesión</h2>
          <p class="auth-lead">Entra para seguir donde lo dejaste.</p>
          ${userField('login-a-user', 'alex')}
          ${pwField('login-a-pass', 'Contraseña', 'demodemo')}
          <label class="check-row"><input type="checkbox" checked><span>Mantener la sesión en este dispositivo</span></label>
          <button class="btn btn-primary btn-block press" type="submit">Entrar ${ic('arrow-right')}</button>
          <p class="auth-alt">¿Primera vez por aquí? <a href="#conectar" data-nav="connect">Conectar tu fuente</a></p>
          <p class="auth-help">¿No recuerdas tus datos? Pídeselos a quien administra tu hogar.</p>
        </form>
      </section>
    </div>`;
  }

  /* ============================ LOGIN · B ============================ */
  function loginB() {
    return `<div class="screen no-gutter auth-screen auth-b">
      <section class="auth-b-side">
        <a class="auth-logo" href="#inicio" data-nav="home" aria-label="WalacTV">${brand()}</a>
        <div class="auth-b-copy">
          <p class="b-overline">Señal privada <span>·</span> Acceso</p>
          <h1>Toda tu señal.<br><em>Un solo acceso.</em></h1>
          <p>Canales en directo, películas y series en una interfaz hecha para decidir rápido.</p>
        </div>
        <ul class="auth-b-stats">
          <li><strong>12</strong><span>canales</span></li>
          <li><strong>24</strong><span>títulos</span></li>
          <li><strong>1</strong><span>biblioteca</span></li>
        </ul>
      </section>
      <section class="auth-b-main">
        <form class="auth-form auth-b-form" data-form="login" novalidate>
          <p class="b-overline">Acceso a la cuenta</p>
          <h2>Iniciar sesión</h2>
          <p class="auth-lead">Usa las credenciales de tu cuenta WalacTV.</p>
          ${userField('login-b-user', 'alex')}
          ${pwField('login-b-pass', 'Contraseña', 'demodemo')}
          <div class="auth-b-row"><label class="check-row"><input type="checkbox" checked><span>Recordarme</span></label><span class="auth-b-secure">${ic('shield')} Conexión privada</span></div>
          <button class="b-btn b-btn-amber btn-block press" type="submit">Entrar ${ic('arrow-right')}</button>
          <p class="auth-alt">¿Aún no hay fuente? <a href="#conectar" data-nav="connect">Conectar tu proveedor</a></p>
        </form>
      </section>
    </div>`;
  }

  /* ============================ LOGIN · C ============================ */
  function loginC() {
    const posters = ['interstellar', 'la-llegada', 'severance'].map((id) => {
      const it = D.movies.find((m) => m.id === id) || D.series.find((s) => s.id === id);
      return A.posterArt(it);
    });
    return `<div class="screen no-gutter auth-screen auth-c">
      <div class="auth-c-bg" aria-hidden="true">
        <div class="auth-c-poster p1">${posters[0]}</div>
        <div class="auth-c-poster p2">${posters[1]}</div>
        <div class="auth-c-poster p3">${posters[2]}</div>
      </div>
      <div class="auth-c-veil" aria-hidden="true"></div>
      <header class="auth-c-top"><a class="auth-logo" href="#inicio" data-nav="home" aria-label="WalacTV">${brand()}</a></header>
      <form class="auth-form auth-c-card" data-form="login" novalidate>
        <p class="auth-c-hello">Qué bien verte</p>
        <h2>Entra a tu <em>cine en casa</em></h2>
        <p class="auth-lead">Tu lista, tus canales y tus series te están esperando.</p>
        ${userField('login-c-user', 'alex')}
        ${pwField('login-c-pass', 'Contraseña', 'demodemo')}
        <label class="check-row"><input type="checkbox" checked><span>Mantener la sesión abierta</span></label>
        <button class="c-btn c-btn-primary btn-block press" type="submit">Entrar ${ic('arrow-right')}</button>
        <p class="auth-alt">¿Crear tu biblioteca? <a href="#conectar" data-nav="connect">Conectar una fuente</a></p>
      </form>
      <p class="auth-c-foot">${ic('shield')} Contenido privado · Tu biblioteca no se comparte</p>
    </div>`;
  }

  /* ============================ CONECTAR FUENTE ============================ */
  function connectScreen(dir) {
    const copy = {
      a: { eyebrow: 'Primer paso', title: 'Conecta tu <em>proveedor.</em>', lead: 'Añade tu lista M3U o tu cuenta Xtream. WalacTV la analiza y organiza canales, películas y series por ti.', cta: 'Guardar y analizar' },
      b: { eyebrow: 'Configuración · Fuente', title: 'Configura tu <em>fuente.</em>', lead: 'Conecta la lista que ya pagas. La analizamos, normalizamos y dejamos tu biblioteca lista para emitir.', cta: 'Guardar y analizar' },
      c: { eyebrow: 'Tu cine empieza aquí', title: 'Trae tu cine <em>a casa.</em>', lead: 'Enlaza tu lista privada una sola vez. A partir de ahí, todo tu contenido vive en un solo lugar bonito.', cta: 'Guardar y analizar' },
    }[dir];
    const steps = [
      ['1', 'Pega tu lista', 'M3U o Xtream Codes; la URL se guarda cifrada.'],
      ['2', 'La analizamos', 'Canales, películas, series y versiones en unos minutos.'],
      ['3', 'Disfruta', 'Tu biblioteca aparece organizada en Inicio.'],
    ].map(([n, t, d]) => `<li><span class="step-n">${n}</span><div><strong>${t}</strong><p>${d}</p></div></li>`).join('');
    return `<div class="screen no-gutter connect-screen connect-${dir}">
      <header class="connect-top">
        <a class="auth-logo" href="#inicio" data-nav="home" aria-label="WalacTV">${brand()}</a>
        <button class="link-btn press" type="button" data-nav="home">Saltar por ahora</button>
      </header>
      <div class="connect-grid">
        <section class="connect-intro">
          <p class="connect-eyebrow">${copy.eyebrow}</p>
          <h1>${copy.title}</h1>
          <p class="connect-lead">${copy.lead}</p>
          <ol class="connect-steps">${steps}</ol>
          <p class="connect-secure">${ic('shield')}<span>Tu fuente se guarda cifrada en el servidor. Las credenciales solo se descifran en memoria, nunca en la interfaz.</span></p>
        </section>
        <form class="connect-form" data-form="connect" novalidate>
          <div class="connect-tabs" role="group" aria-label="Tipo de fuente">
            <button class="press is-active" type="button" aria-pressed="true">Lista M3U</button>
            <button class="press" type="button" aria-pressed="false">Xtream Codes</button>
          </div>
          <div class="form-field"><label for="conn-name">Nombre de la fuente</label><input id="conn-name" type="text" value="Lista privada" spellcheck="false"></div>
          <div class="form-field"><label for="conn-url">URL de la lista</label><input id="conn-url" type="url" value="https://tv.ejemplo.org/lista.m3u" spellcheck="false" autocomplete="off"><small class="help">Acepta enlaces http(s) que terminen en .m3u o devuelvan una lista M3U.</small></div>
          <div class="form-two">
            ${userField('conn-user', '', 'Usuario del proveedor')}
            ${pwField('conn-pass', 'Contraseña del proveedor', '')}
          </div>
          <p class="field-help">${ic('shield')} Solo necesitas usuario y contraseña si tu proveedor los pide.</p>
          <button class="btn btn-primary btn-block press" type="submit">${copy.cta} ${ic('arrow-right')}</button>
          <p class="connect-legal">Al guardar, WalacTV valida la fuente antes de incorporarla a tu biblioteca.</p>
        </form>
      </div>
    </div>`;
  }

  /* ============================ SISTEMA VISUAL ============================ */
  function systemScreen(info) {
    const swatches = info.roles.map(([role, hex, token]) => `<div class="swatch"><span class="swatch-chip" style="background:${hex}"></span><strong>${esc(role)}</strong><code>${esc(hex)}</code><small>${esc(token)}</small></div>`).join('');
    return `<div class="page system-page system-${info.dir}">
      <header class="page-head">
        <div class="page-head-copy">
          <p class="sys-kicker">Sistema visual · Dirección ${info.dir.toUpperCase()}</p>
          <h1 class="page-title">${esc(info.name)}</h1>
          <p class="page-sub">${esc(info.tagline)}</p>
        </div>
        <div class="page-head-tools"><span class="sys-pal-tag">Paleta · ${esc(info.palName)}</span></div>
      </header>

      <section class="sys-section">
        <header class="sys-sec-head"><h2>Paleta</h2><span>Cambia entre las dos paletas de esta dirección desde la barra superior.</span></header>
        <div class="swatches">${swatches}</div>
      </section>

      <div class="sys-two">
        <section class="sys-card sys-type">
          <header class="sys-sec-head"><h2>Tipografía</h2><span>${esc(info.fontDisplayShort)} + ${esc(info.fontBodyShort)}</span></header>
          <p class="sys-font-label">${esc(info.fontDisplay)} · títulos</p>
          <p class="sys-display-sample">Una noche de cine<br><em>en tu propia pantalla</em></p>
          <p class="sys-font-label">${esc(info.fontBody)} · interfaz</p>
          <p class="sys-body-sample">Canales en directo, películas y series con nombres legibles, metadatos claros y botones que se pulsan sin apuntar. La interfaz habla español y no grita.</p>
          <div class="sys-type-row"><span class="sys-big-num">12</span><span class="sys-big-label">canales en directo<br>4 favoritos · 4 emitiendo</span></div>
        </section>
        <section class="sys-card sys-principles">
          <header class="sys-sec-head"><h2>Principios</h2><span>Qué defiende esta dirección</span></header>
          <ol>${info.principles.map((p, i) => `<li><span>0${i + 1}</span><p>${esc(p)}</p></li>`).join('')}</ol>
          <div class="sys-notes"><strong>Evita</strong><p>${esc(info.avoid)}</p></div>
        </section>
      </div>

      <section class="sys-card sys-components">
        <header class="sys-sec-head"><h2>Componentes</h2><span>Estados normales, activos y foco visible</span></header>
        <div class="sys-comp-grid">
          <div class="sys-comp"><h3>Botones</h3><div class="sys-row"><button class="btn btn-primary press" type="button">${ic('play')} Reproducir</button><button class="btn btn-ghost press" type="button">${ic('heart')} Mi lista</button><button class="link-btn" type="button">Enlace de texto ${ic('arrow-right')}</button></div></div>
          <div class="sys-comp"><h3>Filtros y estados</h3><div class="sys-row"><button class="filter-chip press is-active" type="button">Todas</button><button class="filter-chip press" type="button">Ciencia ficción</button>${livePill('En directo')}<span class="status-pill is-ok"><span class="live-dot"></span> Conectada</span></div></div>
          <div class="sys-comp"><h3>Campo de texto</h3><div class="form-field"><label for="sys-input">Usuario</label><input id="sys-input" type="text" value="alex" spellcheck="false"></div></div>
          <div class="sys-comp"><h3>Progreso y canales</h3><div class="sys-row sys-row--col"><div>${bar(62)}<small>62% · Telediario 2 · 20:00–21:00</small></div><div class="sys-channels">${logoPlate(D.channels[0], 'sm')}${logoPlate(D.channels[1], 'sm')}${logoPlate(D.channels[2], 'sm')}${logoPlate(D.channels[3], 'sm')}</div></div></div>
        </div>
      </section>

      <section class="sys-card sys-metrics">
        <header class="sys-sec-head"><h2>Forma y movimiento</h2><span>${esc(info.shape)}</span></header>
        <div class="sys-metric-row">
          ${info.metrics.map(([k, v]) => `<div class="sys-metric"><small>${esc(k)}</small><strong>${esc(v)}</strong></div>`).join('')}
        </div>
      </section>
    </div>`;
  }

  window.WTV_MISC = { settingsScreen, loginA, loginB, loginC, connectScreen, systemScreen };
})();
