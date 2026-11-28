import { ChangeDetectionStrategy, Component, booleanAttribute, computed, effect, input, linkedSignal, signal } from '@angular/core';
import { CodeBlock } from '../../code/code-block';
import { fileLanguage } from '../../code/language';
import { Prose } from '../../code/prose';
import type { RepoFile } from '../../models';
import { CopyCommand } from '../../ui/copy-command';
import { Notice } from '../core/notice';
import { Icon } from '../icon';
import { fileSize } from './file-tree';

type MarkdownMode = 'rendered' | 'source';

const isMarkdown = (path: string) => /\.(md|markdown)$/i.test(path);

/**
 * <kt-file-view [file]="file" [cloneCommand]="'git clone …'" [truncated]="tree.truncated" />: one file of a
 * repository (kata-files design.md Decision 6). Text in a code block with every line, its language from the
 * file name; Markdown rendered with Preview/Source tabs like an editor's; binary or too large files by name and size
 * with the clone command. `truncated` adds that the tree lists only part of the repository.
 */
@Component({
  selector: 'kt-file-view',
  imports: [CodeBlock, CopyCommand, Icon, Notice, Prose],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @let f = file();
    @if (truncated()) {
      <kt-notice tone="warn" icon="warn">The repository has more files than listed here. Clone it to see all of them.</kt-notice>
    }
    <div class="bar">
      @if (markdown()) {
        <div class="tabs" role="tablist" aria-label="Show Markdown" (keydown)="tabKey($event)">
          @for (m of modes; track m.value) {
            <button type="button" role="tab" class="tab" [attr.aria-selected]="mode() === m.value" [attr.tabindex]="mode() === m.value ? 0 : -1"
                    [attr.aria-controls]="'file-body'" (click)="mode.set(m.value)">
              <kt-icon [name]="m.icon" />{{ m.value === 'rendered' ? name() : 'Source' }}
            </button>
          }
        </div>
      } @else {
        <div class="tabs"><span class="tab" aria-current="true"><kt-icon name="file" />{{ name() }}</span></div>
      }
      <span class="size" [title]="f.path">{{ size(f.size) }}</span>
    </div>
    <div class="body" id="file-body" [attr.role]="markdown() ? 'tabpanel' : null" tabindex="-1">
    @if (f.binary || f.tooLarge) {
      <div class="unshown" data-testid="unshown">
        <p>{{ f.binary ? 'This is a binary file, it cannot be shown here.' : 'This file is larger than 1 MiB, too large to show here.' }}
          Clone the repository to see it:</p>
        <kt-copy-command [command]="cloneCommand()" />
      </div>
    } @else if (f.kind === 'symlink') {
      <p class="unshown">Symbolic link to <code>{{ f.content }}</code></p>
    } @else if (markdown() && mode() === 'rendered') {
      <div class="prose" [ktProse]="html()"></div>
    } @else {
      <kt-code-block uncapped [code]="f.content ?? ''" [language]="language()" />
    }
    </div>
  `,
  styles: `
    /* An editor pane: a tab bar on top, the body scrolls inside the height the parent gives the host. */
    :host { display: flex; flex-direction: column; min-width: 0; min-height: 0; border: 1px solid var(--color-border); border-radius: var(--radius-m); overflow: hidden; background: var(--color-surface); }
    kt-notice { margin: var(--space-2); }
    .bar { display: flex; align-items: flex-end; gap: var(--space-2); padding: var(--space-1) var(--space-2) 0; border-bottom: 1px solid var(--color-border); background: var(--color-surface-sunken); }
    .tabs { display: flex; min-width: 0; overflow-x: auto; }
    .tab {
      display: inline-flex; align-items: center; gap: var(--space-1); margin-bottom: -1px; padding: var(--space-1) var(--space-3);
      font: inherit; font-family: var(--font-mono); font-size: var(--font-size-s); white-space: nowrap; color: var(--color-text-muted);
      background: none; border: 1px solid transparent; border-bottom: none; border-radius: var(--radius-m) var(--radius-m) 0 0; cursor: pointer;
    }
    span.tab { cursor: default; }
    .tab:hover { color: var(--color-text); }
    .tab[aria-selected='true'], span.tab { color: var(--color-text); font-weight: 500; background: var(--color-surface); border-color: var(--color-border); }
    .tab:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
    .size { margin-left: auto; padding-bottom: var(--space-1); font-size: var(--font-size-s); color: var(--color-text-muted); white-space: nowrap; }
    .body { flex: 1; min-height: 0; overflow: auto; }
    .body:has(> kt-code-block) { display: flex; flex-direction: column; overflow: hidden; }
    .prose { padding: var(--space-3) var(--space-4); }
    .unshown { margin: 0; padding: var(--space-3) var(--space-4); display: flex; flex-direction: column; gap: var(--space-2); }
    .unshown p { margin: 0; }
    kt-code-block { flex: 1; min-height: 0; margin: 0; border: none; border-radius: 0; }
  `,
})
export class FileView {
  readonly file = input.required<RepoFile>();
  /** Shown for files the view cannot show, e.g. `git clone https://…/git/alice/go-worker-pool.git`. */
  readonly cloneCommand = input.required<string>();
  readonly truncated = input(false, { transform: booleanAttribute });

  protected readonly size = fileSize;
  protected readonly modes: { value: MarkdownMode; icon: string }[] = [{ value: 'rendered', icon: 'eye' }, { value: 'source', icon: 'code' }];
  protected readonly name = computed(() => this.file().path.split('/').pop() ?? this.file().path);
  protected readonly markdown = computed(() => isMarkdown(this.file().path));
  protected readonly language = computed(() => fileLanguage(this.file().path));
  /** Back to Rendered whenever another file is shown. */
  protected readonly mode = linkedSignal<string, MarkdownMode>({ source: () => this.file().path, computation: () => 'rendered' });
  protected readonly html = signal('');
  private seq = 0;

  /** Left/Right switch between Preview and Source, as in a WAI-ARIA tab list. */
  protected tabKey(e: KeyboardEvent): void {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return;
    e.preventDefault();
    this.mode.set(this.mode() === 'rendered' ? 'source' : 'rendered');
    const host = (e.currentTarget as HTMLElement);
    setTimeout(() => host.querySelector<HTMLElement>('[aria-selected=true]')?.focus());
  }

  constructor() {
    // marked loads lazily, like the highlighter: '@katalog/shared' must not pull it into every bundle (index.ts).
    effect(() => {
      const f = this.file();
      const n = ++this.seq;
      this.html.set('');
      if (!isMarkdown(f.path) || f.content == null) return;
      // The page's h1 is the kata; the file's shallowest heading becomes h2.
      import('../../markdown').then((m) => n === this.seq && this.html.set(m.renderMarkdown(f.content!, { headingLevel: 2 })));
    });
  }
}
