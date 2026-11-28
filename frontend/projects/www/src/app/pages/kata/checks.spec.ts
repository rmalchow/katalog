import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Events, Session, type Kata, type KataCheck, type KataCheckList, type KataVersionItem, type LiveEvent, type Me } from '@katalog/shared';
import { routes } from '../../app.routes';
import { bySeverity, refusalText, versionBadge } from './checks';

// The Settings tab's Checks section: kata-checks design.md Decisions 7, 9, 11, 20 (written, not run in the no-testing run).

const base = '/api/v1/katas/alice/go-worker-pool';
const checksUrl = `${base}/checks`;

const kata = (): Kata => ({
  id: 'k1', owner: 'alice', name: 'go-worker-pool', draft: false, title: 'Worker pool with channels',
  summary: 'Bounded concurrency.', license: 'MIT', languages: ['go'], tools: [], topics: [],
  difficulty: 'beginner', estimatedMinutes: 45, authors: [], prerequisites: [], objectives: [],
  latestVersion: { version: 'v1.1.0', commit: '8c1d0e4', publishedAt: '2026-11-28T15:55:00Z' },
  shortId: '7m3q9xk2', shortUrl: 'https://www.example/k/7m3q9xk2',
  cloneUrl: 'https://www.example/git/alice/go-worker-pool.git', createdAt: '2026-11-01T00:00:00Z',
  stats: { attemptsStarted: 0, attemptsPassed: 0 },
});

const VERSIONS: KataVersionItem[] = [
  { version: 'v1.1.0', commit: '8c1d0e4', publishedAt: '2026-11-28T15:55:20Z', title: 'T', state: 'published', unchecked: false,
    check: { id: 'c2', state: 'done', outcome: 'advice', counts: { flag: 0, advice: 2, info: 0 }, waitReason: null } },
  { version: 'v1.0.0', commit: 'abc1234', publishedAt: '2026-11-10T00:00:00Z', title: 'T', state: 'published', unchecked: true, check: null },
];

const advice = (msg: string, rec: string) => ({
  source: 'model' as const, rule: null, category: 'checkability', severity: 'advice' as const, path: 'katalog.yaml', line: 31, ref: 'clean-cancellation#2', message: msg, recommendation: rec,
});

const check = (over: Partial<KataCheck> = {}): KataCheck => ({
  id: 'c2',
  kata: { id: 'k1', owner: 'alice', name: 'go-worker-pool' },
  target: { type: 'version', version: 'v1.1.0', commit: '8c1d0e4aa' },
  versionState: { state: 'published', waitReason: null, unchecked: false, publishedAt: '2026-11-28T15:55:20Z', released: null },
  trigger: 'publish',
  requestedBy: null,
  state: 'done',
  budgetWait: false,
  outcome: 'advice',
  counts: { flag: 0, advice: 2, info: 0 },
  confidence: 'high',
  summary: 'Clear task.',
  findings: [
    advice('"Run has no data races" cannot be decided by reading.', 'Name the synchronisation you expect.'),
    { ...advice('45 minutes looks short.', 'Raise estimatedMinutes to 60-75.'), category: 'plausibility', line: 9, ref: null },
  ],
  model: 'anthropic/claude-haiku-5.5',
  modelLabel: 'anthropic/claude-haiku-5.5 via OpenRouter',
  promptVersion: 'kata_check/1',
  batch: false,
  input: null,
  reusedFrom: null,
  error: null,
  createdAt: '2026-11-28T15:55:00Z',
  finishedAt: '2026-11-28T15:55:20Z',
  ...over,
});

const dryRun = (over: Partial<KataCheck> = {}) =>
  check({ id: 'd1', target: { type: 'main', version: null, commit: '3f9ab27c1d' }, versionState: null, trigger: 'dry_run', requestedBy: { handle: 'alice' }, ...over });

const list = (checks: KataCheck[], over: Partial<KataCheckList> = {}): KataCheckList => ({
  checks, total: checks.length, nextOffset: null, kataChecks: 'on',
  disclosure: "Kata checks send this kata's text and files, private katas included, to an AI provider (anthropic/claude-haiku-5.5 via OpenRouter). Details: https://www.example/legal/ai",
  quota: { perDay: 10, usedToday: 4 },
  ...over,
});

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  return {
    provider: { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    emit: (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch())),
  };
}

async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

const alice = { handle: 'alice', role: 'user' } as Me;

async function open(answer: KataCheckList, versions = VERSIONS) {
  const ev = fakeEvents();
  TestBed.configureTestingModule({
    providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting(), ev.provider],
  });
  TestBed.inject(Session).me.set(alice);
  const harness = await RouterTestingHarness.create();
  await harness.navigateByUrl('/katas/alice/go-worker-pool/settings');
  const http = TestBed.inject(HttpTestingController);
  http.expectOne(base).flush(kata());
  http.expectOne(`${base}/versions`).flush({ versions });
  await settle(harness.fixture);
  http.expectOne((r) => r.url === checksUrl && r.method === 'GET').flush(answer);
  await settle(harness.fixture);
  return { ev, fixture: harness.fixture, http, el: harness.fixture.nativeElement as HTMLElement };
}

describe('Settings tab: Checks', () => {
  it('lists v1.1.0 as published with both findings and their recommendations; disclosure and quota under Check main', async () => {
    const { el } = await open(list([check()]));
    const section = el.querySelector('#checks')!;
    const v = section.querySelector<HTMLDetailsElement>('[data-version="v1.1.0"]')!;
    expect(v.open).toBe(true);
    expect(v.querySelector('[data-testid=version-state]')?.textContent).toContain('Published');
    expect(v.querySelector('[data-testid=outcome]')?.textContent).toContain('Advice');
    const recs = [...v.querySelectorAll('[data-testid=recommendation]')].map((r) => r.textContent?.trim());
    expect(recs).toEqual(['Name the synchronisation you expect.', 'Raise estimatedMinutes to 60-75.']);
    const old = section.querySelector('[data-version="v1.0.0"]')!;
    expect(old.querySelector('[data-testid=version-state]')?.textContent).toContain('Published without a check');
    const disclosure = section.querySelector('[data-testid=disclosure]')!;
    expect(disclosure.textContent).not.toContain('https://www.example/legal/ai');
    expect(disclosure.querySelector('a')?.getAttribute('href')).toBe('/legal/ai');
    expect(section.querySelector('[data-testid=quota]')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('4 of 10 checks used in the last 24 hours');
  });

  it('Check main: POST, the queued dry run, its result after ai.job.updated for this kata only', async () => {
    const { ev, fixture, http, el } = await open(list([]));
    el.querySelector<HTMLButtonElement>('[data-testid=check-main]')!.click();
    const post = http.expectOne((r) => r.method === 'POST');
    expect(post.request.url).toBe(checksUrl);
    expect(post.request.body).toEqual({});
    const queued = dryRun({ state: 'queued', outcome: null, counts: null, summary: null, findings: [], model: null, modelLabel: null, confidence: null, finishedAt: null });
    post.flush({ check: queued, kataChecks: 'on', disclosure: null, quota: { perDay: 10, usedToday: 5 } }, { status: 202, statusText: 'Accepted' });
    await settle(fixture);
    expect(el.querySelector('[data-testid=dry-run] summary')?.textContent).toContain('Queued');

    await ev.emit({ type: 'ai.job.updated', kataId: 'other', check: 'x' });
    http.expectNone((r) => r.url === checksUrl && r.method === 'GET');

    const done = ev.emit({ type: 'ai.job.updated', kataId: 'k1', check: 'd1' });
    http.expectOne((r) => r.url === checksUrl && r.method === 'GET').flush(list([dryRun()]));
    await done;
    await settle(fixture);
    expect(el.querySelector('[data-testid=dry-run] [data-testid=outcome]')?.textContent).toContain('Advice');
  });

  it('a recommendation with an image: the alt text, no img element', async () => {
    const c = check({ findings: [{ ...advice('m', '![x](https://evil.example/p.png) <img src="https://evil.example/q.png">'), severity: 'flag', category: 'safety' }] });
    const { el } = await open(list([c]));
    const section = el.querySelector('#checks')!;
    expect(section.querySelector('img')).toBeNull();
    expect(section.querySelector('[data-testid=recommendation]')?.textContent).toContain('x');
    expect(section.innerHTML).not.toContain('<img'); // raw HTML is shown escaped, as text
  });

  it('checks not configured: the off note and no control', async () => {
    const { el } = await open(list([], { kataChecks: 'off', disclosure: null, quota: null }));
    expect(el.querySelector('[data-testid=checks-off]')?.textContent).toContain('Kata checks are not enabled on this instance; tagged versions are published without a check.');
    expect(el.querySelector('[data-testid=check-main]')).toBeNull();
  });

  it('refusals by code: the quota message from the api, empty_repository with the push hint', async () => {
    const { fixture, http, el } = await open(list([]));
    el.querySelector<HTMLButtonElement>('[data-testid=check-main]')!.click();
    http.expectOne((r) => r.method === 'POST').flush(
      { error: { code: 'ai_quota_checks', message: 'You have used your 10 kata checks of the last 24 hours; the next one is possible after 15:42 UTC.' } },
      { status: 429, statusText: 'Too Many Requests' },
    );
    await settle(fixture);
    expect(el.querySelector('[data-testid=refusal]')?.textContent).toContain('after 15:42 UTC');
    el.querySelector<HTMLButtonElement>('[data-testid=check-main]')!.click();
    http.expectOne((r) => r.method === 'POST').flush({ error: { code: 'empty_repository', message: 'x' } }, { status: 409, statusText: 'Conflict' });
    await settle(fixture);
    expect(el.querySelector('[data-testid=refusal]')?.textContent).toContain('git push origin main');
  });

  it('a held version and a released one', async () => {
    const versions: KataVersionItem[] = [
      { ...VERSIONS[0], version: 'v1.2.0', state: 'held', publishedAt: null, check: { id: 'c3', state: 'done', outcome: 'flagged', counts: { flag: 1, advice: 0, info: 0 }, waitReason: null } },
      ...VERSIONS,
    ];
    const released = check({ versionState: { state: 'published', waitReason: null, unchecked: false, publishedAt: '2026-11-28T16:00:00Z', released: { at: '2026-11-28T16:00:00Z', by: { handle: 'carol' }, note: 'teaches prompt injection' } } });
    const held = check({ id: 'c3', target: { type: 'version', version: 'v1.2.0', commit: 'bbb' }, outcome: 'flagged' });
    const { el } = await open(list([held, released]), versions);
    expect(el.querySelector('[data-version="v1.2.0"] [data-testid=version-state]')?.textContent).toContain('Held');
    expect(el.querySelector('[data-version="v1.1.0"] [data-testid=version-state]')?.textContent).toContain('Released by carol');
  });

  it('an escalated check names the first model, its confidence and the escalation model (review-escalation Decision 9)', async () => {
    const escalated = check({
      confidence: 'medium',
      model: 'anthropic/claude-sonnet-5.5',
      modelLabel: 'anthropic/claude-sonnet-5.5 via OpenRouter',
      escalation: { fromModel: 'anthropic/claude-haiku-5.5', fromConfidence: 'low', model: 'anthropic/claude-sonnet-5.5' },
    });
    const { el } = await open(list([escalated, dryRun({ escalation: null })]));
    const line = el.querySelector('[data-version="v1.1.0"] [data-testid=check-escalated]');
    expect(line?.textContent?.replace(/\s+/g, ' ').trim()).toBe(
      'Escalated from anthropic/claude-haiku-5.5 (confidence low) to anthropic/claude-sonnet-5.5.',
    );
    expect(el.querySelector('[data-testid=dry-run] [data-testid=check-escalated]')).toBeNull();
  });
});

describe('checks helpers', () => {
  it('bySeverity puts flag first', () => {
    const f = check().findings;
    expect(bySeverity([{ ...f[0], severity: 'info' }, f[1], { ...f[0], severity: 'flag' }]).map((x) => x.severity)).toEqual(['flag', 'advice', 'info']);
  });

  it('versionBadge per state and wait reason', () => {
    const v = VERSIONS[0];
    expect(versionBadge({ ...v, state: 'pending_check', check: { ...v.check!, waitReason: 'checking' } }, undefined).label).toBe('Being checked');
    expect(versionBadge({ ...v, state: 'pending_check', check: { ...v.check!, waitReason: 'budget_exhausted' } }, undefined).label).toBe('Waiting for the check');
    expect(versionBadge({ ...v, state: 'held' }, undefined).label).toBe('Held');
  });

  it('refusalText falls back to the shared messages', () => {
    expect(refusalText(new Error('x'))).toBe('Something went wrong.');
  });
});
