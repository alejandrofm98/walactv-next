import { Component, DestroyRef, ElementRef, HostListener, Input, computed, effect, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink, UrlTree } from '@angular/router';
import { Subscription } from 'rxjs';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ApiService } from '../../core/api.service';
import { apiErrorMessage } from '../../core/api-error';
import { ContentRoutes } from '../../core/content-routes';
import { buildLiveEventContext } from '../../core/live-event-context';
import { inferMediaQuality } from '../../core/media-info';
import type { CatalogItem, SportsEvent, SportsEventChannel, SportsEventsResponse } from '../../models';
import type { LibraryComponent } from './library.component';

const EVENTS_UPCOMING_WINDOW_MINUTES = 60;
const EVENTS_RECENT_WINDOW_MINUTES = 180;
const EVENTS_DIAL_STOPS = ['SD', 'HD', 'FHD', '4K'] as const;

@Component({
  selector: 'wtv-library-events',
  standalone: true,
  imports: [FormsModule, RouterLink],
  templateUrl: './library-events.component.html',
  styleUrl: './library-events.component.css',
})
export class LibraryEventsComponent {
  @Input({ required: true }) host!: LibraryComponent;

  private readonly api = inject(ApiService);
  private readonly contentRoutes = inject(ContentRoutes);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly elementRef = inject(ElementRef) as ElementRef<HTMLElement>;

  readonly dialStops = EVENTS_DIAL_STOPS;
  readonly loading = signal(false);
  readonly refreshing = signal(false);
  readonly error = signal('');
  readonly data = signal<SportsEventsResponse | null>(null);
  readonly channelUrls = signal<Record<string, UrlTree>>({});
  readonly selectedDate = signal('');
  readonly selectedSport = signal('');
  readonly search = signal('');
  readonly searchDraft = signal('');
  readonly onlyAvailable = signal(false);
  readonly selectedVariants = signal<Record<string, string>>({});
  readonly selectedEventId = signal('');
  readonly selectedChannelId = signal('');
  readonly tunerOpen = signal(false);
  readonly now = signal(Date.now());

  private request?: Subscription;
  private generation = 0;
  private loadedSourceId = '';
  private scrollTimer?: ReturnType<typeof setTimeout>;
  private readonly clockTimer = setInterval(() => this.now.set(Date.now()), 30_000);

  readonly days = computed(() => this.data()?.days || []);
  readonly selectedDay = computed(() => {
    const days = this.days();
    return days.find(day => day.date === this.selectedDate()) || days[0] || null;
  });
  readonly sportFilters = computed(() => {
    const day = this.selectedDay();
    if (!day) return [];
    const counts = new Map<string, number>();
    for (const event of day.events) counts.set(event.sport, (counts.get(event.sport) || 0) + 1);
    return [...counts.entries()]
      .map(([name, count]) => ({ name, count }))
      .sort((left, right) => left.name.localeCompare(right.name, 'es', { sensitivity: 'base' }));
  });
  readonly visibleEvents = computed(() => {
    const day = this.selectedDay();
    if (!day) return [];
    const query = this.normalizeSearch(this.search()).trim();
    const sport = this.selectedSport();
    const onlyAvailable = this.onlyAvailable();
    return day.events.filter(event => {
      if (sport && event.sport !== sport) return false;
      if (onlyAvailable && !this.eventAvailable(event)) return false;
      if (!query) return true;
      const haystack = this.normalizeSearch([
        event.teams, event.competition || '', event.competitionStage || '', event.sport,
        ...event.channels.flatMap(channel => [
          channel.name, channel.source,
          ...this.channelVariants(channel).map(variant => `${variant.title} ${variant.categoryName || ''}`),
        ]),
      ].join(' '));
      return haystack.includes(query);
    }).sort((left, right) => left.time.localeCompare(right.time) || left.id.localeCompare(right.id));
  });
  readonly selectedEvent = computed(() => {
    const visible = this.visibleEvents();
    return visible.find(event => event.id === this.selectedEventId()) || visible[0] || null;
  });
  readonly selectedChannel = computed(() => {
    const event = this.selectedEvent();
    if (!event) return null;
    const available = event.channels.filter(channel => this.channelVariants(channel).length > 0);
    return available.find(channel => channel.name === this.selectedChannelId()) || available[0] || null;
  });
  readonly selectedVariant = computed(() => {
    const event = this.selectedEvent();
    const channel = this.selectedChannel();
    if (!event || !channel) return null;
    const variants = this.channelVariants(channel);
    const chosen = this.selectedVariants()[this.channelVariantKey(event, channel)];
    return variants.find(variant => variant.id === chosen) || variants[0] || null;
  });
  readonly selectedDayAvailable = computed(() => (this.selectedDay()?.events || []).filter(event => this.eventAvailable(event)).length);
  readonly hasActiveFilters = computed(() => !!this.search().trim() || !!this.selectedSport() || this.onlyAvailable());

  constructor() {
    this.destroyRef.onDestroy(() => {
      clearInterval(this.clockTimer);
      if (this.scrollTimer) clearTimeout(this.scrollTimer);
      this.request?.unsubscribe();
    });
    effect(() => {
      const source = this.host.source();
      const checked = this.host.runtimeVersionChecked();
      const supported = this.host.runtimeSupports('sports-events');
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
    if (this.scrollTimer) { clearTimeout(this.scrollTimer); this.scrollTimer = undefined; }
    this.loading.set(false);
    this.refreshing.set(false);
    this.data.set(null);
    this.channelUrls.set({});
    this.error.set('');
    this.selectedDate.set('');
    this.selectedSport.set('');
    this.search.set('');
    this.searchDraft.set('');
    this.onlyAvailable.set(false);
    this.selectedVariants.set({});
    this.selectedEventId.set('');
    this.selectedChannelId.set('');
    this.tunerOpen.set(false);
  }

  refresh(): void {
    const source = this.host.source();
    if (!source || this.loading() || this.refreshing()) return;
    this.refreshing.set(true);
    this.load(source.id);
  }

  private load(sourceId: string): void {
    this.request?.unsubscribe();
    const generation = ++this.generation;
    this.loading.set(true);
    this.error.set('');
    this.request = this.api.sportsEvents(sourceId).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: response => {
        if (generation !== this.generation || this.host.source()?.id !== sourceId) return;
        void this.applyResponse(sourceId, generation, response);
      },
      error: err => {
        if (generation !== this.generation || this.host.source()?.id !== sourceId) return;
        this.loading.set(false);
        this.refreshing.set(false);
        this.error.set(apiErrorMessage(err, 'No se pudieron cargar los eventos.'));
      },
    });
  }

  private async applyResponse(sourceId: string, generation: number, response: SportsEventsResponse): Promise<void> {
    const source = this.host.source();
    const providers = new Map<string, CatalogItem>();
    const addProvider = (item: CatalogItem | undefined) => {
      if (item && !providers.has(item.id)) providers.set(item.id, item);
    };
    for (const day of response.days || []) {
      for (const event of day.events || []) {
        for (const channel of event.channels || []) {
          addProvider(channel.provider);
          for (const variant of channel.variants || []) addProvider(variant);
        }
      }
    }
    const urls: Record<string, UrlTree> = {};
    if (source && providers.size) {
      try {
        const entries = await Promise.all([...providers.values()].map(async provider => [provider.id, this.router.parseUrl(await this.contentRoutes.item(source, provider))] as const));
        for (const [id, url] of entries) urls[id] = url;
      } catch {
        // The screen remains readable even if an opaque route token cannot be derived.
      }
    }
    if (generation !== this.generation || this.host.source()?.id !== sourceId) return;
    this.channelUrls.set(urls);
    this.chooseDefaultDay(response);
    this.data.set(response);
    this.loading.set(false);
    this.refreshing.set(false);
    this.tunerOpen.set(false);
    this.syncSelectedEventForDay(true);
  }

  private chooseDefaultDay(response: SportsEventsResponse): void {
    const days = response.days || [];
    if (!days.length) {
      this.selectedDate.set('');
      this.selectedSport.set('');
      return;
    }
    const current = this.selectedDate();
    if (current && days.some(day => day.date === current)) return;
    const today = this.localDateString(new Date(this.now()));
    const exact = days.find(day => day.date === today);
    this.selectedDate.set(exact?.date || days[0].date);
    this.selectedSport.set('');
  }

  private syncSelectedEventForDay(scrollToRelevant: boolean): void {
    const visible = this.visibleEvents();
    if (!visible.length) {
      this.selectedEventId.set('');
      this.selectedChannelId.set('');
      return;
    }
    const current = visible.find(event => event.id === this.selectedEventId());
    const relevant = this.relevantEventInDay(this.selectedDay(), visible);
    const target = current || relevant || visible[0];
    this.selectedEventId.set(target.id);
    if (!current) this.selectedChannelId.set('');
    if (scrollToRelevant && relevant && relevant.id === target.id) this.scheduleScrollToEvent(relevant.id);
  }

  private relevantEventInDay(day: { date: string } | null, events: SportsEvent[]): SportsEvent | null {
    if (!day) return null;
    const now = new Date(this.now());
    if (day.date !== this.localDateString(now)) return null;
    const minutesNow = now.getHours() * 60 + now.getMinutes();
    let best: SportsEvent | null = null;
    let bestDistance = Number.POSITIVE_INFINITY;
    for (const event of events) {
      const match = /^([0-9]{1,2}):([0-9]{2})$/.exec(event.time);
      if (!match) continue;
      const start = Number(match[1]) * 60 + Number(match[2]);
      const delta = start - minutesNow;
      if (delta < -EVENTS_RECENT_WINDOW_MINUTES || delta > EVENTS_UPCOMING_WINDOW_MINUTES) continue;
      const distance = Math.abs(delta);
      if (distance < bestDistance || distance === bestDistance && (!best || event.time < best.time || event.time === best.time && event.id < best.id)) {
        best = event;
        bestDistance = distance;
      }
    }
    return best;
  }

  private scheduleScrollToEvent(eventId: string): void {
    if (this.scrollTimer) clearTimeout(this.scrollTimer);
    const reduceMotion = typeof window !== 'undefined' && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
    this.scrollTimer = setTimeout(() => {
      this.scrollTimer = undefined;
      const target = this.elementRef.nativeElement.querySelector<HTMLElement>(`[data-event-id="${eventId}"]`);
      if (!target) return;
      target.scrollIntoView({ behavior: reduceMotion ? 'auto' : 'smooth', block: 'start' });
    }, 80);
  }

  selectDay(date: string): void {
    if (this.selectedDate() === date) return;
    this.selectedDate.set(date);
    this.selectedSport.set('');
    this.selectedChannelId.set('');
    this.selectedEventId.set('');
    this.tunerOpen.set(false);
    this.syncSelectedEventForDay(true);
  }

  selectSport(sport: string): void {
    this.selectedSport.set(sport);
    this.tunerOpen.set(false);
  }

  onSearch(value: string): void {
    const text = value.slice(0, 150);
    this.searchDraft.set(text);
    this.search.set(text);
  }

  toggleOnlyAvailable(): void {
    this.onlyAvailable.update(value => !value);
  }

  clearFilters(): void {
    this.search.set('');
    this.searchDraft.set('');
    this.selectedSport.set('');
    this.onlyAvailable.set(false);
  }

  isSelectedEvent(eventId: string): boolean {
    return this.selectedEvent()?.id === eventId;
  }

  selectEvent(eventId: string): void {
    this.selectedEventId.set(eventId);
    this.selectedChannelId.set('');
    if (this.isMobileViewport()) this.tunerOpen.set(true);
  }

  selectChannel(channelName: string): void {
    this.selectedChannelId.set(channelName);
  }

  selectVariant(variantId: string): void {
    const event = this.selectedEvent();
    const channel = this.selectedChannel();
    if (!event || !channel) return;
    this.selectedVariants.update(values => ({
      ...values,
      [this.channelVariantKey(event, channel)]: variantId,
    }));
  }

  closeTuner(): void {
    this.tunerOpen.set(false);
  }

  private isMobileViewport(): boolean {
    return typeof window !== 'undefined' && window.matchMedia?.('(max-width: 920px)').matches;
  }

  @HostListener('document:keydown.escape')
  onEscape(): void {
    if (this.tunerOpen()) this.tunerOpen.set(false);
  }

  eventReminderOn(event: SportsEvent): boolean { return this.host.hasReminder('event', event.id); }
  eventsReminderLabel(event: SportsEvent): string { return this.eventReminderOn(event) ? 'Recordatorio activado' : 'Recordármelo'; }
  toggleEventReminder(mouseEvent: MouseEvent, sportsEvent: SportsEvent): void {
    mouseEvent.preventDefault();
    mouseEvent.stopPropagation();
    const detail = [sportsEvent.time, sportsEvent.sport, sportsEvent.competition].filter(Boolean).join(' · ');
    void this.host.toggleReminder('event', sportsEvent.id, sportsEvent.teams, detail);
  }
  downloadEventCalendar(mouseEvent: MouseEvent, sportsEvent: SportsEvent): void {
    mouseEvent.preventDefault();
    mouseEvent.stopPropagation();
    const dateMatch = /^(\d{4})-(\d{2})-(\d{2})$/.exec(sportsEvent.date);
    const timeMatch = /^([01]?\d|2[0-3]):([0-5]\d)$/.exec(sportsEvent.time);
    if (!dateMatch || !timeMatch) return;
    const start = new Date(Number(dateMatch[1]), Number(dateMatch[2]) - 1, Number(dateMatch[3]), Number(timeMatch[1]), Number(timeMatch[2]));
    if (Number.isNaN(start.getTime())) return;
    const end = new Date(start.getFullYear(), start.getMonth(), start.getDate(), start.getHours(), start.getMinutes() + 120);
    const pad = (value: number) => String(value).padStart(2, '0');
    const localStamp = (value: Date) => `${value.getFullYear()}${pad(value.getMonth() + 1)}${pad(value.getDate())}T${pad(value.getHours())}${pad(value.getMinutes())}00`;
    const now = new Date();
    const utcStamp = (value: Date) => `${value.getUTCFullYear()}${pad(value.getUTCMonth() + 1)}${pad(value.getUTCDate())}T${pad(value.getUTCHours())}${pad(value.getUTCMinutes())}${pad(value.getUTCSeconds())}Z`;
    const clean = (value: string) => value.replace(/\r?\n/g, ' ').replace(/([\\;,])/g, '\\$1').trim();
    const ics = ['BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//WalacTV//Eventos//ES', 'BEGIN:VEVENT',
      `UID:${clean(sportsEvent.id)}@walactv.local`, `DTSTAMP:${utcStamp(now)}`,
      `DTSTART:${localStamp(start)}`, `DTEND:${localStamp(end)}`,
      `SUMMARY:${clean(sportsEvent.teams)}`, `DESCRIPTION:${clean([sportsEvent.competition, sportsEvent.competitionStage, sportsEvent.sport].filter(Boolean).join(' · '))}`,
      'END:VEVENT', 'END:VCALENDAR'].join('\r\n');
    if (typeof document === 'undefined') return;
    const blob = new Blob([ics], { type: 'text/calendar;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url; link.download = `evento-${sportsEvent.id}.ics`; link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  eventAvailable(event: SportsEvent): boolean {
    return (event.channels || []).some(channel => this.channelVariants(channel).length > 0);
  }

  availableChannels(event: SportsEvent): SportsEventChannel[] {
    return (event.channels || []).filter(channel => this.channelVariants(channel).length > 0);
  }

  unavailableChannelCount(event: SportsEvent): number {
    return (event.channels || []).length - this.availableChannels(event).length;
  }

  channelVariants(channel: SportsEventChannel): CatalogItem[] {
    if (channel.variants?.length) return channel.variants;
    return channel.provider ? [channel.provider] : [];
  }

  channelVariantKey(event: SportsEvent, channel: SportsEventChannel): string {
    return `${event.id}:${channel.name}`;
  }

  channelMark(channel: SportsEventChannel): string {
    const words = channel.name.replace(/[^A-Za-z0-9+]+/g, ' ').trim().split(/\s+/).filter(Boolean);
    if (!words.length) return 'TV';
    if (words.length === 1) return words[0].slice(0, 3).toUpperCase();
    return words.slice(0, 2).map(word => word[0]).join('').toUpperCase();
  }

  sportMark(sport: string): string {
    const value = this.normalizeSearch(sport);
    if (value.includes('baloncesto') || value.includes('nba')) return 'BAL';
    if (value.includes('ciclismo')) return 'CIC';
    if (value.includes('futbol americano') || value.includes('nfl')) return 'NFL';
    if (value.includes('marcial') || value.includes('ufc')) return 'UFC';
    if (value.includes('tenis')) return 'TEN';
    if (value.includes('golf')) return 'GOL';
    return 'FUT';
  }

  qualityLabel(item: CatalogItem | null | undefined): string {
    return item ? inferMediaQuality(item.title) : '';
  }

  qualityScaleRank(item: CatalogItem | null | undefined): number {
    const quality = this.qualityLabel(item);
    if (quality === '8K' || quality === '4K') return 4;
    if (quality === 'FHD') return 3;
    if (quality === 'HD') return 2;
    if (quality === 'SD') return 1;
    return 0;
  }

  variantLabel(variant: CatalogItem, variants: CatalogItem[]): string {
    const duplicates = variants.filter(candidate => candidate.title === variant.title);
    if (duplicates.length <= 1) return variant.title;
    const occurrence = duplicates.findIndex(candidate => candidate.id === variant.id) + 1;
    return `${variant.title} · Opción ${occurrence}`;
  }

  variantSourceInfo(variant: CatalogItem): string {
    const parts: string[] = [];
    if (variant.categoryName) parts.push(variant.categoryName);
    if (variant.language && variant.language !== 'und') parts.push(this.host.languageName(variant.language));
    return parts.join(' · ') || 'Señal del proveedor';
  }

  channelUrl(provider: CatalogItem): UrlTree | null {
    return this.channelUrls()[provider.id] || null;
  }

  openChannel(event: MouseEvent, provider: CatalogItem): void {
    this.host.rememberLiveRecent(provider);
    this.host.rememberCatalogContext(event, 'live:' + provider.id);
  }

  eventNavigationState(event: SportsEvent, channel: SportsEventChannel, variant: CatalogItem): Record<string, unknown> {
    const state = this.host.contentNavigationState('live:' + variant.id);
    const source = this.host.source();
    const userId = this.host.auth.user()?.id || '';
    const liveEvent = source && userId ? buildLiveEventContext(event, channel.name, variant, userId, source.id) : null;
    return liveEvent ? { ...state, liveEvent } : state;
  }

  dayRelativeLabel(date: string): string {
    const offset = this.dayOffset(date);
    if (offset === 0) return 'Hoy';
    if (offset === 1) return 'Mañana';
    if (offset === -1) return 'Ayer';
    return new Intl.DateTimeFormat('es-ES', { weekday: 'short' }).format(this.parseLocalDate(date)).replace('.', '');
  }

  dayDateLabel(date: string): string {
    return new Intl.DateTimeFormat('es-ES', { day: 'numeric', month: 'short' }).format(this.parseLocalDate(date)).replace('.', '');
  }

  dayFullLabel(date: string): string {
    return new Intl.DateTimeFormat('es-ES', { weekday: 'long', day: 'numeric', month: 'long' }).format(this.parseLocalDate(date));
  }

  updatedLabel(): string {
    const timestamp = this.data()?.fetchedAt;
    if (!timestamp) return '';
    const date = new Date(timestamp);
    if (!Number.isFinite(date.getTime())) return '';
    return new Intl.DateTimeFormat('es-ES', { hour: '2-digit', minute: '2-digit' }).format(date);
  }

  dayOffset(date: string): number {
    const target = this.parseLocalDate(date);
    const today = new Date();
    today.setHours(0, 0, 0, 0);
    return Math.round((target.getTime() - today.getTime()) / 86_400_000);
  }

  private parseLocalDate(date: string): Date {
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
    if (!match) return new Date(date);
    return new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
  }

  private localDateString(date: Date): string {
    const year = date.getFullYear();
    const month = String(date.getMonth() + 1).padStart(2, '0');
    const day = String(date.getDate()).padStart(2, '0');
    return `${year}-${month}-${day}`;
  }

  private normalizeSearch(value: string): string {
    return value.normalize('NFD').replace(/\p{M}/gu, '').toLocaleLowerCase('es').trim();
  }
}
