/** A single replaceable delayed action owned by the current view. */
export class PendingTask {
  private timer?: ReturnType<typeof setTimeout>;

  schedule(delay: number, run: () => void): void {
    this.cancel();
    this.timer = setTimeout(() => {
      this.timer = undefined;
      run();
    }, delay);
  }

  cancel(): void {
    clearTimeout(this.timer);
    this.timer = undefined;
  }
}
