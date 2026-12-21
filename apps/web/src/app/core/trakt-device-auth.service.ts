import { Injectable, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { ApiService } from './api.service';
import { TraktDeviceAuthorization, TraktDevicePoll } from '../models';

export interface TraktDeviceAuthOutcome { status: TraktDevicePoll['status']; at: number; }

/**
 * Keeps a pending Trakt device authorization alive while the user navigates
 * away from the settings view. The API stores the pending authorization per
 * user; this root service keeps the visible code and polling timer so leaving
 * and re-entering /cuenta does not discard the authorization in progress.
 */
@Injectable({ providedIn: 'root' })
export class TraktDeviceAuthService {
  private readonly api = inject(ApiService);
  readonly device = signal<TraktDeviceAuthorization | null>(null);
  readonly checking = signal(false);
  readonly error = signal('');
  readonly outcome = signal<TraktDeviceAuthOutcome | null>(null);

  private chooseAfterAuthorization = false;
  private timer?: ReturnType<typeof setTimeout>;
  private inFlight = false;
  private pollToken = 0;

  constructor() {
    if (typeof window !== 'undefined') {
      window.addEventListener('focus', () => this.onWindowFocus());
    }
  }

  requestPreferenceAfterAuthorization(): void { this.chooseAfterAuthorization = true; }
  hasPreferenceRequest(): boolean { return this.chooseAfterAuthorization; }
  clearPreferenceRequest(): void { this.chooseAfterAuthorization = false; }
  clearOutcome(at: number): void { if (this.outcome()?.at === at) this.outcome.set(null); }

  async start(): Promise<boolean> {
    this.clearTimer();
    this.pollToken++;
    this.inFlight = false;
    this.checking.set(false);
    this.error.set('');
    this.outcome.set(null);
    try {
      const device = await firstValueFrom(this.api.startTraktDeviceAuthorization());
      this.device.set(device);
      this.schedule(Math.max(1, Number(device.interval) || 5));
      return true;
    } catch (error) {
      this.error.set(this.errorMessage(error, 'No se pudo iniciar la conexión con Trakt.'));
      return false;
    }
  }

  async cancel(): Promise<boolean> {
    this.clearTimer();
    this.pollToken++;
    this.inFlight = false;
    this.checking.set(false);
    this.error.set('');
    try {
      await firstValueFrom(this.api.cancelTraktDeviceAuthorization());
      this.device.set(null);
      return true;
    } catch {
      this.error.set('No se pudo cancelar la autorización.');
      if (this.device()) this.schedule(2);
      return false;
    }
  }

  reset(): void {
    this.clearTimer();
    this.pollToken++;
    this.inFlight = false;
    this.device.set(null);
    this.checking.set(false);
    this.error.set('');
    this.outcome.set(null);
    this.chooseAfterAuthorization = false;
  }

  checkNow(): void {
    if (!this.device() || this.checking() || this.inFlight) return;
    void this.poll(true);
  }

  onWindowFocus(): void {
    if (this.device() && !this.checking() && !this.inFlight) this.checkNow();
  }

  private schedule(seconds: number): void {
    this.clearTimer();
    const token = this.pollToken;
    this.timer = setTimeout(() => {
      this.timer = undefined;
      if (token === this.pollToken) void this.poll(false);
    }, Math.max(1, seconds) * 1000);
  }

  private clearTimer(): void {
    if (this.timer) clearTimeout(this.timer);
    this.timer = undefined;
  }

  private async poll(force: boolean): Promise<void> {
    if (!this.device() || this.inFlight) return;
    this.clearTimer();
    this.inFlight = true;
    const token = this.pollToken;
    if (force) this.checking.set(true);
    try {
      const result = await firstValueFrom(this.api.pollTraktDeviceAuthorization(force));
      if (token !== this.pollToken || !this.device()) return;
      if (result.status === 'connected') {
        this.device.set(null);
        this.outcome.set({ status: 'connected', at: Date.now() });
      } else if (result.status === 'expired' || result.status === 'denied' || result.status === 'none') {
        this.device.set(null);
        if (result.status === 'denied') this.error.set('Has rechazado la conexión con Trakt.');
        else if (result.status === 'expired') this.error.set('El código ha caducado. Inicia una nueva conexión.');
        else this.error.set('La autorización ya no está activa. Inicia una nueva conexión.');
        this.outcome.set({ status: result.status, at: Date.now() });
      } else {
        this.schedule(result.retryAfterSeconds || this.device()?.interval || 5);
      }
    } catch (error) {
      if (token !== this.pollToken) return;
      if (error instanceof HttpErrorResponse && (error.status === 401 || error.status === 403)) {
        this.reset();
        return;
      }
      if (this.device()) this.schedule(2);
    } finally {
      if (token === this.pollToken) {
        this.inFlight = false;
        this.checking.set(false);
      }
    }
  }

  private errorMessage(error: unknown, fallback: string): string {
    if (typeof error === 'object' && error !== null && 'error' in error) {
      const body = (error as { error?: { error?: { message?: string } } }).error;
      return body?.error?.message || fallback;
    }
    return fallback;
  }
}
