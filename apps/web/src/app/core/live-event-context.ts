import type { CatalogItem, SportsEvent, SportsEventChannel } from '../models';

const MAX_CHANNELS = 32;
const MAX_VARIANTS = 16;
const VARIANT_ID_PATTERN = /^[0-9]{1,32}$/;
const EVENT_DATE_PATTERN = /^(\d{4})-(\d{2})-(\d{2})$/;
const EVENT_TIME_PATTERN = /^([01]\d|2[0-3]):[0-5]\d$/;

export interface LiveEventChannelContext {
  name: string;
  variants: CatalogItem[];
}

export interface LiveEventContext {
  userId: string;
  sourceId: string;
  eventId: string;
  teams: string;
  sport: string;
  competition: string;
  competitionStage: string;
  date: string;
  time: string;
  channelName: string;
  variantId: string;
  channels: LiveEventChannelContext[];
}

function cleanText(value: unknown, max: number): string {
  if (typeof value !== 'string') return '';
  return value.replace(/[\u0000-\u001f\u007f]+/g, ' ').replace(/\s+/g, ' ').trim().slice(0, max);
}

function sanitizeVariant(raw: unknown): CatalogItem | null {
  if (!raw || typeof raw !== 'object') return null;
  const value = raw as Partial<CatalogItem>;
  const id = typeof value.id === 'string' ? value.id.trim() : '';
  if (!VARIANT_ID_PATTERN.test(id)) return null;
  const title = cleanText(value.title, 300);
  if (!title) return null;
  const item: CatalogItem = {
    id,
    title,
    kind: 'live',
    categoryId: cleanText(value.categoryId, 128),
    language: cleanText(value.language, 32),
  };
  const categoryName = cleanText(value.categoryName, 160);
  if (categoryName) item.categoryName = categoryName;
  const contentKey = cleanText(value.contentKey, 300);
  if (contentKey) item.contentKey = contentKey;
  return item;
}

function sourceChannelVariants(channel: SportsEventChannel): CatalogItem[] {
  if (channel.variants?.length) return channel.variants;
  return channel.provider ? [channel.provider] : [];
}

function sanitizeChannels(rawChannels: unknown): LiveEventChannelContext[] {
  if (!Array.isArray(rawChannels)) return [];
  const channels: LiveEventChannelContext[] = [];
  const seenChannels = new Set<string>();
  for (const rawChannel of rawChannels.slice(0, MAX_CHANNELS)) {
    if (!rawChannel || typeof rawChannel !== 'object') continue;
    const input = rawChannel as { name?: unknown; variants?: unknown };
    const name = cleanText(input.name, 120);
    if (!name || seenChannels.has(name)) continue;
    const variants: CatalogItem[] = [];
    const seenVariants = new Set<string>();
    if (Array.isArray(input.variants)) {
      for (const rawVariant of input.variants.slice(0, MAX_VARIANTS)) {
        const variant = sanitizeVariant(rawVariant);
        if (!variant || seenVariants.has(variant.id)) continue;
        seenVariants.add(variant.id);
        variants.push(variant);
        if (variants.length >= MAX_VARIANTS) break;
      }
    }
    if (!variants.length) continue;
    seenChannels.add(name);
    channels.push({ name, variants });
  }
  return channels;
}

function validEventDate(value: unknown): string {
  if (typeof value !== 'string') return '';
  const match = EVENT_DATE_PATTERN.exec(value);
  if (!match) return '';
  const year = Number(match[1]), month = Number(match[2]), day = Number(match[3]);
  const date = new Date(year, month - 1, day);
  if (date.getFullYear() !== year || date.getMonth() !== month - 1 || date.getDate() !== day) return '';
  return value;
}

function validEventTime(value: unknown): string {
  return typeof value === 'string' && EVENT_TIME_PATTERN.test(value) ? value : '';
}

function contextFromParts(
  sourceId: string,
  userId: string,
  event: { id: string; teams: string; sport: string; competition: string; competitionStage: string; date: string; time: string },
  channels: LiveEventChannelContext[],
  preferredChannel: string,
  variantId: string,
): LiveEventContext | null {
  if (!sourceId || !userId || !event.id || !event.teams || !channels.length) return null;
  const selectedChannel = channels.find(channel => channel.name === preferredChannel && channel.variants.some(variant => variant.id === variantId))
    || channels.find(channel => channel.variants.some(variant => variant.id === variantId));
  if (!selectedChannel) return null;
  return {
    userId,
    sourceId,
    eventId: event.id,
    teams: event.teams,
    sport: event.sport,
    competition: event.competition,
    competitionStage: event.competitionStage,
    date: event.date,
    time: event.time,
    channelName: selectedChannel.name,
    variantId,
    channels,
  };
}

export function buildLiveEventContext(
  event: SportsEvent,
  channelName: string,
  variant: CatalogItem,
  userId: string,
  sourceId: string,
): LiveEventContext | null {
  const selectedVariant = sanitizeVariant(variant);
  if (!selectedVariant || !event || !Array.isArray(event.channels)) return null;
  const channels: LiveEventChannelContext[] = [];
  for (const channel of event.channels.slice(0, MAX_CHANNELS)) {
    const name = cleanText(channel?.name, 120);
    if (!name) continue;
    const variants: CatalogItem[] = [];
    const seen = new Set<string>();
    for (const candidate of sourceChannelVariants(channel).slice(0, MAX_VARIANTS * 2)) {
      const sanitized = sanitizeVariant(candidate);
      if (!sanitized || seen.has(sanitized.id)) continue;
      seen.add(sanitized.id);
      variants.push(sanitized);
      if (variants.length >= MAX_VARIANTS) break;
    }
    if (!variants.length) continue;
    const existing = channels.find(entry => entry.name === name);
    if (existing) {
      for (const candidate of variants) {
        if (!existing.variants.some(item => item.id === candidate.id) && existing.variants.length < MAX_VARIANTS) existing.variants.push(candidate);
      }
    } else {
      channels.push({ name, variants });
    }
  }
  const date = validEventDate(event.date);
  const time = validEventTime(event.time);
  if (!date || !time) return null;
  return contextFromParts(
    cleanText(sourceId, 160),
    cleanText(userId, 160),
    {
      id: cleanText(event.id, 160),
      teams: cleanText(event.teams, 240),
      sport: cleanText(event.sport, 80),
      competition: cleanText(event.competition, 180),
      competitionStage: cleanText(event.competitionStage, 160),
      date,
      time,
    },
    channels,
    cleanText(channelName, 120),
    selectedVariant.id,
  );
}

export function readLiveEventContext(
  raw: unknown,
  userId: string,
  sourceId: string,
  currentItemId: string,
): LiveEventContext | null {
  if (!raw || typeof raw !== 'object') return null;
  const value = raw as Record<string, unknown>;
  if (value['userId'] !== userId || value['sourceId'] !== sourceId) return null;
  if (typeof currentItemId !== 'string' || !VARIANT_ID_PATTERN.test(currentItemId)) return null;
  const channels = sanitizeChannels(value['channels']);
  if (!channels.some(channel => channel.variants.some(variant => variant.id === currentItemId))) return null;
  const date = validEventDate(value['date']);
  const time = validEventTime(value['time']);
  if (!date || !time) return null;
  return contextFromParts(
    sourceId,
    userId,
    {
      id: cleanText(value['eventId'], 160),
      teams: cleanText(value['teams'], 240),
      sport: cleanText(value['sport'], 80),
      competition: cleanText(value['competition'], 180),
      competitionStage: cleanText(value['competitionStage'], 160),
      date,
      time,
    },
    channels,
    cleanText(value['channelName'], 120),
    currentItemId,
  );
}

export function selectLiveEventVariant(
  context: LiveEventContext,
  channelName: string,
  variantId: string,
): LiveEventContext | null {
  const channel = context.channels.find(entry => entry.name === channelName);
  if (!channel || !channel.variants.some(variant => variant.id === variantId)) return null;
  return { ...context, channelName, variantId };
}

export function liveEventOtherChannelCount(context: LiveEventContext): number {
  return context.channels.filter(channel => channel.name !== context.channelName).length;
}

export function liveEventOtherSignalCount(context: LiveEventContext): number {
  return context.channels.reduce((total, channel) => total + channel.variants.length, 0) - 1;
}

export function liveEventWhenLabel(date: string, time: string, now = new Date()): string {
  const match = EVENT_DATE_PATTERN.exec(date);
  if (!match) return time;
  const day = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
  if (Number.isNaN(day.getTime())) return time;
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const offset = Math.round((day.getTime() - today.getTime()) / 86_400_000);
  let label: string;
  if (offset === 0) label = 'Hoy';
  else if (offset === 1) label = 'Mañana';
  else if (offset === -1) label = 'Ayer';
  else label = new Intl.DateTimeFormat('es-ES', { day: 'numeric', month: 'short' }).format(day).replace('.', '');
  return `${label} · ${time}`;
}
