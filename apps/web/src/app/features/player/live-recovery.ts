/** Bounded retry budget for one active live playback. */
export class LiveRecoveryBudget {
  private attempts: number[] = [];
  private previousPosition = Number.NaN;
  private previousWallTime?: number;
  private stablePlaybackMs = 0;

  constructor(private readonly maxAttempts = 3, private readonly windowMs = 120_000, private readonly stableResetMs = 60_000) {}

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

  consume(now = Date.now()): boolean {
    this.attempts = this.attempts.filter(at => now - at < this.windowMs);
    if (this.attempts.length >= this.maxAttempts) return false;
    this.attempts.push(now);
    this.clearProgress();
    return true;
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
