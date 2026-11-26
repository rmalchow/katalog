import { ChangeDetectionStrategy, Component, ElementRef, input, signal, viewChild } from '@angular/core';
import { Action } from '../kit/core/action';

/** A command in a mono block with a copy button; selects the text when the clipboard is unavailable. */
@Component({
  selector: 'kt-copy-command',
  imports: [Action],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="prompt" aria-hidden="true">$</span>
    <pre #pre><code>{{ command() }}</code></pre>
    <button ktAction type="button" kind="icon" [icon]="copied() ? 'check' : 'copy'" [aria-label]="copied() ? 'Copied' : 'Copy command'" (click)="copy()">
      <span class="visually-hidden" aria-live="polite">{{ copied() ? 'Copied' : '' }}</span>
    </button>
  `,
  styles: `
    :host {
      display: flex;
      align-items: flex-start;
      gap: var(--space-2);
      padding: var(--space-1) var(--space-1) var(--space-1) var(--space-3);
      background: var(--color-surface-sunken);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
    }
    /* Long commands wrap (anywhere, a curl URL has no spaces) instead of scrolling; the button stays top right. */
    pre { flex: 1; min-width: 0; margin: 0; padding: var(--space-1) 0; overflow: visible; white-space: pre-wrap; overflow-wrap: anywhere; font-size: var(--font-size-m); line-height: 1.5; }
    code { white-space: inherit; }
    .prompt { padding: var(--space-1) 0; font-family: var(--font-mono); line-height: 1.5; color: var(--color-text-muted); user-select: none; }
  `,
})
export class CopyCommand {
  readonly command = input.required<string>();
  protected readonly copied = signal(false);
  private readonly pre = viewChild.required<ElementRef<HTMLElement>>('pre');

  async copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.command());
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 2000);
    } catch {
      // No clipboard (insecure context, denied): select the command so the user can copy it.
      const range = document.createRange();
      range.selectNodeContents(this.pre().nativeElement);
      const sel = getSelection();
      sel?.removeAllRanges();
      sel?.addRange(range);
    }
  }
}
