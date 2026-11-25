import { Component, input } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { renderMarkdown } from './markdown';

@Component({ selector: 'kt-md-host', template: '<div [innerHTML]="html()"></div>' })
class Host {
  readonly html = input.required<string>();
}

function render(md: string): HTMLElement {
  const f = TestBed.createComponent(Host);
  f.componentRef.setInput('html', renderMarkdown(md));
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
