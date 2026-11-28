import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { ICON_NAMES, TECH } from '@katalog/shared';
import { KitPage } from './kit';

describe('KitPage', () => {
  it('renders every icon and makes no HTTP request', async () => {
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    const fixture = TestBed.createComponent(KitPage);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('h1')?.textContent).toContain('Kit');
    const text = el.textContent ?? '';
    for (const n of ICON_NAMES) expect(text).toContain(n);
    expect(el.querySelectorAll('[data-testid=icon]').length).toBe(ICON_NAMES.length);
    expect(el.querySelectorAll('kt-combobox').length).toBe(6);
    expect(el.querySelectorAll('kt-heatmap [role=grid]').length).toBe(2);
    expect(el.querySelectorAll('kt-stacked-bars table').length).toBe(1);
    expect(el.querySelectorAll('kt-tag-cloud .cloud > li').length).toBe(13);
    expect(el.querySelector('kt-file-tree[role=tree] [aria-selected=true]')?.getAttribute('href')).toBe('/_kit?file=README.md');
    expect(el.querySelectorAll('kt-file-view').length).toBe(2);
    expect(el.querySelector('kt-connection-hint[role=status]')?.textContent).toContain('Reconnecting…');
    expect(el.querySelectorAll('kt-stepper nav.list [aria-current=step]').length).toBe(1);
    expect(el.querySelectorAll('kt-choice-group fieldset').length).toBe(4);
    expect(el.querySelectorAll('kt-scale [role=radiogroup]').length).toBe(3);
    TestBed.inject(HttpTestingController).verify();
  });

  it('shows every TECH entry as kt-tech in each theme panel', async () => {
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    const fixture = TestBed.createComponent(KitPage);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    for (const m of ['light', 'dark']) {
      const panel = el.querySelector(`[data-theme-scope=${m}]`)!;
      expect(panel.querySelectorAll('kt-tech').length).toBe(TECH.length);
    }
    expect(el.querySelectorAll('.demo-table')[0].querySelectorAll('tbody tr').length).toBe(TECH.length);
    expect(el.querySelectorAll('[data-testid=tech-fallback] kt-tech, [data-testid=tech-fallback] kt-tech-icon').length).toBe(3) // pill, its own icon, standalone icon;
    TestBed.inject(HttpTestingController).verify();
  });

  it('renders the code blocks section without an api request', async () => {
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()],
    });
    const fixture = TestBed.createComponent(KitPage);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelectorAll('kt-code-block').length).toBeGreaterThanOrEqual(13); // 9 samples + prose 1 + setup 1 + 2 theme panels
    expect(el.querySelectorAll('.demo-table')[2].querySelectorAll('tbody tr').length).toBe(12);
    TestBed.inject(HttpTestingController).verify();
  });
});
