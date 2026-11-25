import { ChangeDetectionStrategy, Component, booleanAttribute, input, signal } from '@angular/core';
import { Action } from './action';

/** <kt-identifier value="3f2a9c1" label="commit" copy />: an inline mono value, optionally with a copy button. */
@Component({
  selector: 'kt-identifier',
  imports: [Action],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="value kit-mono">{{ value() }}</span>
    @if (copy()) {
      <button ktAction type="button" kind="icon" [icon]="copied() ? 'check' : 'copy'" [aria-label]="'Copy ' + label()" (click)="write()">
        <span class="visually-hidden" aria-live="polite">{{ copied() ? 'Copied' : '' }}</span>
      </button>
    }
  `,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      max-width: 100%;
      vertical-align: middle;
      background: var(--color-surface-sunken);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-s);
    }
    .value { padding: 0 var(--space-1); font-size: 0.9em; overflow-wrap: anywhere; }
    button[ktAction] { width: 1.5rem; min-height: 1.5rem; border-radius: var(--radius-s); }
  `,
})
export class Identifier {
  readonly value = input.required<string>();
  readonly label = input('value');
  readonly copy = input(false, { transform: booleanAttribute });
  protected readonly copied = signal(false);

  protected async write(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.value());
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 2000);
    } catch {
      // No clipboard (insecure context, denied): the value stays selectable by hand.
    }
  }
}
