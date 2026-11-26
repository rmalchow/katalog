import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Events, type LiveEvent } from '@katalog/shared';
import { AttemptsPage } from './attempts';

const attempt = {
  id: 'a1',
  kata: { owner: 'alice', name: 'go-worker-pool', title: 'Worker pool' },
  version: 'v1.0.0',
  status: 'passed',
  progress: { met: 3, total: 3 },
  lastActivityAt: new Date().toISOString(),
  passedAt: new Date().toISOString(),
};

/** Captures the subscriptions so a test can play the service: match, then refetch. */
type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  const fire = async (e: LiveEvent) => {
    await Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch()));
  };
  return { subs, fire, provider: { provide: Events, useValue: { on: (types: string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } } };
}

async function open(state?: string) {
  const events = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), events.provider] });
  const fixture = TestBed.createComponent(AttemptsPage);
  if (state) fixture.componentRef.setInput('state', state);
  await fixture.whenStable();
  const http = TestBed.inject(HttpTestingController);
  const settle = async () => {
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
  };
  return { fixture, http, settle, events, el: fixture.nativeElement as HTMLElement };
}

describe('AttemptsPage', () => {
  it('requests completed attempts and lists them', async () => {
    const { http, settle, el } = await open('completed');
    const req = http.expectOne((r) => r.url === '/api/v1/attempts');
    expect(req.request.params.get('state')).toBe('completed');
    req.flush({ attempts: [attempt] });
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')?.textContent).toContain('Worker pool');
    expect(el.textContent).toContain('alice/go-worker-pool · v1.0.0');
    const checked = [...el.querySelectorAll('[role=radio][aria-checked=true]')].map((b) => b.textContent?.trim());
    expect(checked).toEqual(['Completed']);
  });

  it('links to /katas when there are no attempts', async () => {
    const { http, settle, el } = await open();
    const req = http.expectOne('/api/v1/attempts');
    expect(req.request.params.has('state')).toBe(false);
    req.flush({ attempts: [] });
    await settle();
    expect(el.textContent).toContain('No attempts yet.');
    expect(el.querySelector('a[href="/katas"]')).toBeTruthy();
  });

  it('says which filter is empty and navigates on a segment click', async () => {
    const { http, settle, el } = await open('open');
    http.expectOne('/api/v1/attempts?state=open').flush({ attempts: [] });
    await settle();
    expect(el.textContent).toContain('No open attempts');
    expect(el.querySelector('a[href="/katas"]')).toBeNull();

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const seg = (label: string) => [...el.querySelectorAll<HTMLButtonElement>('[role=radio]')].find((b) => b.textContent?.trim() === label)!;
    seg('Open').click(); // already selected: no navigation
    expect(navigate).not.toHaveBeenCalled();
    seg('All').click();
    expect(navigate).toHaveBeenLastCalledWith(['/attempts'], { queryParams: { state: null } });
  });

  it('refetches with the filter when an attempt changes, and the attempt leaves the list', async () => {
    const { http, settle, events, el } = await open('open');
    http.expectOne('/api/v1/attempts?state=open').flush({ attempts: [{ ...attempt, status: 'needs_corrections' }] });
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeTruthy();

    const done = events.fire({ type: 'review.posted', attempt: 'a1' });
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeTruthy(); // no loading state meanwhile
    http.expectOne('/api/v1/attempts?state=open').flush({ attempts: [] });
    await done;
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeNull();
    expect(el.textContent).toContain('No open attempts');
  });

  it('keeps the list when a live refetch fails', async () => {
    const { http, settle, events, el } = await open();
    http.expectOne('/api/v1/attempts').flush({ attempts: [attempt] });
    await settle();
    const done = events.fire({ type: 'attempt.updated', attempt: 'a1' });
    http.expectOne('/api/v1/attempts').flush({ error: { code: 'internal', message: 'boom' } }, { status: 500, statusText: 'x' });
    await done;
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeTruthy();
    expect(el.querySelector('[role=alert]')).toBeNull();
  });

  it('leads a row with the language logo, else the kata glyph', async () => {
    const { http, settle, el } = await open();
    const go = { ...attempt, id: 'a2', kata: { ...attempt.kata, languages: ['go'], tools: [] } };
    http.expectOne('/api/v1/attempts').flush({ attempts: [go, attempt] });
    await settle();
    const rows = [...el.querySelectorAll('li')];
    expect(rows[0].querySelector('kt-tech-icon[data-tech="go"]')).toBeTruthy();
    expect(rows[1].querySelector('kt-tech-icon')).toBeNull();
    expect(rows[1].querySelector('kt-icon[media]')).toBeTruthy();
  });
});
