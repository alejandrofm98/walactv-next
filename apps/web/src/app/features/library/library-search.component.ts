import { Component, DestroyRef, ElementRef, Input, OnInit, afterNextRender, computed, inject, signal, viewChild } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Subscription, catchError, forkJoin, of } from 'rxjs';
import { PendingTask } from '../../core/pending-task';
import { ApiService } from '../../core/api.service';
import { LocalStorageService } from '../../core/local-storage.service';
import type { CatalogItem, LibrarySection } from '../../models';
import type { LibraryComponent } from './library.component';

interface SearchResults { live: CatalogItem[]; movie: CatalogItem[]; series: CatalogItem[]; }
type SearchSection = 'live' | 'movie' | 'series';
interface ResultGroup { section: SearchSection; label: string; glyph: string; items: CatalogItem[]; }

const EMPTY_RESULTS: SearchResults = { live: [], movie: [], series: [] };
const RESULT_LIMIT = 6;

@Component({
  selector: 'wtv-library-search',
  standalone: true,
  imports: [FormsModule],
  templateUrl: './library-search.component.html',
  styleUrl: './library-search.component.css',
})
export class LibrarySearchComponent implements OnInit {
  @Input({ required: true }) host!: LibraryComponent;

  private readonly api = inject(ApiService);
  private readonly storage = inject(LocalStorageService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly dialog = viewChild<ElementRef<HTMLElement>>('dialog');
  private readonly searchInput = viewChild<ElementRef<HTMLInputElement>>('searchInput');

  readonly history = signal<string[]>([]);
  readonly query = signal('');
  readonly results = signal<SearchResults>(EMPTY_RESULTS);
  readonly loading = signal(false);
  readonly searched = signal(false);
  readonly error = signal('');
  readonly activeIndex = signal(-1);
  readonly trimmed = computed(() => this.query().trim());
  readonly flat = computed<CatalogItem[]>(() => {
    const results = this.results();
    return [...results.live, ...results.movie, ...results.series];
  });
  readonly totalResults = computed(() => this.flat().length);
  readonly groups = computed<ResultGroup[]>(() => {
    const results = this.results();
    return [
      { section: 'live' as const, label: 'Canales en directo', glyph: 'live', items: results.live },
      { section: 'movie' as const, label: 'Películas', glyph: 'movie', items: results.movie },
      { section: 'series' as const, label: 'Series', glyph: 'series', items: results.series },
    ].filter(group => group.items.length > 0);
  });
  readonly quickLinks: { id: LibrarySection; label: string; glyph: string }[] = [
    { id: 'home', label: 'Inicio', glyph: 'home' },
    { id: 'live', label: 'En directo', glyph: 'live' },
    { id: 'movie', label: 'Películas', glyph: 'movie' },
    { id: 'series', label: 'Series', glyph: 'series' },
    { id: 'favorites', label: 'Mi lista', glyph: 'heart' },
  ];

  private readonly debounce = new PendingTask();
  private request?: Subscription;
  private requestGeneration = 0;
  private readonly previousOverflow: string;

  constructor() {
    this.previousOverflow = typeof document !== 'undefined' ? document.body.style.overflow : '';
    if (typeof document !== 'undefined') document.body.style.overflow = 'hidden';
    this.destroyRef.onDestroy(() => {
      if (typeof document !== 'undefined') document.body.style.overflow = this.previousOverflow;
      this.debounce.cancel();
    });
    afterNextRender(() => this.searchInput()?.nativeElement.focus());
  }

  ngOnInit(): void { this.restoreHistory(); }

  private historyKey(): string | null {
    const userId = this.host.auth.user()?.id;
    return userId ? this.storage.key('search-history', userId) : null;
  }

  private restoreHistory(): void {
    const values = this.storage.readJson(this.historyKey(), (raw): string[] | null => {
      if (!Array.isArray(raw)) return null;
      return raw.filter((value): value is string => typeof value === 'string').map(value => value.trim().slice(0, 150)).filter(value => value.length >= 2).slice(0, 6);
    });
    this.history.set(values || []);
  }

  private remember(term: string): void {
    const value = term.trim().slice(0, 150);
    if (value.length < 2) return;
    const next = [value, ...this.history().filter(item => item.toLocaleLowerCase() !== value.toLocaleLowerCase())].slice(0, 6);
    this.history.set(next);
    this.storage.writeJson(this.historyKey(), next);
  }

  useRecent(term: string): void {
    this.query.set(term);
    this.onQuery(term);
    this.searchInput()?.nativeElement.focus();
  }

  clearHistory(): void {
    this.history.set([]);
    this.storage.remove(this.historyKey());
  }

  onQuery(value: string): void {
    this.query.set(value.slice(0, 150));
    this.activeIndex.set(-1);
    this.results.set(EMPTY_RESULTS);
    this.searched.set(false);
    this.error.set('');
    this.debounce.cancel();
    this.request?.unsubscribe();
    const term = this.trimmed();
    if (term.length < 2) {
      this.requestGeneration++;
      this.loading.set(false);
      return;
    }
    this.loading.set(true);
    this.debounce.schedule(240, () => this.runSearch());
  }

  private runSearch(): void {
    const source = this.host.source();
    const term = this.trimmed();
    const generation = ++this.requestGeneration;
    if (!source || term.length < 2) { this.loading.set(false); this.searched.set(false); return; }
    this.loading.set(true);
    this.error.set('');
    const search = (kind: SearchSection, unified: boolean) => this.api.items(source.id, kind, '', '', 1, term, unified).pipe(
      catchError(() => of(null)),
    );
    this.request?.unsubscribe();
    this.request = forkJoin({ live: search('live', false), movie: search('movie', true), series: search('series', true) })
      .pipe(takeUntilDestroyed(this.destroyRef)).subscribe(({ live, movie, series }) => {
        if (generation !== this.requestGeneration) return;
        this.loading.set(false);
        this.searched.set(true);
        if (this.host.source()?.id !== source.id) return;
        if (!live && !movie && !series) {
          this.error.set('No se pudo completar la búsqueda. Comprueba la conexión.');
          this.results.set(EMPTY_RESULTS);
          return;
        }
        this.results.set({
          live: (live?.items || []).slice(0, RESULT_LIMIT),
          movie: (movie?.items || []).slice(0, RESULT_LIMIT),
          series: (series?.items || []).slice(0, RESULT_LIMIT),
        });
      });
  }

  close(): void { this.host.closeGlobalSearch(); }

  choose(item: CatalogItem): void {
    this.remember(this.trimmed());
    void this.host.openSearchResult(item);
  }

  viewAll(section: SearchSection): void {
    const term = this.trimmed();
    if (term.length < 2) return;
    this.remember(term);
    this.host.openCatalogSearch(section, term);
  }

  go(section: LibrarySection): void {
    this.host.closeGlobalSearch(false);
    this.host.selectSection(section);
  }

  submit(): void {
    const term = this.trimmed();
    if (term.length < 2) return;
    this.debounce.cancel();
    const item = this.flat()[this.activeIndex()];
    if (item) { this.choose(item); return; }
    this.remember(term);
    this.runSearch();
  }

  onInputKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') { event.preventDefault(); this.close(); return; }
    if (event.key === 'ArrowDown') { event.preventDefault(); this.moveActive(1); return; }
    if (event.key === 'ArrowUp') { event.preventDefault(); this.moveActive(-1); return; }
    if (event.key === 'Enter') { event.preventDefault(); this.submit(); }
  }

  private moveActive(delta: number): void {
    const total = this.flat().length;
    if (!total) return;
    const next = (this.activeIndex() + delta + total) % total;
    this.activeIndex.set(next);
    queueMicrotask(() => document.getElementById('global-search-result-' + next)?.scrollIntoView({ block: 'nearest' }));
  }

  private itemIndex(item: CatalogItem): number {
    return this.flat().findIndex(candidate => candidate.kind === item.kind && candidate.id === item.id);
  }

  isActive(item: CatalogItem): boolean { return this.itemIndex(item) === this.activeIndex(); }

  activate(item: CatalogItem): void {
    const index = this.itemIndex(item);
    if (index >= 0) this.activeIndex.set(index);
  }

  resultId(item: CatalogItem): string { return 'global-search-result-' + this.itemIndex(item); }

  displayTitle(item: CatalogItem): string { return this.host.displayTitle(item.title, item.kind); }

  resultMeta(item: CatalogItem): string {
    const category = item.categoryName || (item.categoryId ? this.host.categoryName(item.categoryId) : '');
    if (item.kind === 'live') {
      const language = item.language ? this.host.languageName(item.language) : '';
      return [category, language].filter(part => part && part !== 'Sin categoría').join(' · ') || 'Canal en directo';
    }
    return [category && category !== 'Sin categoría' ? category : '', item.kind === 'movie' ? 'Película' : 'Serie'].filter(Boolean).join(' · ');
  }

  onBackdropClick(): void { this.close(); }

  onDialogKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') { event.stopPropagation(); this.close(); return; }
    if (event.key !== 'Tab') return;
    const root = this.dialog()?.nativeElement;
    if (!root) return;
    const focusable = Array.from(root.querySelectorAll<HTMLElement>('input:not(:disabled), button:not(:disabled), [href], select:not(:disabled)'))
      .filter(element => element.offsetParent !== null || element === document.activeElement);
    if (!focusable.length) return;
    const first = focusable[0], last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  }
}
