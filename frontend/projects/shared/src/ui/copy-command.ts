import { Component, ElementRef, input, signal, viewChild } from '@angular/core';

/** A command in a code block with a copy button; selects the text when the clipboard is unavailable. */
@Component({
  selector: 'kt-copy-command',
  template: `
    <div class="code">
      <div class="code-actions">
        <button type="button" class="secondary" (click)="copy()">{{ copied() ? 'Copied' : 'Copy' }}</button>
        <span class="visually-hidden" aria-live="polite">{{ copied() ? 'Copied' : '' }}</span>
      </div>
      <pre #pre><code>{{ command() }}</code></pre>
    </div>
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
      // No clipboard (insecure context, denied): select the text so the user can copy it.
      const range = document.createRange();
      range.selectNodeContents(this.pre().nativeElement);
      const sel = getSelection();
      sel?.removeAllRanges();
      sel?.addRange(range);
    }
  }
}
