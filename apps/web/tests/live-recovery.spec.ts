import { expect, test } from '@playwright/test';
import { LiveRecoveryBudget } from '../src/app/features/player/live-recovery';
import { liveHlsConfig } from '../src/app/features/player/live-hls-config';

test('el directo permite cuatro reintentos acotados y aplica backoff con jitter', () => {
  const budget = new LiveRecoveryBudget();
  expect([1, 2, 3, 4].map(() => budget.consumeAttempt(0))).toEqual([1, 2, 3, 4]);
  expect(budget.consumeAttempt(0)).toBeNull();
  expect(budget.retryDelayMs(1, 0)).toBe(800);
  expect(budget.retryDelayMs(2, 0)).toBe(1600);
  expect(budget.retryDelayMs(4, 0)).toBe(6000);
  expect(budget.retryDelayMs(4, 0.5)).toBe(6125);
});

test('el directo renueva el presupuesto tras treinta segundos de avance estable', () => {
  const budget = new LiveRecoveryBudget();
  for (let i = 0; i < 4; i++) expect(budget.consume(0)).toBe(true);
  expect(budget.consume(0)).toBe(false);
  for (let i = 0; i <= 35; i++) budget.observeProgress(i, i * 1000);
  expect(budget.consume(35_000)).toBe(true);
});

test('la configuración HLS compartida prioriza continuidad sin multiplicar reintentos', () => {
  const config = liveHlsConfig();
  expect(config.maxBufferLength).toBeGreaterThanOrEqual(60);
  expect(config.liveSyncDurationCount).toBeGreaterThanOrEqual(4);
  expect(config.liveMaxLatencyDurationCount).toBeGreaterThan(config.liveSyncDurationCount);
  expect(config.capLevelToPlayerSize).toBe(true);
  expect(config.manifestLoadingMaxRetry).toBeLessThanOrEqual(2);
  expect(config.manifestLoadingMaxRetry * config.fragLoadingMaxRetry).toBeLessThanOrEqual(6);
});
