import { Component, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import { AuthService } from '../../core/auth.service';
import { ContentRoutes } from '../../core/content-routes';

@Component({
  standalone: true,
  imports: [FormsModule],
  template: `
    <main class="login-page">
      <div class="login-glow login-glow-one" aria-hidden="true"></div>
      <div class="login-glow login-glow-two" aria-hidden="true"></div>
      <header class="login-brand">
        <span class="brand-mark"><img src="/logo.png" alt="" width="40" height="21"></span>
        <span class="brand-word">walac<span>tv</span></span>
        <span class="brand-chip">Tu IPTV, bien hecha</span>
      </header>
      <section class="login-layout">
        <div class="login-showcase">
          <p class="login-eyebrow">Cine, series y directo</p>
          <h1>Todo tu contenido,<br><span>en una sola pantalla.</span></h1>
          <p class="login-lead">Tu propia lista IPTV con una experiencia cuidada: canales en directo, catálogo unificado y tu progreso siempre a mano.</p>
          <ul class="login-points" aria-label="Ventajas de WalacTV">
            <li>Guía de programación en directo</li>
            <li>Películas y series agrupadas por obra e idioma</li>
            <li>Progreso local o sincronizado con Trakt</li>
          </ul>
        </div>
        <form class="login-card" (ngSubmit)="submit()">
          <div class="login-heading">
            <p class="login-card-kicker">Bienvenido de nuevo</p>
            <h2>Iniciar sesión</h2>
            <p>Accede con tu cuenta de WalacTV.</p>
          </div>
          <label for="username">Usuario</label>
          <input id="username" class="login-input" name="username" autocomplete="username" spellcheck="false" [(ngModel)]="username" required autofocus>
          <label for="password">Contraseña</label>
          <div class="password-field">
            <input id="password" class="login-input" name="password" [type]="passwordVisible() ? 'text' : 'password'" autocomplete="current-password" [(ngModel)]="password" (keydown)="updateCapsLock($event)" (keyup)="updateCapsLock($event)" (blur)="capsLockActive.set(false)" required>
            <button class="password-visibility" type="button" [attr.aria-pressed]="passwordVisible()" [attr.aria-label]="passwordVisible() ? 'Ocultar contraseña' : 'Mostrar contraseña'" [title]="passwordVisible() ? 'Ocultar contraseña' : 'Mostrar contraseña'" (click)="togglePasswordVisibility()"><svg aria-hidden="true"><use [attr.href]="passwordVisible() ? '/icons.svg#eye-off' : '/icons.svg#eye'"/></svg></button>
          </div>
          @if (capsLockActive()) { <p class="caps-lock-warning" role="status">Bloq Mayús está activado.</p> }
          @if (error()) { <div class="form-error" role="alert">{{ error() }}</div> }
          <button class="button-primary login-submit" type="submit" [disabled]="busy()">
            {{ busy() ? 'Entrando…' : 'Entrar' }} <span aria-hidden="true"><svg><use href="/icons.svg#arrow-right"/></svg></span>
          </button>
        </form>
      </section>
    </main>
  `,
  styles: [`
    :host { display: block; min-height: 100vh; }
    .login-page {
      position: relative;
      isolation: isolate;
      display: flex;
      flex-direction: column;
      min-height: 100vh;
      padding: clamp(22px, 4vw, 44px);
      background:
        radial-gradient(ellipse 70% 55% at 78% -8%, oklch(46% 0.09 78 / 0.22), transparent 62%),
        radial-gradient(ellipse 55% 45% at 4% 105%, oklch(38% 0.07 30 / 0.14), transparent 60%),
        transparent;
      color: var(--color-text);
      overflow: hidden;
    }
    .login-glow {
      position: absolute;
      z-index: -1;
      border-radius: 50%;
      filter: blur(12px);
      pointer-events: none;
    }
    .login-glow-one {
      top: 16%;
      left: 38%;
      width: min(560px, 52vw);
      height: min(560px, 52vw);
      background: radial-gradient(circle, oklch(62% 0.11 78 / 0.12), transparent 66%);
    }
    .login-glow-two {
      right: -8%;
      bottom: -18%;
      width: min(460px, 44vw);
      height: min(460px, 44vw);
      background: radial-gradient(circle, oklch(56% 0.1 35 / 0.1), transparent 66%);
    }
    .login-brand {
      display: flex;
      align-items: center;
      gap: 11px;
      color: var(--color-text);
      font-family: var(--font-display);
      font-size: 1.125rem;
      font-weight: 700;
      letter-spacing: -0.025em;
    }
    .brand-word span { color: var(--color-accent); }
    .brand-mark { display: flex; align-items: center; justify-content: center; flex: 0 0 auto; }
    .brand-mark img { display: block; width: 40px; height: auto; object-fit: contain; filter: drop-shadow(0 4px 14px oklch(58% 0.14 78 / 0.28)); }
    .brand-chip {
      margin-left: 8px;
      padding: 5px 10px;
      border: 1px solid oklch(100% 0 0 / 0.09);
      border-radius: var(--radius-pill);
      background: oklch(100% 0 0 / 0.035);
      color: var(--color-text-muted);
      font-family: var(--font-sans);
      font-size: 0.75rem;
      font-weight: 550;
      letter-spacing: 0;
    }
    .login-layout {
      display: grid;
      grid-template-columns: minmax(0, 1.12fr) minmax(360px, 440px);
      align-items: center;
      gap: clamp(36px, 6vw, 96px);
      width: 100%;
      max-width: 1180px;
      margin: auto;
      padding: 36px 0 48px;
    }
    .login-showcase { min-width: 0; }
    .login-eyebrow {
      margin: 0 0 16px;
      color: var(--color-accent);
      font-size: 0.8125rem;
      font-weight: 650;
      letter-spacing: 0.14em;
      text-transform: uppercase;
    }
    .login-showcase h1 {
      margin: 0;
      color: var(--color-text);
      font-family: var(--font-display);
      font-size: clamp(2.5rem, 4.8vw, 4.5rem);
      font-weight: 700;
      letter-spacing: -0.058em;
      line-height: 1.01;
      text-wrap: balance;
    }
    .login-showcase h1 span {
      background: linear-gradient(105deg, var(--color-accent-strong) 10%, oklch(76% 0.11 52) 86%);
      -webkit-background-clip: text;
      background-clip: text;
      color: transparent;
    }
    .login-lead {
      max-width: 48ch;
      margin: 22px 0 0;
      color: var(--color-text-soft);
      font-size: 1.0625rem;
      line-height: 1.65;
    }
    .login-points {
      display: grid;
      gap: 11px;
      margin: 28px 0 0;
      padding: 0;
      list-style: none;
      color: var(--color-text-soft);
      font-size: 0.9375rem;
    }
    .login-points li { display: flex; align-items: flex-start; gap: 11px; line-height: 1.5; }
    .login-points li::before {
      flex: 0 0 7px;
      width: 7px;
      height: 7px;
      margin-top: 8px;
      border-radius: 50%;
      background: var(--color-accent);
      box-shadow: 0 0 0 4px color-mix(in oklab, var(--color-accent) 16%, transparent);
      content: "";
    }
    .login-card {
      width: 100%;
      padding: clamp(26px, 3.2vw, 36px);
      border: 1px solid oklch(100% 0 0 / 0.09);
      border-radius: var(--radius-large);
      background: linear-gradient(180deg, oklch(18.5% 0.014 74 / 0.92), oklch(13% 0.01 70 / 0.95));
      box-shadow: var(--shadow-stage);
      backdrop-filter: blur(22px) saturate(1.1);
    }
    .login-heading { margin-bottom: 22px; }
    .login-card-kicker { margin: 0 0 6px; color: var(--color-accent); font-size: 0.75rem; font-weight: 650; letter-spacing: 0.1em; text-transform: uppercase; }
    .login-heading h2 {
      margin: 0 0 7px;
      font-family: var(--font-display);
      font-size: clamp(1.65rem, 3vw, 1.95rem);
      font-weight: 700;
      letter-spacing: -0.045em;
    }
    .login-heading p:last-child { color: var(--color-text-soft); font-size: 0.875rem; line-height: 1.5; }
    .login-card label {
      display: block;
      margin: 16px 0 7px;
      color: var(--color-text-soft);
      font-size: 0.8125rem;
      font-weight: 600;
    }
    .login-card label:first-of-type { margin-top: 0; }
    .login-input {
      width: 100%;
      height: 50px;
      padding: 0 14px;
      border: 1px solid oklch(100% 0 0 / 0.09);
      border-radius: var(--radius-control);
      background: oklch(8% 0.008 70 / 0.72);
      color: var(--color-text);
      font-size: 0.9375rem;
      outline: none;
      transition: border-color 0.18s var(--ease-out), box-shadow 0.18s var(--ease-out);
    }
    .login-input::placeholder { color: var(--color-text-muted); }
    .login-input:hover { border-color: var(--color-line-strong); }
    .login-input:focus { border-color: var(--color-accent); box-shadow: var(--focus-ring); }
    .password-field { position: relative; display: flex; align-items: center; }
    .password-field .login-input { padding-right: 58px; }
    .password-visibility {
      position: absolute;
      right: 4px;
      display: grid;
      place-items: center;
      width: 44px;
      height: 44px;
      min-width: 44px;
      padding: 0;
      border: 0;
      border-radius: 50%;
      background: transparent;
      color: var(--color-accent);
      cursor: pointer;
      transition: background-color 0.18s var(--ease-out), color 0.18s var(--ease-out);
    }
    .password-visibility:hover { background: oklch(100% 0 0 / 0.055); color: var(--color-accent-strong); }
    .password-visibility svg { width: 20px; height: 20px; }
    .caps-lock-warning { margin: 8px 0 0; color: var(--color-accent); font-size: 0.8125rem; line-height: 1.4; }
    .login-card .form-error { margin-top: 14px; }
    .login-submit {
      width: 100%;
      min-height: 50px;
      margin-top: 24px;
      justify-content: space-between;
      padding-inline: 18px;
    }
    .login-submit span { display: grid; place-items: center; }
    .login-submit svg { width: 18px; height: 18px; }
    @media (max-width: 980px) {
      .login-layout { grid-template-columns: 1fr; justify-items: center; padding-top: 28px; }
      .login-showcase { display: none; }
      .login-card { max-width: 440px; }
    }
    @media (max-width: 520px) {
      .login-page { padding: 20px 16px; }
      .login-layout { padding: 24px 0 32px; }
      .login-card { padding: 24px 20px; border-radius: var(--radius-surface); }
      .brand-chip { display: none; }
    }
  `],
})
export class LoginComponent {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly contentRoutes = inject(ContentRoutes);
  username = '';
  password = '';
  readonly busy = signal(false);
  readonly error = signal('');
  readonly passwordVisible = signal(false);
  readonly capsLockActive = signal(false);

  togglePasswordVisibility(): void {
    this.passwordVisible.update(visible => !visible);
  }

  updateCapsLock(event: KeyboardEvent): void {
    try {
      this.capsLockActive.set(typeof event.getModifierState === 'function' && event.getModifierState('CapsLock'));
    } catch {
      this.capsLockActive.set(false);
    }
  }

  async submit(): Promise<void> {
    if (this.busy()) return;
    this.error.set('');
    if (!this.username.trim() || this.password.length === 0) {
      this.error.set('Introduce tu usuario y contraseña para continuar.');
      return;
    }
    this.busy.set(true);
    try {
      await this.auth.signIn(this.username.trim(), this.password);
      this.password = '';
      await this.router.navigateByUrl(this.contentRoutes.returnAfterLogin(this.route.snapshot.queryParamMap.get('returnUrl')));
    } catch (err: unknown) {
      if (err instanceof HttpErrorResponse && err.status === 429) {
        const rawRetryAfter = err.headers.get('Retry-After');
        const numericRetryAfter = Number(rawRetryAfter);
        const retryAfter = Number.isFinite(numericRetryAfter) && numericRetryAfter > 0
          ? numericRetryAfter
          : rawRetryAfter ? Math.max(0, (Date.parse(rawRetryAfter) - Date.now()) / 1000) : 0;
        this.error.set(Number.isFinite(retryAfter) && retryAfter > 0
          ? `Has realizado demasiados intentos. Espera ${Math.ceil(retryAfter)} segundos y vuelve a intentarlo.`
          : 'Has realizado demasiados intentos. Espera un momento y vuelve a intentarlo.');
      } else this.error.set(this.message(err));
      this.password = '';
    } finally { this.busy.set(false); }
  }

  private message(err: unknown): string {
    if (!(err instanceof HttpErrorResponse)) return 'No se pudo iniciar sesión. Revisa tus datos e inténtalo de nuevo.';
    const code = typeof err.error?.error?.code === 'string' ? err.error.error.code.toUpperCase() : '';
    if (code === 'INVALID_CREDENTIALS' || code === 'UNAUTHORIZED') return 'Usuario o contraseña incorrectos.';
    if (code === 'INVALID_INPUT') return 'Revisa el formato del usuario y vuelve a intentarlo.';
    if (err.status === 0) return 'No se pudo conectar con el servidor. Comprueba tu conexión e inténtalo de nuevo.';
    return 'No se pudo iniciar sesión. Revisa tus datos e inténtalo de nuevo.';
  }
}
