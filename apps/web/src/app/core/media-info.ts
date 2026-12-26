/** Utilidades locales para resumir calidad y formato visible de un medio. */

export function displayMediaTitle(title: string, kind: string): string {
  if (kind !== 'live') return title;
  return title.replace(/#{2,}/g, ' ').replace(/\s+/g, ' ').trim() || 'Canal sin nombre';
}

export function inferMediaQuality(...values: Array<string | null | undefined>): string {
  const text = values.filter(Boolean).join(' ').toLowerCase();
  if (!text) return '';
  if (/(?:^|[^a-z0-9])(?:8k|4320p?)(?:[^a-z0-9]|$)/.test(text)) return '8K';
  if (/(?:^|[^a-z0-9])(?:4k|uhd|2160p?)(?:[^a-z0-9]|$)/.test(text)) return '4K';
  if (/(?:^|[^a-z0-9])(?:fhd|full[-\s]?hd|1080[pi]?)(?:[^a-z0-9]|$)/.test(text)) return 'FHD';
  if (/(?:^|[^a-z0-9])(?:hd|720p?)(?:[^a-z0-9]|$)/.test(text)) return 'HD';
  if (/(?:^|[^a-z0-9])(?:sd|576[pi]?|480[pi]?|360[pi]?)(?:[^a-z0-9]|$)/.test(text)) return 'SD';
  return '';
}

export function normalizeFrameRate(value: number): number | null {
  if (!Number.isFinite(value) || value <= 0 || value > 240) return null;
  for (const common of [24, 25, 30, 48, 50, 60, 100, 120]) {
    if (Math.abs(value - common) <= 1.2) return common;
  }
  return Math.round(value * 100) / 100;
}

export function formatMediaCodec(codec: string): string {
  const raw = codec.trim();
  if (!raw) return '';
  const lower = raw.toLowerCase();
  if (lower.startsWith('avc') || lower === 'h264' || lower === 'h.264') return 'H.264';
  if (lower.startsWith('hvc') || lower.startsWith('hev') || lower === 'hevc' || lower === 'h265') return 'H.265/HEVC';
  if (lower.startsWith('av01') || lower === 'av1') return 'AV1';
  if (lower.startsWith('vp9')) return 'VP9';
  if (lower.startsWith('vp8')) return 'VP8';
  if (lower.startsWith('mp4a') || lower === 'aac') return 'AAC';
  if (lower === 'ac-3' || lower === 'ac3') return 'AC-3';
  if (lower === 'ec-3' || lower === 'eac3') return 'E-AC-3';
  if (lower === 'opus') return 'Opus';
  if (lower === 'vorbis') return 'Vorbis';
  if (lower === 'flac') return 'FLAC';
  if (lower === 'mp3') return 'MP3';
  if (lower === 'dts') return 'DTS';
  if (lower === 'truehd') return 'Dolby TrueHD';
  if (lower === 'mpeg2video') return 'MPEG-2';
  if (lower === 'mpeg4') return 'MPEG-4';
  return raw.length > 22 ? raw.slice(0, 22) : raw.toUpperCase();
}
