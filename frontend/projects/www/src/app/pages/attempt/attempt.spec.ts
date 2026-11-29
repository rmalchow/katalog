import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Events, InstanceInfo, Session, type AttemptDetail, type InstanceAi, type Instance, type LiveEvent, type Me, type Review } from '@katalog/shared';
import { beforeEach, vi } from 'vitest';
import { AttemptPage } from './attempt';

const attempt = (): AttemptDetail => ({
  id: 'a1',
  learner: 'bob',
  kata: { owner: 'alice', name: 'go-worker-pool', title: 'Worker pool with channels' },
  version: 'v1.0.0',
  name: 'go-worker-pool-1',
  branch: 'main',
  cloneUrl: 'https://www.example/git/bob/go-worker-pool-1.git',
  status: 'needs_corrections',
  progress: { met: 2, total: 3 },
  startedAt: '2026-11-25T10:00:00Z',
  lastActivityAt: '2026-11-26T09:12:00Z',
  passedAt: null,
  submissionCount: 1,
  objectives: [
    { id: 'bounded-concurrency', title: 'At most N jobs run at the same time', met: true },
    { id: 'all-results', title: 'Every result is returned', met: true },
    { id: 'clean-cancellation', title: 'Cancellation stops the workers', met: false },
  ],
  submissions: [
    {
      id: 's1',
      number: 1,
      tag: 'submission/1',
      commit: 'a1b2c3d4e5',
      submittedAt: '2026-11-26T09:12:00Z',
      reviews: [
        {
          id: 'r1',
          submissionId: 's1',
          reviewerKind: 'ai',
          reviewer: 'bob',
          trust: 'self_reported',
          verdict: 'needs_work',
          met: 2,
          total: 3,
          objectives: [
            { id: 'all-results', met: true },
            { id: 'bounded-concurrency', met: true },
            { id: 'clean-cancellation', met: false, comment: 'leaks the feeder goroutine' },
          ],
          summary: '<b>done</b>',
          createdAt: '2026-11-26T09:13:00Z',
          deciding: true,
        },
      ],
    },
  ],
});


/** Captures the subscriptions so a test can play the service: match, then refetch. */
type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  const fire = async (e: LiveEvent) => {
    await Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch()));
  };
  return { subs, fire, provider: { provide: Events, useValue: { on: (types: string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } } };
}

// The api's Promise resolves after the flush; let it settle, then render.
async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

async function open(handle: string, role: Me['role'] = 'user', available?: boolean, linked: object[] = [], over: Partial<AttemptDetail> = {}) {
  const events = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), events.provider] });
  TestBed.inject(Session).me.set({ handle, role } as Me);
  const http = TestBed.inject(HttpTestingController);
  const fixture = TestBed.createComponent(AttemptPage);
  fixture.componentRef.setInput('id', 'a1');
  await fixture.whenStable();
  http.expectOne('/api/v1/attempts/a1').flush({ ...(available === undefined ? attempt() : { ...attempt(), kata: { ...attempt().kata, available } }), ...over });
  await settle(fixture);
  // The learner also asks for the linked questionnaires; the other tests do not care about them.
  const asked = http.match((r) => r.url === '/api/v1/questionnaires');
  asked.forEach((r) => r.flush({ items: linked, total: linked.length, nextOffset: null }));
  await settle(fixture);
  return { fixture, http, events, asked, el: fixture.nativeElement as HTMLElement };
}

describe('AttemptPage', () => {
  it('shows the learner the resume and clone commands and no review form', async () => {
    const { el } = await open('bob');
    const codes = [...el.querySelectorAll('pre')].map((p) => p.textContent?.trim());
    expect(codes).toContain('katalog resume go-worker-pool-1');
    expect(codes).toContain('git clone https://www.example/git/bob/go-worker-pool-1.git');
    expect(el.querySelector('kt-review-form')).toBeNull();
    expect(el.textContent?.toLowerCase()).toContain('self-reported');
    expect(el.textContent).toContain('leaks the feeder goroutine');
  });

  it('shows the review summary literally', async () => {
    const { el } = await open('bob');
    const summary = el.querySelector('.summary')!;
    expect(summary.textContent).toBe('<b>done</b>');
    expect(summary.querySelector('b')).toBeNull();
  });

  it('offers the kata owner the form; passed marks every objective met, then reloads', async () => {
    const { fixture, http, el } = await open('alice');
    expect(el.textContent).not.toContain('katalog resume');
    const form = el.querySelector('kt-review-form')!;
    expect(form).not.toBeNull();

    (form.querySelector('input[value="passed"]') as HTMLInputElement).click();
    const summary = form.querySelector('textarea')!;
    summary.value = 'Well done.';
    summary.dispatchEvent(new Event('input'));
    await fixture.whenStable();
    const boxes = [...form.querySelectorAll<HTMLInputElement>('input[type=checkbox]')];
    expect(boxes.every((b) => b.checked && b.disabled)).toBe(true);

    (form.querySelector('button[type=submit]') as HTMLButtonElement).click();
    const req = http.expectOne('/api/v1/submissions/s1/reviews');
    expect(req.request.body).toEqual({
      reviewerKind: 'human',
      verdict: 'passed',
      objectives: [
        { id: 'bounded-concurrency', met: true },
        { id: 'all-results', met: true },
        { id: 'clean-cancellation', met: true },
      ],
      summary: 'Well done.',
    });
    req.flush({}, { status: 201, statusText: 'Created' });
    await settle(fixture);
    http.expectOne('/api/v1/attempts/a1').flush(attempt());
    await settle(fixture);
    http.verify();
  });

  it('requires a summary before posting', async () => {
    const { fixture, http, el } = await open('alice');
    (el.querySelector('kt-review-form button[type=submit]') as HTMLButtonElement).click();
    await fixture.whenStable();
    http.expectNone('/api/v1/submissions/s1/reviews');
    expect(el.querySelector('kt-field .error')?.textContent).toContain('Write a summary');
    expect(document.activeElement).toBe(el.querySelector('kt-review-form textarea'));
  });

  it('offers admins the form on platform katas', async () => {
    TestBed.resetTestingModule();
    const a = attempt();
    a.kata.owner = 'katalog';
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    TestBed.inject(Session).me.set({ handle: 'root', role: 'admin' } as Me);
    const fixture = TestBed.createComponent(AttemptPage);
    fixture.componentRef.setInput('id', 'a1');
    await fixture.whenStable();
    TestBed.inject(HttpTestingController).expectOne('/api/v1/attempts/a1').flush(a);
    await settle(fixture);
    expect((fixture.nativeElement as HTMLElement).querySelector('kt-review-form')).not.toBeNull();
  });

  it('shows a review that arrives live, without a loading state', async () => {
    const { fixture, http, events, el } = await open('bob');
    expect(el.textContent).toContain('2 of 3 objectives met');
    const next = attempt();
    next.progress = { met: 3, total: 3 };
    next.status = 'passed';
    next.submissions[0].reviews.push({ ...next.submissions[0].reviews[0], id: 'r2', reviewer: 'katalog-ai', summary: 'All good', met: 3 });
    const done = events.fire({ type: 'review.posted', attempt: 'a1', submission: 's1' });
    http.expectOne('/api/v1/attempts/a1').flush(next);
    await done;
    await settle(fixture);
    expect(el.querySelector('h1')).not.toBeNull(); // page stayed on screen
    expect(el.textContent).toContain('3 of 3 objectives met');
    expect(el.textContent).toContain('All good');
  });

  it("keeps the author's draft in the review form across a refresh", async () => {
    const { fixture, http, events, el } = await open('alice');
    const form = el.querySelector('kt-review-form')!;
    (form.querySelector('input[value="passed"]') as HTMLInputElement).click();
    const summary = form.querySelector('textarea')!;
    summary.value = 'half written';
    summary.dispatchEvent(new Event('input'));
    await fixture.whenStable();

    const done = events.fire({ type: 'submission.created', attempt: 'a1', submission: 's2' });
    const next = attempt();
    next.submissionCount = 2;
    http.expectOne('/api/v1/attempts/a1').flush(next);
    await done;
    await settle(fixture);

    expect(el.querySelector('kt-review-form')).toBe(form); // same instance: track by id
    expect(el.querySelector<HTMLTextAreaElement>('kt-review-form textarea')!.value).toBe('half written');
    expect((el.querySelector('kt-review-form input[value="passed"]') as HTMLInputElement).checked).toBe(true);
  });

  it('keeps the shown attempt when a live refetch fails', async () => {
    const { fixture, http, events, el } = await open('bob');
    const done = events.fire({ type: 'attempt.updated', attempt: 'a1' });
    http.expectOne('/api/v1/attempts/a1').flush({ error: { code: 'internal', message: 'boom' } }, { status: 500, statusText: 'x' });
    await done;
    await settle(fixture);
    expect(el.textContent).toContain('2 of 3 objectives met');
    expect(el.querySelector('[role=alert]')).toBeNull();
  });

  it('ignores events about another attempt', async () => {
    const { http, events } = await open('bob');
    await events.fire({ type: 'attempt.updated', attempt: 'other' });
    await events.fire({ type: 'workspace.updated', attempt: 'a1' });
    http.verify();
  });

  it('Learner\'s attempt page: a private kata is named without a link, the rest stays', async () => {
    const { el } = await open('bob', 'user', false);
    expect(el.querySelector('[data-testid=kata-private]')?.textContent).toContain('alice/go-worker-pool');
    expect(el.querySelector('[data-testid=kata-private]')?.textContent).toContain('Worker pool with channels');
    expect(el.textContent).toContain('private');
    expect(el.querySelector('a[href="/katas/alice/go-worker-pool"]')).toBeNull();
    expect(el.textContent).toContain('Cancellation stops the workers');
    expect(el.textContent).toContain('leaks the feeder goroutine');
  });

  it('links the kata while it is available', async () => {
    const { el } = await open('bob');
    expect(el.querySelector('a[href="/katas/alice/go-worker-pool"]')).toBeTruthy();
  });

  describe('breadcrumb (page-breadcrumbs)', () => {
    const crumbs = (el: HTMLElement) =>
      [...el.querySelectorAll('nav[aria-label=Breadcrumb] li')].map((li) => ({
        label: li.textContent?.trim(),
        href: li.querySelector('a')?.getAttribute('href') ?? null,
      }));

    it('Attempt in a workspace: @bob / Workspaces / go-practice / <kata>', async () => {
      const { el } = await open('bob', 'user', undefined, [], { workspace: 'bob/go-practice', workspaceId: 'w1' });
      expect(crumbs(el)).toEqual([
        { label: '@bob', href: '/bob' },
        { label: 'Workspaces', href: '/bob/workspaces' },
        { label: 'go-practice', href: '/bob/workspaces/w1' },
        { label: 'go-worker-pool', href: null },
      ]);
    });

    it('Attempt without a workspace: @bob / Attempts / <kata>', async () => {
      const { el } = await open('bob');
      expect(crumbs(el)).toEqual([
        { label: '@bob', href: '/bob' },
        { label: 'Attempts', href: '/bob/attempts' },
        { label: 'go-worker-pool', href: null },
      ]);
    });

    it("Someone else's attempt: Attempts not linked, no workspace", async () => {
      // The api withholds the workspace from other readers; even if it came, it is not shown.
      const { el } = await open('alice', 'user', undefined, [], { workspace: 'bob/go-practice', workspaceId: 'w1' });
      expect(crumbs(el)).toEqual([
        { label: '@bob', href: '/bob' },
        { label: 'Attempts', href: null },
        { label: 'go-worker-pool', href: null },
      ]);
    });
  });

  describe('review requests', () => {
    // bob's attempt with a second submission and `humanReviewers` as given.
    const two = (rr: unknown = null, humanReviewers = true): AttemptDetail => {
      const a = attempt();
      return {
        ...a, kata: { ...a.kata, humanReviewers }, submissionCount: 2,
        submissions: [{ ...a.submissions[0], reviewRequest: null }, { ...a.submissions[0], id: 's2', number: 2, reviews: [], reviewRequest: rr as never }],
      };
    };
    const rr = (state: string) => ({ id: 'rr1', state, message: 'Is it idiomatic?', createdAt: '2026-11-27T10:00:00Z', closedAt: null });
    async function openWith(handle: string, a: AttemptDetail) {
      const o = await open(handle);
      o.http.verify();
      void o.fixture.componentInstance.refresh();
      o.http.expectOne('/api/v1/attempts/a1').flush(a);
      await settle(o.fixture);
      return o;
    }

    it('learner requests on the latest submission only, with the message; keeps input on a live refresh', async () => {
      const { fixture, http, el, events } = await openWith('bob', two());
      expect(el.querySelectorAll('[data-testid=request-review]')).toHaveLength(1);
      expect(el.textContent).toContain('visible to signed-in users');
      const ta = el.querySelector('textarea')!;
      ta.value = 'Is it idiomatic?';
      ta.dispatchEvent(new Event('input'));
      const live = events.fire({ type: 'review.requested', attempt: 'a1' });
      http.expectOne('/api/v1/attempts/a1').flush(two());
      await live;
      await settle(fixture);
      expect(el.querySelector('textarea')!.value).toBe('Is it idiomatic?');
      (el.querySelector('[data-testid=request-review] button') as HTMLButtonElement).click();
      const req = http.expectOne('/api/v1/submissions/s2/review-requests');
      expect(req.request.body).toEqual({ message: 'Is it idiomatic?' });
      req.flush({}, { status: 201, statusText: 'Created' });
      await settle(fixture);
      http.expectOne('/api/v1/attempts/a1').flush(two(rr('open')));
      await settle(fixture);
      expect(el.querySelector('[data-testid=review-request]')?.textContent).toContain('Review requested');
      expect(el.querySelector('[data-testid=request-review]')).toBeNull();
    });

    it('is not offered without another writer', async () => {
      const { el } = await openWith('bob', two(null, false));
      expect(el.querySelector('[data-testid=request-review]')).toBeNull();
    });

    it('withdraws after confirmation', async () => {
      const { fixture, http, el } = await openWith('bob', two(rr('open')));
      const click = (label: string) => ([...el.querySelectorAll('button')].find((b) => b.textContent?.includes(label)) as HTMLButtonElement).click();
      click('Withdraw request');
      await settle(fixture);
      await new Promise((r) => setTimeout(r, 400)); // the confirm ignores clicks right after arming
      click('Withdraw');
      http.expectOne({ method: 'DELETE', url: '/api/v1/review-requests/rr1' }).flush({ ...rr('withdrawn') });
      await settle(fixture);
      http.expectOne('/api/v1/attempts/a1').flush(two({ ...rr('withdrawn'), closedAt: '2026-11-27T11:00:00Z' }));
      await settle(fixture);
      expect(el.querySelector('[data-testid=review-request]')?.textContent).toContain('Review request withdrawn');
      expect(el.querySelector('[data-testid=request-review]')).not.toBeNull();
    });

    it('shows the author the request message above the review form', async () => {
      const { el } = await openWith('alice', two(rr('open')));
      const msg = el.querySelector('[data-testid=review-request-message]')!;
      expect(msg.textContent).toContain('Is it idiomatic?');
      expect(el.querySelector('[data-testid=request-review]')).toBeNull();
      const forms = [...el.querySelectorAll('kt-review-form')];
      expect(msg.compareDocumentPosition(forms[forms.length - 1]) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    });
  });

  describe('questionnaires', () => {
    const q = (id: string, status: string) => ({ id, title: `Reflection ${id}`, status, createdAt: '2026-11-27T10:00:00Z', questions: [] });
    const listing = (r: { url: string }) => r.url === '/api/v1/questionnaires';

    it('the learner gets the linked ones, listed with status and link, and a live refresh', async () => {
      const { fixture, http, events, asked, el } = await open('bob', 'user', undefined, [q('q1', 'submitted')]);
      expect(asked.map((r) => r.request.params.get('attempt'))).toEqual(['a1']);
      const section = [...el.querySelectorAll('kt-section')].find((s) => s.querySelector('h2')?.textContent === 'Questionnaires')!;
      expect(section.textContent).toContain('Reflection q1');
      expect(section.textContent).toContain('Submitted');
      expect(section.querySelector('a')?.getAttribute('href')).toBe('/q/q1');

      const fired = events.fire({ type: 'questionnaire.created', attempt: 'a1', questionnaire: 'q2' });
      http.expectOne(listing).flush({ items: [q('q2', 'open'), q('q1', 'submitted')], total: 2, nextOffset: null });
      await fired;
      await settle(fixture);
      expect(el.textContent).toContain('Reflection q2');
      await events.fire({ type: 'questionnaire.created', attempt: 'other' });
      http.expectNone(listing);
    });

    it('no section without questionnaires', async () => {
      const { el, asked } = await open('bob');
      expect(asked.length).toBe(1);
      expect([...el.querySelectorAll('kt-section h2')].map((h) => h.textContent)).not.toContain('Questionnaires');
    });

    it('another viewer makes no questionnaire request', async () => {
      const { http, events, asked } = await open('alice');
      expect(asked.length).toBe(0);
      await events.fire({ type: 'questionnaire.created', attempt: 'a1' });
      http.expectNone(listing);
    });
  });

  describe('passed moment', () => {
    const passed = (): AttemptDetail => ({
      ...attempt(),
      kata: { ...attempt().kata, languages: ['go'], topics: ['concurrency', 'channels'], estimatedMinutes: 60 },
      status: 'passed',
      progress: { met: 3, total: 3 },
      passedAt: '2026-11-26T09:20:00Z',
      objectives: attempt().objectives.map((o) => ({ ...o, met: true })),
    });
    const isActivity = (r: { url: string }) => r.url.startsWith('/api/v1/users/bob/activity');
    const isSearch = (r: { url: string }) => r.url === '/api/v1/search/katas';
    const activity = { timeZone: 'UTC', from: '2025-11-24', to: '2026-11-26', days: [], streaks: { current: 7, longest: 9 } };
    const next = { id: 'k2', owner: 'katalog', name: 'go-rate-limiter', title: 'The rate limiter', draft: false, latestVersion: null };

    beforeEach(() => localStorage.clear());

    /** Opens as `handle`, then turns the attempt passed through a live refresh. */
    async function openPassed(handle = 'bob') {
      const o = await open(handle);
      const live = o.events.fire({ type: 'attempt.updated', attempt: 'a1' });
      o.http.expectOne('/api/v1/attempts/a1').flush(passed());
      await live;
      await settle(o.fixture);
      return o;
    }

    it('turns up expanded when the attempt passes live, with the streak, topics and a next kata; remembered per attempt', async () => {
      const { fixture, http, el } = await openPassed();
      const panel = el.querySelector('kt-passed')!;
      expect(panel.classList).toContain('expanded');
      expect(panel.querySelector('h2')?.textContent).toContain('Passed. Worker pool with channels');
      expect(panel.textContent).toContain('~60 min');
      expect(panel.textContent).toContain('#concurrency');
      expect(localStorage.getItem('katalog.passed-seen.a1')).toBe('1');

      http.expectOne(isActivity).flush(activity);
      const search = http.expectOne(isSearch);
      expect(search.request.params.get('forMe')).toBe('true');
      expect(search.request.params.get('language')).toBe('go');
      expect(search.request.params.get('sort')).toBe('popular');
      search.flush({ results: [{ kata: { ...attempt().kata, id: 'k1', draft: false, latestVersion: null } }, { kata: next }], semantic: 'off', total: 2, nextOffset: null });
      await settle(fixture);
      expect(panel.querySelector('[data-testid=passed-streak]')?.textContent).toContain('7 days');
      expect(panel.querySelector('[data-testid=passed-streak]')?.textContent).toContain('+1 today');
      const link = panel.querySelector('[data-testid=passed-next]')!;
      expect(link.textContent).toContain('Next: The rate limiter');
      expect(link.getAttribute('href')).toBe('/katas/katalog/go-rate-limiter');
      expect(document.activeElement?.closest('kt-passed')).toBeNull();
    });

    it('is a collapsed line on a later visit, and reads nothing until expanded', async () => {
      localStorage.setItem('katalog.passed-seen.a1', '1');
      const { fixture, http, el } = await openPassed();
      const panel = el.querySelector('kt-passed')!;
      expect(panel.classList).not.toContain('expanded');
      expect(panel.querySelector('.line')?.textContent).toContain('Passed. Worker pool with channels');
      http.expectNone(isActivity);
      (panel.querySelector('.toggle') as HTMLButtonElement).click();
      await settle(fixture);
      expect(panel.classList).toContain('expanded');
      http.expectOne(isActivity).flush(activity);
      http.expectOne(isSearch).flush({ results: [], semantic: 'off', total: 0, nextOffset: null });
      await settle(fixture);
      expect(panel.querySelector('[data-testid=passed-next]')?.getAttribute('href')).toBe('/katas');
    });

    it('leaves out the streak when its read fails, and works without storage', async () => {
      const get = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('blocked'); });
      const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('blocked'); });
      try {
        const { fixture, http, el } = await openPassed();
        expect(el.querySelector('kt-passed')?.classList).toContain('expanded');
        http.expectOne(isActivity).flush({}, { status: 502, statusText: 'Bad Gateway' });
        http.expectOne(isSearch).flush({}, { status: 502, statusText: 'Bad Gateway' });
        await settle(fixture);
        expect(el.querySelector('[data-testid=passed-streak]')).toBeNull();
        expect(el.querySelector('[data-testid=passed-next]')?.getAttribute('href')).toBe('/katas');
      } finally {
        get.mockRestore();
        set.mockRestore();
      }
    });

    it('"Request a review" opens the latest submission\'s request control', async () => {
      const { fixture, http, el } = await openPassed();
      http.match(isActivity).forEach((r) => r.flush(activity));
      http.match(isSearch).forEach((r) => r.flush({ results: [], semantic: 'off', total: 0, nextOffset: null }));
      await settle(fixture);
      (el.querySelector('[data-testid=passed-request]') as HTMLButtonElement).click();
      const d = el.querySelector<HTMLDetailsElement>('details[data-testid=request-review]')!;
      expect(d.open).toBe(true);
      expect(document.activeElement).toBe(d.querySelector('textarea'));
    });

    it('is not shown to other viewers', async () => {
      const { http, el } = await openPassed('alice');
      expect(el.querySelector('kt-passed')).toBeNull();
      http.expectNone(isActivity);
      http.expectNone(isSearch);
    });
  });
});

describe('AttemptPage platform reviews', () => {
  const onRequest: InstanceAi = {
    reviews: 'on_request',
    kataChecks: 'off',
    provider: 'OpenRouter',
    models: { review: 'anthropic/claude-sonnet-5.5', kataCheck: null },
    dataPolicy: 'no_training',
    local: false,
  };
  const off: InstanceAi = { reviews: 'off', kataChecks: 'off', provider: null, models: null, dataPolicy: null, local: false };

  const platformReview = (): Review => ({
    id: 'r9',
    submissionId: 's1',
    reviewerKind: 'server_ai',
    reviewer: 'katalog',
    trust: 'trusted',
    verdict: 'needs_work',
    met: 2,
    total: 3,
    objectives: [],
    summary: 'Cancellation leaks the **feeder**.',
    createdAt: '2026-11-28T15:42:41Z',
    deciding: true,
    details: null,
  });

  async function openAi(handle: string, ai: InstanceAi | undefined, edit: (a: AttemptDetail) => void = () => {}) {
    const events = fakeEvents();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), events.provider] });
    TestBed.inject(Session).me.set({ handle, role: 'user' } as Me);
    TestBed.inject(InstanceInfo).instance.set({ name: 'Katalog', ai } as Instance);
    const http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(AttemptPage);
    fixture.componentRef.setInput('id', 'a1');
    await fixture.whenStable();
    const a = attempt();
    edit(a);
    http.expectOne('/api/v1/attempts/a1').flush(a);
    await settle(fixture);
    http.match((r) => r.url === '/api/v1/questionnaires').forEach((r) => r.flush({ items: [], total: 0, nextOffset: null }));
    await settle(fixture);
    return { fixture, http, events, el: fixture.nativeElement as HTMLElement };
  }

  it('tells the learner reviews are off, without a button', async () => {
    const { el } = await openAi('bob', off);
    expect(el.querySelector('[data-testid="ai-review-off"]')?.textContent).toContain('Platform AI reviews are not enabled on this instance.');
    expect(el.querySelector('[data-testid="request-ai-review"]')).toBeNull();
  });

  it('treats an api without the ai block as off', async () => {
    const { el } = await openAi('bob', undefined);
    expect(el.querySelector('[data-testid="ai-review-off"]')).not.toBeNull();
  });

  it('offers the learner the button with the disclosure line and a Details link', async () => {
    const { el } = await openAi('bob', onRequest);
    expect(el.querySelector('[data-testid="request-ai-review"]')?.textContent).toContain('Request a platform review');
    const line = el.querySelector('[data-testid="ai-review-disclosure"]')!;
    expect(line.textContent).toContain('Submissions are reviewed by an AI provider (anthropic/claude-sonnet-5.5 via OpenRouter).');
    expect(line.querySelector('a')?.getAttribute('href')).toBe('/legal/ai');
    expect(el.querySelector('[data-testid="ai-review-off"]')).toBeNull();
  });

  it('names a local model as running on the instance', async () => {
    const { el } = await openAi('bob', { ...onRequest, provider: 'Ollama', models: { review: 'qwen3:4b', kataCheck: null }, local: true });
    expect(el.querySelector('[data-testid="ai-review-disclosure"]')?.textContent).toContain(
      "Submissions are reviewed by a language model on this instance's own infrastructure (qwen3:4b).",
    );
  });

  it('shows no control to other viewers, but the card', async () => {
    const { el } = await openAi('alice', onRequest, (a) => a.submissions[0].reviews.push(platformReview()));
    expect(el.querySelector('[data-testid="request-ai-review"]')).toBeNull();
    expect(el.querySelector('[data-testid="ai-review-off"]')).toBeNull();
    expect(el.querySelector('kt-platform-review')).not.toBeNull();
    expect(el.textContent).toContain('Platform AI review');
  });

  it('requests, then refreshes', async () => {
    const { fixture, http, el } = await openAi('bob', onRequest);
    (el.querySelector('[data-testid="request-ai-review"]') as HTMLButtonElement).click();
    const req = http.expectOne('/api/v1/submissions/s1/ai-review');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({});
    req.flush({ state: 'queued' }, { status: 202, statusText: 'Accepted' });
    await settle(fixture);
    const next = attempt();
    next.submissions[0].aiReview = { state: 'queued', jobId: 'j1', error: null };
    http.expectOne('/api/v1/attempts/a1').flush(next);
    await settle(fixture);
    expect(el.querySelector('[data-testid="ai-review-state"]')?.textContent).toContain('Your submission is being reviewed');
    expect(el.querySelector('[data-testid="ai-review-phase"]')?.textContent).toContain('Queued');
    expect(el.querySelector('[data-testid="request-ai-review"]')?.getAttribute('aria-disabled')).toBe('true');
    fixture.destroy();
  });

  it('shows the waiting strip over the objectives while queued or running, the button disabled with the reason', async () => {
    const { el: q, fixture: fq } = await openAi('bob', onRequest, (a) => (a.submissions[0].aiReview = { state: 'queued', jobId: 'j1', error: null }));
    const strip = q.querySelector('[data-testid="ai-review-state"]')!;
    expect(strip.getAttribute('data-state')).toBe('queued');
    expect(strip.textContent).toContain('Your submission is being reviewed');
    expect(strip.textContent).toContain('The result appears here by itself.');
    expect(strip.querySelector('[role="progressbar"]')).not.toBeNull();
    expect(q.querySelector('[data-testid="ai-review-elapsed"]')?.textContent).toMatch(/\d+ s/);
    expect(q.querySelector('[data-testid="ai-review-announce"]')?.getAttribute('aria-live')).toBe('polite');
    // over the Objectives section, and no old line in the submission card
    const objectives = [...q.querySelectorAll('kt-section')].find((x) => x.textContent?.includes('Objectives'))!;
    expect(strip.compareDocumentPosition(objectives) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(q.textContent).not.toContain('Platform review queued');
    expect(q.querySelector('[data-testid="request-ai-review"]')?.getAttribute('aria-disabled')).toBe('true');
    expect(q.querySelector('[data-testid="ai-review-reason"]')?.textContent).toContain('Review queued…');
    fq.destroy();
    TestBed.resetTestingModule();
    const { el: r, fixture: fr } = await openAi('bob', onRequest, (a) => (a.submissions[0].aiReview = { state: 'running', jobId: 'j1', error: null }));
    expect(r.querySelector('[data-testid="ai-review-phase"]')?.textContent).toContain('Running');
    expect(r.querySelector('[data-testid="ai-review-reason"]')?.textContent).toContain('Review running…');
    fr.destroy();
  });

  it('ends a review pending for too long as failed instead of spinning on', async () => {
    const createdAt = new Date(Date.now() - 11 * 60 * 1000).toISOString();
    const { el, fixture } = await openAi('bob', onRequest, (a) => (a.submissions[0].aiReview = { state: 'running', jobId: 'j1', error: null, createdAt }));
    const strip = el.querySelector('[data-testid="ai-review-state"]')!;
    expect(strip.getAttribute('data-state')).toBe('failed');
    expect(strip.textContent).toContain('Review failed — request again');
    fixture.destroy();
  });

  it('turns the strip into the result when the review is done while the page is open', async () => {
    const { fixture, http, events, el } = await openAi('bob', onRequest, (a) => (a.submissions[0].aiReview = { state: 'running', jobId: 'j1', error: null }));
    const done = events.fire({ type: 'review.posted', attempt: 'a1', submission: 's1' });
    const next = attempt();
    next.submissions[0].aiReview = { state: 'done', jobId: 'j1', error: null };
    next.submissions[0].reviews.push(platformReview());
    http.expectOne('/api/v1/attempts/a1').flush(next);
    await done;
    await settle(fixture);
    const strip = el.querySelector('[data-testid="ai-review-state"]')!;
    expect(strip.getAttribute('data-state')).toBe('done');
    expect(strip.textContent).toContain('Needs work · 2 of 3 objectives met');
    expect(el.querySelector('[data-testid="ai-review-announce"]')?.textContent).toContain('Review done: Needs work, 2 of 3 objectives met.');
    expect(el.querySelector('kt-platform-review')).not.toBeNull();
  });

  it('shows a failed job with its error and the button again', async () => {
    const message = 'The platform reviewer is unavailable right now. This request was not counted against your quota.';
    const { el } = await openAi('bob', onRequest, (a) => {
      a.submissions[0].aiReview = { state: 'failed', jobId: 'j1', error: { code: 'provider_timeout', message } };
    });
    const strip = el.querySelector('[data-testid="ai-review-state"]')!;
    expect(strip.textContent).toContain('Review failed — request again');
    expect(strip.textContent).toContain(message);
    expect(el.querySelector('[data-testid="ai-review-retry"]')).not.toBeNull();
    expect(el.querySelector('[data-testid="request-ai-review"]')?.getAttribute('aria-disabled')).toBeNull();
  });

  it('disables the button once the submission has its platform review and says why up front', async () => {
    const { el } = await openAi('bob', onRequest, (a) => {
      a.submissions[0].reviews.push(platformReview());
      a.submissions[0].aiReview = { state: 'done', jobId: 'j1', error: null };
      a.submissions[0].aiReviewAvailability = {
        canRequest: false,
        reason: { code: 'ai_quota_submission', message: 'Submission 1 already has its platform review; submit again for a new one.' },
      };
    });
    expect(el.querySelector('[data-testid="request-ai-review"]')?.getAttribute('aria-disabled')).toBe('true');
    expect(el.querySelector('[data-testid="ai-review-reason"]')?.textContent).toContain('Reviewed by the platform · submit again for a new review.');
    expect(el.querySelector('[data-testid="ai-review-state"]')).toBeNull();
  });

  it("shows the api's reason when no review may be requested", async () => {
    const message = 'You have used your 5 platform reviews of the last 24 hours; the next one is possible after 15:42 UTC.';
    const { el } = await openAi('bob', onRequest, (a) => {
      a.submissions[0].aiReviewAvailability = { canRequest: false, reason: { code: 'ai_quota_daily', message } };
    });
    expect(el.querySelector('[data-testid="request-ai-review"]')?.getAttribute('aria-disabled')).toBe('true');
    expect(el.querySelector('[data-testid="ai-review-reason"]')?.textContent).toContain(message);
  });

  it("labels the learner's agent review as self-reported", async () => {
    const own = { ...platformReview(), id: 'r-own', reviewerKind: 'ai' as const, reviewer: 'bob', trust: 'self_reported' as const };
    const { el } = await openAi('bob', onRequest, (a) => a.submissions[0].reviews.push(own));
    expect(el.querySelector('[data-testid="reviewer-label"]')?.textContent).toContain("Your agent's review (self-reported)");
    TestBed.resetTestingModule();
    const { el: other } = await openAi('alice', onRequest, (a) => a.submissions[0].reviews.push(own));
    expect(other.querySelector('[data-testid="reviewer-label"]')?.textContent).toContain("@bob's agent review (self-reported)");
  });

  for (const [code, status, message] of [
    ['ai_quota_daily', 429, 'You have used your 5 platform reviews of the last 24 hours; the next one is possible after 15:42 UTC.'],
    ['ai_quota_submission', 409, 'Submission 1 already has its platform review; submit again for a new one.'],
    ['ai_budget_exhausted', 409, "The instance's AI budget for this month is used up; platform reviews are paused until next month."],
    ['submission_too_large', 422, 'The changed files of submission 1 need about 71 200 tokens; this instance reviews at most 60 000. Submit fewer or smaller changed files.'],
    ['not_latest_submission', 409, 'Only the latest submission (2) can get a platform review.'],
    ['ai_off', 409, 'Platform AI reviews are not enabled on this instance.'],
  ] as const) {
    it(`shows the refusal ${code}`, async () => {
      const { fixture, http, el } = await openAi('bob', onRequest);
      (el.querySelector('[data-testid="request-ai-review"]') as HTMLButtonElement).click();
      http.expectOne('/api/v1/submissions/s1/ai-review').flush({ error: { code, message } }, { status, statusText: 'x' });
      await settle(fixture);
      expect(el.querySelector('[data-testid="ai-review-refusal"]')?.textContent).toContain(message);
    });
  }

  it('falls back to its own text when a refusal has no message', async () => {
    const { fixture, http, el } = await openAi('bob', onRequest);
    (el.querySelector('[data-testid="request-ai-review"]') as HTMLButtonElement).click();
    http.expectOne('/api/v1/submissions/s1/ai-review').flush({ error: { code: 'ai_quota_daily', message: '' } }, { status: 429, statusText: 'x' });
    await settle(fixture);
    expect(el.querySelector('[data-testid="ai-review-refusal"]')?.textContent).toContain('You have used your platform reviews of the last 24 hours');
  });

  it('refreshes on ai.job.updated for its attempt only', async () => {
    const { fixture, http, events, el } = await openAi('bob', onRequest);
    await events.fire({ type: 'ai.job.updated', attempt: 'other', submission: 'sx' });
    http.expectNone('/api/v1/attempts/a1');
    const done = events.fire({ type: 'ai.job.updated', attempt: 'a1', submission: 's1' });
    const next = attempt();
    next.submissions[0].aiReview = { state: 'running', jobId: 'j1', error: null };
    http.expectOne('/api/v1/attempts/a1').flush(next);
    await done;
    await settle(fixture);
    expect(el.querySelector('[data-testid="ai-review-phase"]')?.textContent).toContain('Running');
    fixture.destroy();
  });

  it('labels the header progress, with a hint while nothing is submitted', async () => {
    const { el } = await openAi('bob', onRequest);
    expect(el.querySelector('[data-testid="objectives-progress-label"]')?.textContent).toContain('2 of 3 objectives met');
    TestBed.resetTestingModule();
    const { el: fresh } = await openAi('bob', onRequest, (a) => {
      a.progress = { met: 0, total: 3 };
      a.submissionCount = 0;
      a.submissions = [];
    });
    expect(fresh.querySelector('[data-testid="objectives-progress-label"]')?.textContent).toContain('0 of 3 objectives met');
    expect(fresh.querySelector('[data-testid="objectives-progress-hint"]')?.textContent).toContain('submit to get a review');
  });

  it('shows how a passed attempt was passed', async () => {
    const { el } = await openAi('alice', onRequest, (a) => {
      a.status = 'passed';
      a.passedAt = '2026-11-28T15:42:41Z';
      a.passedTrust = 'trusted';
    });
    expect(el.textContent).toContain('Trusted (platform review)');
  });

  describe('summary card (attempt-summary)', () => {
    it('heads the page by whose attempt it is', async () => {
      const { el } = await openAi('bob', onRequest);
      expect(el.querySelector('h1')?.textContent?.trim()).toBe('Your attempt');
      TestBed.resetTestingModule();
      const { el: other } = await openAi('alice', onRequest);
      expect(other.querySelector('h1')?.textContent?.trim()).toBe('Attempt by @bob');
    });

    it('shows the kata title, links owner/name and version to the kata, and the facts as term/value pairs', async () => {
      const { el } = await openAi('bob', onRequest, (a) => (a.kata.languages = ['go']));
      const card = el.querySelector('[data-testid="attempt-summary"]')!;
      expect(card.querySelector('h2')?.textContent?.trim()).toBe('Worker pool with channels');
      const link = card.querySelector<HTMLAnchorElement>('[data-testid="attempt-summary-kata"]')!;
      expect(link.getAttribute('href')).toBe('/katas/alice/go-worker-pool');
      expect(link.textContent).toContain('alice/go-worker-pool');
      expect(link.textContent).toContain('v1.0.0');
      expect(card.querySelector('kt-tech-tile')?.getAttribute('data-tech')).toBe('go');
      expect(card.querySelector('kt-tech-tile')?.getAttribute('data-size')).toBe('m');
      const terms = [...card.querySelectorAll('dl dt')].map((d) => d.textContent?.trim());
      expect(terms).toEqual(['Submissions', 'Started', 'Last activity']);
      expect(card.querySelector('dl dd')?.textContent?.trim()).toBe('1');
      expect(card.querySelectorAll('dl dd time[datetime]').length).toBe(2);
    });

    it('draws the progress as a small labelled ring, in the warm accent for the learner only', async () => {
      const { el } = await openAi('bob', onRequest);
      const ring = el.querySelector('[data-testid="attempt-summary"] kt-objectives-progress')!;
      expect(ring.getAttribute('data-size')).toBe('lg');
      expect(ring.getAttribute('data-tone')).toBe('ember');
      const bar = ring.querySelector('[role=progressbar]')!;
      expect(bar.getAttribute('aria-valuenow')).toBe('2');
      expect(bar.getAttribute('aria-valuemax')).toBe('3');
      expect(bar.getAttribute('aria-label')).toBe('2 of 3 objectives met');
      TestBed.resetTestingModule();
      const { el: other } = await openAi('alice', onRequest);
      expect(other.querySelector('[data-testid="attempt-summary"] kt-objectives-progress')?.getAttribute('data-tone')).toBe('primary');
    });

    it('marks a passed attempt with the rosette, a Passed badge and the pass trust', async () => {
      const { el } = await openAi('alice', onRequest, (a) => {
        a.status = 'passed';
        a.passedAt = '2026-11-28T15:42:41Z';
        a.passedTrust = 'trusted';
        a.progress = { met: 3, total: 3 };
      });
      const card = el.querySelector('[data-testid="attempt-summary"]')!;
      expect(card.getAttribute('data-passed')).toBe('true');
      expect(card.querySelector('kt-illustration[data-name="pass"]')).not.toBeNull();
      expect(card.querySelector('[data-testid="attempt-summary-passed"]')?.textContent).toContain('Passed');
      expect(card.querySelector('kt-objectives-progress')?.getAttribute('data-tone')).toBe('ok');
      expect(card.textContent).toContain('Trusted (platform review)');
    });
  });
  describe('abandon (attempt-abandon)', () => {
    async function openWith(handle: string, a: AttemptDetail) {
      const o = await open(handle);
      o.http.verify();
      void o.fixture.componentInstance.refresh();
      o.http.expectOne('/api/v1/attempts/a1').flush(a);
      await settle(o.fixture);
      return o;
    }
    const button = (el: HTMLElement, label: string) =>
      [...el.querySelectorAll('button')].find((b) => b.textContent?.trim().startsWith(label)) as HTMLButtonElement | undefined;

    it('with submissions: only Abandon, saying why it cannot be deleted; it hides the attempt and offers Restore', async () => {
      const { fixture, http, el } = await openWith('bob', attempt());
      expect(el.querySelector('[data-testid=abandon-delete]')).toBeNull();
      expect(el.querySelector('[data-testid=abandon-hide]')?.textContent).toContain('has submissions, so it cannot be deleted');
      button(el, 'Abandon')!.click();
      await settle(fixture);
      await new Promise((r) => setTimeout(r, 400)); // the confirm ignores clicks right after arming
      button(el, 'Abandon go-worker-pool-1')!.click();
      http.expectOne({ method: 'PUT', url: '/api/v1/attempts/a1/abandoned' }).flush({ ...attempt(), abandonedAt: '2026-11-28T10:00:00Z' });
      await settle(fixture);
      expect(el.querySelector('[data-testid=abandoned]')?.textContent).toContain('Abandoned');
      expect(el.querySelector('[data-testid=abandon-hide]')).toBeNull();
      el.querySelector<HTMLButtonElement>('[data-testid=abandoned-notice] button[data-testid=restore]')!.click();
      http.expectOne({ method: 'DELETE', url: '/api/v1/attempts/a1/abandoned' }).flush(attempt());
      await settle(fixture);
      expect(el.querySelector('[data-testid=abandoned]')).toBeNull();
    });

    it('without submissions: Abandon and delete in the danger zone, explaining that it disappears completely', async () => {
      const { el } = await openWith('bob', { ...attempt(), submissionCount: 0, submissions: [] });
      expect(el.querySelector('[data-testid=abandon-hide]')).toBeNull();
      expect(el.querySelector('[data-testid=abandon-delete]')?.textContent).toContain('Danger zone');
      const input = el.querySelector<HTMLInputElement>('[data-testid=abandon-delete] input')!;
      input.value = 'go-worker-pool-1';
      input.dispatchEvent(new Event('input'));
      await new Promise((r) => setTimeout(r));
      expect(el.querySelector('[data-testid=abandon-delete]')?.textContent).toContain('Nothing was submitted, so abandoning deletes this attempt');
      expect(button(el, 'Abandon and delete')).toBeTruthy();
    });

    it('offers nothing to another user', async () => {
      const { el } = await openWith('alice', attempt());
      expect(el.querySelector('[data-testid=abandon-hide]')).toBeNull();
      expect(el.querySelector('[data-testid=abandon-delete]')).toBeNull();
    });

    it('shows that the attempt was deleted when attempt.deleted arrives and the attempt is gone', async () => {
      const { fixture, http, el, events } = await openWith('bob', attempt());
      const live = events.fire({ type: 'attempt.deleted', attempt: 'a1' });
      http.expectOne('/api/v1/attempts/a1').flush({ error: { code: 'not_found' } }, { status: 404, statusText: 'Not Found' });
      await live;
      await settle(fixture);
      expect(el.querySelector('[data-testid=attempt-deleted]')?.textContent).toContain('This attempt was deleted');
    });
  });
});
