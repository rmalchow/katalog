import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import { renderMarkdown } from '../markdown';
import { Prose } from './prose';

@Component({ imports: [Prose], template: `<div class="prose" [ktProse]="html()"></div>` })
class Host {
  readonly html = signal('');
}

async function render(md: string) {
  const f = TestBed.createComponent(Host);
  f.componentInstance.html.set(renderMarkdown(md));
  await f.whenStable();
  return { f, el: f.nativeElement.querySelector('.prose') as HTMLElement };
}

const fence = (word: string, body: string) => '```' + word + '\n' + body + '\n```\n';

describe('Prose', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('upgrades each fence to a kt-code-block and leaves inline code alone', async () => {
    const { el } = await render('Use `go test`.\n\n' + fence('go', 'package main') + '\n' + fence('', 'go run .\ngo test ./...'));
    const blocks = el.querySelectorAll('kt-code-block');
    expect(blocks).toHaveLength(2);
    expect(el.querySelector(':scope > pre')).toBeNull();
    expect(blocks[0].querySelector('.label')?.textContent).toBe('Go');
    expect([...blocks[0].attributes].some((a) => a.name.startsWith('_nghost'))).toBe(true); // component styles apply
    expect(blocks[1].querySelectorAll('.kt-code-line')).toHaveLength(2); // trailing newline dropped
    expect(el.querySelector('p > code')?.textContent).toBe('go test');
  });

  it('wraps each table in a keyboard-focusable scroll region', async () => {
    const { el } = await render('| a | b |\n|---|---|\n| 1 | 2 |\n');
    const wrap = el.querySelector(':scope > .table-scroll')!;
    expect(wrap.getAttribute('tabindex')).toBe('0');
    expect(wrap.getAttribute('role')).toBe('region');
    expect(wrap.getAttribute('aria-label')).toBe('Table');
    expect(wrap.querySelector(':scope > table td')?.textContent).toBe('1');
  });

  it('destroys the old blocks when the input changes', async () => {
    const { f, el } = await render(fence('go', 'a'));
    const old = el.querySelector('kt-code-block')!;
    f.componentInstance.html.set(renderMarkdown('Text only.'));
    await f.whenStable();
    expect(old.isConnected).toBe(false);
    expect(el.querySelector('kt-code-block')).toBeNull();
    expect(el.querySelector('p')?.textContent).toBe('Text only.');
  });

  // code-blocks design.md Decision 7
  describe('XSS', () => {
    it('keeps a closing code tag and script in a fence as text', async () => {
      const { f, el } = await render(fence('html', '</code><script>alert(1)</script>'));
      // Highlighting loads its language lazily: wait for it (time-based; the CI runner is slow) instead of a fixed number of ticks.
      for (const end = Date.now() + 10_000; !el.querySelector('[class^="hljs-"]') && Date.now() < end; ) {
        await new Promise((r) => setTimeout(r, 20)).then(() => f.whenStable());
      }
      expect(el.querySelectorAll('kt-code-block')).toHaveLength(1);
      expect(el.querySelector('[class^="hljs-"]')).not.toBeNull();
      expect(el.querySelector('script')).toBeNull();
      expect(el.querySelector('.kt-code-line')?.textContent).toBe('</code><script>alert(1)</script>');
    });

    it('shows a hostile fence word only as text', async () => {
      const { el } = await render(fence('"><img src=x onerror=alert(1)>', 'x'));
      expect(el.querySelector('img')).toBeNull();
      expect(el.innerHTML).not.toContain('onerror=');
      expect(el.querySelector('kt-code-block .label')?.textContent).toBe('"><img');
    });

    it('shows HTML in Go code literally', async () => {
      const { el } = await render(fence('go', '`<b>`'));
      expect(el.querySelector('b')).toBeNull();
      expect(el.querySelector('.kt-code-line')?.textContent).toBe('`<b>`');
    });

    it('sanitises raw HTML outside fences', async () => {
      const { el } = await render('<img src=x onerror=alert(1)>\n\n<script>alert(1)</script>');
      expect(el.innerHTML).not.toContain('onerror');
      expect(el.querySelector('script')).toBeNull();
    });
  });
});
