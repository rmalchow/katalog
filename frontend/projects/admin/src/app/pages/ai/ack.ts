import { Component, inject, input, output, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { Action, ApiClient, ApiError, Dialog, Field, Notice, Toasts, messageFor, type AdminAiItem } from '@katalog/shared';
import { acknowledgeUrl, itemSubject } from './items';

const texts: Record<string, string> = { not_held: 'This version is no longer held.' };

/**
 * Acknowledging a held kata version (held-acknowledge Decisions 1, 2): "Acknowledge (keep held)" opens a dialog with
 * an optional note (≤ 500 characters); the version stays held for learners and its authors but leaves the
 * Overview's lists and the default Submissions list. An acknowledged version offers "Un-acknowledge" instead, which
 * puts it back at once.
 */
@Component({
  selector: 'kt-ai-acknowledge',
  imports: [ReactiveFormsModule, Action, Dialog, Field, Notice],
  template: `
    @if (item().status === 'acknowledged') {
      <button ktAction type="button" icon="bell" data-testid="unacknowledge" [busy]="busy()" (click)="unacknowledge()">Un-acknowledge</button>
    } @else {
      <button ktAction type="button" icon="check" data-testid="acknowledge" (click)="show()">Acknowledge (keep held)</button>
    }
    <kt-dialog [(open)]="open" heading="Acknowledge this held version">
      <p>{{ subject() }} stays held: learners do not see it and its authors still see it as held. It leaves the Overview and the Submissions list until you show acknowledged versions. A new version of the kata needs attention again.</p>
      <kt-field label="Note (optional)" hint="Why it can wait, for other admins. At most 500 characters.">
        <textarea [formControl]="note" maxlength="500" rows="3"></textarea>
      </kt-field>
      @if (error(); as m) { <kt-notice tone="bad" icon="alert">{{ m }}</kt-notice> }
      <div actions>
        <button ktAction type="button" (click)="open.set(false)">Cancel</button>
        <button ktAction tone="primary" type="button" data-testid="confirm-acknowledge" [busy]="busy()" (click)="acknowledge()">Acknowledge {{ item().subject.version }}</button>
      </div>
    </kt-dialog>
  `,
  styles: `:host { display: inline-flex; } p { margin: 0; }`,
})
export class AiAcknowledge {
  readonly item = input.required<AdminAiItem>();
  readonly changed = output<void>();
  private readonly api = inject(ApiClient);
  private readonly toasts = inject(Toasts);
  protected readonly open = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly note = new FormControl('', { nonNullable: true });

  protected subject(): string {
    return itemSubject(this.item());
  }

  protected show(): void {
    this.note.reset('');
    this.error.set(null);
    this.open.set(true);
  }

  protected async acknowledge(): Promise<void> {
    if (this.busy()) return;
    const note = this.note.value.trim();
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.api.post(acknowledgeUrl(this.item()), note ? { note } : {});
      this.open.set(false);
      this.toasts.success(`Acknowledged ${this.subject()}; it stays held`);
      this.changed.emit();
    } catch (e) {
      this.error.set((e instanceof ApiError && texts[e.code]) || messageFor(e));
      if (e instanceof ApiError && e.code === 'not_held') this.changed.emit();
    } finally {
      this.busy.set(false);
    }
  }

  protected async unacknowledge(): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    try {
      await this.api.delete(acknowledgeUrl(this.item()));
      this.toasts.success(`${this.subject()} needs attention again`);
      this.changed.emit();
    } catch (e) {
      this.toasts.error(messageFor(e));
    } finally {
      this.busy.set(false);
    }
  }
}
