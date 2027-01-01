import { Component, DestroyRef, ElementRef, OnInit, computed, inject, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ApiService } from '../../core/api.service';
import type { CatalogItem, Source } from '../../models';
import { MultiviewTileComponent } from './multiview-tile.component';

@Component({
  selector: 'wtv-multiview',
  standalone: true,
  imports: [RouterLink, MultiviewTileComponent],
  templateUrl: './multiview.component.html',
  styleUrl: './multiview.component.css',
})
export class MultiviewComponent implements OnInit {
  private readonly api = inject(ApiService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly pickerSearchInput = viewChild<ElementRef<HTMLInputElement>>('pickerSearch');
  private readonly pickerDialog = viewChild<ElementRef<HTMLElement>>('pickerDialog');

  readonly source = signal<Source | null>(null);
  readonly loadingSource = signal(true);
  readonly sourceError = signal('');
  readonly slots = signal<Array<CatalogItem | null>>([null, null, null, null]);
  readonly activeSlot = signal(0);
  readonly usedCount = computed(() => this.slots().filter(Boolean).length);

  readonly pickerOpen = signal(false);
  readonly pickerTarget = signal<number | null>(null);
  readonly pickerQuery = signal('');
  readonly pickerItems = signal<CatalogItem[]>([]);
  readonly pickerLoading = signal(false);
  readonly pickerError = signal('');
  readonly pickerHasMore = signal(false);
  readonly pickerIncludeHidden = signal(false);

  private pickerPage = 1;
  private pickerRequest = 0;
  private pickerTimer?: ReturnType<typeof setTimeout>;
  private pickerTrigger: HTMLElement | null = null;
  private previousOverflow = '';
  private destroyed = false;

  constructor() {
    this.destroyRef.onDestroy(() => {
      this.destroyed = true;
      if (this.pickerTimer) clearTimeout(this.pickerTimer);
      this.unlockScroll();
    });
  }

  ngOnInit(): void { this.loadSource(); }

  loadSource(): void {
    this.loadingSource.set(true);
    this.sourceError.set('');
    this.api.sources().pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: ({ sources }) => {
        this.loadingSource.set(false);
        if (!sources.length) {
          this.source.set(null);
          this.sourceError.set('Conecta tu fuente IPTV para usar Multivista.');
          return;
        }
        this.source.set(sources[0]);
        this.loadPicker(1, '', false);
      },
      error: () => {
        this.loadingSource.set(false);
        this.source.set(null);
        this.sourceError.set('No se pudieron cargar tus fuentes.');
      },
    });
  }

  activateSlot(index: number): void {
    if (this.slots()[index]) this.activeSlot.set(index);
  }

  removeSlot(index: number): void {
    this.slots.update(slots => slots.map((slot, position) => position === index ? null : slot));
    if (this.activeSlot() === index) {
      const nextActive = this.slots().findIndex(Boolean);
      this.activeSlot.set(nextActive >= 0 ? nextActive : 0);
    }
  }

  clearAll(): void {
    this.slots.set([null, null, null, null]);
    this.activeSlot.set(0);
  }

  openPicker(index: number): void {
    this.pickerTrigger = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    this.pickerTarget.set(index);
    this.pickerQuery.set('');
    this.pickerError.set('');
    this.pickerItems.set([]);
    this.pickerHasMore.set(false);
    this.pickerOpen.set(true);
    this.lockScroll();
    this.loadPicker(1, '', false);
    setTimeout(() => this.pickerSearchInput()?.nativeElement.focus(), 0);
  }

  retryPicker(): void {
    this.loadPicker(1, this.pickerQuery().trim(), false);
  }

  togglePickerIncludeHidden(): void {
    this.pickerIncludeHidden.update(value => !value);
    this.loadPicker(1, this.pickerQuery().trim(), false);
  }

  closePicker(restoreFocus = true): void {
    if (!this.pickerOpen()) return;
    this.pickerOpen.set(false);
    this.pickerRequest++;
    if (this.pickerTimer) { clearTimeout(this.pickerTimer); this.pickerTimer = undefined; }
    this.unlockScroll();
    const trigger = this.pickerTrigger;
    this.pickerTrigger = null;
    if (restoreFocus && trigger?.isConnected) setTimeout(() => trigger.focus(), 0);
  }

  onPickerInput(event: Event): void {
    const value = (event.currentTarget as HTMLInputElement).value.slice(0, 100);
    this.pickerQuery.set(value);
    if (this.pickerTimer) clearTimeout(this.pickerTimer);
    this.pickerTimer = setTimeout(() => {
      this.pickerTimer = undefined;
      this.loadPicker(1, value.trim(), false);
    }, 280);
  }

  loadMorePicker(): void {
    if (this.pickerLoading() || !this.pickerHasMore()) return;
    this.loadPicker(this.pickerPage + 1, this.pickerQuery().trim(), true);
  }

  private loadPicker(page: number, query: string, append: boolean): void {
    const source = this.source();
    if (!source) return;
    const generation = ++this.pickerRequest;
    this.pickerLoading.set(true);
    this.pickerError.set('');
    this.api.items(source.id, 'live', '', '', page, query, false, '', false, 0, false, false, this.pickerIncludeHidden()).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: result => {
        if (generation !== this.pickerRequest || this.destroyed) return;
        this.pickerLoading.set(false);
        const items = result.items.filter(item => item.kind === 'live');
        if (append) {
          const existing = new Set(this.pickerItems().map(item => item.id));
          this.pickerItems.update(previous => [...previous, ...items.filter(item => !existing.has(item.id))]);
        } else {
          this.pickerItems.set(items);
        }
        this.pickerPage = page;
        this.pickerHasMore.set(result.hasMore === true || (result.total > 0 && result.page * result.pageSize < result.total));
      },
      error: () => {
        if (generation !== this.pickerRequest || this.destroyed) return;
        this.pickerLoading.set(false);
        this.pickerError.set('No se pudieron cargar los canales.');
      },
    });
  }

  chooseChannel(item: CatalogItem): void {
    const target = this.pickerTarget();
    if (target === null || this.isPicked(item)) return;
    this.slots.update(slots => slots.map((slot, index) => index === target ? item : slot));
    this.activeSlot.set(target);
    this.closePicker(false);
  }

  isPicked(item: CatalogItem): boolean {
    const target = this.pickerTarget();
    return this.slots().some((slot, index) => index !== target && slot?.id === item.id);
  }

  hideImage(event: Event): void {
    (event.currentTarget as HTMLImageElement).hidden = true;
  }

  onDialogKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') { event.stopPropagation(); event.preventDefault(); this.closePicker(); return; }
    if (event.key !== 'Tab') return;
    const root = this.pickerDialog()?.nativeElement;
    if (!root) return;
    const focusable = Array.from(root.querySelectorAll<HTMLElement>('input:not(:disabled), button:not(:disabled), [href]'))
      .filter(element => element.offsetParent !== null || element === document.activeElement);
    if (!focusable.length) return;
    const first = focusable[0], last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  }

  private lockScroll(): void {
    if (typeof document === 'undefined') return;
    this.previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
  }

  private unlockScroll(): void {
    if (typeof document === 'undefined') return;
    document.body.style.overflow = this.previousOverflow;
  }
}
