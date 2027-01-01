/** Shared stability-oriented HLS settings for live playback and Multivista. */
export function liveHlsConfig() {
  return {
    backBufferLength: 30,
    maxBufferLength: 60,
    maxMaxBufferLength: 120,
    liveSyncDurationCount: 4,
    liveMaxLatencyDurationCount: 12,
    maxLiveSyncPlaybackRate: 1.25,
    capLevelToPlayerSize: true,
    startFragPrefetch: true,
    manifestLoadingMaxRetry: 2,
    manifestLoadingRetryDelay: 500,
    manifestLoadingMaxRetryTimeout: 4000,
    levelLoadingMaxRetry: 2,
    levelLoadingRetryDelay: 500,
    levelLoadingMaxRetryTimeout: 4000,
    fragLoadingMaxRetry: 3,
    fragLoadingRetryDelay: 500,
    fragLoadingMaxRetryTimeout: 5000,
  };
}
