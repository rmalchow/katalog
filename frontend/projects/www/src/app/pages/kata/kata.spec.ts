import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Events, Session, type Kata, type KataVersion, type LiveEvent, type Me, type RepoFile, type RepoTree } from '@katalog/shared';
import { routes } from '../../app.routes';

const base = '/api/v1/katas/alice/go-worker-pool';
const objectives = [{ id: 'bounded', title: 'At most N jobs run at the same time', description: 'Bounded.' }];

const kata = (): Kata => ({
  id: 'k1', owner: 'alice', name: 'go-worker-pool', draft: false, title: 'Worker pool with channels',
  summary: 'Bounded concurrency.', license: 'MIT', languages: ['go'], tools: [], topics: ['concurrency'],
  difficulty: 'beginner', estimatedMinutes: 45, authors: [{ name: 'Alice' }], prerequisites: [], objectives,
  suggestedPersona: 'socratic-questioner',
  latestVersion: { version: 'v1.2.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z' },
  shortId: '7m3q9xk2', shortUrl: 'https://www.example/k/7m3q9xk2',
  cloneUrl: 'https://www.example/git/alice/go-worker-pool.git', createdAt: '2026-11-01T00:00:00Z',
  stats: { attemptsStarted: 12, attemptsPassed: 5 },
});

const content = (version: string): KataVersion => ({
  ...(kata() as unknown as KataVersion),
  version, commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z',
  objectives: [{ ...objectives[0], checks: ['no more than N goroutines run jobs at once'] }],
  instructions: { learner: '# Build it\n\nUse **channels**.' },
});

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
/** A stand-in for `Events`: `emit` runs the refetch of every subscription the event matches. */
function fakeEvents() {
  const subs: Sub[] = [];
  return {
    provider: { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    emit: (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch())),
  };
}

// The api's Promise resolves after the flush; let it settle, then render.
async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

const NOT_FOUND = { error: { code: 'not_found', message: 'not found' } };
/** Answers the Overview's README request: 404 (none) or a file. */
function readme(http: HttpTestingController, kbase = base, content?: string, url = `${kbase}/files/README.md`) {
  const r = http.expectOne(url);
  if (content === undefined) r.flush(NOT_FOUND, { status: 404, statusText: 'Not Found' });
  else r.flush({ path: 'README.md', ref: 'v1.2.0', commit: '5c0ffee', size: content.length, kind: 'file', content });
}

const VERSIONS = [
  { version: 'v1.2.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z', title: 'Worker pool with channels' },
  { version: 'v1.0.0', commit: 'abc1234', publishedAt: '2026-11-10T00:00:00Z', title: 'Worker pool with channels' },
];

/** Navigates the app's real routes (parent + tab child) and answers the kata and its versions. */
async function open(me: Me | null, url = '/katas/alice/go-worker-pool', patch: Partial<Kata> = {}, versions = VERSIONS, asked?: string) {
  const ev = fakeEvents();
  TestBed.configureTestingModule({
    providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting(), ev.provider],
  });
  TestBed.inject(Session).me.set(me);
  const harness = await RouterTestingHarness.create();
  await harness.navigateByUrl(url);
  const fixture = harness.fixture;
  const http = TestBed.inject(HttpTestingController);
  const k = { ...kata(), ...patch };
  const kbase = asked ?? `/api/v1/katas/${k.owner}/${k.name}`;
  http.expectOne(kbase).flush(k);
  http.expectOne(`${kbase}/versions`).flush({ versions });
  await settle(fixture);
  return { ev, fixture, http, el: fixture.nativeElement as HTMLElement, router: TestBed.inject(Router) };
}

describe('KataPage', () => {
  it('shows the short link without scheme on Overview and Files; copy writes the full URL; no /k route', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const { fixture, http, el, router } = await open({ handle: 'bob' } as Me, '/katas/alice/go-worker-pool/files');
    http.match(() => true);
    expect(el.querySelector('[data-testid=short-url]')?.textContent).toBe('k/7m3q9xk2');
    (el.querySelector('.short button') as HTMLButtonElement).click();
    await settle(fixture);
    expect(writeText).toHaveBeenCalledWith('https://www.example/k/7m3q9xk2');
    expect(el.querySelector('.short button')?.getAttribute('aria-label')).toBe('Copied');
    await router.navigateByUrl('/katas/alice/go-worker-pool');
    http.match(() => true);
    await settle(fixture);
    expect(el.querySelector('[data-testid=short-url]')?.textContent).toBe('k/7m3q9xk2');
    expect(router.config.some((r) => r.path === 'k' || r.path?.startsWith('k/'))).toBe(false);
  });

  it('upgrades a fenced block in the instructions to a kt-code-block', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me);
    http.expectOne(`${base}/versions/latest`).flush({
      ...content('v1.2.0'), instructions: { learner: '# Build it\n\n```go\nfunc main() {}\n```\n' },
    });
    readme(http);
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
    readme(http);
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
    expect(el.querySelector('[data-testid=summary]')?.textContent).toBe('Bounded concurrency.');
    // The three sections stay, saying why they are empty; no README request (the files api answers 401).
    const sections = [...el.querySelectorAll('.content kt-section')].slice(0, 3);
    expect(sections.map((x) => x.querySelector('h2')?.textContent?.trim())).toEqual(['Clone', 'Summary', 'README']);
    expect(sections[0].textContent).toContain('Sign in to clone the repository.');
    expect(el.querySelector('kt-copy-command')).toBeNull();
    expect(el.textContent).toContain('MIT');
    expect(el.textContent).toContain('At most N jobs run at the same time');
    const signin = el.querySelector<HTMLAnchorElement>('a[href^="/signin"]');
    expect(signin?.getAttribute('href')).toBe('/signin?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool');    expect(el.textContent).toContain('Socratic questioner'); // humanised slug: the lookup needs a session
    expect(el.textContent).not.toContain('socratic-questioner');
    const aside = el.querySelector('aside kt-kata-sidebar')!;
    expect([...aside.querySelectorAll('kt-card h2')].map((h) => h.textContent?.trim())).toEqual(['Stats', 'About']);
    expect(aside.textContent).toContain('12 attempts');
    expect(aside.textContent).toContain('@alice');
    expect(aside.querySelector('kt-copy-command')).toBeNull(); // the repository answers signed-out visitors 401
  });

  it('tab row: Overview current, Files a link; version control enabled on both; no metadata badges in the header', async () => {
    const { fixture, http, el, router } = await open({ handle: 'bob' } as Me);
    http.match(() => true);
    const tabs = () => [...el.querySelectorAll<HTMLAnchorElement>('kt-subnav a')];
    expect(tabs().map((a) => a.textContent?.trim())).toEqual(['Overview', 'Files', 'Reviews']);
    expect(tabs()[0].getAttribute('aria-current')).toBe('page');
    const select = () => el.querySelector<HTMLSelectElement>('select[aria-label=Version]')!;
    expect(select().disabled).toBe(false);
    expect(select().hasAttribute('aria-describedby')).toBe(false);
    const header = el.querySelector('kt-page header')!;
    expect(header.querySelector('kt-tech, kt-badge, [data-testid=short-url]')).toBeNull();
    expect(header.textContent).not.toContain('MIT');
    // The summary leaves the header for the Overview, above the instructions.
    expect(header.textContent).not.toContain('Bounded concurrency.');
    const summary = el.querySelector('[data-testid=summary]')!;
    expect(summary.textContent).toBe('Bounded concurrency.');
    // Clone, Summary, README first, in this order (kata-settings-tab design.md Decision 4).
    const sections = [...el.querySelectorAll('.content kt-section')];
    expect(sections.slice(0, 3).map((x) => x.querySelector('h2')?.textContent?.trim())).toEqual(['Clone', 'Summary', 'README']);
    expect(sections[1].contains(summary)).toBe(true);
    // The selected version's published date and commit stay on the Overview.
    // page-header-band: the author is linked in that line; profile-crumbs: the breadcrumb is `Katas / <name> / <Tab>`.
    expect(el.querySelector('[data-testid=version-meta]')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('by @alice · v1.2.0 · published 2026-11-20 · commit 5c0ffee');
    expect(el.querySelector('[data-testid=version-meta] a')?.getAttribute('href')).toBe('/alice');
    const crumbs = () => [...el.querySelectorAll('nav[aria-label=Breadcrumb] li')].map((li) => [li.textContent?.trim(), li.querySelector('a')?.getAttribute('href') ?? null]);
    expect(crumbs()).toEqual([['Katas', '/katas'], ['go-worker-pool', '/katas/alice/go-worker-pool'], ['Overview', null]]);
    expect(header.querySelector('.lock, #kata-version-lock')).toBeNull();
    expect(el.querySelector('.lede')).toBeNull(); // no empty lede row under the title
    // The content comes first in the DOM, the sidebar after it (phone order without CSS reordering).
    const layout = el.querySelector('kt-page .frame')!;
    expect([...layout.children].map((c) => c.className)).toEqual(['head', 'tabs', 'aside', 'body']);
    expect(layout.querySelector('.tabs kt-subnav')).toBeTruthy();
    expect(layout.querySelector('.aside aside kt-kata-sidebar')).toBeTruthy();
    // The clone command: full width on the Overview, not in the About card.
    expect(el.querySelector('.content [data-testid=clone] kt-copy-command')?.textContent).toContain('git clone https://www.example/git/alice/go-worker-pool.git');
    expect(el.querySelector('aside kt-copy-command')).toBeNull();

    await router.navigateByUrl('/katas/alice/go-worker-pool/files');
    http.match(() => true);
    await settle(fixture);
    expect(tabs()[1].getAttribute('aria-current')).toBe('page');
    expect(crumbs()).toEqual([['Katas', '/katas'], ['go-worker-pool', '/katas/alice/go-worker-pool'], ['Files', null]]);
    expect(select().disabled).toBe(false);
    expect([...el.querySelectorAll('button')].some((b) => b.textContent?.includes('Start attempt'))).toBe(true);
    expect(el.querySelector('aside [data-testid=short-url]')).toBeTruthy();
    // colour-accents: the header is tinted in the lead technology with its tile, "Start attempt" is ember.
    expect(el.querySelector('kt-page')?.classList.contains('tinted')).toBe(true);
    expect(el.querySelector('kt-page .head kt-tech-tile')?.getAttribute('data-tech')).toBe('go');
    expect([...el.querySelectorAll('button')].find((b) => b.textContent?.includes('Start attempt'))?.getAttribute('data-tone')).toBe('ember');
  });

  it('signed in: loads latest content, renders instructions and checks, links the persona', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me);
    http.expectOne(`${base}/versions/latest`).flush(content('v1.2.0'));
    readme(http);
    http.expectOne('/api/v1/attempts').flush({ attempts: [] });
    http.expectOne('/api/v1/personas/katalog/socratic-questioner').flush({
      owner: 'katalog', name: 'socratic-questioner', title: 'Socratic questioner', summary: '', instructions: '', commit: '', cloneUrl: '',
    });
    await settle(fixture);
    expect(el.querySelector('.prose strong')?.textContent).toBe('channels');
    expect(el.textContent).toContain('no more than N goroutines run jobs at once');
    http.expectNone(`${base}/attempts`); // the counts come with the kata detail
    expect(el.querySelector('[data-testid=stats]')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('12 attempts · 5 passed · 42 % pass rate');
    expect(el.textContent).toContain('Socratic questioner');
    const link = el.querySelector<HTMLAnchorElement>('a[href^="/bob/workspaces/new"]');
    expect(link?.getAttribute('href')).toBe('/bob/workspaces/new?persona=katalog%2Fsocratic-questioner');
  });

  it('?version=v1.0.0 loads that version and starts the attempt at it', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me, '/katas/alice/go-worker-pool?version=v1.0.0');
    http.expectOne(`${base}/versions/v1.0.0`).flush(content('v1.0.0'));
    http.expectOne('/api/v1/attempts').flush({ attempts: [] });
    http.expectOne('/api/v1/personas/katalog/socratic-questioner').flush({}, { status: 404, statusText: 'Not Found' });
    await settle(fixture);

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    expect(el.querySelector<HTMLSelectElement>('select[aria-label=Version]')?.value).toBe('v1.0.0');
    expect(el.querySelector('[data-testid=version-meta]')?.textContent).toContain('commit abc1234');
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Start attempt'))!.click();
    const req = http.expectOne((r) => r.method === 'POST' && r.url === '/api/v1/attempts');
    expect(req.request.body).toEqual({ kata: 'alice/go-worker-pool', version: 'v1.0.0' });
    req.flush({ id: '0193d1' }, { status: 201, statusText: 'Created' });
    await settle(fixture);
    expect(navigate).toHaveBeenCalledWith(['/attempts', '0193d1']);
  });

  it('404 shows the not-found page', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()] });
    TestBed.inject(Session).me.set(null);
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/katas/alice/nope');
    const http = TestBed.inject(HttpTestingController);
    const notFound = { error: { code: 'not_found', message: 'not found' } };
    http.expectOne('/api/v1/katas/alice/nope').flush(notFound, { status: 404, statusText: 'Not Found' });
    http.expectOne('/api/v1/katas/alice/nope/versions').flush(notFound, { status: 404, statusText: 'Not Found' });
    await settle(harness.fixture);
    const el = harness.fixture.nativeElement as HTMLElement;
    expect(el.querySelector('h1')?.textContent).toBe('Page not found');
    expect(el.querySelector('a[href="/katas"]')?.textContent).toContain('Browse katas');
  });

});

const ENTRIES: RepoTree['entries'] = [
  { path: 'README.md', size: 1840, kind: 'file' },
  { path: 'TEACHER.md', size: 2210, kind: 'file' },
  { path: 'docs/diagram.png', size: 48211, kind: 'file' },
  { path: 'internal/queue/queue.go', size: 300, kind: 'file' },
  { path: 'pool.go', size: 734, kind: 'file' },
];
const tree = (ref = 'v1.2.0', entries = ENTRIES): RepoTree => ({ ref, commit: ref === 'main' ? 'beef' : '5c0ffee', entries });
const file = (path: string, more: Partial<RepoFile> = {}, ref = 'v1.2.0'): RepoFile => ({
  path, ref, commit: '5c0ffee', size: 734, kind: 'file', content: 'package pool\n', ...more,
});
const draft: Partial<Kata> = { name: 'rust-lifetimes', draft: true, title: '', summary: '', latestVersion: null, objectives: [], stats: { attemptsStarted: 0, attemptsPassed: 0, openReviewRequests: 0 } };
const dbase = '/api/v1/katas/alice/rust-lifetimes';

describe('KataPage Files', () => {
  it('Browse to a file: README.md first, a file link carries the version, the file shows as Go', async () => {
    const { fixture, http, el, router } = await open({ handle: 'bob' } as Me, '/katas/alice/go-worker-pool/files');
    const t = http.expectOne(`${base}/tree`);
    expect(t.request.params.has('ref')).toBe(false); // the api's default: the latest version
    t.flush(tree());
    http.expectNone(`${base}/versions/latest`); // Overview content is not loaded on Files
    await settle(fixture);
    http.expectOne(`${base}/files/README.md?ref=v1.2.0`).flush(file('README.md', { content: '# Pool' }));
    await settle(fixture);
    expect(el.querySelector('kt-subnav a[aria-current=page]')?.textContent).toBe('Files');
    expect(el.querySelector('[role=tree] [aria-selected=true]')?.getAttribute('data-path')).toBe('README.md');

    const link = el.querySelector<HTMLAnchorElement>('a[data-path="pool.go"]')!;
    expect(link.getAttribute('href')).toBe('/katas/alice/go-worker-pool/files/pool.go?version=v1.2.0');
    link.click();
    await settle(fixture);
    expect(router.url).toBe('/katas/alice/go-worker-pool/files/pool.go?version=v1.2.0');
    http.expectOne(`${base}/files/pool.go?ref=v1.2.0`).flush(file('pool.go'));
    await settle(fixture);
    expect(el.querySelector('kt-file-view kt-code-block .label')?.textContent).toBe('Go');
    expect(el.querySelectorAll('kt-file-view .kt-code-line').length).toBeGreaterThan(0);
  });

  it('Linked file in a folder: the folders on its way are expanded and it is selected and shown', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me, '/katas/alice/go-worker-pool/files/internal/queue/queue.go');
    http.expectOne(`${base}/tree`).flush(tree());
    await settle(fixture);
    http.expectOne(`${base}/files/internal/queue/queue.go?ref=v1.2.0`).flush(file('internal/queue/queue.go', { content: 'package queue\n' }));
    await settle(fixture);
    expect(el.querySelector('[data-path="internal"]')?.getAttribute('aria-expanded')).toBe('true');
    expect(el.querySelector('[data-path="internal/queue"]')?.getAttribute('aria-expanded')).toBe('true');
    expect(el.querySelector('[data-path="internal/queue/queue.go"]')?.getAttribute('aria-selected')).toBe('true');
    expect(el.querySelector('kt-file-view .tab')?.textContent?.trim()).toBe('queue.go');
    expect(el.querySelector('kt-file-view .size')?.getAttribute('title')).toBe('internal/queue/queue.go');
  });

  it('Markdown file: rendered, with a control switching to its source', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me, '/katas/alice/go-worker-pool/files/TEACHER.md');
    http.expectOne(`${base}/tree`).flush(tree());
    await settle(fixture);
    http.expectOne(`${base}/files/TEACHER.md?ref=v1.2.0`).flush(file('TEACHER.md', { content: '# Teacher\n\nHints **here**.' }));
    await vi.waitFor(() => expect(el.querySelector('kt-file-view .prose strong')?.textContent).toBe('here'), { timeout: 10_000 });
    [...el.querySelectorAll<HTMLButtonElement>('kt-file-view [role=tab]')].find((b) => b.textContent?.trim() === 'Source')!.click();
    await settle(fixture);
    expect(el.querySelector('kt-file-view kt-code-block')?.textContent).toContain('Hints **here**.');
  });

  it('Binary file: name and size, why it is not shown, the clone command', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me, '/katas/alice/go-worker-pool/files/docs/diagram.png');
    http.expectOne(`${base}/tree`).flush(tree());
    await settle(fixture);
    http.expectOne(`${base}/files/docs/diagram.png?ref=v1.2.0`).flush(file('docs/diagram.png', { size: 48211, content: undefined, binary: true }));
    await settle(fixture);
    expect(el.querySelector('kt-file-view .tab')?.textContent?.trim()).toBe('diagram.png');
    expect(el.querySelector('kt-file-view .size')?.textContent).toBe('47 KB');
    expect(el.querySelector('[data-testid=unshown]')?.textContent).toContain('cannot be shown');
    expect(el.querySelector('[data-testid=unshown] kt-copy-command')?.textContent).toContain('git clone https://www.example/git/alice/go-worker-pool.git');
  });

  it('Work in progress: main is offered on Files only and selecting it shows the tree and file of main', async () => {
    const { fixture, http, el, router } = await open({ handle: 'alice' } as Me, '/katas/alice/go-worker-pool/files/pool.go');
    http.expectOne(`${base}/tree`).flush(tree());
    await settle(fixture);
    http.expectOne(`${base}/files/pool.go?ref=v1.2.0`).flush(file('pool.go'));
    await settle(fixture);
    const select = el.querySelector<HTMLSelectElement>('select[aria-label=Version]')!;
    expect([...select.options].map((o) => o.textContent?.trim())).toEqual(['v1.2.0 (latest)', 'v1.0.0', 'main (unpublished)']);
    expect(el.querySelector('kt-subnav a')?.getAttribute('href')).toBe('/katas/alice/go-worker-pool');

    select.value = 'main';
    select.dispatchEvent(new Event('change'));
    await settle(fixture);
    expect(router.url).toBe('/katas/alice/go-worker-pool/files/pool.go?version=main');
    http.expectOne(`${base}/tree?ref=main`).flush(tree('main', [...ENTRIES, { path: 'worker.go', size: 10, kind: 'file' }]));
    await settle(fixture);
    http.expectOne(`${base}/files/pool.go?ref=main`).flush(file('pool.go', { content: 'package pool // wip\n' }, 'main'));
    await settle(fixture);
    expect(el.querySelector('[data-path="worker.go"]')).toBeTruthy();
    expect(el.querySelector('kt-file-view kt-code-block')?.textContent).toContain('// wip');
    expect(el.querySelector('a[data-path="pool.go"]')?.getAttribute('href')).toBe('/katas/alice/go-worker-pool/files/pool.go?version=main');
    // The Overview tab has no `main`: its link drops it.
    expect(el.querySelector('kt-subnav a')?.getAttribute('href')).toBe('/katas/alice/go-worker-pool');
    expect(el.textContent).not.toContain('Start attempt');
  });

  it('Signed out: offers sign-in and requests no tree', async () => {
    const { fixture, http, el } = await open(null, '/katas/alice/go-worker-pool/files');
    await settle(fixture);
    http.expectNone((r) => r.url.includes('/tree') || r.url.includes('/files/'));
    expect(el.querySelector('a[href^="/signin"]')?.getAttribute('href')).toBe('/signin?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool%2Ffiles');
    expect(el.querySelector('kt-file-tree')).toBeNull();
  });

  it('Agent pushes to the draft: the new file appears on kata.updated; a version view ignores it', async () => {
    const { ev, fixture, http, el } = await open({ handle: 'alice' } as Me, '/katas/alice/rust-lifetimes/files', draft, []);
    http.expectOne(`${dbase}/tree`).flush(tree('main', [{ path: 'README.md', size: 10, kind: 'file' }]));
    await settle(fixture);
    http.expectOne(`${dbase}/files/README.md?ref=main`).flush(file('README.md', { content: '# Lifetimes' }, 'main'));
    await settle(fixture);

    await ev.emit({ type: 'kata.updated', kata: 'alice/other' });
    http.expectNone(`${dbase}/tree`);
    const done = ev.emit({ type: 'kata.updated', kata: 'alice/rust-lifetimes' });
    http.expectOne(`${dbase}/tree`).flush(tree('main', [{ path: 'README.md', size: 10, kind: 'file' }, { path: 'src/lib.rs', size: 20, kind: 'file' }]));
    await done;
    await settle(fixture);
    http.expectOne(`${dbase}/files/README.md?ref=main`).flush(file('README.md', { content: '# Lifetimes' }, 'main'));
    await settle(fixture);
    expect(el.querySelector('[data-path="src"]')).toBeTruthy();
  });

  it('a version view refreshes on kata.version.published, not on kata.updated', async () => {
    const { ev, fixture, http } = await open({ handle: 'alice' } as Me, '/katas/alice/go-worker-pool/files');
    http.expectOne(`${base}/tree`).flush(tree());
    await settle(fixture);
    http.expectOne(`${base}/files/README.md?ref=v1.2.0`).flush(file('README.md'));
    await ev.emit({ type: 'kata.updated', kata: 'alice/go-worker-pool' });
    http.expectNone(`${base}/tree`);
    void ev.emit({ type: 'kata.version.published', kata: 'alice/go-worker-pool' });
    http.expectOne(`${base}/tree`);
    http.expectOne(base); // the version control learns the new version
  });

  it('Owner opens a draft: marked, tabs with Settings, opens on Files; Overview: Clone, empty Summary, empty README, nothing else', async () => {
    const { fixture, http, el, router } = await open({ handle: 'alice' } as Me, '/katas/alice/rust-lifetimes', draft, []);
    await settle(fixture);
    expect(router.url).toBe('/katas/alice/rust-lifetimes/files');
    http.expectNone(`${dbase}/versions/latest`);
    http.match(`${dbase}/files/README.md`); // asked for before the redirect to Files; answered on the Overview below
    const t = http.expectOne(`${dbase}/tree`);
    expect(t.request.params.has('ref')).toBe(false); // a draft's default is main
    t.flush(tree('main', [{ path: 'src/lib.rs', size: 20, kind: 'file' }]));
    await settle(fixture);
    expect(el.querySelector('kt-badge')?.textContent).toContain('Draft');
    const tabs = [...el.querySelectorAll<HTMLAnchorElement>('kt-subnav a')];
    expect(tabs.map((a) => a.textContent?.trim())).toEqual(['Overview', 'Files', 'Reviews', 'Settings']);
    expect(tabs[1].getAttribute('aria-current')).toBe('page');
    expect(el.querySelector('aside [data-testid=stats]')?.textContent).toContain('0 attempts');
    expect(el.querySelector('aside [data-testid=short-url]')).toBeTruthy();
    expect(el.textContent).not.toContain('Publish this draft');
    expect(el.querySelector('kt-danger-zone')).toBeNull();
    expect(el.textContent).not.toContain('Start attempt');
    expect(el.querySelector('[data-path="src"]')).toBeTruthy();

    await router.navigateByUrl('/katas/alice/rust-lifetimes');
    await settle(fixture);
    expect(router.url).toBe('/katas/alice/rust-lifetimes');
    http.expectNone((r) => r.url.includes('/versions/'));
    readme(http, dbase); // the api's default ref: main for a draft
    await settle(fixture);
    const sections = [...el.querySelectorAll('.content kt-section')];
    expect(sections.map((x) => x.querySelector('h2')?.textContent?.trim())).toEqual(['Clone', 'Summary', 'README']);
    expect(sections[0].querySelector('kt-copy-command')?.textContent).toContain('git clone https://www.example/git/alice/go-worker-pool.git');
    expect(el.querySelector('[data-testid=summary-empty]')?.textContent).toBe('No summary yet.');
    expect(el.querySelector('[data-testid=readme-empty]')?.textContent).toBe('No README yet.');
    expect(el.textContent).not.toContain('Publish this draft');
    expect(el.textContent).not.toContain('git tag v1.0.0');

    await router.navigateByUrl('/katas/alice/rust-lifetimes/reviews');
    await settle(fixture);
    for (const state of ['open', 'answered']) {
      http.expectOne((r) => r.url.startsWith(`${dbase}/review-requests`) && r.url.includes(`state=${state}`)).flush({ items: [], next: null });
    }
    await settle(fixture);
    expect(el.querySelector('[data-testid=reviews-empty]')?.textContent).toContain('No review requests yet');
    expect(el.textContent).not.toContain('Publish this draft');
    expect(el.querySelector('kt-danger-zone')).toBeNull();
  });

  it('README: rendered on the Overview at the selected version; instructions that are the README get no section of their own', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me, '/katas/alice/go-worker-pool?version=v1.0.0');
    http.expectOne(`${base}/versions/v1.0.0`).flush({ ...content('v1.0.0'), instructions: { learner: '# Build it\n\nUse **channels**.' } });
    readme(http, base, '# Build it\n\nUse **channels**.\n', `${base}/files/README.md?ref=v1.0.0`);
    http.match(() => true);
    await settle(fixture);
    expect(el.querySelector('[data-testid=readme] .prose strong')?.textContent).toBe('channels');
    expect(el.querySelector('[data-testid=instructions]')).toBeNull();
  });

  it('README too large: says so in place of the README', async () => {
    const { fixture, http, el } = await open({ handle: 'bob' } as Me);
    http.expectOne(`${base}/files/README.md`).flush({ path: 'README.md', ref: 'v1.2.0', commit: '5c0ffee', size: 2 << 20, kind: 'file', tooLarge: true });
    http.match(() => true);
    await settle(fixture);
    expect(el.querySelector('[data-testid=readme-unshown]')?.textContent).toContain('too large');
  });

  it('Reviews tab: label with the open count, lists open then answered, version control disabled with a note', async () => {
    const { fixture, http, el, router } = await open({ handle: 'alice' } as Me, '/katas/alice/go-worker-pool', { stats: { attemptsStarted: 1, attemptsPassed: 0, openReviewRequests: 2 } });
    http.match(() => true);
    const item = (id: string, learner: string, message: string) => ({
      id, state: 'open', message, createdAt: '2026-11-27T10:00:00Z', closedAt: null, learner,
      attempt: { id: `a-${id}`, name: `go-worker-pool-${id}` }, submission: { id: `s-${id}`, number: 2 },
      kata: { owner: 'alice', name: 'go-worker-pool', title: 'T' },
    });
    expect([...el.querySelectorAll('kt-subnav a')].map((a) => a.textContent?.trim())).toEqual(['Overview', 'Files', 'Reviews (2)', 'Settings']);
    expect(el.querySelector('aside [data-testid=open-reviews]')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('2 open review requests');
    await router.navigateByUrl('/katas/alice/go-worker-pool/reviews');
    await settle(fixture);
    http.expectOne((r) => r.url.includes('state=open')).flush({ items: [item('1', 'bob', 'Is it idiomatic?'), item('2', 'dave', '')], next: null });
    http.expectOne((r) => r.url.includes('state=answered')).flush({ items: [{ ...item('3', 'carol', ''), state: 'answered', closedAt: '2026-11-28T10:00:00Z' }], next: null });
    await settle(fixture);
    const rows = [...el.querySelectorAll('.content li')].map((li) => li.textContent?.replace(/\s+/g, ' '));
    expect(rows[0]).toContain('@bob');
    expect(rows[0]).toContain('Is it idiomatic?');
    expect(rows[1]).toContain('@dave');
    expect(rows[2]).toContain('@carol');
    expect(el.querySelector('select[aria-label=Version]')?.hasAttribute('disabled')).toBe(true);
    expect(el.querySelector('#kata-version-lock')?.textContent).toContain('Reviews cover every version');
    expect([...el.querySelectorAll('button')].some((b) => b.textContent?.includes('Start attempt'))).toBe(true);
  });

  it('Reviews tab signed out: offers sign-in, requests no review requests', async () => {
    const { fixture, http, el } = await open(null, '/katas/alice/go-worker-pool/reviews');
    await settle(fixture);
    http.expectNone((r) => r.url.includes('review-requests'));
    expect(el.textContent).toContain('Sign in to see review requests');
  });

  it('Empty draft: says nothing has been pushed yet and shows the clone command', async () => {
    const { fixture, http, el } = await open({ handle: 'alice' } as Me, '/katas/alice/rust-lifetimes/files', draft, []);
    http.expectOne(`${dbase}/tree`).flush({ ref: 'main', commit: null, entries: [] });
    await settle(fixture);
    expect(el.textContent).toContain('Nothing pushed yet');
    expect(el.querySelector('kt-file-tree')).toBeNull();
    expect(el.querySelectorAll('kt-copy-command').length).toBeGreaterThan(0);
    http.expectNone((r) => r.url.includes('/files/'));
  });

  describe('Settings tab', () => {
    const alice = { handle: 'alice' } as Me;
    const unlock = async (f: { whenStable(): Promise<unknown> }, el: HTMLElement, name: string) => {
      const box = el.querySelector<HTMLInputElement>('kt-danger-zone input')!;
      box.value = name;
      box.dispatchEvent(new Event('input'));
      await settle(f);
    };
    const button = (el: HTMLElement, text: string) =>
      [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === text) as HTMLButtonElement | undefined;
    const typeName = async (f: { whenStable(): Promise<unknown> }, el: HTMLElement, name: string) => {
      const input = el.querySelector<HTMLInputElement>('input[name=newName]')!;
      input.value = name;
      input.dispatchEvent(new Event('input'));
      await settle(f);
    };
    const headings = (el: HTMLElement) => [...el.querySelectorAll('.content kt-section h2')].map((h) => h.textContent?.trim());

    it('published kata: General with visibility and rename, no publish steps, no danger zone; version control disabled', async () => {
      const { fixture, http, el } = await open(alice, '/katas/alice/go-worker-pool/settings');
      http.match(() => true);
      await settle(fixture);
      const tabs = [...el.querySelectorAll<HTMLAnchorElement>('kt-subnav a')];
      expect(tabs.map((a) => a.textContent?.trim())).toEqual(['Overview', 'Files', 'Reviews', 'Settings']);
      expect(tabs[3].getAttribute('aria-current')).toBe('page');
      expect(headings(el)).toEqual(['Checks', 'General']);
      expect(el.querySelector('kt-danger-zone')).toBeNull();
      expect(button(el, 'Make private')).toBeTruthy();
      expect(button(el, 'Rename')).toBeTruthy();
      expect(el.querySelector('select[aria-label=Version]')?.hasAttribute('disabled')).toBe(true);
      expect(el.querySelector('#kata-version-lock')?.textContent).toContain('Settings cover every version');
    });

    it('draft: Publish this draft, General with rename only, then the danger zone', async () => {
      const { fixture, http, el } = await open(alice, '/katas/alice/rust-lifetimes/settings', draft, []);
      http.match(() => true);
      await settle(fixture);
      expect(headings(el)).toEqual(['Publish this draft', 'Checks', 'General', 'Danger zone']);
      expect(el.querySelector('[data-testid=check-first]')?.textContent).toContain('katalog kata check');
      const commands = [...el.querySelectorAll('.content kt-copy-command')].map((c) => c.textContent);
      expect(commands.some((c) => c?.includes('git clone https://www.example/git/alice/go-worker-pool.git'))).toBe(true);
      expect(commands.some((c) => c?.includes('git tag v1.0.0 && git push origin v1.0.0'))).toBe(true);
      expect(button(el, 'Make private')).toBeUndefined();
      expect(button(el, 'Rename')).toBeTruthy();
    });

    it('Rename: sends the name and shows the Settings tab at the new address', async () => {
      const { fixture, http, el, router } = await open(alice, '/katas/alice/go-worker-pool/settings');
      http.match(() => true);
      await settle(fixture);
      await typeName(fixture, el, 'go-bounded-workers');
      button(el, 'Rename')!.click();
      const r = http.expectOne((q) => q.method === 'PATCH');
      expect(r.request.url).toBe(base);
      expect(r.request.body).toEqual({ name: 'go-bounded-workers' });
      r.flush({ ...kata(), name: 'go-bounded-workers' });
      await settle(fixture);
      expect(router.url).toBe('/katas/alice/go-bounded-workers/settings');
      http.match(() => true);
    });

    it('Name taken: says so and keeps the address', async () => {
      const { fixture, http, el, router } = await open(alice, '/katas/alice/go-worker-pool/settings');
      http.match(() => true);
      await settle(fixture);
      await typeName(fixture, el, 'other');
      button(el, 'Rename')!.click();
      http.expectOne((q) => q.method === 'PATCH').flush(
        { error: { code: 'repository_exists', message: 'exists' } }, { status: 409, statusText: 'Conflict' });
      await settle(fixture);
      expect(el.querySelector('.content')?.textContent).toContain('This name is taken.');
      expect(router.url).toBe('/katas/alice/go-worker-pool/settings');
    });

    it('Make private: asks for confirmation, sends the visibility, marks the kata and offers making it readable', async () => {
      const { fixture, http, el } = await open(alice, '/katas/alice/go-worker-pool/settings');
      http.match(() => true);
      await settle(fixture);
      button(el, 'Make private')!.click();
      await settle(fixture);
      http.expectNone((q) => q.method === 'PATCH'); // the first click only arms
      await new Promise((r) => setTimeout(r, 450)); // the confirm button ignores clicks right after it appears
      button(el, 'Make go-worker-pool private')!.click();
      const r = http.expectOne((q) => q.method === 'PATCH');
      expect(r.request.body).toEqual({ visibility: 'private' });
      r.flush({ ...kata(), visibility: 'private' });
      await settle(fixture);
      expect(el.querySelector('kt-badge')?.textContent).toContain('Private');
      expect(button(el, 'Make readable')).toBeTruthy();
    });

    it('Delete a draft: deletes and shows /katas/mine', async () => {
      const { fixture, http, el, router } = await open(alice, '/katas/alice/rust-lifetimes/settings', draft, []);
      http.match(() => true);
      await settle(fixture);
      await unlock(fixture, el, 'rust-lifetimes');
      button(el, 'Delete draft')!.click();
      await settle(fixture);
      await new Promise((r) => setTimeout(r, 450));
      button(el, 'Delete rust-lifetimes')!.click();
      const r = http.expectOne((q) => q.method === 'DELETE');
      expect(r.request.url).toBe(dbase);
      r.flush(null, { status: 204, statusText: 'No Content' });
      await settle(fixture);
      expect(router.url).toBe('/katas/mine');
    });

    it('Other user: no Settings tab, and no settings on any tab', async () => {
      const { el, http } = await open({ handle: 'bob' } as Me);
      http.match(() => true);
      expect([...el.querySelectorAll('kt-subnav a')].map((a) => a.textContent?.trim())).toEqual(['Overview', 'Files', 'Reviews']);
      expect(el.querySelector('kt-danger-zone')).toBeNull();
      expect(el.textContent).not.toContain('Rename');
    });

    it('Other user at the address: the not-found page without the kata header; the guard asks the api', async () => {
      TestBed.configureTestingModule({ providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()] });
      TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
      const harness = await RouterTestingHarness.create();
      const http = TestBed.inject(HttpTestingController);
      const nav = harness.navigateByUrl('/katas/alice/go-worker-pool/settings');
      await new Promise((r) => setTimeout(r));
      http.expectOne(base).flush(kata()); // owned by alice: bob may not write it
      await nav;
      await settle(harness.fixture);
      const el = harness.fixture.nativeElement as HTMLElement;
      expect(el.querySelector('h1')?.textContent).toBe('Page not found');
      expect(el.querySelector('kt-subnav')).toBeNull();
      expect(el.querySelector('kt-kata-settings')).toBeNull();
      http.expectNone(`${base}/versions`);
    });

    it('Admin on a katalog kata: the guard asks the api and lets them in', async () => {
      TestBed.configureTestingModule({ providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()] });
      TestBed.inject(Session).me.set({ handle: 'root', role: 'admin' } as Me);
      const harness = await RouterTestingHarness.create();
      const http = TestBed.inject(HttpTestingController);
      const kb = '/api/v1/katas/katalog/go-worker-pool';
      const nav = harness.navigateByUrl('/katas/katalog/go-worker-pool/settings');
      await new Promise((r) => setTimeout(r));
      http.expectOne(kb).flush({ ...kata(), owner: 'katalog' });
      await nav;
      http.expectOne(kb).flush({ ...kata(), owner: 'katalog' });
      http.expectOne(`${kb}/versions`).flush({ versions: VERSIONS });
      await settle(harness.fixture);
      expect(TestBed.inject(Router).url).toBe('/katas/katalog/go-worker-pool/settings');
      expect((harness.fixture.nativeElement as HTMLElement).querySelector('kt-kata-settings')).toBeTruthy();
    });

    it('Signed out at the address: sent to sign-in with returnTo', async () => {
      TestBed.configureTestingModule({ providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()] });
      TestBed.inject(Session).me.set(null);
      const harness = await RouterTestingHarness.create();
      await harness.navigateByUrl('/katas/alice/go-worker-pool/settings');
      TestBed.inject(HttpTestingController).match(() => true);
      expect(TestBed.inject(Router).url).toBe('/signin?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool%2Fsettings');
    });
  });

  it('Old link: replaces the address with the current name, keeping tab, path and query', async () => {
    const { fixture, http, router } = await open(
      null, '/katas/alice/go-worker-pool/files/pool.go?version=v1.0.0', { name: 'go-bounded-workers' }, VERSIONS, base);
    await settle(fixture);
    expect(router.url).toBe('/katas/alice/go-bounded-workers/files/pool.go?version=v1.0.0');
    expect(http.match('/api/v1/katas/alice/go-bounded-workers').length).toBeGreaterThan(0); // reloaded under the new name
    http.match(() => true);
  });

  // kata-checks design.md Decisions 11, 20 (written, not run).
  describe('version states', () => {
    const pending = (waitReason: string | null, state = 'pending_check') => [
      { version: 'v1.3.0', commit: 'aaa1111', publishedAt: null, title: 'T', state, unchecked: false,
        check: { id: 'c1', state: state === 'held' ? 'done' : 'running', outcome: state === 'held' ? 'flagged' : null,
          counts: state === 'held' ? { flag: 1, advice: 0, info: 0 } : null, waitReason } },
      ...VERSIONS.map((v) => ({ ...v, state: 'published', unchecked: false, check: null })),
    ] as unknown as typeof VERSIONS;

    it('writer: "being checked" notice and version suffix', async () => {
      const { el, http } = await open({ handle: 'alice' } as Me, '/katas/alice/go-worker-pool', {}, pending('checking'));
      http.match(() => true);
      expect(el.querySelector('[data-testid=version-notice]')?.textContent).toContain('Version v1.3.0 is being checked.');
      const options = [...el.querySelectorAll('select[aria-label=Version] option')].map((o) => o.textContent?.replace(/\s+/g, ' ').trim());
      expect(options).toContain('v1.3.0 · being checked');
      expect(options).toContain('v1.2.0 (latest)');
    });

    it('writer: the waiting reasons in the Decision 11 wording', async () => {
      const { el, http } = await open({ handle: 'alice' } as Me, '/katas/alice/go-worker-pool', {}, pending('provider_unavailable'));
      http.match(() => true);
      const n = el.querySelector('[data-testid=version-notice]')!;
      expect(n.textContent).toContain('Version v1.3.0 is waiting for the check: the checking service is unavailable; an admin can release it.');
      expect([...el.querySelectorAll('select[aria-label=Version] option')].some((o) => o.textContent?.includes('v1.3.0 · waiting for the check'))).toBe(true);
    });

    it('writer: a held version links to the checks on the Settings tab', async () => {
      const { el, http } = await open({ handle: 'alice' } as Me, '/katas/alice/go-worker-pool', {}, pending(null, 'held'));
      http.match(() => true);
      const n = el.querySelector('[data-testid=version-notice]')!;
      expect(n.textContent).toContain('Version v1.3.0 is held: 1 safety issue.');
      expect(n.querySelector('a')?.getAttribute('href')).toBe('/katas/alice/go-worker-pool/settings#checks');
    });

    it('writer: a version held for quality says it does not meet the quality criteria', async () => {
      const versions = pending(null, 'held');
      (versions[0] as unknown as { check: { holdReason: string } }).check.holdReason = 'quality';
      const { el, http } = await open({ handle: 'alice' } as Me, '/katas/alice/go-worker-pool', {}, versions);
      http.match(() => true);
      expect(el.querySelector('[data-testid=version-notice]')?.textContent).toContain('Version v1.3.0 is held: does not meet our quality criteria.');
    });

    it('learner: no notice even if the list carried such a version', async () => {
      const { el, http } = await open({ handle: 'bob' } as Me, '/katas/alice/go-worker-pool', {}, pending('checking'));
      http.match(() => true);
      expect(el.querySelector('[data-testid=version-notice]')).toBeNull();
    });

    it('kata.version.updated for the kata refetches kata and versions; the notice goes', async () => {
      const { ev, el, http, fixture } = await open({ handle: 'alice' } as Me, '/katas/alice/go-worker-pool', {}, pending('checking'));
      http.match((r) => r.url !== base && r.url !== `${base}/versions`);
      const done = ev.emit({ type: 'kata.version.updated', kata: 'alice/go-worker-pool', kataId: 'k1', version: 'v1.3.0' });
      http.expectOne(base).flush({ ...kata(), latestVersion: { version: 'v1.3.0', commit: 'aaa1111', publishedAt: '2026-11-28T16:00:00Z' } });
      http.expectOne(`${base}/versions`).flush({ versions: [{ version: 'v1.3.0', commit: 'aaa1111', publishedAt: '2026-11-28T16:00:00Z', title: 'T', state: 'published' }, ...VERSIONS] });
      await done;
      await settle(fixture);
      http.match(() => true);
      expect(el.querySelector('[data-testid=version-notice]')).toBeNull();
      expect([...el.querySelectorAll('select[aria-label=Version] option')].some((o) => o.textContent?.includes('v1.3.0 (latest)'))).toBe(true);
    });
  });
});
