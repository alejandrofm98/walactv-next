import { Component, ElementRef, EventEmitter, HostListener, Input, OnChanges, OnDestroy, Output, SimpleChanges, ViewChild } from '@angular/core';

/**
 * Small accessible confirmation dialog: modal role, initial focus, Tab trap,
 * Escape cancel, keyboard-operable actions and focus restoration to the
 * element that opened it.
 */
@Component({
  selector: 'wtv-confirm-dialog',
  standalone: true,
  template: `
    @if (open) {
      <div class="confirm-backdrop" (click)="cancel()">
        <section #dialog class="confirm-dialog" role="alertdialog" aria-modal="true"
          aria-labelledby="wtv-confirm-title" aria-describedby="wtv-confirm-description"
          tabindex="-1" (click)="$event.stopPropagation()">
          <h2 id="wtv-confirm-title">{{ title }}</h2>
          <p id="wtv-confirm-description">{{ message }}</p>
          <div class="confirm-actions">
            <button #cancelButton type="button" class="confirm-cancel" (click)="cancel()">{{ cancelLabel }}</button>
            <button #confirmButton type="button" class="confirm-accept" (click)="confirm()">{{ confirmLabel }}</button>
          </div>
        </section>
      </div>
    }
  `,
  styles: [`
    :host { display: block; }
    .confirm-backdrop {
      position: fixed;
      inset: 0;
      z-index: 1000;
      display: grid;
      place-items: center;
      padding: 18px;
      background: var(--color-backdrop);
      backdrop-filter: blur(4px);
    }
    .confirm-dialog {
      width: min(480px, 100%);
      padding: 24px;
      border: 1px solid var(--color-line);
      border-radius: var(--radius-large);
      background: var(--color-surface);
      color: var(--color-text);
      box-shadow: var(--shadow-surface);
    }
    .confirm-dialog h2 { margin: 0 0 10px; font-size: 1.25rem; font-weight: 650; line-height: 1.25; letter-spacing: -0.015em; }
    .confirm-dialog p { margin: 0; color: var(--color-text-soft); font-size: 0.9375rem; line-height: 1.6; }
    .confirm-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 10px; margin-top: 20px; }
    .confirm-actions button {
      min-height: 44px;
      padding: 0 16px;
      border-radius: var(--radius-control);
      font: inherit;
      font-size: 0.9375rem;
      cursor: pointer;
    }
    .confirm-cancel { border: 1px solid var(--color-line); background: var(--color-raised); color: var(--color-text); }
    .confirm-cancel:hover { border-color: var(--color-accent); color: var(--color-accent); }
    .confirm-accept { border: 1px solid transparent; background: var(--color-accent); color: var(--color-accent-ink); font-weight: 650; }
    .confirm-accept:hover { background: var(--color-accent-strong); }
    .confirm-actions button:focus-visible,
    .confirm-dialog:focus-visible { outline: 2px solid var(--color-accent); outline-offset: 3px; }
    @media (max-width: 480px) {
      .confirm-dialog { padding: 20px; border-radius: var(--radius-surface); }
      .confirm-actions button { flex: 1 1 auto; }
    }
  `],
})
export class ConfirmDialogComponent implements OnChanges, OnDestroy {
  @Input() open = false;
  @Input() title = 'Confirmar acción';
  @Input() message = '';
  @Input() confirmLabel = 'Continuar';
  @Input() cancelLabel = 'Cancelar';
  @Output() confirmed = new EventEmitter<void>();
  @Output() cancelled = new EventEmitter<void>();

  @ViewChild('dialog') private dialog?: ElementRef<HTMLElement>;
  @ViewChild('cancelButton') private cancelButton?: ElementRef<HTMLButtonElement>;
  @ViewChild('confirmButton') private confirmButton?: ElementRef<HTMLButtonElement>;

  private trigger: HTMLElement | null = null;

  ngOnChanges(changes: SimpleChanges): void {
    const state = changes['open'];
    if (!state) return;
    if (state.currentValue && !state.previousValue) {
      this.trigger = typeof document !== 'undefined' && document.activeElement instanceof HTMLElement ? document.activeElement : null;
      setTimeout(() => this.confirmButton?.nativeElement.focus(), 0);
    } else if (!state.currentValue && state.previousValue) {
      this.restoreFocus();
    }
  }

  ngOnDestroy(): void {
    if (this.open) this.restoreFocus();
  }

  confirm(): void { this.confirmed.emit(); }
  cancel(): void { this.cancelled.emit(); }

  @HostListener('document:keydown', ['$event'])
  handleDocumentKeydown(event: KeyboardEvent): void {
    if (!this.open) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      this.cancel();
      return;
    }
    if (event.key !== 'Tab') return;
    const dialog = this.dialog?.nativeElement;
    if (!dialog) return;
    const controls = Array.from(dialog.querySelectorAll<HTMLElement>('button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'))
      .filter(control => control.getClientRects().length > 0);
    if (!controls.length) {
      event.preventDefault();
      dialog.focus();
      return;
    }
    event.preventDefault();
    const first = controls[0], last = controls[controls.length - 1];
    const active = document.activeElement;
    if (event.shiftKey) {
      if (active === first || !dialog.contains(active)) last.focus();
      else (controls[Math.max(0, controls.indexOf(active as HTMLElement) - 1)] ?? last).focus();
    } else {
      if (active === last || !dialog.contains(active)) first.focus();
      else (controls[Math.min(controls.length - 1, controls.indexOf(active as HTMLElement) + 1)] ?? first).focus();
    }
  }

  private restoreFocus(): void {
    const trigger = this.trigger;
    this.trigger = null;
    if (!trigger) return;
    setTimeout(() => {
      if (trigger.isConnected) trigger.focus({ preventScroll: true });
    }, 0);
  }
}
