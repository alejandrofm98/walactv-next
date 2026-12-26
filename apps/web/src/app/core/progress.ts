export const WATCHED_PROGRESS_RATIO = 0.95;
export const WATCHED_PROGRESS_PERCENT = 95;

export function progressCompleted(positionSeconds: number, durationSeconds: number): boolean {
  return Number.isFinite(positionSeconds) && Number.isFinite(durationSeconds)
    && durationSeconds > 0 && positionSeconds > 0
    && positionSeconds / durationSeconds >= WATCHED_PROGRESS_RATIO;
}
