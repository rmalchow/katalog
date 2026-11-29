import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { describe, expect, it } from 'vitest';
import { Avatar } from './avatar';
import { Badge } from './badge';
import { Card } from './card';
import { Illustration } from './illustration';
import { NotFound } from './not-found';
import { Page } from './page';
import { Props } from './props';
import { Section } from './section';

describe('Page', () => {
  it('renders crumbs with links and aria-current on the last', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(Page);
    fixture.componentRef.setInput('heading', 'worker-pool');
    fixture.componentRef.setInput('crumbs', [{ label: 'Katas', link: '/katas' }, { label: 'alice', link: '/u/alice' }, { label: 'worker-pool' }]);
    fixture.componentRef.setInput('ledePlaceholder', 'No summary');
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    const items = Array.from(el.querySelectorAll('nav[aria-label="Breadcrumb"] li'));
    expect(items.map((li) => li.textContent?.trim())).toEqual(['Katas', 'alice', 'worker-pool']);
    expect(items[0].querySelector('a')?.getAttribute('href')).toBe('/katas');
    expect(items[2].querySelector('a')).toBeNull();
    expect(items[2].querySelector('[aria-current="page"]')).not.toBeNull();
    expect(el.querySelectorAll('[aria-current]').length).toBe(1);
    expect(el.querySelector('h1')?.textContent).toBe('worker-pool');
    expect(el.querySelector('.lede.placeholder')?.textContent).toBe('No summary');
  });

  it('a bound lede keeps its row while empty; no lede set, no row', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(Page);
    fixture.componentRef.setInput('heading', 'x');
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('.lede')).toBeNull();
    fixture.componentRef.setInput('lede', undefined); // still loading
    await fixture.whenStable();
    expect(el.querySelector('.lede')?.textContent).toBe('');
    fixture.componentRef.setInput('lede', 'Every kata you started');
    await fixture.whenStable();
    expect(el.querySelector('.lede')?.textContent).toBe('Every kata you started');
  });
});

@Component({
  imports: [Page, Illustration],
  template: `<kt-page heading="AI on this instance"><kt-illustration art name="read" /><p>Body</p></kt-page>`,
})
class WithArt {}

describe('Page art', () => {
  it('puts a projected drawing at the band\'s end, after the title, and nothing on pages without one', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(WithArt);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    const art = el.querySelector('.head .main > .art');
    expect(art?.querySelector('kt-illustration[data-name="read"]')?.getAttribute('aria-hidden')).toBe('true');
    expect(art?.previousElementSibling?.classList.contains('actions')).toBe(true);
    expect(el.querySelector('.body kt-illustration')).toBeNull();

    const plain = TestBed.createComponent(Page);
    plain.componentRef.setInput('heading', 'x');
    await plain.whenStable();
    expect((plain.nativeElement as HTMLElement).querySelector('.art')?.childElementCount).toBe(0);
  });
});

describe('NotFound', () => {
  it('says "Page not found" and links home', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(NotFound);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('h1')?.textContent).toBe('Page not found');
    expect(el.querySelector('a[href="/"]')?.textContent).toContain('Home');
  });
});

@Component({
  imports: [Avatar, Badge, Card, Props, Section],
  template: `
    <kt-section heading="Tokens" icon="key" headingLevel="3" empty>
      <button actions type="button">Add</button>
      <kt-props [items]="items" [columns]="3" />
    </kt-section>
    <div class="kit-cards"><kt-card heading="Browse" icon="kata">Text</kt-card></div>
    <kt-avatar handle="alice" size="l" /><kt-badge tone="warn" icon="clock">Waiting</kt-badge>
  `,
})
class Composed {
  readonly items = [
    { label: 'Handle', value: 'alice', copy: true },
    { label: 'Commit', value: '3f2a9c1', mono: true },
    { label: 'Summary', value: null },
  ];
}

describe('core composition', () => {
  it('renders sections, props, identifiers, cards, avatars and badges', async () => {
    const fixture = TestBed.createComponent(Composed);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    const section = el.querySelector('kt-section')!;
    expect(section.getAttribute('aria-labelledby')).toBe(section.querySelector('h3')?.id);
    expect(section.querySelector('.actions button')?.textContent).toBe('Add');
    expect(Array.from(el.querySelectorAll('dd')).map((d) => d.textContent?.trim())).toEqual(['alice', '3f2a9c1', '—']);
    expect(el.querySelector('kt-identifier button')?.getAttribute('aria-label')).toBe('Copy Handle');
    expect(el.querySelector('kt-avatar')?.textContent).toBe('A');
    expect(el.querySelector('kt-card h2')?.textContent?.trim()).toBe('Browse');
  });
});
