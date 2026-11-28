import { Component, input } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { type MarkdownOptions, renderMarkdown, renderReviewMarkdown } from './markdown';

@Component({ selector: 'kt-md-host', template: '<div [innerHTML]="html()"></div>' })
class Host {
  readonly html = input.required<string>();
}

function render(md: string, opts?: MarkdownOptions): HTMLElement {
  const f = TestBed.createComponent(Host);
  f.componentRef.setInput('html', renderMarkdown(md, opts));
  f.detectChanges();
  return f.nativeElement.querySelector('div');
}

describe('renderMarkdown', () => {
  it('renders headings and code', () => {
    const el = render('# Title\n\n```go\nfmt.Println(1)\n```\n\n`x`');
    expect(el.querySelector('h1')?.textContent).toBe('Title');
    expect(el.querySelector('pre code')?.textContent).toContain('fmt.Println(1)');
    expect(el.querySelector('p code')?.textContent).toBe('x');
  });

  it('names the fence word in the code class ([ktProse] reads it)', () => {
    expect(render('```go\nx\n```').querySelector('pre > code')?.className).toBe('language-go');
    expect(render('```\nx\n```').querySelector('pre > code')?.hasAttribute('class')).toBe(false);
  });

  it('maps the shallowest heading to headingLevel, keeps the steps, caps at h6', () => {
    const tags = (md: string, opts: MarkdownOptions) =>
      [...render(md, opts).querySelectorAll('h1, h2, h3, h4, h5, h6')].map((h) => h.tagName);
    expect(tags('# A\n\n## B\n\n###### F', { headingLevel: 3 })).toEqual(['H3', 'H4', 'H6']);
    expect(tags('## A\n\n### B\n\n## C', { headingLevel: 3 })).toEqual(['H3', 'H4', 'H3']);
    // after dropping the title, `##` is the shallowest left
    expect(tags('# T\n\n## A\n\n### B', { headingLevel: 3, dropTitle: 'T' })).toEqual(['H3', 'H4']);
    expect(tags('Text only', { headingLevel: 3 })).toEqual([]);
  });

  it('drops a leading heading equal to the title, and only that', () => {
    const el = render('\n# Worker pool \n\nText\n\n# Worker pool', { dropTitle: 'worker pool' });
    expect(el.querySelectorAll('h1')).toHaveLength(1);
    expect(el.firstElementChild?.tagName).toBe('P');
    expect(render('# Other\n\nText', { dropTitle: 'Worker pool' }).querySelector('h1')?.textContent).toBe('Other');
  });

  it('strips onerror and script elements', () => {
    const el = render('<img src=x onerror=alert(1)>\n\n<script>alert(1)</script>');
    expect(el.innerHTML).not.toContain('onerror');
    expect(el.querySelector('script')).toBeNull();
  });

  it('does not keep an executable javascript: href', () => {
    const el = render('[click](javascript:alert(1))');
    const href = el.querySelector('a')?.getAttribute('href') ?? '';
    expect(href.toLowerCase()).not.toMatch(/^\s*javascript:/);
  });

  it('adds rel and target to links', () => {
    const a = render('[ok](https://example.org/?a=1&b="2")').querySelector('a')!;
    expect(a.getAttribute('href')).toContain('https://example.org/');
    expect(a.getAttribute('rel')).toBe('noopener noreferrer');
    expect(a.getAttribute('target')).toBe('_blank');
  });
});

describe('renderReviewMarkdown', () => {
  function review(md: string): HTMLElement {
    const f = TestBed.createComponent(Host);
    f.componentRef.setInput('html', renderReviewMarkdown(md));
    f.detectChanges();
    return f.nativeElement.querySelector('div');
  }

  it('shows an image as its alt text only', () => {
    const el = review('See ![chart](https://evil.example/c.png?d=secret) here');
    expect(el.querySelector('img')).toBeNull();
    expect(el.textContent?.trim()).toBe('See chart here');
    expect(el.innerHTML).not.toContain('evil.example');
  });

  it('shows raw HTML literally', () => {
    const el = review('Inline <a href="https://evil.example">x</a> and\n\n<img src=x onerror=alert(1)>');
    expect(el.querySelector('a')).toBeNull();
    expect(el.querySelector('img')).toBeNull();
    expect(el.textContent).toContain('<a href="https://evil.example">x</a>');
    expect(el.textContent).toContain('<img src=x onerror=alert(1)>');
  });

  it('shows a link as its text and target, an autolink once', () => {
    const el = review('Read [docs](https://go.dev/blog/pipelines), <https://go.dev/doc> or https://go.dev/ref.');
    expect(el.querySelector('a')).toBeNull();
    expect(el.textContent?.trim()).toBe('Read docs (https://go.dev/blog/pipelines), https://go.dev/doc or https://go.dev/ref.');
  });

  it('turns a heading into a strong paragraph', () => {
    const el = review('# Verdict\n\nText');
    expect(el.querySelector('h1, h2, h3, h4, h5, h6')).toBeNull();
    expect(el.querySelector('p > strong')?.textContent).toBe('Verdict');
  });

  it('keeps inline code and emphasis', () => {
    const el = review('Watch `ctx.Done()` in the **feeder** and _here_.');
    expect(el.querySelector('code')?.textContent).toBe('ctx.Done()');
    expect(el.querySelector('strong')?.textContent).toBe('feeder');
    expect(el.querySelector('em')?.textContent).toBe('here');
  });

  it('keeps code blocks plain, markup inside shown literally', () => {
    const el = review('```go\n</code><script>alert(1)</script>\n```');
    expect(el.querySelector('script')).toBeNull();
    const code = el.querySelector('pre > code')!;
    expect(code.hasAttribute('class')).toBe(false);
    expect(code.textContent).toContain('</code><script>alert(1)</script>');
  });
});
