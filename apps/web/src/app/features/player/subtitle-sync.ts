export type SubtitleSyncCue = { start: number; end: number; text: string };

export type SubtitleSyncAlignment = {
  cues: SubtitleSyncCue[];
  offsetSeconds: number;
  scale: number;
  matched: number;
  changed: boolean;
  message: string;
};

type SyncCandidate = {
  scale: number;
  offset: number;
  matched: number;
  coverage: number;
  medianResidual: number;
  withinResidual: number;
};

const MAX_ALIGNMENT_SHIFT_SECONDS = 300;
const HISTOGRAM_BIN_SECONDS = 0.1;
const MATCH_TOLERANCE_SECONDS = 1;
const MIN_MEDIAN_RESIDUAL_SECONDS = 0.55;
const MIN_COVERAGE = 0.45;
const MIN_WITHIN_RESIDUAL = 0.65;
const MIN_SCALE = 0.9;
const MAX_SCALE = 1.1;

function normalizeCues(cues: SubtitleSyncCue[]): SubtitleSyncCue[] {
  return cues
    .filter(cue => Number.isFinite(cue.start) && Number.isFinite(cue.end) && cue.end > cue.start && cue.start >= 0)
    .sort((left, right) => left.start - right.start || left.end - right.end);
}

function sampleCues(cues: SubtitleSyncCue[], limit: number): SubtitleSyncCue[] {
  if (cues.length <= limit) return cues;
  const sampled: SubtitleSyncCue[] = [];
  const step = (cues.length - 1) / (limit - 1);
  for (let index = 0; index < limit; index++) {
    sampled.push(cues[Math.round(index * step)]);
  }
  return sampled;
}

function findCoarseOffset(reference: SubtitleSyncCue[], external: SubtitleSyncCue[], scale = 1): { offset: number; score: number } | null {
  const referenceSample = sampleCues(reference, 120);
  const externalSample = sampleCues(external, 600);
  if (referenceSample.length < 3 || externalSample.length < 3) return null;
  const bins = Math.round((MAX_ALIGNMENT_SHIFT_SECONDS * 2) / HISTOGRAM_BIN_SECONDS) + 1;
  const histogram = new Int32Array(bins);
  for (const ref of referenceSample) {
    for (const ext of externalSample) {
      const delta = ref.start - ext.start * scale;
      if (delta < -MAX_ALIGNMENT_SHIFT_SECONDS || delta > MAX_ALIGNMENT_SHIFT_SECONDS) continue;
      const bin = Math.round((delta + MAX_ALIGNMENT_SHIFT_SECONDS) / HISTOGRAM_BIN_SECONDS);
      if (bin >= 0 && bin < bins) histogram[bin]++;
    }
  }
  let bestBin = -1;
  let bestScore = 0;
  for (let index = 0; index < bins; index++) {
    const score = histogram[index]
      + 0.7 * ((histogram[index - 1] || 0) + (histogram[index + 1] || 0))
      + 0.35 * ((histogram[index - 2] || 0) + (histogram[index + 2] || 0));
    if (score > bestScore || score === bestScore && bestBin >= 0 && Math.abs(index - bins / 2) < Math.abs(bestBin - bins / 2)) {
      bestScore = score;
      bestBin = index;
    }
  }
  if (bestBin < 0 || bestScore < 3) return null;
  return {
    offset: bestBin * HISTOGRAM_BIN_SECONDS - MAX_ALIGNMENT_SHIFT_SECONDS,
    score: bestScore,
  };
}

function nearestExternalCue(external: SubtitleSyncCue[], target: number, scale: number, offset: number): { cue: SubtitleSyncCue; residual: number } | null {
  let low = 0;
  let high = external.length - 1;
  while (low < high) {
    const middle = (low + high) >> 1;
    if (external[middle].start * scale + offset < target) low = middle + 1;
    else high = middle;
  }
  let best: { cue: SubtitleSyncCue; residual: number } | null = null;
  for (const index of [low - 1, low, low + 1]) {
    const candidate = external[index];
    if (!candidate) continue;
    const residual = Math.abs(candidate.start * scale + offset - target);
    if (!best || residual < best.residual) best = { cue: candidate, residual };
  }
  return best;
}

function median(values: number[]): number {
  if (!values.length) return 0;
  const sorted = [...values].sort((left, right) => left - right);
  const middle = sorted.length >> 1;
  return sorted.length % 2 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2;
}

function collectPairs(reference: SubtitleSyncCue[], external: SubtitleSyncCue[], scale: number, offset: number, tolerance = MATCH_TOLERANCE_SECONDS): Array<{ reference: number; external: number; residual: number }> {
  const pairs: Array<{ reference: number; external: number; residual: number }> = [];
  for (const ref of reference) {
    const match = nearestExternalCue(external, ref.start, scale, offset);
    if (!match || match.residual > tolerance) continue;
    pairs.push({ reference: ref.start, external: match.cue.start, residual: match.residual });
  }
  return pairs;
}

function fitTransform(pairs: Array<{ reference: number; external: number }>, fixedScale?: number): { scale: number; offset: number } | null {
  if (pairs.length < 3) return null;
  if (fixedScale !== undefined) {
    const offset = median(pairs.map(pair => pair.reference - fixedScale * pair.external));
    return Number.isFinite(offset) ? { scale: fixedScale, offset } : null;
  }
  const count = pairs.length;
  const meanX = pairs.reduce((total, pair) => total + pair.external, 0) / count;
  const meanY = pairs.reduce((total, pair) => total + pair.reference, 0) / count;
  let covariance = 0;
  let variance = 0;
  for (const pair of pairs) {
    const dx = pair.external - meanX;
    covariance += dx * (pair.reference - meanY);
    variance += dx * dx;
  }
  if (variance < 1 || count < 6) return null;
  const scale = covariance / variance;
  if (!Number.isFinite(scale) || scale < MIN_SCALE || scale > MAX_SCALE) return null;
  const offset = meanY - scale * meanX;
  return Number.isFinite(offset) ? { scale, offset } : null;
}

function refineCandidate(reference: SubtitleSyncCue[], external: SubtitleSyncCue[], seed: { scale: number; offset: number }, allowScale: boolean): SyncCandidate | null {
  let scale = seed.scale;
  let offset = seed.offset;
  for (const tolerance of [1.5, 1, 0.9]) {
    const pairs = collectPairs(reference, external, scale, offset, tolerance);
    const fitted = fitTransform(pairs, allowScale ? undefined : 1);
    if (!fitted) return null;
    scale = allowScale ? fitted.scale : 1;
    offset = fitted.offset;
  }
  if (!Number.isFinite(scale) || !Number.isFinite(offset) || scale < MIN_SCALE || scale > MAX_SCALE || Math.abs(offset) > MAX_ALIGNMENT_SHIFT_SECONDS) return null;
  const finalPairs = collectPairs(reference, external, scale, offset, MATCH_TOLERANCE_SECONDS);
  if (finalPairs.length < 3) return null;
  const residuals = finalPairs.map(pair => pair.residual);
  return {
    scale,
    offset,
    matched: finalPairs.length,
    coverage: finalPairs.length / Math.min(reference.length, external.length),
    medianResidual: median(residuals),
    withinResidual: residuals.filter(residual => residual <= MIN_MEDIAN_RESIDUAL_SECONDS).length / residuals.length,
  };
}

function chooseCandidate(candidate: SyncCandidate | null): SyncCandidate | null {
  if (!candidate) return null;
  return candidate.coverage >= MIN_COVERAGE && candidate.medianResidual <= MIN_MEDIAN_RESIDUAL_SECONDS * 0.75 && candidate.withinResidual >= MIN_WITHIN_RESIDUAL
    ? candidate
    : null;
}

function candidateScales(): number[] {
  const scales = new Set<number>();
  const rates = [23.976, 24, 25, 29.97, 30, 50, 59.94, 60];
  for (const source of rates) {
    for (const target of rates) {
      const ratio = source / target;
      if (ratio >= MIN_SCALE && ratio <= MAX_SCALE) scales.add(Math.round(ratio * 1_000_000) / 1_000_000);
    }
  }
  for (let step = -6; step <= 6; step++) scales.add(Math.round((1 + step * 0.005) * 1000) / 1000);
  return [...scales];
}

function findBestAlignment(reference: SubtitleSyncCue[], external: SubtitleSyncCue[]): SyncCandidate | null {
  const constantCoarse = findCoarseOffset(reference, external, 1);
  const constant = choice(constantCoarse ? refineCandidate(reference, external, { scale: 1, offset: constantCoarse.offset }, false) : null);
  let bestLinearCoarse: { scale: number; offset: number; score: number } | null = null;
  for (const scale of candidateScales()) {
    const coarse = findCoarseOffset(reference, external, scale);
    if (coarse && (!bestLinearCoarse || coarse.score > bestLinearCoarse.score)) {
      bestLinearCoarse = { scale, offset: coarse.offset, score: coarse.score };
    }
  }
  let linear = bestLinearCoarse ? refineCandidate(reference, external, bestLinearCoarse, true) : null;
  if (linear && Math.abs(linear.scale - 1) < 0.003) {
    linear = refineCandidate(reference, external, { scale: 1, offset: linear.offset }, false);
  }
  linear = chooseCandidate(linear);
  if (!linear) return constant;
  if (!constant) return linear;
  if (Math.abs(linear.scale - 1) < 0.003) return constant;
  const clearlyBetter = linear.coverage > constant.coverage + 0.06
    || (Math.abs(linear.scale - 1) >= 0.004 && linear.medianResidual < constant.medianResidual * 0.6 && linear.coverage >= constant.coverage - 0.02);
  return clearlyBetter ? linear : constant;
}

function choice(candidate: SyncCandidate | null): SyncCandidate | null {
  return chooseCandidate(candidate);
}

function formatScale(scale: number): string {
  return `${scale.toFixed(3).replace('.', ',')}×`;
}

function formatShift(offset: number): string {
  const magnitude = Math.abs(offset).toFixed(1).replace('.', ',');
  if (offset > 0) return `Retrasados ${magnitude} s`;
  if (offset < 0) return `Adelantados ${magnitude} s`;
  return 'Sincronizados';
}

export function alignExternalSubtitleCues(referenceInput: SubtitleSyncCue[], externalInput: SubtitleSyncCue[]): SubtitleSyncAlignment | null {
  const reference = normalizeCues(referenceInput);
  const external = normalizeCues(externalInput);
  if (reference.length < 3 || external.length < 3) return null;
  const candidate = findBestAlignment(reference, external);
  if (!candidate) return null;
  const scale = Math.round(candidate.scale * 10000) / 10000;
  const offset = Math.round(candidate.offset * 1000) / 1000;
  if (Math.abs(scale - 1) < 0.003 && Math.abs(offset) < 0.05) {
    return { cues: external, offsetSeconds: 0, scale: 1, matched: candidate.matched, changed: false, message: 'Los subtítulos ya están alineados.' };
  }
  const cues: SubtitleSyncCue[] = [];
  for (const cue of external) {
    const start = Math.max(0, scale * cue.start + offset);
    const end = scale * cue.end + offset;
    if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start || end <= 0) continue;
    cues.push({ start, end, text: cue.text });
  }
  if (cues.length < Math.max(2, Math.ceil(external.length * 0.5))) return null;
  const message = Math.abs(scale - 1) >= 0.003
    ? `Alineación automática aplicada · ${formatShift(offset)} · escala ${formatScale(scale)}`
    : `Alineación automática aplicada · ${formatShift(offset)}`;
  return { cues, offsetSeconds: offset, scale, matched: candidate.matched, changed: true, message };
}
