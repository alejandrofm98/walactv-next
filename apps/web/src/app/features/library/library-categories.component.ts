import { Component, DestroyRef, ElementRef, Input, afterNextRender, computed, inject, signal, viewChild } from '@angular/core';
import { FormsModule } from '@angular/forms';
import type { Category } from '../../models';
import type { LibraryComponent } from './library.component';

@Component({
  selector: 'wtv-library-categories',
  standalone: true,
  imports: [FormsModule],
  templateUrl: './library-categories.component.html',
  styleUrl: './library-categories.component.css',
})
export class LibraryCategoriesComponent {
  @Input({ required: true }) host!: LibraryComponent;

  private readonly destroyRef = inject(DestroyRef);
  private readonly dialog = viewChild<ElementRef<HTMLElement>>('dialog');
  private readonly searchInput = viewChild<ElementRef<HTMLInputElement>>('categorySearch');

  readonly query = signal('');
  readonly sortAlpha = signal(false);
  readonly trimmed = computed(() => this.query().trim().toLocaleLowerCase());
  readonly filtered = computed<Category[]>(() => {
    const term = this.trimmed();
    const values = this.host.categories();
    return term ? values.filter(category => category.name.toLocaleLowerCase().includes(term)) : values;
  });
  readonly displayed = computed<Category[]>(() => {
    const values = this.filtered();
    return this.sortAlpha() ? [...values].sort((first, second) => first.name.localeCompare(second.name, 'es')) : values;
  });
  readonly title = computed(() => this.host.section() === 'live' ? 'Grupos de canales' : this.host.section() === 'movie' ? 'Categorías de películas' : 'Categorías de series');
  readonly allLabel = computed(() => this.host.section() === 'live' ? 'Todos los grupos' : 'Todas las categorías');
  private readonly previousOverflow: string;

  constructor() {
    this.previousOverflow = typeof document !== 'undefined' ? document.body.style.overflow : '';
    if (typeof document !== 'undefined') document.body.style.overflow = 'hidden';
    this.destroyRef.onDestroy(() => {
      if (typeof document !== 'undefined') document.body.style.overflow = this.previousOverflow;
    });
    afterNextRender(() => {
      const input = this.searchInput()?.nativeElement;
      if (input) input.focus();
      else this.dialog()?.nativeElement.focus();
    });
  }

  onQuery(value: string): void { this.query.set(value.slice(0, 80)); }

  toggleSort(): void { this.sortAlpha.update(value => !value); }

  countLabel(category: Category): string {
    if (category.count === undefined) return '';
    const count = category.count;
    if (this.host.section() === 'live') return `${count} ${count === 1 ? 'canal' : 'canales'}`;
    return `${count} ${count === 1 ? 'título' : 'títulos'}`;
  }

  select(id: string): void { this.host.chooseCategoryFromBrowser(id); }

  close(): void { this.host.closeCategoryBrowser(); }

  onBackdropClick(): void { this.close(); }

  onDialogKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') { event.stopPropagation(); this.close(); return; }
    if (event.key !== 'Tab') return;
    const root = this.dialog()?.nativeElement;
    if (!root) return;
    const focusable = Array.from(root.querySelectorAll<HTMLElement>('input:not(:disabled), button:not(:disabled), [href]'))
      .filter(element => element.offsetParent !== null || element === document.activeElement);
    if (!focusable.length) return;
    const first = focusable[0], last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  }
}
