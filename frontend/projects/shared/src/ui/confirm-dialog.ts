import { Component, ElementRef, booleanAttribute, input, output, viewChild } from '@angular/core';

let count = 0; // unique heading ids when a page has several dialogs

/**
 * A modal confirmation on a native <dialog>. The question is the projected content:
 *   <kt-confirm-dialog #del heading="Delete token?" confirmLabel="Delete" danger (confirmed)="remove()">…</kt-confirm-dialog>
 *   <button (click)="del.open()">Delete</button>
 */
@Component({
  selector: 'kt-confirm-dialog',
  template: `
    <dialog #dialog [attr.aria-labelledby]="id" (close)="closed(dialog.returnValue)">
      <form method="dialog" class="stack">
        <h2 [id]="id">{{ heading() }}</h2>
        <ng-content />
        <p class="cluster">
          <button value="confirm" [class.danger]="danger()">{{ confirmLabel() }}</button>
          <button value="cancel" class="secondary" autofocus>Cancel</button>
        </p>
      </form>
    </dialog>
  `,
})
export class ConfirmDialog {
  readonly heading = input('Are you sure?');
  readonly confirmLabel = input('Confirm');
  readonly danger = input(false, { transform: booleanAttribute });
  readonly confirmed = output<void>();
  protected readonly id = `kt-confirm-${++count}`;
  private readonly dialog = viewChild.required<ElementRef<HTMLDialogElement>>('dialog');

  open(): void {
    const d = this.dialog().nativeElement;
    d.returnValue = '';
    d.showModal();
  }

  protected closed(value: string): void {
    if (value === 'confirm') this.confirmed.emit();
  }
}
