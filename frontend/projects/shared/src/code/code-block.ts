import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, ElementRef, booleanAttribute, computed, effect, input, signal, viewChild } from '@angular/core';
import { Action } from '../kit/core/action';
import { Dialog } from '../kit/data/dialog';
import { TechIcon } from '../kit/tech/tech-icon';
import { codeLanguage } from './language';
import { splitPlain } from './lines';

/** Lines shown in the page before the block scrolls inside itself (the 31.5lh in the styles follows it). */
const MAX_LINES = 30;

/**
 * <kt-code-block [code]="src" language="go" />: a fenced code block (code-blocks design.md Decision 5).
 * Header with logo, label, copy and expand; CSS-numbered lines (global .kt-code styles); a full-size
 * lightbox with wrap. Highlighting loads lazily per grammar; plain lines show until it resolves.
 */
@Component({
  selector: 'kt-code-block',
  imports: [Action, Dialog, TechIcon, NgTemplateOutlet],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="head" (click)="headClick($event)">
      @if (lang().tech; as t) { <kt-tech-icon decorative [value]="t" /> }
      <span class="label">{{ lang().label }}</span>
      <button ktAction type="button" kind="icon" [icon]="copied() ? 'check' : 'copy'" [aria-label]="copied() ? 'Copied' : 'Copy code'" (click)="copy()">
        <span class="visually-hidden" aria-live="polite">{{ copied() ? 'Copied' : '' }}</span>
      </button>
      <button #expand ktAction type="button" kind="icon" icon="expand" aria-label="Expand code" (click)="open()"></button>
    </div>
    <div class="scroll" [class.capped]="capped()">
      <pre tabindex="0" [attr.aria-label]="heading()" (keydown.enter)="open()"><code #pageCode class="kt-code" (copy)="copySelection($event)" [style.--kt-code-digits]="digits()"><ng-container *ngTemplateOutlet="lines" /></code></pre>
    </div>
    @if (capped()) {
      <div class="more"><button ktAction kind="text" type="button" (click)="open()">Show all {{ lineCount() }} lines</button></div>
    }
    <kt-dialog size="full" [(open)]="lightbox" [heading]="heading()">
      @if (lightbox()) {
        <pre tabindex="0" class="box" [attr.aria-label]="heading()"><code #boxCode class="kt-code" (copy)="copySelection($event)" [attr.data-wrap]="wrap() ? '' : null" [style.--kt-code-digits]="digits()"><ng-container *ngTemplateOutlet="lines" /></code></pre>
      }
      <div actions>
        <button ktAction type="button" icon="wrap" [attr.aria-pressed]="wrap()" (click)="wrap.set(!wrap())">Wrap lines</button>
        <button ktAction type="button" [icon]="copied() ? 'check' : 'copy'" (click)="copy()">
          Copy code<span class="visually-hidden" aria-live="polite">{{ copied() ? 'Copied' : '' }}</span>
        </button>
        <button ktAction type="button" (click)="lightbox.set(false)">Close</button>
      </div>
    </kt-dialog>
    <!-- One content child per line: the line is a grid, its number the ::before (_base.scss). -->
    <ng-template #lines>
      @if (html(); as h) {
        @for (l of h; track $index) {<span class="kt-code-line"><span class="kt-code-text" [innerHTML]="l"></span></span>}
      } @else {
        @for (l of plain(); track $index) {<span class="kt-code-line"><span class="kt-code-text">{{ l }}</span></span>}
      }
    </ng-template>
  `,
  styles: `
    :host { display: block; margin: 0 0 1em; overflow: hidden; background: var(--color-surface-sunken); border: 1px solid var(--color-border); border-radius: var(--radius-m); }
    .head { display: flex; align-items: center; gap: var(--space-2); padding: 0 var(--space-1) 0 var(--space-3); font-size: var(--font-size-s); color: var(--color-text-muted); border-bottom: 1px solid var(--color-border); cursor: zoom-in; }
    .label { flex: 1; min-width: 0; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    pre { margin: 0; padding: var(--space-3) var(--space-4); overflow: auto; font-size: var(--font-size-m); line-height: 1.5; background: var(--color-surface-sunken); }
    pre:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
    /* Over MAX_LINES lines the page block scrolls inside a MAX_LINES-line window; the extra bottom padding
       lets the last line clear the fade at the end of the scroll. The lightbox (.box) has no cap. */
    .scroll { position: relative; }
    /* Uncapped (a whole file): fill the height the parent gives, the code scrolls below the header. */
    :host([uncapped]) { display: flex; flex-direction: column; min-height: 0; }
    :host([uncapped]) .scroll { display: flex; flex-direction: column; flex: 1; min-height: 0; }
    :host([uncapped]) pre { flex: 1; min-height: 0; }
    .capped pre { max-height: calc(var(--space-3) + 31.5lh); padding-bottom: 1.5lh; }
    .capped::after { content: ''; position: absolute; inset: auto 0 0; height: 1.5lh; font-size: var(--font-size-m); line-height: 1.5; background: linear-gradient(transparent, var(--color-surface-sunken)); pointer-events: none; }
    .more { display: flex; justify-content: center; padding: var(--space-1); border-top: 1px solid var(--color-border); font-size: var(--font-size-s); }
    .box { box-sizing: border-box; height: 100%; font-size: var(--font-size-l); border: 1px solid var(--color-border); border-radius: var(--radius-m); }
  `,
})
export class CodeBlock {
  readonly code = input.required<string>();
  /** The fence word as written (`golang`, `console`), null for an unlabelled fence. */
  readonly language = input<string | null>(null);
  /** Show every line in the page (a whole file, kt-file-view), not the MAX_LINES window of a Markdown excerpt. */
  readonly uncapped = input(false, { transform: booleanAttribute });

  protected readonly lang = computed(() => codeLanguage(this.language()));
  protected readonly plain = computed(() => splitPlain(this.code()));
  protected readonly html = signal<string[] | null>(null);
  protected readonly lineCount = computed(() => this.plain().length);
  protected readonly capped = computed(() => !this.uncapped() && this.lineCount() > MAX_LINES);
  protected readonly digits = computed(() => String(this.lineCount()).length);
  protected readonly heading = computed(() => (this.lang().label ? `${this.lang().label} code` : 'Code'));
  protected readonly wrap = signal(false);
  protected readonly lightbox = signal(false);
  protected readonly copied = signal(false);

  private readonly expand = viewChild.required('expand', { read: ElementRef<HTMLElement> });
  private readonly pageCode = viewChild.required<ElementRef<HTMLElement>>('pageCode');
  private readonly boxCode = viewChild<ElementRef<HTMLElement>>('boxCode');
  private seq = 0;

  constructor() {
    effect(() => {
      const code = this.code();
      const grammar = this.lang().grammar;
      const n = ++this.seq;
      this.html.set(null);
      if (!grammar) return; // plain text: the highlighter chunk is never fetched
      import('./highlight')
        .then((m) => m.highlight(code, grammar))
        .then(
          (lines) => n === this.seq && this.html.set(lines), // a newer code/language wins
          () => undefined, // chunk failed to load: stay plain
        );
    });
  }

  /** Focus the expand button first, so the dialog's restoreFocus returns there on close. */
  protected open(): void {
    this.expand().nativeElement.focus();
    this.wrap.set(false);
    this.lightbox.set(true);
  }

  protected headClick(e: MouseEvent): void {
    if ((e.target as Element).closest('button') || getSelection()?.isCollapsed === false) return;
    this.open();
  }

  /**
   * Ctrl+C on a selection across lines: one line per .kt-code-line. The browser's own serialisation
   * of block lines drops empty lines (two block boundaries collapse into one break).
   */
  protected copySelection(e: ClipboardEvent): void {
    const range = getSelection()?.rangeCount ? getSelection()!.getRangeAt(0) : null;
    const code = e.currentTarget as Element;
    if (!range || !e.clipboardData || !code.contains(range.commonAncestorContainer)) return;
    const lines = range.cloneContents().querySelectorAll('.kt-code-line');
    if (lines.length < 2) return; // within one line the default is right
    e.clipboardData.setData('text/plain', Array.from(lines, (l) => l.textContent ?? '').join('\n'));
    e.preventDefault();
  }

  protected async copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.code().replace(/\n$/, ''));
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 2000);
    } catch {
      // No clipboard (insecure context, denied): select the code so the user can press Ctrl+C.
      const range = document.createRange();
      range.selectNodeContents((this.boxCode() ?? this.pageCode()).nativeElement);
      const sel = getSelection();
      sel?.removeAllRanges();
      sel?.addRange(range);
    }
  }
}
