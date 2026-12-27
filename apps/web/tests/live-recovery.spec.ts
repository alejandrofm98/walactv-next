import { expect, test } from '@playwright/test';
import { LiveRecoveryBudget } from '../src/app/features/player/live-recovery';

test('el directo limita reintentos y recupera el presupuesto tras un minuto estable', () => {
  const budget = new LiveRecoveryBudget();
  for (let i = 0; i < 3; i++) expect(budget.consume(0)).toBe(true);
  expect(budget.consume(0)).toBe(false);
  for (let i = 0; i < 60; i++) budget.observeProgress(i, i * 1000);
  expect(budget.consume(59000)).toBe(false);
  budget.observeProgress(60, 60000);
  expect(budget.consume(60000)).toBe(true);
});
