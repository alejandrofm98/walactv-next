import { Injectable } from '@angular/core';

/** In-memory counter for consecutive completed episodes of the series being watched. */
@Injectable({ providedIn: 'root' })
export class BingeSessionService {
  private seriesId = '';
  private completed = 0;

  startSeries(seriesId: string | null | undefined): void {
    const next = seriesId || '';
    if (next !== this.seriesId) {
      this.seriesId = next;
      this.completed = 0;
    }
  }

  recordCompleted(seriesId: string | null | undefined): void {
    const id = seriesId || '';
    if (!id) return;
    this.startSeries(id);
    this.completed++;
  }

  completedCount(seriesId: string | null | undefined): number {
    return seriesId && seriesId === this.seriesId ? this.completed : 0;
  }

  resetSeries(): void {
    this.completed = 0;
  }

  clear(): void {
    this.seriesId = '';
    this.completed = 0;
  }
}
