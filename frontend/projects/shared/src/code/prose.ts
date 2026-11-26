import {
  ApplicationRef,
  type ComponentRef,
  DestroyRef,
  Directive,
  ElementRef,
  EnvironmentInjector,
  Injector,
  SecurityContext,
  createComponent,
  effect,
  inject,
  input,
  untracked,
} from '@angular/core';
import { DomSanitizer } from '@angular/platform-browser';
import { CodeBlock } from './code-block';
import { fenceWord } from './language';

/**
 * <div class="prose" [ktProse]="html"></div>: rendered Markdown in place of [innerHTML]
 * (code-blocks design.md Decision 1). Sanitised exactly as [innerHTML] would be, then every
 * `pre > code` is replaced by a kt-code-block and every table wrapped in a focusable scroll region. Nothing else may bind content into the host.
 */
@Directive({ selector: '[ktProse]' })
export class Prose {
  readonly html = input<string | null | undefined>('', { alias: 'ktProse' });

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly sanitizer = inject(DomSanitizer);
  private readonly appRef = inject(ApplicationRef);
  private readonly environmentInjector = inject(EnvironmentInjector);
  private readonly elementInjector = inject(Injector);
  private blocks: ComponentRef<CodeBlock>[] = [];

  constructor() {
    effect(() => {
      const html = this.html() ?? '';
      untracked(() => this.render(html));
    });
    inject(DestroyRef).onDestroy(() => this.clear());
  }

  private render(html: string): void {
    this.clear();
    this.host.innerHTML = this.sanitizer.sanitize(SecurityContext.HTML, html) ?? '';
    // A table scrolls in a focusable region so the keyboard can scroll it (axe scrollable-region-focusable).
    // ponytail: every table gets the tab stop, overflowing or not; measuring would need a ResizeObserver.
    for (const table of Array.from(this.host.querySelectorAll('table'))) {
      const wrap = document.createElement('div');
      wrap.className = 'table-scroll';
      wrap.tabIndex = 0;
      wrap.setAttribute('role', 'region');
      wrap.setAttribute('aria-label', 'Table');
      table.replaceWith(wrap);
      wrap.append(table);
    }
    // ponytail: the pre is replaced as a whole; anything raw HTML put beside its <code> is dropped.
    for (const code of Array.from(this.host.querySelectorAll('pre > code'))) {
      const hostElement = document.createElement('kt-code-block');
      code.parentElement!.replaceWith(hostElement);
      const ref = createComponent(CodeBlock, {
        hostElement,
        environmentInjector: this.environmentInjector,
        elementInjector: this.elementInjector,
      });
      ref.setInput('code', (code.textContent ?? '').replace(/\n$/, ''));
      ref.setInput('language', fenceWord(code));
      this.appRef.attachView(ref.hostView);
      this.blocks.push(ref);
    }
  }

  private clear(): void {
    for (const ref of this.blocks) ref.destroy();
    this.blocks = [];
  }
}
