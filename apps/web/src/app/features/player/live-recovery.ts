/** Bounded retry budget for one active live playback. */
export class LiveRecoveryBudget {
  private attempts: number[] = [];
  private previousPosition = Number.NaN;
  private previousWallTime?: number;
  private stablePlaybackMs = 0;

  constructor(
    private readonly maxAttempts = 4,
    private readonly windowMs = 180_000,
    private readonly stableResetMs = 30_000,
  ) {}

  observeProgress(positionSeconds: number, now = Date.now()): void {
    if (!Number.isFinite(positionSeconds)) return;
    const positionDelta = positionSeconds - this.previousPosition;
    const wallDelta = now - (this.previousWallTime ?? now);
    if (positionDelta > 0.03 && positionDelta <= 2.5 && wallDelta > 0 && wallDelta <= 2_500) {
      this.stablePlaybackMs += Math.min(wallDelta, 1_500);
      if (this.stablePlaybackMs >= this.stableResetMs) this.attempts = [];
    } else if (positionDelta > 2.5 || positionDelta <= 0 || wallDelta > 2_500) {
      this.stablePlaybackMs = 0;
    }
    this.previousPosition = positionSeconds;
    this.previousWallTime = now;
  }

  /** Consumes one retry and returns its 1-based attempt number, or null when exhausted. */
  consumeAttempt(now = Date.now()): number | null {
    this.attempts = this.attempts.filter(at => now - at < this.windowMs);
    if (this.attempts.length >= this.maxAttempts) return null;
    this.attempts.push(now);
    this.clearProgress();
    return this.attempts.length;
  }

  consume(now = Date.now()): boolean {
    return this.consumeAttempt(now) !== null;
  }

  retryDelayMs(attempt: number, jitter = Math.random()): number {
    const base = Math.min(6_000, 800 * 2 ** Math.max(0, attempt - 1));
    return base + Math.floor(Math.max(0, Math.min(1, jitter)) * 250);
  }

  reset(): void {
    this.attempts = [];
    this.clearProgress();
  }

  private clearProgress(): void {
    this.previousPosition = Number.NaN;
    this.previousWallTime = undefined;
    this.stablePlaybackMs = 0;
  }
}
