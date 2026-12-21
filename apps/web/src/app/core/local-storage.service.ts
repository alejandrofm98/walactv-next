import { Injectable } from '@angular/core';

const NAMESPACE = 'walactv';

type StorageLike = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;

/**
 * Tolerant, namespaced browser storage wrapper. Storage exceptions (private
 * mode, disabled storage, quota) never escape; callers receive defaults.
 * Values are JSON-encoded and validated by the caller; never store secrets,
 * URLs, tokens or credentials here.
 */
@Injectable({ providedIn: 'root' })
export class LocalStorageService {
  private storage(): StorageLike | null {
    try {
      if (typeof window === 'undefined') return null;
      const candidate = window.localStorage;
      if (!candidate) return null;
      const probe = `${NAMESPACE}.probe`;
      candidate.setItem(probe, '1');
      candidate.removeItem(probe);
      return candidate;
    } catch {
      return null;
    }
  }

  /** Builds a namespaced, user/source-scoped key without accepting empty parts. */
  key(...parts: string[]): string | null {
    const clean = parts.map(part => `${part ?? ''}`.trim()).filter(part => part.length > 0);
    if (clean.length !== parts.length) return null;
    return [NAMESPACE, ...clean].map(part => encodeURIComponent(part)).join(':');
  }

  readJson<T>(key: string | null, validate: (value: unknown) => T | null): T | null {
    if (!key) return null;
    const storage = this.storage();
    if (!storage) return null;
    try {
      const raw = storage.getItem(key);
      if (!raw) return null;
      return validate(JSON.parse(raw) as unknown);
    } catch {
      return null;
    }
  }

  writeJson(key: string | null, value: unknown): boolean {
    if (!key) return false;
    const storage = this.storage();
    if (!storage) return false;
    try {
      storage.setItem(key, JSON.stringify(value));
      return true;
    } catch {
      return false;
    }
  }

  remove(key: string | null): void {
    if (!key) return;
    const storage = this.storage();
    if (!storage) return;
    try { storage.removeItem(key); } catch { /* Storage is optional. */ }
  }
}
