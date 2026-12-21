/**
 * Central registry for the player's repeating work and delayed side effects.
 * Each named slot replaces any previous timer, so changing playback or
 * destroying the component cannot leave stale intervals alive.
 */
export class PlayerTimers {
  private readonly intervals = new Map<string, ReturnType<typeof setInterval>>();
  private readonly timeouts = new Map<string, ReturnType<typeof setTimeout>>();

  setInterval(key: string, callback: () => void, milliseconds: number): void {
    this.clearInterval(key);
    this.intervals.set(key, setInterval(callback, milliseconds));
  }

  hasInterval(key: string): boolean {
    return this.intervals.has(key);
  }

  clearInterval(key: string): void {
    const timer = this.intervals.get(key);
    if (timer !== undefined) clearInterval(timer);
    this.intervals.delete(key);
  }

  setTimeout(key: string, callback: () => void, milliseconds: number): void {
    this.clearTimeout(key);
    this.timeouts.set(key, setTimeout(() => {
      this.timeouts.delete(key);
      callback();
    }, milliseconds));
  }

  clearTimeout(key: string): void {
    const timer = this.timeouts.get(key);
    if (timer !== undefined) clearTimeout(timer);
    this.timeouts.delete(key);
  }

  clearAll(): void {
    for (const timer of this.intervals.values()) clearInterval(timer);
    for (const timer of this.timeouts.values()) clearTimeout(timer);
    this.intervals.clear();
    this.timeouts.clear();
  }
}
