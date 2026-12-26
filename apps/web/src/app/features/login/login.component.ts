import { Component, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { AuthService } from '../../core/auth.service';
import { ContentRoutes } from '../../core/content-routes';

@Component({
  standalone: true,
  imports: [FormsModule, RouterLink],
  template: `
    <main class="login-page">
      <div class="login-art" aria-hidden="true"><span class="login-orb"></span></div>
      <div class="login-veil" aria-hidden="true"></div>
      <section class="login-showcase">
        <a class="login-brand" routerLink="/" aria-label="WalacTV, ir a Inicio">
          <span class="brand-mark"><img src="/logo.png" alt="" width="39" height="21"></span>
          <span class="brand-word">walac<span>tv</span></span>
        </a>
        <div class="login-quote">
          <p class="login-eyebrow">Tu cine en casa</p>
          <h1>Tu contenido,<br><em>en un solo lugar.</em></h1>
          <p class="login-lead">Tus canales, tus películas y tus series, con tu progreso siempre a mano. Sin ruido.</p>
        </div>
        <p class="login-foot"><svg aria-hidden="true"><use href="/icons.svg#shield"/></svg> Acceso privado · Solo para tu hogar</p>
      </section>
      <section class="login-formside">
        <form class="login-card" (ngSubmit)="submit()">
          <div class="login-heading">
            <h2>Iniciar sesión</h2>
            <p class="login-card-lead">Entra para seguir donde lo dejaste.</p>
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
          @if (notice()) { <div class="form-notice" role="status">{{ notice() }}</div> }
          <button class="button-primary login-submit" type="submit" [disabled]="busy()">
            {{ busy() ? 'Entrando…' : 'Entrar' }} <svg aria-hidden="true"><use href="/icons.svg#arrow-right"/></svg>
          </button>
          <p class="login-help">¿No recuerdas tus datos? Pídeselos a quien administra tu hogar.</p>
        </form>
      </section>
    </main>
  `,
  styles: [`
    :host { display: block; min-height: 100vh; }
    .login-page {
      position: relative;
      isolation: isolate;
      display: grid;
      grid-template-columns: minmax(0, 1.08fr) minmax(0, 0.92fr);
      min-height: 100vh;
      overflow: hidden;
      background: var(--color-canvas);
      color: var(--color-text);
      font-family: var(--font-sans);
    }
    .login-art {
      position: absolute;
      inset: 0;
      z-index: -3;
      overflow: hidden;
      background:
        radial-gradient(1px 1px at 18% 16%, rgba(246, 241, 233, 0.7), transparent 100%),
        radial-gradient(1.5px 1.5px at 42% 8%, rgba(246, 241, 233, 0.55), transparent 100%),
        radial-gradient(1px 1px at 26% 34%, rgba(246, 241, 233, 0.45), transparent 100%),
        radial-gradient(1.5px 1.5px at 64% 18%, rgba(246, 241, 233, 0.5), transparent 100%),
        radial-gradient(1px 1px at 8% 42%, rgba(246, 241, 233, 0.35), transparent 100%),
        radial-gradient(ellipse 70% 80% at 20% 36%, #0c1322 0%, #0b0b10 58%, #101013 100%);
    }
    .login-orb {
      position: absolute;
      left: 28%;
      top: 22%;
      width: min(920px, 80vw);
      aspect-ratio: 1;
      border-radius: 50%;
      background: radial-gradient(circle at 32% 22%, #b06c60 0%, #7b4641 22%, #3d2a2d 48%, #1b151b 70%, #101013 88%);
      box-shadow: inset -80px -60px 150px rgba(0, 0, 0, 0.62), inset 36px 24px 100px rgba(255, 176, 146, 0.1);
    }
    .login-veil {
      position: absolute;
      inset: 0;
      z-index: -2;
      background:
        linear-gradient(90deg, rgba(16, 16, 19, 0.86) 0%, rgba(16, 16, 19, 0.56) 38%, #101013 54%, #101013 100%),
        linear-gradient(0deg, rgba(16, 16, 19, 0.82) 0%, transparent 50%);
    }
    .login-showcase {
      position: relative;
      z-index: 1;
      display: flex;
      flex-direction: column;
      justify-content: space-between;
      gap: 28px;
      min-height: 100%;
      padding: clamp(28px, 3.4vw, 44px) clamp(28px, 3.6vw, 52px) 34px;
    }
    .login-brand {
      display: flex;
      align-items: center;
      gap: 10px;
      color: var(--color-text);
      font-family: var(--font-sans);
      font-size: 1.3125rem;
      font-weight: 700;
      letter-spacing: -0.035em;
      line-height: 1;
      text-decoration: none;
      cursor: pointer;
    }
    .brand-word span { color: var(--color-accent); font-weight: 650; }
    .brand-mark { display: flex; align-items: center; justify-content: center; flex: 0 0 auto; }
    .brand-mark img { display: block; width: 39px; height: auto; object-fit: contain; filter: drop-shadow(0 6px 16px rgba(52, 72, 240, 0.26)); }
    .login-quote { max-width: 470px; margin: auto 0; }
    .login-eyebrow {
      margin: 0 0 10px;
      color: var(--color-accent);
      font-family: var(--font-display);
      font-size: 1.375rem;
      font-style: italic;
      line-height: 1.1;
    }
    .login-showcase h1 {
      margin: 0;
      color: var(--color-text);
      font-family: var(--font-display);
      font-size: clamp(3rem, 5vw, 4.5rem);
      font-weight: 400;
      letter-spacing: -0.016em;
      line-height: 0.97;
      text-wrap: balance;
    }
    .login-showcase h1 em { font-style: italic; color: var(--color-accent); }
    .login-lead { max-width: 370px; margin: 18px 0 0; color: var(--color-text-soft); font-size: 0.9375rem; line-height: 1.62; }
    .login-foot { display: inline-flex; align-items: center; gap: 7px; margin: 0; color: var(--color-text-muted); font-size: 0.7813rem; line-height: 1.4; }
    .login-foot svg { width: 15px; height: 15px; color: var(--color-success); }

    .login-formside { position: relative; z-index: 1; display: flex; align-items: center; justify-content: center; padding: clamp(30px, 4vw, 48px) clamp(24px, 3.4vw, 44px); }
    .login-card { display: flex; flex-direction: column; width: min(360px, 100%); padding: 0; border: 0; background: none; box-shadow: none; backdrop-filter: none; }
    .login-heading { margin-bottom: 20px; }
    .login-heading h2 { margin: 0 0 6px; font-family: var(--font-display); font-size: clamp(2.35rem, 3.4vw, 2.75rem); font-weight: 400; letter-spacing: -0.014em; line-height: 1.02; }
    .login-card-lead { margin: 0; color: var(--color-text-muted); font-size: 0.875rem; line-height: 1.5; }
    .login-card label { display: block; margin: 14px 0 6px; color: color-mix(in srgb, var(--color-text) 82%, transparent); font-size: 0.7813rem; font-weight: 600; }
    .login-input {
      width: 100%;
      height: 46px;
      padding: 0 14px;
      border: 1px solid var(--color-line);
      border-radius: 12px;
      background: color-mix(in srgb, var(--color-text) 3%, transparent);
      color: var(--color-text);
      font-size: 0.875rem;
      outline: none;
      transition: border-color 0.18s var(--ease-out), box-shadow 0.18s var(--ease-out), background-color 0.18s var(--ease-out);
    }
    .login-input::placeholder { color: var(--color-text-muted); }
    .login-input:hover { border-color: var(--color-line-strong); }
    .login-input:focus { border-color: var(--color-accent); background: color-mix(in srgb, var(--color-accent) 5%, transparent); box-shadow: 0 0 0 2px color-mix(in srgb, var(--color-accent) 22%, transparent); }
    .password-field { position: relative; display: flex; align-items: center; }
    .password-field .login-input { padding-right: 52px; }
    .password-visibility {
      position: absolute;
      right: 1px;
      display: grid;
      place-items: center;
      width: 44px;
      height: 44px;
      min-width: 44px;
      padding: 0;
      border: 0;
      border-radius: 50%;
      background: transparent;
      color: var(--color-text-muted);
      cursor: pointer;
      transition: background-color 0.18s var(--ease-out), color 0.18s var(--ease-out);
    }
    .password-visibility:hover { background: color-mix(in srgb, var(--color-text) 6%, transparent); color: var(--color-text); }
    .password-visibility svg { width: 19px; height: 19px; }
    .caps-lock-warning { margin: 8px 0 0; color: var(--color-accent); font-size: 0.75rem; line-height: 1.4; }
    .login-card .form-error { margin-top: 14px; }
    .login-card .form-notice { margin-top: 14px; padding: 10px 12px; border: 1px solid color-mix(in srgb, var(--color-success) 34%, transparent); border-radius: 10px; background: color-mix(in srgb, var(--color-success) 10%, transparent); color: var(--color-success); font-size: 0.8125rem; line-height: 1.45; }
    .login-submit { width: 100%; min-height: 46px; margin-top: 22px; justify-content: center; gap: 8px; }
    .login-submit svg { width: 17px; height: 17px; }
    .login-help { margin: 20px 0 0; padding-top: 14px; border-top: 1px solid var(--color-line); color: var(--color-text-muted); font-size: 0.75rem; line-height: 1.5; text-align: center; }

    @media (max-width: 900px) {
      .login-page { display: flex; flex-direction: column; overflow-y: auto; }
      .login-orb { left: 24%; top: 3%; width: min(760px, 120vw); }
      .login-veil {
        background:
          linear-gradient(180deg, rgba(16, 16, 19, 0.34) 0%, rgba(16, 16, 19, 0.6) 42%, #101013 64%, #101013 100%);
      }
      .login-showcase { flex: none; min-height: 0; gap: 22px; padding: 28px 30px 24px; }
      .login-quote { margin: 0; }
      .login-showcase h1 { font-size: clamp(2.5rem, 6.6vw, 3.6rem); }
      .login-lead { margin-top: 14px; font-size: 0.9rem; }
      .login-formside { flex: none; align-items: flex-start; padding: 22px 30px 42px; }
      .login-card { width: min(440px, 100%); margin: 0 auto; }
    }
    @media (max-width: 520px) {
      .login-showcase { padding: 22px 18px 20px; gap: 18px; }
      .login-showcase h1 { font-size: clamp(2.4rem, 10.6vw, 3.05rem); }
      .login-eyebrow { font-size: 1.2rem; }
      .login-formside { padding: 18px 18px 34px; }
      .login-heading { margin-bottom: 16px; }
      .login-heading h2 { font-size: 2.25rem; }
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
  readonly notice = signal('');

  constructor() {
    if (typeof window !== 'undefined') {
      const state = window.history.state as { loginNotice?: unknown } | null;
      if (typeof state?.loginNotice === 'string' && state.loginNotice.trim()) {
        this.notice.set(state.loginNotice.trim().slice(0, 240));
        window.history.replaceState({ ...window.history.state, loginNotice: undefined }, '');
      }
    }
  }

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
