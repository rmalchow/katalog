import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Session, type Kata, type KataVersion, type Me } from '@katalog/shared';
import { KataPage } from './kata';

const base = '/api/v1/katas/alice/go-worker-pool';
const objectives = [{ id: 'bounded', title: 'At most N jobs run at the same time', description: 'Bounded.' }];

const kata = (): Kata => ({
  id: 'k1', owner: 'alice', name: 'go-worker-pool', draft: false, title: 'Worker pool with channels',
  summary: 'Bounded concurrency.', license: 'MIT', languages: ['go'], tools: [], topics: ['concurrency'],
  difficulty: 'beginner', estimatedMinutes: 45, authors: [{ name: 'Alice' }], prerequisites: [], objectives,
  suggestedPersona: 'socratic-questioner',
  latestVersion: { version: 'v1.2.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z' },
  cloneUrl: 'https://www.example/git/alice/go-worker-pool.git', createdAt: '2026-11-01T00:00:00Z',
});

const content = (version: string): KataVersion => ({
  ...(kata() as unknown as KataVersion),
  version, commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z',
  objectives: [{ ...objectives[0], checks: ['no more than N goroutines run jobs at once'] }],
  instructions: { learner: '# Build it\n\nUse **channels**.' },
});

// The api's Promise resolves after the flush; let it settle, then render.
async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

async function open(me: Me | null, version?: string, patch: Partial<Kata> = {}) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set(me);
  const fixture = TestBed.createComponent(KataPage);
  fixture.componentRef.setInput('owner', 'alice');
  fixture.componentRef.setInput('name', 'go-worker-pool');
  if (version) fixture.componentRef.setInput('version', version);
  await fixture.whenStable();
  const http = TestBed.inject(HttpTestingController);
  http.expectOne(base).flush({ ...kata(), ...patch });
  http.expectOne(`${base}/versions`).flush({
    versions: [
      { version: 'v1.2.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z', title: 'Worker pool with channels' },
      { version: 'v1.0.0', commit: 'abc1234', publishedAt: '2026-11-10T00:00:00Z', title: 'Worker pool with channels' },
    ],
  });
  await settle(fixture);
  return { fixture, http, el: fixture.nativeElement as HTMLElement };
}

describe('KataPage', () => {
  it('upgrades a fenced block in the instructions to a kt-code-block', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me);
    http.expectOne(`${base}/versions/latest`).flush({
      ...content('v1.2.0'), instructions: { learner: '# Build it\n\n```go\nfunc main() {}\n```\n' },
    });
    http.expectOne(`${base}/attempts`).flush({ started: 0, passed: 0, attempts: [] });
    http.expectOne('/api/v1/attempts').flush({ attempts: [] });
    http.expectOne('/api/v1/personas/katalog/socratic-questioner').flush({
      owner: 'katalog', name: 'socratic-questioner', title: 'S', summary: '', instructions: '', commit: '', cloneUrl: '',
    });
    await settle(fixture);
    expect(el.querySelector('.prose kt-code-block')).toBeTruthy();
  });

  it('one h1: drops the leading title heading, the rest nest as h3 under the h2; prerequisites as a list', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me, undefined, { prerequisites: ['Go basics', 'Channels'] });
    http.expectOne(`${base}/versions/latest`).flush({
      ...content('v1.2.0'), prerequisites: ['Go basics', 'Channels'],
      instructions: { learner: '# Worker pool with channels\n\n## Your task\n\nDo it.', teacher: '# Teacher notes: pool\n\nHint.' },
    });
    http.expectOne(`${base}/attempts`).flush({ started: 0, passed: 0, attempts: [] });
    http.expectOne('/api/v1/attempts').flush({ attempts: [] });
    http.expectOne('/api/v1/personas/katalog/socratic-questioner').flush({
      owner: 'katalog', name: 'socratic-questioner', title: 'S', summary: '', instructions: '', commit: '', cloneUrl: '',
    });
    await settle(fixture);
    expect(el.querySelectorAll('h1')).toHaveLength(1);
    expect(el.querySelector('.prose h4')).toBeNull();
    expect([...el.querySelectorAll('.prose h3')].map((h) => h.textContent)).toEqual(['Your task', 'Teacher notes: pool']);
    expect([...el.querySelectorAll('.prereqs li')].map((li) => li.textContent)).toEqual(['Go basics', 'Channels']);
  });

  it('shows a pill per language and tool, unknown ones as plain text', async () => {
    const { el } = await open(null, undefined, { languages: ['golang'], tools: ['cargo'] });
    const pills = [...el.querySelectorAll('kt-tech')].map((p) => p.textContent?.trim());
    expect(pills).toEqual(['Go', 'cargo']);
    expect(el.querySelector('kt-tech kt-tech-icon[data-tech="go"]')).toBeTruthy();
    expect(el.querySelector('kt-tech kt-tech-icon[data-known="false"]')).toBeTruthy();
  });

  it('signed out: shows metadata and objectives, offers sign-in, requests no content', async () => {
    const { fixture, http, el } = await open(null);
    await fixture.whenStable();
    http.expectNone((r) => r.url.includes('/versions/'));
    http.expectNone('/api/v1/attempts');
    http.verify();
    expect(el.querySelector('h1')?.textContent).toContain('Worker pool with channels');
    expect(el.textContent).toContain('MIT');
    expect(el.textContent).toContain('At most N jobs run at the same time');
    const signin = el.querySelector<HTMLAnchorElement>('a[href^="/signin"]');
    expect(signin?.getAttribute('href')).toBe('/signin?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool');    expect(el.textContent).toContain('Socratic questioner'); // humanised slug: the lookup needs a session
    expect(el.textContent).not.toContain('socratic-questioner');
  });

  it('signed in: loads latest content, renders instructions and checks, links the persona', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me);
    http.expectOne(`${base}/versions/latest`).flush(content('v1.2.0'));
    http.expectOne(`${base}/attempts`).flush({ started: 12, passed: 5, attempts: [] });
    http.expectOne('/api/v1/attempts').flush({ attempts: [] });
    http.expectOne('/api/v1/personas/katalog/socratic-questioner').flush({
      owner: 'katalog', name: 'socratic-questioner', title: 'Socratic questioner', summary: '', instructions: '', commit: '', cloneUrl: '',
    });
    await settle(fixture);
    expect(el.querySelector('.prose strong')?.textContent).toBe('channels');
    expect(el.textContent).toContain('no more than N goroutines run jobs at once');
    const counts = [...el.querySelectorAll('kt-props dd')].map((d) => d.textContent?.trim());
    expect(counts.slice(0, 2)).toEqual(['12', '5']);
    expect(el.textContent).toContain('Started');
    expect(el.textContent).toContain('Socratic questioner');
    const link = el.querySelector<HTMLAnchorElement>('a[href^="/workspaces/new"]');
    expect(link?.getAttribute('href')).toBe('/workspaces/new?persona=katalog%2Fsocratic-questioner');
  });

  it('?version=v1.0.0 loads that version and starts the attempt at it', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me, 'v1.0.0');
    http.expectOne(`${base}/versions/v1.0.0`).flush(content('v1.0.0'));
    http.expectOne(`${base}/attempts`).flush({ started: 0, passed: 0, attempts: [] });
    http.expectOne('/api/v1/attempts').flush({ attempts: [] });
    http.expectOne('/api/v1/personas/katalog/socratic-questioner').flush({}, { status: 404, statusText: 'Not Found' });
    await settle(fixture);

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    expect(el.querySelector<HTMLSelectElement>('select[aria-label=Version]')?.value).toBe('v1.0.0');
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Start attempt'))!.click();
    const req = http.expectOne((r) => r.method === 'POST' && r.url === '/api/v1/attempts');
    expect(req.request.body).toEqual({ kata: 'alice/go-worker-pool', version: 'v1.0.0' });
    req.flush({ id: '0193d1' }, { status: 201, statusText: 'Created' });
    await settle(fixture);
    expect(navigate).toHaveBeenCalledWith(['/attempts', '0193d1']);
  });

  it('404 shows the not-found page', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    TestBed.inject(Session).me.set(null);
    const fixture = TestBed.createComponent(KataPage);
    fixture.componentRef.setInput('owner', 'alice');
    fixture.componentRef.setInput('name', 'nope');
    await fixture.whenStable();
    const http = TestBed.inject(HttpTestingController);
    const notFound = { error: { code: 'not_found', message: 'not found' } };
    http.expectOne('/api/v1/katas/alice/nope').flush(notFound, { status: 404, statusText: 'Not Found' });
    http.expectOne('/api/v1/katas/alice/nope/versions').flush(notFound, { status: 404, statusText: 'Not Found' });
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('h1')?.textContent).toBe('Page not found');
    expect(el.querySelector('a[href="/katas"]')?.textContent).toContain('Browse katas');
  });
});
