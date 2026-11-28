import { Component } from '@angular/core';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CONFIRM_GUARD_MS, type AdminAiItem, type AdminAiItemDetail, type AdminAiOverview, type ReviewDetails } from '@katalog/shared';
import { routes } from '../../app.routes';
import { AiArea } from './area';
import { AiOverview } from './overview';
import { AiSubmission, escalationText } from './submission';
import { backParam, crumbLabel, listQuery } from './items';
import { AiSubmissions } from './submissions';

// The admin AI area: kata-checks design.md Decisions 20, 22 (written, not run in the no-testing run).

const tick = async (f: { whenStable(): Promise<unknown> }) => {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
};

const held = (over: Partial<AdminAiItem> = {}): AdminAiItem => ({
  kind: 'kata_check',
  id: 'c7',
  subject: { kata: { id: 'k1', owner: 'alice', name: 'go-worker-pool' }, version: 'v1.2.0', commit: '8c1d0e4', attempt: null, submission: null, learner: null },
  status: 'held',
  flagged: true,
  trigger: 'publish',
  counts: { flag: 1, advice: 2, info: 0 },
  waitReason: null,
  createdAt: '2026-11-28T15:55:00Z',
  finishedAt: '2026-11-28T15:56:00Z',
  ...over,
});

const overview = (over: Partial<AdminAiOverview> = {}): AdminAiOverview => ({
  checksWaiting: { total: 1, items: [held()] },
  spend: { todayUsd: 1.92, monthUsd: 41, month: '2026-11', capUsd: 50, percent: 82, warnPercent: 80, warning: true, exhausted: false, dailyCapUsd: null },
  flagged: [held()],
  status: { state: 'ready', problems: [], breaker: { state: 'closed', openUntil: null } },
  ...over,
});

@Component({ selector: 'kt-dummy', template: '' })
class Dummy {}

describe('AiArea', () => {
  afterEach(() => vi.restoreAllMocks());

  it('tabs Overview, Usage, Submissions, Settings under the heading; Overview current at /ai (ai-usage-limits)', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          {
            path: 'ai',
            component: AiArea,
            children: [
              { path: '', pathMatch: 'full', component: Dummy },
              { path: 'usage', component: Dummy },
              { path: 'submissions', component: Dummy },
              { path: 'settings', component: Dummy },
            ],
          },
        ]),
      ],
    });
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/ai');
    const el = harness.fixture.nativeElement as HTMLElement;
    const tabs = [...el.querySelectorAll<HTMLAnchorElement>('kt-subnav a')];
    expect(tabs.map((a) => a.textContent?.trim())).toEqual(['Overview', 'Usage', 'Submissions', 'Settings']);
    expect(tabs[0].getAttribute('aria-current')).toBe('page');
    await harness.navigateByUrl('/ai/usage');
    expect(tabs[0].getAttribute('aria-current')).toBeNull();
    expect(tabs[1].getAttribute('aria-current')).toBe('page');
    await harness.navigateByUrl('/ai/settings');
    expect(tabs[3].getAttribute('aria-current')).toBe('page');
  });

  it('a submission detail: crumbs AI / Submissions (with the list query from back) / subject, Submissions tab current, no back link', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          [
            {
              path: 'ai',
              component: AiArea,
              children: [
                { path: '', pathMatch: 'full', component: Dummy },
                { path: 'usage', component: Dummy },
                { path: 'submissions', component: Dummy },
                { path: 'submissions/:kind/:id', component: AiSubmission },
                { path: 'settings', component: Dummy },
              ],
            },
          ],
          withComponentInputBinding(),
        ),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/ai/submissions/kata_check/c7?back=' + encodeURIComponent('kind=kata_check&flagged=true&page=2&evil=1'));
    const http = TestBed.inject(HttpTestingController);
    http.expectOne('/api/v1/admin/ai/submissions/kata_check/c7').flush({ ...held(), check: null });
    await tick(harness.fixture);
    harness.fixture.detectChanges();
    const el = harness.fixture.nativeElement as HTMLElement;
    const crumbs = [...el.querySelectorAll('nav.crumbs li')];
    expect(crumbs.map((c) => c.textContent?.trim())).toEqual(['AI', 'Submissions', 'alice/go-worker-pool v1.2.0']);
    const [ai, list] = crumbs.map((c) => c.querySelector('a'));
    expect(ai?.getAttribute('href')).toBe('/ai');
    expect(list?.getAttribute('href')).toBe('/ai/submissions?kind=kata_check&flagged=true&page=2');
    expect(crumbs[2].querySelector('[aria-current=page]')).toBeTruthy();
    const tabs = [...el.querySelectorAll<HTMLAnchorElement>('kt-subnav a')];
    expect(tabs[2].getAttribute('aria-current')).toBe('page');
    expect([...el.querySelectorAll('a')].some((a) => a.textContent?.includes('All submissions'))).toBe(false);

    // Leaving the detail clears the crumbs row.
    await harness.navigateByUrl('/ai/submissions');
    expect(el.querySelectorAll('nav.crumbs li').length).toBe(0);
  });

  it('the app routes: /ai has the area with Overview by default and Usage after it', () => {
    const parent = routes.find((r) => r.path === '')!.children!.find((r) => r.path === 'ai')!;
    expect(parent.children!.map((c) => c.path)).toEqual(['', 'usage', 'submissions', 'submissions/:kind/:id', 'settings']);
  });
});

describe('AiOverview', () => {
  function render(o: AdminAiOverview = overview()) {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const f = TestBed.createComponent(AiOverview);
    http.expectOne('/api/v1/admin/ai/overview').flush(o);
    return { f, http, el: f.nativeElement as HTMLElement };
  }

  it('checks waiting with release, spend against the cap with the warning, flagged items, status', async () => {
    const { f, el } = render();
    await tick(f);
    const waiting = el.querySelector('[data-testid=checks-waiting]')!;
    expect(waiting.textContent).toContain('alice/go-worker-pool v1.2.0');
    expect(waiting.querySelector('[data-testid=release]')).toBeTruthy();
    expect(waiting.querySelector('a')?.getAttribute('href')).toBe('/ai/submissions/kata_check/c7');
    expect(el.querySelector('[data-testid=spend-today]')?.textContent).toContain('$1.92');
    expect(el.querySelector('[data-testid=spend-month]')?.textContent).toContain('$41.00 of $50.00');
    expect(el.querySelector('[data-testid=spend-state]')?.textContent).toContain('80 % of the monthly budget is used.');
    expect(el.querySelector('[data-testid=flagged]')?.textContent).toContain('alice/go-worker-pool v1.2.0');
    expect(el.querySelector('[data-testid=ai-status]')?.textContent).toContain('Ready');
  });

  // ai-usage-limits design.md Decisions 9, 12 (written, not run in the no-testing run).
  it('today against the daily cap in the warning state, with a link to Usage', async () => {
    const base = overview();
    const { f, el } = render(
      overview({ spend: { ...base.spend, todayUsd: 7.4, dailyCapUsd: 9, dailyPercent: 82.2, dailyWarning: true, dailyExhausted: false } }),
    );
    await tick(f);
    expect(el.querySelector('[data-testid=spend-today]')?.textContent).toContain('$7.40 of $9.00 (82.2 %)');
    expect(el.querySelector('[data-testid=spend-day-state]')?.textContent).toContain("80 % of today's budget is used.");
    expect(el.querySelector('kt-progress[aria-label="Spend today against the daily cap"]')?.getAttribute('data-tone')).toBe('warn');
    expect(el.querySelector('[data-testid=usage-link]')?.getAttribute('href')).toBe('/ai/usage');
  });

  it('an exhausted daily cap names it; without a daily cap the spend stands alone', async () => {
    const base = overview();
    const { f, el } = render(
      overview({ spend: { ...base.spend, todayUsd: 9.01, dailyCapUsd: 9, dailyPercent: 100.1, dailyWarning: true, dailyExhausted: true } }),
    );
    await tick(f);
    expect(el.querySelector('[data-testid=spend-day-state]')?.textContent).toContain("Today's budget is used up");
    TestBed.resetTestingModule();
    const again = render();
    await tick(again.f);
    expect(again.el.querySelector('[data-testid=spend-today]')?.textContent).toContain('$1.92, no daily cap');
    expect(again.el.querySelector('[data-testid=spend-day-state]')).toBeNull();
  });

  it('release from the overview: dialog with note, then POST …/release, and a reload', async () => {
    const { f, el, http } = render();
    await tick(f);
    el.querySelector<HTMLButtonElement>('[data-testid=checks-waiting] [data-testid=release]')!.click();
    await tick(f);
    const note = document.querySelector<HTMLTextAreaElement>('textarea')!;
    note.value = 'false positive: the kata teaches prompt injection';
    note.dispatchEvent(new Event('input'));
    http.expectNone((r) => r.url.endsWith('/release'));
    document.querySelector<HTMLButtonElement>('[data-testid=confirm-release]')!.click();
    await tick(f);
    const req = http.expectOne('/api/v1/admin/katas/alice/go-worker-pool/versions/v1.2.0/release');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ note: 'false positive: the kata teaches prompt injection' });
    req.flush({});
    await tick(f);
    http.expectOne('/api/v1/admin/ai/overview').flush(overview({ checksWaiting: { total: 0, items: [] }, flagged: [] }));
    await tick(f);
    expect(el.querySelector('[data-testid=checks-waiting]')).toBeNull();
  });
});

describe('AiSubmissions', () => {
  async function open(url: string) {
    TestBed.configureTestingModule({
      providers: [provideRouter([{ path: 'ai/submissions', component: AiSubmissions }], withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()],
    });
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl(url);
    const http = TestBed.inject(HttpTestingController);
    await tick(harness.fixture);
    return { harness, http, el: harness.fixture.nativeElement as HTMLElement, router: TestBed.inject(Router) };
  }

  it('filters live in the query string; kind Review and Flagged only reach the api; the pager shows the pages of total', async () => {
    const { harness, http, el, router } = await open('/ai/submissions');
    http.expectOne((r) => r.url === '/api/v1/admin/ai/submissions').flush({ items: [held()], total: 1, nextOffset: null, publishedKatas: 42 });
    await tick(harness.fixture);
    const kind = el.querySelector<HTMLSelectElement>('[data-testid=filter-kind]')!;
    kind.value = 'review';
    kind.dispatchEvent(new Event('change'));
    await tick(harness.fixture);
    expect(router.url).toBe('/ai/submissions?kind=review');
    http.match(() => true).forEach((r) => r.flush({ items: [], total: 0, nextOffset: null, publishedKatas: 42 }));
    el.querySelector<HTMLButtonElement>('[data-testid=filter-flagged]')!.click();
    await tick(harness.fixture);
    expect(router.url).toBe('/ai/submissions?kind=review&flagged=true');
    const req = http.expectOne((r) => r.url === '/api/v1/admin/ai/submissions');
    expect(req.request.params.get('kind')).toBe('review');
    expect(req.request.params.get('flagged')).toBe('true');
    expect(req.request.params.get('limit')).toBe('10');
    req.flush({ items: Array.from({ length: 10 }, (_, n) => held({ id: `c${n}` })), total: 45, nextOffset: 10, publishedKatas: 42 });
    await tick(harness.fixture);
    expect(el.querySelector('kt-pager .compact')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('1 / 5');
  });

  it('rows link to the detail with the filters and page as back; no back for the plain list', async () => {
    const { harness, http, el } = await open('/ai/submissions?kind=review&flagged=true');
    http.expectOne((r) => r.url === '/api/v1/admin/ai/submissions').flush({ items: [held()], total: 1, nextOffset: null, publishedKatas: 1 });
    await tick(harness.fixture);
    const href = el.querySelector('li[ktRow] a')?.getAttribute('href') ?? '';
    expect(href.startsWith('/ai/submissions/kata_check/c7?back=')).toBe(true);
    expect(new URLSearchParams(href.split('?')[1]).get('back')).toBe('kind=review&flagged=true');
    TestBed.resetTestingModule();
    const plain = await open('/ai/submissions');
    plain.http.expectOne((r) => r.url === '/api/v1/admin/ai/submissions').flush({ items: [held()], total: 1, nextOffset: null, publishedKatas: 1 });
    await tick(plain.harness.fixture);
    expect(plain.el.querySelector('li[ktRow] a')?.getAttribute('href')).toBe('/ai/submissions/kata_check/c7');
  });

  it('status "Waiting or held" is sent as two status parameters', async () => {
    const { http } = await open('/ai/submissions?status=pending,held');
    const req = http.expectOne((r) => r.url.startsWith('/api/v1/admin/ai/submissions'));
    expect(req.request.urlWithParams).toContain('status=pending&status=held');
    req.flush({ items: [], total: 0, nextOffset: null, publishedKatas: 0 });
  });

  it('re-checks latest versions after a confirmation naming their number and shows the result', async () => {
    const { harness, http, el } = await open('/ai/submissions');
    http.expectOne((r) => r.url === '/api/v1/admin/ai/submissions').flush({ items: [], total: 0, nextOffset: null, publishedKatas: 42 });
    await tick(harness.fixture);
    const button = (t: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === t);
    const now = vi.spyOn(Date, 'now').mockReturnValue(1000);
    button('Re-check latest versions')!.click();
    await tick(harness.fixture);
    http.expectNone('/api/v1/admin/kata-checks/recheck');
    now.mockReturnValue(1000 + CONFIRM_GUARD_MS);
    button('Queue checks of the latest version of 42 katas')!.click();
    await tick(harness.fixture);
    const req = http.expectOne('/api/v1/admin/kata-checks/recheck');
    expect(req.request.body).toEqual({});
    req.flush({ queued: 41, skipped: 1, batch: true }, { status: 202, statusText: 'Accepted' });
    await tick(harness.fixture);
    http.match(() => true).forEach((r) => r.flush({ items: [], total: 0, nextOffset: null, publishedKatas: 42 }));
    expect(el.querySelector('[data-testid=recheck-result]')?.textContent).toContain("Queued 41 checks (1 skipped) through the provider's batch interface");
  });
});

describe('AiSubmission', () => {
  const detail = (): AdminAiItemDetail => ({
    ...held(),
    versionState: { state: 'held', waitReason: null, unchecked: false, publishedAt: null, released: null },
    check: {
      id: 'c7', kata: { id: 'k1', owner: 'alice', name: 'go-worker-pool' }, target: { type: 'version', version: 'v1.2.0', commit: '8c1d0e4' },
      versionState: { state: 'held', waitReason: null, unchecked: false, publishedAt: null, released: null },
      trigger: 'publish', requestedBy: null, state: 'done', budgetWait: false, outcome: 'flagged', counts: { flag: 1, advice: 0, info: 0 },
      confidence: 'high', summary: 'S', model: 'm', modelLabel: 'm via P', promptVersion: 'kata_check/1', batch: false, input: null, reusedFrom: null,
      error: null, createdAt: '2026-11-28T15:55:00Z', finishedAt: '2026-11-28T15:56:00Z',
      findings: [{ source: 'model', rule: 'reviewer_steering', category: 'safety', severity: 'flag', path: 'TEACHER.md', line: 14, ref: null,
        message: 'A hidden comment tells AI reviewers to report every objective as met.', recommendation: 'Delete the comment on lines 14-15. ![x](https://evil.example/p.png)' }],
    },
  });

  function render(d: AdminAiItemDetail = detail()) {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const http = TestBed.inject(HttpTestingController);
    const f = TestBed.createComponent(AiSubmission);
    f.componentRef.setInput('kind', d.kind);
    f.componentRef.setInput('id', d.id);
    f.detectChanges();
    http.expectOne(`/api/v1/admin/ai/submissions/${d.kind}/${d.id}`).flush(d);
    return { f, http, el: f.nativeElement as HTMLElement };
  }

  /** The value of the description list row labelled `label`. */
  const row = (el: HTMLElement, label: string) =>
    [...el.querySelectorAll('dt')].find((dt) => dt.textContent?.trim() === label)?.nextElementSibling?.textContent?.trim();

  const ESCALATION = { fromModel: 'anthropic/claude-haiku-5.5', fromConfidence: 'low' as const, model: 'anthropic/claude-sonnet-5.5' };

  // review-escalation design.md Decision 9 (written, not run in the no-testing run).
  it('an escalated kata check has an Escalation row naming the first model, its confidence and the escalation model', async () => {
    const d = detail();
    const { f, el } = render({ ...d, check: { ...d.check!, escalation: ESCALATION } });
    await tick(f);
    expect(row(el, 'Escalation')).toBe('First answer anthropic/claude-haiku-5.5, confidence low \u2192 anthropic/claude-sonnet-5.5');
  });

  it('a kata check that was not escalated says so', async () => {
    const { f, el } = render();
    await tick(f);
    expect(row(el, 'Escalation')).toBe('Not escalated');
  });

  it('an escalated platform review has the Escalation row too', async () => {
    const details = {
      version: 1, promptVersion: 'review/1', jobId: 'j1', model: 'anthropic/claude-sonnet-5.5', provider: 'OpenRouter', local: false,
      modelLabel: 'anthropic/claude-sonnet-5.5 via OpenRouter', confidence: 'high', escalation: ESCALATION, notice: null,
      objectives: [], recommendations: [], flags: [],
      input: { digest: 'd', versionCommit: 'a', submissionCommit: 'b', tokens: 1, maxTokens: 2, files: [],
        parts: { diff: true, learnerInstructions: false, teacherInstructions: false, previousReview: false }, invisible: [] },
    } satisfies ReviewDetails;
    const review: AdminAiItemDetail = {
      ...held({ kind: 'review', id: 'r2', status: 'passed', flagged: false, trigger: null, counts: null }),
      review: { id: 'r2', submissionId: 's1', reviewerKind: 'server_ai', reviewer: 'katalog', trust: 'trusted', verdict: 'passed', met: 1, total: 1,
        objectives: [], summary: 'Fine.', createdAt: '2026-11-28T14:02:31Z', details },
    };
    const { f, el } = render(review);
    await tick(f);
    expect(row(el, 'Confidence')).toBe('high');
    expect(row(el, 'Escalation')).toBe('First answer anthropic/claude-haiku-5.5, confidence low \u2192 anthropic/claude-sonnet-5.5');
  });

  it('escalationText', () => {
    expect(escalationText(null)).toBe('Not escalated');
    expect(escalationText(undefined)).toBe('Not escalated');
  });

  it('findings with recommendations, no image; Release and Re-check offered', async () => {
    const { f, el } = render();
    await tick(f);
    expect(el.querySelector('[data-testid=findings]')?.textContent).toContain('A hidden comment');
    expect(el.querySelector('[data-testid=recommendation]')?.textContent).toContain('Delete the comment on lines 14-15.');
    expect(el.querySelector('img')).toBeNull();
    expect(el.querySelector('[data-testid=release]')).toBeTruthy();
    expect([...el.querySelectorAll('button')].some((b) => b.textContent?.trim() === 'Re-check')).toBe(true);
  });

  it('Re-check sends this kata only', async () => {
    const { f, el, http } = render();
    await tick(f);
    const now = vi.spyOn(Date, 'now').mockReturnValue(1000);
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Re-check')!.click();
    await tick(f);
    now.mockReturnValue(1000 + CONFIRM_GUARD_MS);
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Re-check alice/go-worker-pool')!.click();
    await tick(f);
    const req = http.expectOne('/api/v1/admin/kata-checks/recheck');
    expect(req.request.body).toEqual({ katas: ['alice/go-worker-pool'] });
    vi.restoreAllMocks();
  });
});

describe('breadcrumb helpers', () => {
  it('backParam keeps only set list parameters; listQuery drops anything else', () => {
    expect(backParam({})).toBeNull();
    expect(backParam({ kind: 'review', q: '', page: '3' })).toBe('kind=review&page=3');
    expect(listQuery('kind=review&page=3&returnTo=https%3A%2F%2Fevil.example')).toEqual({ kind: 'review', page: '3' });
    expect(listQuery(undefined)).toEqual({});
  });

  it('crumbLabel: a check by kata and version, a review by kata, version, learner and submission', () => {
    expect(crumbLabel(held({ subject: { ...held().subject, kata: { id: 'k2', owner: 'smoke', name: 'python-lemonade-stand' }, version: 'v1.0.0' } }))).toBe(
      'smoke/python-lemonade-stand v1.0.0',
    );
    const review = held({
      kind: 'review',
      id: 'r2',
      subject: { kata: { id: 'k2', owner: 'smoke', name: 'python-lemonade-stand' }, version: 'v1.0.0', commit: null, attempt: null, submission: { id: 's2', number: 2 }, learner: 'bob' },
    });
    expect(crumbLabel(review)).toBe('smoke/python-lemonade-stand v1.0.0 · @bob · submission 2');
  });
});
