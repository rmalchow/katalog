import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, input, signal } from '@angular/core';
import { Prose } from '@katalog/shared';
import { renderMarkdown } from '@katalog/shared/markdown';
import { MachineSession } from '../machine/machine-session';

/** A Markdown file of /work, rendered (the kata's learner instructions, ux.html § 6); follows the guest's changes. */
@Component({
  selector: 'kt-markdown-tab',
  imports: [Prose],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (html(); as h) {
      <article class="prose" data-testid="markdown-tab" [ktProse]="h"></article>
    } @else {
      <p class="muted">This file is not in the machine any more.</p>
    }
  `,
  styles: `
    :host { display: block; padding: var(--space-4) var(--space-5); }
    article { max-width: 48rem; }
  `,
})
export class MarkdownTab {
  /** MemoryFs path of the file. */
  readonly path = input.required<string>();
  private readonly machine = inject(MachineSession);
  private readonly version = signal(0);
  protected readonly html = computed(() => {
    this.version();
    const fs = this.machine.files;
    const p = this.path();
    if (!fs || fs.stat(p)?.type !== 'file') return null;
    return renderMarkdown(new TextDecoder().decode(fs.readFile(p)), { headingLevel: 2 });
  });

  constructor() {
    const sub = this.machine.fileChanges.subscribe((c) => {
      if (c.path === this.path() || c.to === this.path()) this.version.update((n) => n + 1);
    });
    inject(DestroyRef).onDestroy(() => sub.unsubscribe());
  }
}
