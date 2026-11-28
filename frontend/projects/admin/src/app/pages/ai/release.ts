import { Component, inject, input, output, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { Action, ApiClient, ApiError, Dialog, Field, Notice, Toasts, messageFor, type AdminAiItem } from '@katalog/shared';
import { itemSubject, releaseUrl } from './items';

const texts: Record<string, string> = { not_held: 'This version is already published.' };

/**
 * Release of a pending or held kata version (kata-checks design.md Decision 11): the Release button opens a
 * dialog with an optional note (≤ 500 characters); nothing is sent until "Release <version>" is pressed there.
 */
@Component({
  selector: 'kt-ai-release',
  imports: [ReactiveFormsModule, Action, Dialog, Field, Notice],
  template: `
    <button ktAction type="button" icon="ok" data-testid="release" (click)="show()">Release</button>
    <kt-dialog [(open)]="open" heading="Release this version">
      <p>{{ subject() }}: the version becomes published for learners {{ item().status === 'held' ? 'despite its flagged findings' : 'without waiting for its check' }}. A later check that flags it holds it again.</p>
      <kt-field label="Note (optional)" hint="Why it is fine, for the authors and other admins. At most 500 characters.">
        <textarea [formControl]="note" maxlength="500" rows="3"></textarea>
      </kt-field>
      @if (error(); as m) { <kt-notice tone="bad" icon="alert">{{ m }}</kt-notice> }
      <div actions>
        <button ktAction type="button" (click)="open.set(false)">Cancel</button>
        <button ktAction tone="primary" type="button" data-testid="confirm-release" [busy]="busy()" (click)="release()">Release {{ item().subject.version }}</button>
      </div>
    </kt-dialog>
  `,
  styles: `:host { display: inline-flex; } p { margin: 0; }`,
})
export class AiRelease {
  readonly item = input.required<AdminAiItem>();
  readonly released = output<void>();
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

  protected async release(): Promise<void> {
    if (this.busy()) return;
    const note = this.note.value.trim();
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.api.post(releaseUrl(this.item()), note ? { note } : {});
      this.open.set(false);
      this.toasts.success(`Released ${this.subject()}`);
      this.released.emit();
    } catch (e) {
      this.error.set((e instanceof ApiError && texts[e.code]) || messageFor(e));
      if (e instanceof ApiError && e.code === 'not_held') this.released.emit();
    } finally {
      this.busy.set(false);
    }
  }
}
