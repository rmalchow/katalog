import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo, type Instance } from '@katalog/shared';
import { HomePage } from './home';

const KATA = {
  id: 'k1', owner: 'katalog', name: 'go-worker-pool', draft: false, title: 'Worker pool with channels',
  summary: 'Jobs and goroutines.', languages: ['go'], topics: ['concurrency'], difficulty: 'intermediate',
  estimatedMinutes: 60, latestVersion: { version: '1.0.0', commit: 'abc', publishedAt: '2026-11-20T10:00:00Z' },
};

function setup(selfSignup: boolean, stats?: Instance['stats']) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(InstanceInfo).instance.set({
    name: 'Katalog Dev', passwordAuth: true, selfSignup, legal: { imprint: '', privacy: '' },
    cliInstall: 'curl -fsSL https://www.katalog.acmealias.org/install.sh | sh', cliVersion: null, installScript: null,
    urls: { public: 'https://www.katalog.acmealias.org', admin: 'https://www.katalog.acmealias.org/admin' },
    stats,
  });
  const fixture = TestBed.createComponent(HomePage);
  fixture.detectChanges();
  const http = TestBed.inject(HttpTestingController);
  const el: HTMLElement = fixture.nativeElement;
  const settle = async () => {
    await new Promise((r) => setTimeout(r));
    fixture.detectChanges();
  };
  return { fixture, http, el, settle };
}

const heroLinks = (el: HTMLElement) =>
  Array.from(el.querySelectorAll('.ctas a')).map((a) => [a.textContent?.trim(), a.getAttribute('href')]);

describe('HomePage', () => {
  it('has one h1 (the claim) and the install command, before any read answers', () => {
    const { el } = setup(true);
    expect(el.querySelectorAll('h1').length).toBe(1);
    expect(el.querySelector('h1')?.textContent).toContain('Learn to code by doing');
    expect(el.querySelector('kt-copy-command')?.textContent).toContain('install.sh');
    expect(el.querySelectorAll('.steps kt-illustration').length).toBe(3);
    expect(el.querySelector('.strip')).toBeNull();
    expect(el.querySelector('.numbers')).toBeNull();
  });

  it('offers browsing and sign-up while sign-up is open', () => {
    const { el } = setup(true);
    expect(heroLinks(el)).toEqual([['Browse katas', '/katas'], ['Create an account', '/signup']]);
    expect(el.querySelector('.join a[href="/signup"]')).not.toBeNull();
  });

  it('offers sign-in and "How it works" while sign-up is closed', () => {
    const { el } = setup(false);
    expect(heroLinks(el)).toEqual([['Browse katas', '/katas'], ['Sign in', '/signin'], ['How it works', '#how']]);
    expect(el.querySelector('#how')?.textContent).toBe('How it works');
    expect(el.querySelector('.join a[href="/signin"]')).not.toBeNull();
    expect(el.querySelector('a[href="/signup"]')).toBeNull();
  });

  it('names the example attempt once to assistive technology', () => {
    const { el } = setup(true);
    expect(el.querySelector('kt-example-attempt #example-attempt-caption')?.textContent).toContain('3 of 4 objectives met');
    expect(el.querySelector('.attempt')?.getAttribute('aria-hidden')).toBe('true');
    expect(el.querySelectorAll('.attempt li.met').length).toBe(3);
  });

  it('shows the newest katas, the languages and their numbers once loaded', async () => {
    const { el, http, settle } = setup(true, { learners: 142 });
    http.expectOne((r) => r.url === '/api/v1/katas' && r.params.get('offset') === '0').flush({ katas: [KATA], total: 68, nextOffset: 6 });
    http.expectOne((r) => r.url === '/api/v1/katas/facets' && r.params.get('field') === 'language')
      .flush({ values: [{ value: 'go', count: 30 }, { value: 'java', count: 20 }, { value: 'python', count: 18 }] });
    await settle();
    expect(el.querySelectorAll('kt-kata-card').length).toBe(1);
    expect(el.querySelector('.strip .hd a')?.textContent).toContain('All 68 katas');
    expect(el.querySelectorAll('.langs a').length).toBe(3);
    expect(el.querySelector('.langs a')?.getAttribute('href')).toBe('/katas?language=go');
    const figures = Array.from(el.querySelectorAll('.numbers div')).map((d) => d.textContent?.replace(/\s+/g, ' ').trim());
    expect(figures).toEqual(['68katas', '3languages', '142learners']);
  });

  it('leaves out the learners without a count and the parts whose read failed, without an error', async () => {
    const { el, http, settle } = setup(true, { learners: null });
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ code: 'internal' }, { status: 500, statusText: 'Server Error' });
    http.expectOne((r) => r.url === '/api/v1/katas/facets').flush({ values: [{ value: 'go', count: 1 }] });
    await settle();
    expect(el.querySelector('.strip')).toBeNull();
    const figures = Array.from(el.querySelectorAll('.numbers div')).map((d) => d.getAttribute('data-key'));
    expect(figures).toEqual(['languages']);
    // The example attempt's objectives say "Errors are reported", so look for error UI, not the word.
    expect(el.querySelector('kt-error-alert, [role=alert]')).toBeNull();
    expect(el.textContent).not.toMatch(/failed|went wrong/i);
  });
});
