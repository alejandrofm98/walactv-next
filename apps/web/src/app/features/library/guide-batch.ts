import { signal } from '@angular/core';
import { Subscription, timeout } from 'rxjs';
import type { ApiService } from '../../core/api.service';
import { PendingTask } from '../../core/pending-task';
import type { LiveGuide } from '../../models';

/** Source-scoped EPG queue. Only a completed request may start the next batch. */
export class GuideBatch {
  readonly loading = signal(false);
  readonly cooldownUntil = signal(0);
  readonly guides = signal<Record<string, LiveGuide>>({});
  readonly pending = new Set<string>();
  readonly inFlight = new Set<string>();
  readonly fetchedAt = new Map<string, number>();
  readonly failedAt = new Map<string, number>();
  private readonly task = new PendingTask();
  private request?: Subscription;

  constructor(
    private readonly api: Pick<ApiService, 'liveGuides'>,
    private readonly activeSource: () => string | undefined,
    private readonly grouped: () => boolean,
  ) {}

  cancel(): void {
    this.task.cancel();
    this.request?.unsubscribe();
    this.pending.clear();
    this.inFlight.clear();
    this.loading.set(false);
  }

  reset(): void {
    this.cancel();
    this.cooldownUntil.set(0);
    this.fetchedAt.clear();
    this.failedAt.clear();
    this.guides.set({});
  }

  schedule(delay: number): void {
    if (this.pending.size && !this.loading()) this.task.schedule(delay, () => this.flush());
  }

  flush(): void {
    this.task.cancel();
    const source = this.activeSource();
    if (!source) { this.pending.clear(); return; }
    if (this.loading()) return;
    const prefix = source + ':';
    const limit = this.grouped() ? 24 : 8;
    const ids: string[] = [];
    for (const key of this.pending) {
      this.pending.delete(key);
      if (!key.startsWith(prefix)) continue;
      const id = key.slice(prefix.length);
      if (!/^[0-9]{1,32}$/.test(id)) continue;
      this.inFlight.add(key);
      ids.push(id);
      if (ids.length === limit) break;
    }
    if (!ids.length) return;
    this.loading.set(true);
    this.request = this.api.liveGuides(source, ids).pipe(timeout(15000)).subscribe({
      next: ({ guides }) => {
        this.loading.set(false);
        this.inFlight.clear();
        if (source !== this.activeSource()) return;
        const now = Date.now();
        const updated = { ...this.guides() };
        for (const id of ids) {
          const guide = guides?.[id];
          const key = prefix + id;
          if (guide && guide.status !== 'unavailable') {
            updated[key] = guide;
            this.fetchedAt.set(key, now);
            this.failedAt.delete(key);
          } else this.failedAt.set(key, now);
        }
        this.guides.set(updated);
        this.schedule(this.grouped() ? 0 : 300);
      },
      error: () => {
        const now = Date.now();
        this.cooldownUntil.set(now + 60000);
        for (const key of this.inFlight) this.failedAt.set(key, now);
        this.cancel();
      },
    });
  }
}
