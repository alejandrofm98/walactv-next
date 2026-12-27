import { Component, DestroyRef, computed, effect, inject, input, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Subscription } from 'rxjs';
import { ApiService } from '../../core/api.service';
import { apiErrorMessage } from '../../core/api-error';
import { ContentRoutes } from '../../core/content-routes';
import { buildLiveEventContext } from '../../core/live-event-context';
import { inferMediaQuality } from '../../core/media-info';
import type { CatalogItem, SportsEvent, SportsEventChannel, SportsEventsResponse } from '../../models';
import type { LibraryComponent } from './library.component';

// SportsEvent only has a scheduled start date/time, never an end time. "En directo"
// is therefore claimed only inside a conservative bounded window after the start,
// and the row only surfaces events starting soon or recently started.
const SPORTS_LIVE_WINDOW_MINUTES = 120;
const SPORTS_UPCOMING_WINDOW_MINUTES = 60;
const SPORTS_MAX_HOME_EVENTS = 8;
const CLOCK_INTERVAL_MS = 30_000;

export interface HomeSportsRow {
  event: SportsEvent;
  phase: 'live' | 'upcoming';
  statusLabel: string;
  competition: string;
  playable: boolean;
  variant: CatalogItem | null;
  channelName: string;
  channelMark: string;
  channelNames: string;
  quality: string;
  availableChannelCount: number;
  ariaLabel: string;
}

function parseLocalStart(event: SportsEvent): number | null {
  const date = /^(\d{4})-(\d{2})-(\d{2})$/.exec(event.date);
  const time = /^(\d{1,2}):(\d{2})$/.exec(event.time);
  if (!date || !time) return null;
  const hours = Number(time[1]), minutes = Number(time[2]);
  if (hours > 23 || minutes > 59) return null;
  const start = new Date(Number(date[1]), Number(date[2]) - 1, Number(date[3]), hours, minutes).getTime();
  return Number.isFinite(start) ? start : null;
}

@Component({
  selector: 'wtv-home-sports',
  standalone: true,
  imports: [RouterLink],
  templateUrl: './home-sports.component.html',
  styleUrl: './home-sports.component.css',
})
export class HomeSportsComponent {
  readonly host = input.required<LibraryComponent>();

  private readonly api = inject(ApiService);
  private readonly contentRoutes = inject(ContentRoutes);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);

  readonly loading = signal(true);
  readonly error = signal('');
  readonly actionError = signal('');
  readonly openingEventId = signal('');
  readonly data = signal<SportsEventsResponse | null>(null);
  readonly now = signal(Date.now());

  private request?: Subscription;
  private generation = 0;
  private loadedSourceId = '';
  private readonly clockTimer = setInterval(() => this.now.set(Date.now()), CLOCK_INTERVAL_MS);

  readonly rows = computed<HomeSportsRow[]>(() => {
    const payload = this.data();
    if (!payload) return [];
    const now = this.now();
    const relevant: { event: SportsEvent; startMs: number; deltaMinutes: number }[] = [];
    for (const day of payload.days || []) {
      for (const event of day.events || []) {
        const startMs = parseLocalStart(event);
        if (startMs === null) continue;
        const deltaMinutes = (now - startMs) / 60_000;
        if (deltaMinutes > SPORTS_LIVE_WINDOW_MINUTES || deltaMinutes < -SPORTS_UPCOMING_WINDOW_MINUTES) continue;
        relevant.push({ event, startMs, deltaMinutes });
      }
    }
    relevant.sort((left, right) => {
      const leftLive = left.deltaMinutes >= 0 ? 0 : 1;
      const rightLive = right.deltaMinutes >= 0 ? 0 : 1;
      return leftLive - rightLive || left.startMs - right.startMs || left.event.id.localeCompare(right.event.id);
    });

    return relevant.slice(0, SPORTS_MAX_HOME_EVENTS).map(({ event, deltaMinutes }) => {
      const phase: 'live' | 'upcoming' = deltaMinutes >= 0 ? 'live' : 'upcoming';
      const minutesToStart = Math.min(SPORTS_UPCOMING_WINDOW_MINUTES, Math.max(1, Math.ceil(-deltaMinutes)));
      const statusLabel = phase === 'live' ? 'En directo' : `En ${minutesToStart} min`;
      const available = (event.channels || [])
        .map(channel => ({ channel, variants: this.channelVariants(channel) }))
        .filter(entry => entry.variants.length > 0);
      const primary = available[0] || null;
      const variant = primary?.variants[0] || null;
      const channel = primary?.channel || null;
      const competition = event.competition || event.sport || 'Evento';
      const quality = variant ? inferMediaQuality(variant.title) : '';
      const channelName = channel?.name || '';
      const channelNames = available.map(entry => entry.channel.name).join(', ');
      const moreChannels = available.length > 1 ? ` · ${available.length} canales disponibles` : '';
      const competitionText = competition ? ` · ${competition}` : '';
      const ariaLabel = variant
        ? `Ver ${event.teams} en ${channelName || 'directo'}${competitionText} · ${statusLabel}${quality ? ' · ' + quality : ''}${moreChannels}`
        : `${event.teams}${competitionText} · ${statusLabel}. Sin canal disponible`;

      return {
        event,
        phase,
        statusLabel,
        competition,
        playable: !!variant,
        variant,
        channelName,
        channelMark: channel ? this.channelMark(channel) : '',
        channelNames,
        quality,
        availableChannelCount: available.length,
        ariaLabel,
      };
    });
  });

  constructor() {
    this.destroyRef.onDestroy(() => {
      clearInterval(this.clockTimer);
      this.request?.unsubscribe();
    });
    effect(() => {
      const source = this.host().source();
      const checked = this.host().runtimeVersionChecked();
      const supported = this.host().runtimeSupports('sports-events');
      if (!source || !checked || !supported) {
        this.cancelAndReset();
        return;
      }
      if (this.loadedSourceId === source.id) return;
      if (this.loadedSourceId) this.cancelAndReset();
      this.loadedSourceId = source.id;
      this.load(source.id);
    });
  }

  private cancelAndReset(): void {
    this.generation++;
    this.request?.unsubscribe();
    this.request = undefined;
    this.loadedSourceId = '';
    this.loading.set(false);
    this.error.set('');
    this.actionError.set('');
    this.openingEventId.set('');
    this.data.set(null);
  }

  retry(): void {
    const source = this.host().source();
    if (!source || this.loading()) return;
    this.loadedSourceId = source.id;
    this.load(source.id);
  }

  private load(sourceId: string): void {
    this.request?.unsubscribe();
    const generation = ++this.generation;
    this.loading.set(true);
    this.error.set('');
    this.actionError.set('');
    this.data.set(null);
    this.request = this.api.sportsEvents(sourceId).subscribe({
      next: response => {
        if (generation !== this.generation || this.host().source()?.id !== sourceId) return;
        this.now.set(Date.now());
        this.data.set(response);
        this.loading.set(false);
      },
      error: err => {
        if (generation !== this.generation || this.host().source()?.id !== sourceId) return;
        this.data.set(null);
        this.loading.set(false);
        this.error.set(apiErrorMessage(err, 'No se pudieron cargar los eventos.'));
      },
    });
  }

  async openEvent(row: HomeSportsRow): Promise<void> {
    const source = this.host().source();
    const variant = row.variant;
    if (!source || !variant || !row.playable || this.openingEventId()) return;
    this.actionError.set('');
    this.openingEventId.set(row.event.id);
    const sourceId = source.id;
    const state = this.host().contentNavigationState('live:' + variant.id);
    const userId = this.host().auth.user()?.id || '';
    const liveEvent = userId && row.channelName ? buildLiveEventContext(row.event, row.channelName, variant, userId, sourceId) : null;
    try {
      const target = await this.contentRoutes.item(source, variant);
      if (this.host().source()?.id !== sourceId) return;
      this.host().rememberLiveRecent(variant);
      await this.router.navigateByUrl(target, { state: liveEvent ? { ...state, liveEvent } : state });
    } catch {
      if (this.host().source()?.id === sourceId) this.actionError.set('No se pudo abrir el evento. Inténtalo de nuevo.');
    } finally {
      if (this.openingEventId() === row.event.id) this.openingEventId.set('');
    }
  }

  channelVariants(channel: SportsEventChannel): CatalogItem[] {
    if (channel.variants?.length) return channel.variants;
    return channel.provider ? [channel.provider] : [];
  }

  channelMark(channel: SportsEventChannel): string {
    const words = channel.name.replace(/[^A-Za-z0-9+]+/g, ' ').trim().split(/\s+/).filter(Boolean);
    if (!words.length) return 'TV';
    if (words.length === 1) return words[0].slice(0, 3).toUpperCase();
    return words.slice(0, 2).map(word => word[0]).join('').toUpperCase();
  }
}
