import { Component, HostListener, Input, computed, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { Favorite, ListKind, Progress, SeriesFollow, UserList, UserListItem } from '../../models';
import { WATCHED_PROGRESS_PERCENT } from '../../core/progress';
import type { LibraryComponent } from './library.component';

type LibraryTab = 'favorites' | 'history' | 'lists';
type FavFilter = 'all' | 'movie' | 'series' | 'channel' | 'unwatched' | 'inprogress' | 'watched';
type FavSort = 'added' | 'az' | 'za';
type HistFilter = 'all' | 'movie' | 'series' | 'inprogress' | 'watched';

interface FavoriteEntry {
  favorite: Favorite;
  status: 'unwatched' | 'inprogress' | 'watched';
  percent: number;
}
interface HistoryEntry {
  progress: Progress;
  status: 'inprogress' | 'watched';
  percent: number;
}
interface ListCandidate {
  contentKey: string;
  title: string;
  kind: ListKind;
  image?: string;
  meta: string;
}

@Component({
  selector: 'wtv-library-favorites',
  standalone: true,
  imports: [FormsModule],
  templateUrl: './library-favorites.component.html',
  styleUrl: './library-favorites.component.css',
})
export class LibraryFavoritesComponent {
  @Input({ required: true }) host!: LibraryComponent;

  readonly activeTab = signal<LibraryTab>('favorites');
  readonly favFilter = signal<FavFilter>('all');
  readonly favSort = signal<FavSort>('added');
  readonly favQuery = signal('');
  readonly histFilter = signal<HistFilter>('all');
  readonly histQuery = signal('');
  readonly activeListId = signal('');
  readonly newListOpen = signal(false);
  readonly editingListId = signal('');
  readonly listTitleDraft = signal('');
  readonly listNoteDraft = signal('');
  readonly formError = signal('');
  readonly addTitlesListId = signal('');
  readonly deleteConfirmId = signal('');

  readonly favFilters: Array<{ id: FavFilter; label: string }> = [
    { id: 'all', label: 'Todo' }, { id: 'movie', label: 'Películas' }, { id: 'series', label: 'Series' },
    { id: 'channel', label: 'Canales' }, { id: 'unwatched', label: 'Sin empezar' }, { id: 'inprogress', label: 'En curso' },
    { id: 'watched', label: 'Vistos' },
  ];
  readonly histFilters: Array<{ id: HistFilter; label: string }> = [
    { id: 'all', label: 'Todo' }, { id: 'movie', label: 'Películas' }, { id: 'series', label: 'Series' },
    { id: 'inprogress', label: 'En curso' }, { id: 'watched', label: 'Vistos' },
  ];

  readonly favoriteEntries = computed<FavoriteEntry[]>(() => this.host.favorites().map(favorite => {
    const percent = this.favoritePercent(favorite);
    const status: FavoriteEntry['status'] = this.favoriteWatched(favorite) ? 'watched' : percent > 0 ? 'inprogress' : 'unwatched';
    return { favorite, status, percent };
  }));

  readonly filteredFavorites = computed<FavoriteEntry[]>(() => {
    const filter = this.favFilter();
    const query = this.normalize(this.favQuery());
    let entries = this.favoriteEntries().filter(entry => {
      const kind = entry.favorite.kind;
      if (filter === 'movie' && kind !== 'movie') return false;
      if (filter === 'series' && kind !== 'episode') return false;
      if (filter === 'channel' && kind !== 'live') return false;
      if (filter === 'unwatched' && entry.status !== 'unwatched') return false;
      if (filter === 'inprogress' && entry.status !== 'inprogress') return false;
      if (filter === 'watched' && entry.status !== 'watched') return false;
      return !query || this.normalize(entry.favorite.title).includes(query);
    });
    if (this.favSort() === 'az') entries = entries.slice().sort((a, b) => a.favorite.title.localeCompare(b.favorite.title, 'es'));
    if (this.favSort() === 'za') entries = entries.slice().sort((a, b) => b.favorite.title.localeCompare(a.favorite.title, 'es'));
    return entries;
  });

  readonly filteredFollows = computed<SeriesFollow[]>(() => {
    const filter = this.favFilter();
    if (filter !== 'all' && filter !== 'series') return [];
    const query = this.normalize(this.favQuery());
    return this.host.seriesFollows().filter(follow => !query || this.normalize(follow.title).includes(query))
      .slice().sort((a, b) => this.favSort() === 'az' ? a.title.localeCompare(b.title, 'es') : this.favSort() === 'za' ? b.title.localeCompare(a.title, 'es') : 0);
  });

  readonly historyEntries = computed<HistoryEntry[]>(() => {
    const filter = this.histFilter();
    const query = this.normalize(this.histQuery());
    return this.host.progress()
      .filter(entry => !entry.hidden && !entry.nextUp)
      .filter(entry => {
        const watched = this.historyWatched(entry);
        if (filter === 'movie' && entry.kind !== 'movie') return false;
        if (filter === 'series' && entry.kind !== 'episode') return false;
        if (filter === 'inprogress' && watched) return false;
        if (filter === 'watched' && !watched) return false;
        return !query || this.normalize(`${entry.catalogTitle || ''} ${entry.title || ''}`).includes(query);
      })
      .map((entry): HistoryEntry => ({ progress: entry, status: this.historyWatched(entry) ? 'watched' : 'inprogress', percent: Math.round(this.host.progressPercent(entry)) }))
      .sort((a, b) => String(b.progress.updatedAt || '').localeCompare(String(a.progress.updatedAt || '')));
  });
  readonly historyVisibleCount = computed(() => this.host.progress().filter(entry => !entry.hidden && !entry.nextUp).length);

  readonly activeList = computed<UserList | null>(() => this.host.lists().find(list => list.id === this.activeListId()) || null);
  readonly addTitlesList = computed<UserList | null>(() => this.host.lists().find(list => list.id === this.addTitlesListId()) || null);
  readonly listCandidates = computed<ListCandidate[]>(() => {
    const list = this.addTitlesList();
    if (!list) return [];
    const existing = new Set(list.items.map(item => item.contentKey));
    const candidates: ListCandidate[] = [];
    for (const favorite of this.host.favorites()) {
      if (!favorite.contentKey || existing.has(favorite.contentKey) || !favorite.title) continue;
      candidates.push({ contentKey: favorite.contentKey, title: favorite.title, kind: favorite.kind, image: this.host.favoriteImage(favorite), meta: `${this.host.kindName(favorite.kind)}` });
    }
    for (const follow of this.host.seriesFollows()) {
      if (!follow.contentKey || existing.has(follow.contentKey)) continue;
      candidates.push({ contentKey: follow.contentKey, title: follow.title, kind: 'series', image: follow.posterUrl || follow.backdropUrl || follow.imageUrl, meta: 'Serie' });
    }
    return candidates.slice(0, 60);
  });

  private normalize(value: string): string {
    return (value || '').toLocaleLowerCase('es').normalize('NFD').replace(/[\u0300-\u036f]/g, '').trim();
  }

  private progressFor(contentKey?: string): Progress | undefined {
    if (!contentKey) return undefined;
    return this.host.progress().find(entry => entry.contentKey === contentKey);
  }
  private favoriteWatched(favorite: Favorite): boolean {
    const entry = this.progressFor(favorite.contentKey);
    return !!entry && (entry.watched === true || this.host.progressPercent(entry) >= WATCHED_PROGRESS_PERCENT);
  }
  private favoritePercent(favorite: Favorite): number {
    const entry = this.progressFor(favorite.contentKey);
    return entry ? Math.round(this.host.progressPercent(entry)) : 0;
  }
  favoriteProgressPercent(entry: FavoriteEntry): number { return entry.percent; }
  favoriteStatusText(entry: FavoriteEntry): string {
    if (entry.status === 'watched') return 'Visto';
    if (entry.status === 'inprogress') return `En curso · ${entry.percent}%`;
    return '';
  }

  setTab(tab: LibraryTab): void {
    this.activeTab.set(tab);
    this.activeListId.set('');
    this.addTitlesListId.set('');
    this.host.listActionError.set('');
    if (tab === 'lists') this.host.loadLists();
  }

  setFavFilter(filter: FavFilter): void { this.favFilter.set(filter); }
  setFavSort(event: Event): void { this.favSort.set(((event.target as HTMLSelectElement).value as FavSort) || 'added'); }
  setFavQuery(event: Event): void { this.favQuery.set((event.target as HTMLInputElement).value); }
  setHistFilter(filter: HistFilter): void { this.histFilter.set(filter); }
  setHistQuery(event: Event): void { this.histQuery.set((event.target as HTMLInputElement).value); }
  clearFavFilters(): void { this.favFilter.set('all'); this.favQuery.set(''); }

  historyWatched(entry: Progress): boolean { return entry.watched === true || this.host.progressPercent(entry) >= WATCHED_PROGRESS_PERCENT; }
  historyTypeLabel(entry: Progress): string { return entry.kind === 'episode' ? 'Serie' : entry.kind === 'movie' ? 'Película' : 'Directo'; }
  historyTitle(entry: Progress): string { return entry.catalogTitle || entry.title || 'Contenido'; }
  historyDate(entry: Progress): string {
    const value = entry.updatedAt ? new Date(entry.updatedAt) : null;
    if (!value || Number.isNaN(value.getTime())) return '';
    return new Intl.DateTimeFormat('es-ES', { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit' }).format(value);
  }
  historyCanOpenDetails(entry: Progress): boolean { return entry.resolutionStatus === 'exact' && !!entry.destination; }
  async continueHistory(entry: Progress): Promise<void> {
    if (this.historyWatched(entry)) await this.host.openProgressDetails(entry);
    else await this.host.resume(entry);
  }
  async openHistoryDetails(entry: Progress): Promise<void> { await this.host.openProgressDetails(entry); }
  hideHistory(event: MouseEvent, entry: Progress): void {
    const trigger = event.currentTarget as HTMLElement | null;
    this.host.requestLibraryAction(event, entry.contentKey, this.historyTitle(entry), 'hidden', trigger);
  }
  historyBusy(entry: Progress): boolean { return this.host.libraryActionBusy(entry.contentKey); }
  historyError(entry: Progress): string { return this.host.libraryActionError(entry.contentKey) || ''; }

  openList(list: UserList): void {
    this.activeListId.set(list.id);
    this.host.listActionError.set('');
    this.host.listActionNotice.set('');
    if (typeof window !== 'undefined') window.scrollTo({ top: 0, behavior: 'smooth' });
  }
  closeList(): void { this.activeListId.set(''); this.deleteConfirmId.set(''); }
  listCoverItems(list: UserList): UserListItem[] {
    return list.items.filter(item => !!(item.posterUrl || item.backdropUrl || item.imageUrl)).slice(0, 3);
  }
  firstCover(list: UserList): UserListItem | undefined { return this.listCoverItems(list)[0]; }
  secondCover(list: UserList): UserListItem | undefined { return this.listCoverItems(list)[1]; }
  thirdCover(list: UserList): UserListItem | undefined { return this.listCoverItems(list)[2]; }
  itemImage(item: UserListItem): string { return item.posterUrl || item.backdropUrl || item.imageUrl || ''; }
  itemKind(item: Pick<UserListItem, 'kind'>): string { return this.host.kindName(item.kind); }

  openCreateList(): void {
    this.editingListId.set('');
    this.listTitleDraft.set('');
    this.listNoteDraft.set('');
    this.formError.set('');
    this.host.listActionError.set('');
    this.newListOpen.set(true);
  }
  openEditList(list: UserList): void {
    this.editingListId.set(list.id);
    this.listTitleDraft.set(list.title);
    this.listNoteDraft.set(list.note || '');
    this.formError.set('');
    this.host.listActionError.set('');
    this.newListOpen.set(true);
  }
  closeListDialog(): void { this.newListOpen.set(false); this.editingListId.set(''); this.formError.set(''); }
  setListTitle(value: string): void { this.listTitleDraft.set(value); }
  setListNote(value: string): void { this.listNoteDraft.set(value); }
  async submitList(): Promise<void> {
    const title = this.listTitleDraft().trim();
    const note = this.listNoteDraft().trim();
    if (!title) { this.formError.set('Ponle un nombre a la lista.'); return; }
    if (title.length > 80) { this.formError.set('El nombre no puede superar 80 caracteres.'); return; }
    if (note.length > 160) { this.formError.set('La nota no puede superar 160 caracteres.'); return; }
    this.formError.set('');
    const editId = this.editingListId();
    const result = editId
      ? (await this.host.updateUserList(editId, title, note) ? editId : '')
      : (await this.host.createUserList(title, note))?.id || '';
    if (!result) { this.formError.set(this.host.listActionError() || 'No se pudo guardar la lista.'); return; }
    this.newListOpen.set(false);
    this.editingListId.set('');
  }
  @HostListener('document:keydown.escape')
  onEscape(): void {
    if (this.addTitlesListId()) this.closeAddTitles();
    else if (this.newListOpen()) this.closeListDialog();
  }

  askDeleteList(list: UserList): void { this.deleteConfirmId.set(list.id); }
  cancelDeleteList(): void { this.deleteConfirmId.set(''); }
  async confirmDeleteList(list: UserList): Promise<void> {
    if (this.host.listBusy()) return;
    const ok = await this.host.deleteUserList(list.id);
    this.deleteConfirmId.set('');
    if (ok && this.activeListId() === list.id) this.activeListId.set('');
  }
  openAddTitles(list: UserList): void {
    this.addTitlesListId.set(list.id);
    this.host.listActionError.set('');
    this.host.loadLists();
  }
  closeAddTitles(): void { this.addTitlesListId.set(''); }
  listHasCandidate(candidate: ListCandidate): boolean {
    return !!this.addTitlesList()?.items.some(item => item.contentKey === candidate.contentKey);
  }
  async toggleCandidate(candidate: ListCandidate): Promise<void> {
    const list = this.addTitlesList();
    if (!list || this.host.listBusy()) return;
    await this.host.toggleContentInList(list.id, candidate.contentKey, candidate.title, candidate.kind);
  }
  async removeListItem(list: UserList, item: UserListItem): Promise<void> {
    if (this.host.listBusy()) return;
    await this.host.removeListItem(list.id, item.id);
  }
}
