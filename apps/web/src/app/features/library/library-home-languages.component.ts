import { Component, DestroyRef, ElementRef, Input, OnInit, inject, signal, viewChild } from '@angular/core';
import type { LibraryComponent } from './library.component';

@Component({
  selector: 'wtv-library-home-languages',
  standalone: true,
  templateUrl: './library-home-languages.component.html',
  styleUrl: './library-home-languages.component.css',
})
export class LibraryHomeLanguagesComponent implements OnInit {
  @Input({ required: true }) host!: LibraryComponent;

  private readonly destroyRef = inject(DestroyRef);
  private readonly dialog = viewChild<ElementRef<HTMLElement>>('dialog');
  private previousOverflow = '';

  readonly draft = signal<string[]>([]);

  constructor() {
    this.destroyRef.onDestroy(() => this.unlockScroll());
  }

  ngOnInit(): void {
    this.draft.set([...this.host.homeLanguageSelection()]);
    if (typeof document !== 'undefined') {
      this.previousOverflow = document.body.style.overflow;
      document.body.style.overflow = 'hidden';
    }
    setTimeout(() => this.dialog()?.nativeElement.focus(), 0);
  }

  isSelected(id: string): boolean { return this.draft().includes(id); }

  toggle(id: string): void {
    const normalized = id.trim().toLowerCase();
    this.draft.update(values => values.includes(normalized) ? values.filter(value => value !== normalized) : [...values, normalized]);
  }

  useAccountDefault(): void { this.draft.set([]); }

  apply(): void { this.host.applyHomeLanguages(this.draft()); }

  retry(): void { this.host.retryHomeLanguages(); }

  close(): void { this.host.closeHomeLanguagePicker(); }

  onDialogKeydown(event: KeyboardEvent): void {
    if (event.key === 'Escape') { event.stopPropagation(); event.preventDefault(); this.close(); return; }
    if (event.key !== 'Tab') return;
    const root = this.dialog()?.nativeElement;
    if (!root) return;
    const focusable = Array.from(root.querySelectorAll<HTMLElement>('button:not(:disabled), [href]'))
      .filter(element => element.offsetParent !== null || element === document.activeElement);
    if (!focusable.length) return;
    const first = focusable[0], last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  }

  private unlockScroll(): void {
    if (typeof document !== 'undefined') document.body.style.overflow = this.previousOverflow;
  }
}
