import { Injectable, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { ApiService } from './api.service';
import { PlaybackStateService } from './playback-state.service';
import { CatalogViewStateService } from './catalog-view-state.service';
import { TraktDeviceAuthService } from './trakt-device-auth.service';
import { User } from '../models';

@Injectable({ providedIn: 'root' })
export class AuthService {
  private readonly api = inject(ApiService);
  private readonly playback = inject(PlaybackStateService);
  private readonly catalogView = inject(CatalogViewStateService);
  private readonly traktDeviceAuth = inject(TraktDeviceAuthService);
  readonly user = signal<User | null>(null);
  private initialized?: Promise<boolean>;

  initialize(): Promise<boolean> {
    this.initialized ??= firstValueFrom(this.api.me()).then(session => {
      this.user.set(session.user);
      this.api.setCsrf(session.csrfToken);
      return true;
    }).catch((error: unknown) => {
      if (error instanceof HttpErrorResponse && error.status === 401) {
        this.user.set(null);
        this.api.clearCsrf();
        this.playback.clear();
        this.catalogView.clearSession();
        this.traktDeviceAuth.reset();
        return false;
      }
      // A transient network/5xx failure must not be cached as a permanent
      // anonymous session; the next guard call can retry /auth/me.
      this.initialized = undefined;
      return false;
    });
    return this.initialized;
  }

  async signIn(username: string, password: string): Promise<void> {
    const session = await firstValueFrom(this.api.login(username, password));
    this.user.set(session.user);
    this.api.setCsrf(session.csrfToken);
    this.initialized = Promise.resolve(true);
  }

  async signOut(): Promise<void> {
    try { await firstValueFrom(this.api.logout()); }
    finally {
      this.user.set(null);
      this.api.clearCsrf();
      this.initialized = Promise.resolve(false);
      this.playback.clear();
      this.catalogView.clearSession();
      this.traktDeviceAuth.reset();
    }
  }

  expire(): void {
    this.user.set(null);
    this.api.clearCsrf();
    this.initialized = Promise.resolve(false);
    this.playback.clear();
    this.catalogView.clearSession();
    this.traktDeviceAuth.reset();
  }
}
