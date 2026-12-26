/**
 * Extracts the sanitized message the API returns in `{error:{message}}`.
 * Falls back to a caller-provided Spanish message for transport or unknown
 * errors so UI components never display raw exceptions.
 */
export function apiErrorMessage(error: unknown, fallback: string): string {
  if (typeof error === 'object' && error !== null && 'error' in error) {
    const body = (error as { error?: { error?: { message?: string } } }).error;
    return body?.error?.message || fallback;
  }
  return fallback;
}
