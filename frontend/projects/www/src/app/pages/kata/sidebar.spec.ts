import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Session, type Kata, type Me } from '@katalog/shared';
import { KataSidebar } from './sidebar';

const kata = (started: number, passed: number): Kata => ({
  id: 'k1', owner: 'alice', name: 'go-worker-pool', draft: false, title: 'Worker pool with channels',
  license: 'MIT', languages: ['go'], tools: [], topics: ['concurrency'], difficulty: 'intermediate', estimatedMinutes: 45,
  authors: [{ name: 'Alice Example', url: 'https://alice.example' }], latestVersion: null,
  shortId: '7m3q9xk2', shortUrl: 'https://www.example/k/7m3q9xk2', cloneUrl: '', createdAt: '2026-11-01T00:00:00Z',
  stats: { attemptsStarted: started, attemptsPassed: passed },
});

function render(k: Kata, me: Me | null = null) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set(me);
  const f = TestBed.createComponent(KataSidebar);
  f.componentRef.setInput('kata', k);
  f.detectChanges();
  const el = f.nativeElement as HTMLElement;
  return { f, el, stats: el.querySelector('[data-testid=stats]')!.textContent!.replace(/\s+/g, ' ').trim() };
}

describe('KataSidebar', () => {
  it('Stats with a pass rate: 47 attempts · 19 passed · 40 % pass rate', () => {
    expect(render(kata(47, 19)).stats).toBe('47 attempts · 19 passed · 40 % pass rate');
  });

  it('no pass rate below 5 attempts: 1 of 1 is not 100 %', () => {
    expect(render(kata(1, 1)).stats).toBe('1 attempt · 1 passed');
  });

  it('About: owner, linked author, licence, tech, topic, difficulty, minutes, short URL; never the clone command (it is on the Overview)', () => {
    const { el } = render(kata(0, 0));
    const about = el.querySelectorAll('kt-card')[1];
    expect(about.querySelector('a[href="/alice"]')?.textContent).toBe('@alice');
    expect(about.querySelector('a[href="https://alice.example"]')?.textContent).toBe('Alice Example');
    for (const t of ['MIT', '#concurrency', 'Intermediate', '~45 min']) expect(about.textContent).toContain(t);
    expect(about.querySelector('kt-tech[data-tech="go"]')).toBeTruthy();
    const short = about.querySelector<HTMLAnchorElement>('[data-testid=short-url]')!;
    expect(short.textContent).toBe('k/7m3q9xk2');
    expect(short.getAttribute('href')).toBe('https://www.example/k/7m3q9xk2');
    expect(about.querySelector('kt-copy-command')).toBeNull();
    TestBed.resetTestingModule();
    const signedIn = render(kata(0, 0), { handle: 'bob' } as Me);
    expect(signedIn.el.querySelector('kt-copy-command')).toBeNull();
    expect(signedIn.el.textContent).not.toContain('git clone');
  });

  describe('star', () => {
    const bob = { handle: 'bob' } as Me;
    const url = '/api/v1/katas/alice/go-worker-pool/star';
    const settle = () => new Promise((r) => setTimeout(r));
    const button = (el: HTMLElement) => el.querySelector<HTMLButtonElement>('[data-testid=star] button')!;
    const text = (el: HTMLElement) => el.querySelector('[data-testid=star]')!.textContent!.replace(/\s+/g, ' ').trim();

    it('signed out: the count and a sign-in link, no toggle', () => {
      const { el } = render({ ...kata(0, 0), stars: 12 });
      expect(button(el)).toBeNull();
      expect(text(el)).toContain('★ 12 stars');
      const a = el.querySelector<HTMLAnchorElement>('[data-testid=star] a')!;
      expect(a.textContent).toBe('Sign in to star');
      expect(a.getAttribute('href')).toMatch(/^\/signin\?returnTo=/);
    });

    it('stars with PUT, then unstars with DELETE; the count comes from the answer', async () => {
      const { f, el } = render({ ...kata(0, 0), stars: 12 }, bob);
      const http = TestBed.inject(HttpTestingController);
      expect(button(el).getAttribute('aria-pressed')).toBe('false');
      expect(text(el)).toBe('Star · 12');
      button(el).click();
      f.detectChanges();
      expect(button(el).getAttribute('aria-busy')).toBe('true');
      const put = http.expectOne(url);
      expect(put.request.method).toBe('PUT');
      put.flush({ stars: 13, starred: true });
      await settle();
      f.detectChanges();
      expect(button(el).getAttribute('aria-pressed')).toBe('true');
      expect(text(el)).toBe('Star · 13');
      button(el).click();
      const del = http.expectOne(url);
      expect(del.request.method).toBe('DELETE');
      del.flush({ stars: 12, starred: false });
      await settle();
      f.detectChanges();
      expect(button(el).getAttribute('aria-pressed')).toBe('false');
      expect(text(el)).toBe('Star · 12');
    });

    it('a failure leaves toggle and count as they were and shows the error', async () => {
      const { f, el } = render({ ...kata(0, 0), stars: 3, starred: true }, bob);
      button(el).click();
      TestBed.inject(HttpTestingController).expectOne(url).flush({ error: { code: 'internal', message: 'boom' } }, { status: 500, statusText: 'x' });
      await settle();
      f.detectChanges();
      expect(button(el).getAttribute('aria-pressed')).toBe('true');
      expect(text(el)).toBe('Star · 3');
      expect(el.querySelector('kt-error-alert kt-notice')).toBeTruthy();
    });

    it('refreshes with the kata', () => {
      const { f, el } = render({ ...kata(0, 0), stars: 3 }, bob);
      f.componentRef.setInput('kata', { ...kata(0, 0), stars: 4, starred: true });
      f.detectChanges();
      expect(text(el)).toBe('Star · 4');
      expect(button(el).getAttribute('aria-pressed')).toBe('true');
    });
  });

  it('Open review requests link to the Reviews tab', () => {
    const k = { ...kata(3, 1), stats: { attemptsStarted: 3, attemptsPassed: 1, openReviewRequests: 3 } };
    const a = render(k).el.querySelector<HTMLAnchorElement>('[data-testid=open-reviews] a')!;
    expect(a.textContent?.replace(/\s+/g, ' ').trim()).toBe('3 open review requests');
    expect(a.getAttribute('href')).toBe('/katas/alice/go-worker-pool/reviews');
  });

  // kata-checks design.md Decision 11 (written, not run).
  it('Checked mark: shown when the metadata has checked true, never an outcome or findings', () => {
    const about = render({ ...kata(0, 0), checked: true }).el.querySelectorAll('kt-card')[1];
    const mark = about.querySelector('[data-testid=checked]')!;
    expect(mark.textContent).toContain('Checked');
    expect(mark.textContent).toContain("The instance's automated kata check reviewed this version.");
    expect(mark.querySelector('kt-icon')).toBeTruthy();
    for (const t of ['Flagged', 'Warnings', 'finding']) expect(about.textContent).not.toContain(t);
  });

  it('Not checked: no mark and nothing about kata checks', () => {
    const { el } = render({ ...kata(0, 0), checked: false });
    expect(el.querySelector('[data-testid=checked]')).toBeNull();
    expect(el.textContent).not.toContain('Checked');
  });
});
