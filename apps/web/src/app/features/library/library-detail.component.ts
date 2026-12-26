import { Component, HostListener, Input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import type { ListKind, MetadataSimilar, UserList } from '../../models';
import type { LibraryComponent } from './library.component';

@Component({
  selector: 'wtv-library-detail',
  standalone: true,
  imports: [FormsModule, RouterLink],
  templateUrl: './library-detail.component.html',
  styleUrl: './library-detail.component.css',
})
export class LibraryDetailComponent {
  @Input({ required: true }) host!: LibraryComponent;

  readonly addToListOpen = signal(false);
  readonly newListMode = signal(false);
  readonly newListName = signal('');
  readonly listCreating = signal(false);

  scrollToVersions(): void {
    if (typeof document === 'undefined') return;
    const target = document.getElementById('detail-versions');
    if (!target) return;
    const reduceMotion = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    target.scrollIntoView({ behavior: reduceMotion ? 'auto' : 'smooth', block: 'start' });
  }

  detailContentKey(): string {
    return this.host.detailFor()?.contentKey || '';
  }
  detailTitle(): string {
    return this.host.metadata()?.metadata?.title || this.host.detailFor()?.title || 'este título';
  }
  detailListKind(): ListKind {
    return this.host.detailFor()?.kind === 'series' ? 'series' : 'movie';
  }
  canUseLists(): boolean {
    return this.host.runtimeSupports('named-lists') && !!this.detailContentKey();
  }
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
  similarItems(): MetadataSimilar[] {
    return (this.host.metadata()?.metadata?.similar || []).slice(0, 6);
  }
  openSimilar(item: MetadataSimilar): void {
    this.closeAddToList();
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

  openAddToList(): void {
    this.host.loadLists();
    this.newListMode.set(false);
    this.newListName.set('');
    this.host.listActionError.set('');
    this.host.listActionNotice.set('');
    this.addToListOpen.set(true);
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
  }
}
