import { Component, HostListener, Injector, Input, OnInit, afterNextRender, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import type { Episode, ListKind, MetadataSimilar, UserList } from '../../models';
import type { LibraryComponent } from './library.component';

type DetailTabId = 'catalog' | 'episodes' | 'also' | 'details';

@Component({
  selector: 'wtv-library-detail',
  standalone: true,
  imports: [FormsModule, RouterLink],
  templateUrl: './library-detail.component.html',
  styleUrl: './library-detail.component.css',
})
export class LibraryDetailComponent implements OnInit {
  @Input({ required: true }) host!: LibraryComponent;
  private readonly injector = inject(Injector);

  readonly activeTab = signal<DetailTabId>('catalog');
  readonly synopsisExpanded = signal(false);
  readonly versionsOpen = signal(false);
  readonly versionQuery = signal('');
  readonly moreOpen = signal(false);
  readonly addToListOpen = signal(false);
  readonly newListMode = signal(false);
  readonly newListName = signal('');
  readonly listCreating = signal(false);
  readonly episodeMenuEpisode = signal<Episode | null>(null);
  readonly railCanPrev = signal(false);
  readonly railCanNext = signal(true);

  private versionsTrigger: HTMLElement | null = null;
  private moreTrigger: HTMLElement | null = null;
  private episodeTrigger: HTMLElement | null = null;
  private backdropFailed = signal(false);

  readonly currentItem = computed(() => this.host.detailFor());
  readonly isSeries = computed(() => this.currentItem()?.kind === 'series');
  readonly similar = computed<MetadataSimilar[]>(() => (this.host.metadata()?.metadata?.similar || []).slice(0, 12));
  readonly overviewExpandable = computed(() => {
    const overview = this.host.metadata()?.metadata?.overview || '';
    return overview.length > 220;
  });
  readonly heroBackdrop = computed(() => {
    if (this.backdropFailed()) return '';
    const url = this.host.metadata()?.metadata?.backdropUrl || '';
    return url || '';
  });
  readonly heroPoster = computed(() => {
    const item = this.currentItem();
    return this.host.metadata()?.metadata?.posterUrl || item?.imageUrl || item?.fallbackImageUrl || '';
  });
  readonly versionTriggerLabel = computed(() => {
    const item = this.currentItem();
    return item ? this.host.versionOptionLabel(item) : '';
  });
  readonly versionCount = computed(() => this.host.detailVersions().length);
  readonly versionCountLabel = computed(() => `${this.versionCount()} ${this.versionCount() === 1 ? 'versión' : 'versiones'}`);
  readonly filteredVersions = computed(() => {
    const query = this.normalize(this.versionQuery());
    const versions = this.host.orderedVersionOptions();
    if (!query) return versions;
    return versions.filter(version => this.normalize(this.host.versionOptionLabel(version)).includes(query));
  });
  readonly relatedCatalogItems = computed(() => {
    const item = this.currentItem();
    if (!item) return [];
    return this.host.items().filter(other => other.kind === item.kind && other.id !== item.id).slice(0, 12);
  });
  readonly tabs = computed<Array<{ id: DetailTabId; label: string }>>(() => {
    if (this.isSeries()) {
      return [{ id: 'episodes', label: 'Episodios' }, { id: 'also', label: 'También en series' }, { id: 'details', label: 'Detalles' }];
    }
    return [{ id: 'catalog', label: 'En el catálogo' }, { id: 'details', label: 'Detalles' }];
  });
  readonly showRailTools = computed(() => this.activeTab() !== 'details');

  ngOnInit(): void {
    this.activeTab.set(this.host.detailFor()?.kind === 'series' ? 'episodes' : 'catalog');
    this.backdropFailed.set(false);
    this.focusAfterRender(() => this.syncRailState());
  }

  private normalize(value: string): string {
    return (value || '').toLocaleLowerCase('es').normalize('NFD').replace(/[\u0300-\u036f]/g, '').trim();
  }

  private focusAfterRender(focus: () => void): void {
    afterNextRender(focus, { injector: this.injector });
  }

  setTab(tab: DetailTabId): void {
    this.activeTab.set(tab);
    this.focusAfterRender(() => this.syncRailState());
  }

  toggleSynopsis(): void { this.synopsisExpanded.update(value => !value); }

  onBackdropError(event: Event): void {
    const image = event.currentTarget as HTMLImageElement;
    image.hidden = true;
    this.backdropFailed.set(true);
  }

  showPoster(item: { imageUrl?: string; fallbackImageUrl?: string }): boolean {
    return !this.heroBackdrop() && !!this.heroPoster();
  }

  detailPoster(item: { imageUrl?: string; fallbackImageUrl?: string }): string {
    return this.host.largePosterUrl(this.heroPoster() || item.imageUrl || item.fallbackImageUrl);
  }

  episodeMetaLabel(episode: Episode): string {
    const parts = [this.host.metadataEpisodeRuntimeText(episode), this.host.metadataEpisodeAirDate(episode)].filter(Boolean);
    return parts.join(' · ');
  }

  changeSeason(value: string | number): void {
    const season = Number(value);
    if (!Number.isFinite(season)) return;
    this.host.selectSeason(season);
    this.focusAfterRender(() => this.syncRailState());
  }

  syncRailState(): void {
    const rail = typeof document === 'undefined' ? null : document.querySelector<HTMLElement>('.detail-rail-scroll');
    if (!rail) { this.railCanPrev.set(false); this.railCanNext.set(false); return; }
    this.railCanPrev.set(rail.scrollLeft > 2);
    this.railCanNext.set(rail.scrollLeft + rail.clientWidth < rail.scrollWidth - 2);
  }

  onRailScroll(): void { this.syncRailState(); }

  scrollRail(direction: -1 | 1): void {
    const rail = typeof document === 'undefined' ? null : document.querySelector<HTMLElement>('.detail-rail-scroll');
    if (!rail) return;
    const amount = Math.max(220, rail.clientWidth * 0.82) * direction;
    const reduceMotion = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    rail.scrollBy({ left: amount, behavior: reduceMotion ? 'auto' : 'smooth' });
  }

  detailContentKey(): string { return this.host.detailFor()?.contentKey || ''; }
  detailTitle(): string { return this.host.metadata()?.metadata?.title || this.host.detailFor()?.title || 'este título'; }
  detailListKind(): ListKind { return this.host.detailFor()?.kind === 'series' ? 'series' : 'movie'; }
  canUseLists(): boolean { return this.host.runtimeSupports('named-lists') && !!this.detailContentKey(); }
  feedback() { return this.host.feedbackFor(this.detailContentKey()); }
  canUseFeedback(): boolean { return this.host.runtimeSupports('content-feedback') && !!this.detailContentKey(); }
  toggleLiked(): void {
    const key = this.detailContentKey();
    if (!key) return;
    const current = this.host.feedbackFor(key);
    void this.host.setContentFeedback(key, { liked: !current.liked });
  }
  toggleDisliked(): void {
    const key = this.detailContentKey();
    if (!key) return;
    const current = this.host.feedbackFor(key);
    void this.host.setContentFeedback(key, { disliked: !current.disliked });
  }
  trailerUrl(): string {
    const key = (this.host.metadata()?.metadata?.trailerKey || '').trim();
    return /^[A-Za-z0-9_-]{6,64}$/.test(key) ? `https://www.youtube.com/watch?v=${encodeURIComponent(key)}` : '';
  }
  similarItems(): MetadataSimilar[] { return this.similar(); }
  openSimilar(item: MetadataSimilar): void {
    this.closeAllSheets(false);
    this.host.openSimilarSuggestion(item.title, item.kind === 'series' ? 'series' : 'movie');
  }
  seriesId(): string { return this.host.detailFor()?.kind === 'series' ? this.host.detailFor()?.id || '' : ''; }
  seriesReminderOn(): boolean { return !!this.seriesId() && this.host.hasReminder('series', this.seriesId()); }
  seriesNextDetail(): string {
    const next = this.host.metadata()?.metadata?.nextEpisode;
    if (!next) return '';
    return `T${String(next.season).padStart(2, '0')} E${String(next.episode).padStart(2, '0')}${next.name ? ' · ' + next.name : ''}${next.airDate ? ' · ' + next.airDate : ''}`;
  }
  toggleSeriesReminder(): void {
    const id = this.seriesId();
    if (!id) return;
    void this.host.toggleReminder('series', id, this.detailTitle(), this.seriesNextDetail());
  }
  downloadSeriesCalendar(): void {
    const next = this.host.metadata()?.metadata?.nextEpisode;
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(next?.airDate || '');
    if (!next || !match || typeof document === 'undefined') return;
    const start = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
    if (Number.isNaN(start.getTime())) return;
    const end = new Date(start.getFullYear(), start.getMonth(), start.getDate() + 1);
    const pad = (value: number) => String(value).padStart(2, '0');
    const dateStamp = (value: Date) => `${value.getFullYear()}${pad(value.getMonth() + 1)}${pad(value.getDate())}`;
    const now = new Date();
    const utcStamp = `${now.getUTCFullYear()}${pad(now.getUTCMonth() + 1)}${pad(now.getUTCDate())}T${pad(now.getUTCHours())}${pad(now.getUTCMinutes())}${pad(now.getUTCSeconds())}Z`;
    const clean = (value: string) => value.replace(/\r?\n/g, ' ').replace(/([\\;,])/g, '\\$1').trim();
    const episodeLabel = `T${String(next.season).padStart(2, '0')} E${String(next.episode).padStart(2, '0')}${next.name ? ' · ' + next.name : ''}`;
    const ics = ['BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//WalacTV//Series//ES', 'BEGIN:VEVENT',
      `UID:${clean(this.seriesId())}-${next.season}-${next.episode}@walactv.local`, `DTSTAMP:${utcStamp}`,
      `DTSTART;VALUE=DATE:${dateStamp(start)}`, `DTEND;VALUE=DATE:${dateStamp(end)}`,
      `SUMMARY:${clean(`${this.detailTitle()} · ${episodeLabel}`)}`,
      'END:VEVENT', 'END:VCALENDAR'].join('\r\n');
    const blob = new Blob([ics], { type: 'text/calendar;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url; link.download = `serie-${this.seriesId()}-t${next.season}-e${next.episode}.ics`; link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  detailInList(list: UserList): boolean {
    return this.host.listContains(list, this.detailContentKey());
  }

  openVersions(event: Event): void {
    this.moreOpen.set(false);
    this.versionsTrigger = event.currentTarget as HTMLElement;
    this.versionQuery.set('');
    this.versionsOpen.set(true);
    this.focusAfterRender(() => document.getElementById('detail-version-search')?.focus());
  }
  closeVersions(restoreFocus = true): void {
    if (!this.versionsOpen()) return;
    this.versionsOpen.set(false);
    this.versionQuery.set('');
    const trigger = this.versionsTrigger;
    this.versionsTrigger = null;
    if (restoreFocus) this.focusAfterRender(() => { if (trigger?.isConnected) trigger.focus(); });
  }
  setVersionQuery(event: Event): void {
    this.versionQuery.set((event.target as HTMLInputElement).value);
  }
  clearVersionQuery(): void {
    this.versionQuery.set('');
    this.focusAfterRender(() => document.getElementById('detail-version-search')?.focus());
  }
  versionIsCurrent(id: string): boolean { return this.host.detailFor()?.id === id; }
  selectVersion(id: string): void {
    const current = this.versionIsCurrent(id);
    this.versionsOpen.set(false);
    this.versionQuery.set('');
    if (current) { this.closeVersions(); return; }
    this.host.selectItemVersion(id);
  }

  openMore(event: Event): void {
    this.versionsOpen.set(false);
    this.moreTrigger = event.currentTarget as HTMLElement;
    this.moreOpen.set(true);
    this.focusAfterRender(() => document.querySelector<HTMLElement>('.detail-more-sheet .detail-sheet-close')?.focus());
  }
  closeMore(restoreFocus = true): void {
    if (!this.moreOpen()) return;
    this.moreOpen.set(false);
    const trigger = this.moreTrigger;
    this.moreTrigger = null;
    if (restoreFocus) this.focusAfterRender(() => { if (trigger?.isConnected) trigger.focus(); });
  }

  openEpisodeMenu(event: Event, episode: Episode): void {
    this.episodeTrigger = event.currentTarget as HTMLElement;
    this.episodeMenuEpisode.set(episode);
    if (episode.contentKey) this.host.loadLibraryItemState(episode.contentKey);
    this.focusAfterRender(() => document.querySelector<HTMLElement>('.detail-episode-sheet .detail-sheet-close')?.focus());
  }
  closeEpisodeMenu(restoreFocus = true): void {
    if (!this.episodeMenuEpisode()) return;
    this.episodeMenuEpisode.set(null);
    const trigger = this.episodeTrigger;
    this.episodeTrigger = null;
    if (restoreFocus) this.focusAfterRender(() => { if (trigger?.isConnected) trigger.focus(); });
  }

  private closeAllSheets(restoreFocus = true): void {
    this.closeMore(restoreFocus);
    this.closeVersions(restoreFocus);
    this.closeEpisodeMenu(restoreFocus);
  }

  onSheetKeydown(event: KeyboardEvent, kind: 'versions' | 'more' | 'list' | 'episode'): void {
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      if (kind === 'versions') this.closeVersions();
      else if (kind === 'more') this.closeMore();
      else if (kind === 'episode') this.closeEpisodeMenu();
      else this.closeAddToList();
      return;
    }
    if (event.key !== 'Tab') return;
    const dialog = event.currentTarget as HTMLElement;
    const controls = Array.from(dialog.querySelectorAll<HTMLElement>('button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), summary'))
      .filter(control => control.getClientRects().length > 0);
    if (!controls.length) { event.preventDefault(); dialog.focus(); return; }
    const first = controls[0], last = controls[controls.length - 1];
    if (event.shiftKey && (document.activeElement === first || !dialog.contains(document.activeElement))) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && (document.activeElement === last || !dialog.contains(document.activeElement))) { event.preventDefault(); first.focus(); }
  }

  openAddToList(): void {
    this.closeMore(false);
    this.host.loadLists();
    this.newListMode.set(false);
    this.newListName.set('');
    this.host.listActionError.set('');
    this.host.listActionNotice.set('');
    this.addToListOpen.set(true);
    this.focusAfterRender(() => document.querySelector<HTMLElement>('.detail-list-dialog .detail-list-close')?.focus());
  }
  closeAddToList(): void {
    if (this.listCreating()) return;
    this.addToListOpen.set(false);
    this.newListMode.set(false);
    this.newListName.set('');
  }
  toggleNewListMode(): void {
    this.newListMode.update(value => !value);
    this.newListName.set('');
    this.host.listActionError.set('');
  }
  setNewListName(event: Event): void { this.newListName.set((event.target as HTMLInputElement).value); }

  async toggleDetailList(list: UserList): Promise<void> {
    if (this.host.listBusy() || !this.detailContentKey()) return;
    await this.host.toggleContentInList(list.id, this.detailContentKey(), this.detailTitle(), this.detailListKind());
  }

  async createAndAddToList(): Promise<void> {
    const title = this.newListName().trim();
    if (!title) { this.host.listActionError.set('Ponle un nombre a la lista.'); return; }
    if (title.length > 80) { this.host.listActionError.set('El nombre no puede superar 80 caracteres.'); return; }
    if (this.listCreating()) return;
    this.listCreating.set(true);
    this.host.listActionError.set('');
    try {
      const list = await this.host.createUserList(title, '');
      if (!list) return;
      await this.host.toggleContentInList(list.id, this.detailContentKey(), this.detailTitle(), this.detailListKind());
      if (!this.host.listActionError()) {
        this.newListName.set('');
        this.newListMode.set(false);
      }
    } finally {
      this.listCreating.set(false);
    }
  }

  @HostListener('document:keydown.escape')
  onEscape(): void {
    if (this.addToListOpen()) this.closeAddToList();
    else if (this.versionsOpen()) this.closeVersions();
    else if (this.moreOpen()) this.closeMore();
    else if (this.episodeMenuEpisode()) this.closeEpisodeMenu();
  }
}
