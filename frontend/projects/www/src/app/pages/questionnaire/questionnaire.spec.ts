import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Location } from '@angular/common';
import { provideLocationMocks } from '@angular/common/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Events, Session, type LiveEvent, type Me, type Questionnaire } from '@katalog/shared';
import { routes } from '../../app.routes';
import { QuestionnairePage, SAVE_DELAY_MS } from './questionnaire';
import { QuestionnaireState } from './questionnaire-state';

const ID = '9a3f0c00-0000-4000-8000-000000000001';
const URL = `/api/v1/questionnaires/${ID}`;

function questionnaire(over: Partial<Questionnaire> = {}): Questionnaire {
  return {
    id: ID,
    url: `https://www.katalog.localhost/q/${ID}`,
    title: 'Before we pick a kata: Go concurrency',
    intro: 'Four quick questions so I can pick the right kata.',
    status: 'open',
    client: 'Claude Code',
    attempt: null,
    kata: null,
    createdAt: '2026-11-26T10:12:00Z',
    expiresAt: new Date(Date.now() + 23.5 * 3600_000).toISOString(),
    questions: [
      { id: 'goroutines', label: 'Goroutines', type: 'scale', required: true, prompt: 'How comfortable are you with **goroutines**?', min: 1, max: 5, minLabel: 'never used them', maxLabel: 'use them daily' },
      { id: 'focus', label: 'Practise', type: 'multiple', required: false, prompt: 'What do you want to practise?', min: 0, max: 2,
        options: [{ id: 'channels', label: 'Channels' }, { id: 'sync', label: 'sync.WaitGroup and Mutex' }, { id: 'ctx', label: 'Cancellation with context' }] },
      { id: 'closed', label: 'What prints?', type: 'single', required: false, other: false,
        prompt: 'What does this print?\n\n```go\nch := make(chan int)\nclose(ch)\nv, ok := <-ch\nfmt.Println(v, ok)\n```',
        options: [{ id: 'a', label: '0 false' }, { id: 'b', label: 'it panics' }] },
      { id: 'notes', label: 'Anything else', type: 'text', required: false, multiline: true, maxLength: 2000, prompt: 'Anything else I should know?' },
    ],
    answers: {},
    answered: 0,
    ...over,
  };
}

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  return {
    provider: { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    emit: (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch())),
  };
}

@Component({ template: '<h1>Questionnaires tab</h1>' })
class TabStub {}

let ev = fakeEvents();
let http: HttpTestingController;
let harness: RouterTestingHarness;

const sleep = (ms = 0) => new Promise((r) => setTimeout(r, ms));
async function settle(): Promise<void> {
  for (let i = 0; i < 3; i++) {
    await sleep();
    await harness.fixture.whenStable();
    harness.detectChanges();
  }
}
const el = () => harness.routeNativeElement as HTMLElement;
const text = () => el().textContent ?? '';
const page = () => harness.routeDebugElement!.injector.get(QuestionnaireState);

/** Opens `/q/<id><query>` and answers the GET with `q`. */
async function open(q: Questionnaire | null, query = '', attempt?: object): Promise<void> {
  ev = fakeEvents();
  TestBed.configureTestingModule({
    providers: [
      provideRouter([{ path: 'q/:id', component: QuestionnairePage }, { path: ':handle', component: TabStub }, { path: ':handle/workspaces/:id', component: TabStub }, { path: 'attempts/:id', component: TabStub }], withComponentInputBinding()),
      provideLocationMocks(),
      provideHttpClient(),
      provideHttpClientTesting(),
      ev.provider,
    ],
  });
  TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
  http = TestBed.inject(HttpTestingController);
  harness = await RouterTestingHarness.create();
  TestBed.inject(Router).setUpLocationChangeListener(); // popstate (Back) reaches the router
  const nav = harness.navigateByUrl(`/q/${ID}${query}`);
  await sleep();
  const req = http.expectOne(URL);
  if (q) req.flush(q);
  else req.flush({ error: { code: 'not_found', message: 'Not found.' } }, { status: 404, statusText: 'Not Found' });
  await nav;
  await settle();
  // The linked attempt, read for the breadcrumb (page-breadcrumbs): answered with `attempt`, else a 404.
  for (const r of http.match((r) => r.url.startsWith('/api/v1/attempts/'))) {
    if (attempt) r.flush(attempt);
    else r.flush({ error: { code: 'not_found', message: 'Not found.' } }, { status: 404, statusText: 'Not Found' });
  }
  await settle();
}

describe('questionnaire page', () => {
  afterEach(() => http?.verify());

  it('is routed at /q/:id before :handle, signed in', () => {
    const q = routes.findIndex((r) => r.path === 'q/:id');
    expect(q).toBeGreaterThan(-1);
    expect(q).toBeLessThan(routes.findIndex((r) => r.path === ':handle'));
    expect(routes[q]!.canActivate?.length).toBe(1);
    expect(routes[q]!.title).toBe('Questionnaire');
  });

  it('shows the header: title as the only h1, client, time left, answered count, intro', async () => {
    await open(questionnaire({ answers: { goroutines: 2 }, answered: 1 }));
    expect([...el().querySelectorAll('h1')].map((h) => h.textContent?.trim())).toEqual(['Before we pick a kata: Go concurrency']);
    const line = el().querySelector('[data-testid="header-line"]')!.textContent!;
    expect(line).toContain('From Claude Code');
    expect(line).toMatch(/expires in 23 h/);
    expect(line).toContain('1 of 4 answered');
    expect(text()).toContain('Four quick questions');
    expect(el().querySelector('h2#step-heading')?.textContent).toContain('Question 1 of 4');
    expect(el().querySelector('kt-stepper')?.textContent).toContain('Goroutines');
  });

  it('created in the browser: "From you"', async () => {
    await open(questionnaire({ client: null }));
    expect(el().querySelector('[data-testid="header-line"]')!.textContent).toContain('From you');
  });

  it('Step in the URL: Back returns to question 2 with focus on its heading', async () => {
    await open(questionnaire(), '?step=2');
    expect(el().querySelector('#step-heading')?.textContent).toContain('Question 2 of 4');
    page().go(2);
    await settle();
    expect(TestBed.inject(Router).url).toBe(`/q/${ID}?step=3`);
    expect(el().querySelector('#step-heading')?.textContent).toContain('Question 3 of 4');
    TestBed.inject(Location).back();
    await settle();
    expect(TestBed.inject(Router).url).toBe(`/q/${ID}?step=2`);
    expect(el().querySelector('#step-heading')?.textContent).toContain('Question 2 of 4');
    expect(document.activeElement?.id).toBe('step-heading');
  });

  it('Code in a prompt: a code block with copy control, prompt headings below the step heading', async () => {
    await open(questionnaire(), '?step=3');
    const prompt = el().querySelector('.prompt')!;
    expect(prompt.querySelector('kt-code-block')).not.toBeNull();
    expect(prompt.querySelector('button[aria-label="Copy code"]')).not.toBeNull();
    expect(prompt.querySelector('h1, h2')).toBeNull();
  });

  it('Draft saved: about 500 ms after picking 2 the api gets the PUT and the header says Saved', async () => {
    await open(questionnaire());
    const two = [...el().querySelectorAll<HTMLButtonElement>('kt-scale button')].find((b) => b.textContent?.trim() === '2')!;
    two.click();
    await settle();
    expect(el().querySelector('[data-testid="save-state"]')?.textContent).toContain('Saving');
    http.expectNone(`${URL}/answers/goroutines`);
    await sleep(SAVE_DELAY_MS + 50);
    const put = http.expectOne(`${URL}/answers/goroutines`);
    expect(put.request.method).toBe('PUT');
    expect(put.request.body).toEqual({ value: 2 });
    put.flush({ question: 'goroutines', value: 2, updatedAt: '2026-11-26T10:13:00Z' });
    await settle();
    expect(el().querySelector('[data-testid="save-state"]')?.textContent).toContain('Saved');
    expect(text()).toContain('1 of 4 answered');
  });

  it('saves at once when leaving the step; a failed save offers Retry', async () => {
    await open(questionnaire());
    page().edit('goroutines', 4);
    page().go(1);
    await settle();
    http.expectOne(`${URL}/answers/goroutines`).flush({ error: { code: 'unavailable', message: 'x' } }, { status: 502, statusText: 'Bad Gateway' });
    await settle();
    const state = el().querySelector('[data-testid="save-state"]')!;
    expect(state.textContent).toContain('Not saved');
    state.querySelector<HTMLButtonElement>('button')!.click();
    await settle();
    http.expectOne(`${URL}/answers/goroutines`).flush({ question: 'goroutines', value: 4 });
    await settle();
    expect(el().querySelector('[data-testid="save-state"]')?.textContent).toContain('Saved');
  });

  it('an emptied text or "Other" with nothing typed is sent as null', async () => {
    await open(questionnaire({ answers: { notes: 'x' } }), '?step=4');
    page().edit('notes', '');
    const saved = page().flush();
    await sleep();
    const put = http.expectOne(`${URL}/answers/notes`);
    expect(put.request.body).toEqual({ value: null });
    put.flush({ question: 'notes', value: null });
    await saved;
    await settle();
  });

  it('text fields offer no stored credentials and are never password inputs', async () => {
    await open(questionnaire(), '?step=4');
    const area = el().querySelector('textarea')!;
    expect(area.getAttribute('autocomplete')).toBe('off');
    expect(area.getAttribute('maxlength')).toBe('2000');
    expect(el().querySelector('input[type="password"]')).toBeNull();
  });

  it('a multiple choice with max disables further boxes', async () => {
    await open(questionnaire({ answers: { focus: ['channels', 'ctx'] } }), '?step=2');
    const boxes = [...el().querySelectorAll<HTMLInputElement>('kt-choice-group input[type="checkbox"]')];
    expect(boxes.map((b) => b.disabled)).toEqual([false, true, false]);
    expect(text()).toContain('Choose up to 2');
  });

  it('Draft from another device: the answer to notes appears, the one being typed stays', async () => {
    await open(questionnaire(), '?step=1');
    page().edit('goroutines', 5); // typed here, not yet saved
    await ev.emit({ type: 'questionnaire.answered', questionnaire: 'other', question: 'notes' });
    http.expectNone(URL);
    const done = ev.emit({ type: 'questionnaire.answered', questionnaire: ID, question: 'notes' });
    http.expectOne(URL).flush(questionnaire({ answers: { goroutines: 1, notes: 'I mostly write Python.' } }));
    await done;
    await settle();
    expect(page().answers()['notes']).toBe('I mostly write Python.');
    expect(page().answers()['goroutines']).toBe(5);
    const saved = page().flush();
    await sleep();
    http.expectOne(`${URL}/answers/goroutines`).flush({ question: 'goroutines', value: 5 });
    await saved;
    await settle();
  });

  it('Submit blocked: a missing required answer is marked and no Submit is offered', async () => {
    await open(questionnaire({ answers: { notes: 'hi' } }), '?step=review');
    expect(el().querySelector('#step-heading')?.textContent).toContain('Review');
    const missing = el().querySelectorAll('[data-testid="review"] li.missing');
    expect(missing.length).toBe(1);
    expect(missing[0]!.textContent).toContain('Goroutines');
    expect(missing[0]!.textContent).toContain('Required');
    expect([...el().querySelectorAll('button')].some((b) => b.textContent?.trim() === 'Submit')).toBe(false);
    expect(el().querySelector('[data-testid="submit-blocked"]')).not.toBeNull();
    expect([...el().querySelectorAll('.review-answer')].map((a) => a.textContent?.trim())).toContain('hi');
  });

  it('too few choices block submitting', async () => {
    const q = questionnaire({ answers: { goroutines: 3, focus: ['ctx'] } });
    q.questions[1]!.min = 2;
    await open(q, '?step=review');
    expect(text()).toContain('Choose at least 2');
    expect(el().querySelector('[data-testid="submit-blocked"]')).not.toBeNull();
  });

  it('Submitted: the page says the answers went to the agent and shows them read-only', async () => {
    const answers = { goroutines: 2, focus: ['channels', 'ctx'], closed: 'a' };
    await open(questionnaire({ answers, answered: 3 }), '?step=review');
    const submit = [...el().querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Submit')!;
    expect(text()).toContain('Channels, Cancellation with context');
    submit.click();
    await settle();
    const post = http.expectOne(`${URL}/submit`);
    expect(post.request.method).toBe('POST');
    post.flush(questionnaire({ answers, status: 'submitted', submittedAt: '2026-11-26T10:19:41Z', endedAt: '2026-11-26T10:19:41Z' }));
    await settle();
    expect(el().querySelector('[data-testid="final-notice"]')?.textContent).toContain('Sent to your agent. You can go back to your terminal.');
    expect(text()).toContain('0 false');
    page().go(0);
    await settle();
    expect([...el().querySelectorAll<HTMLButtonElement>('kt-scale button')].every((b) => b.disabled)).toBe(true);
    page().edit('goroutines', 4);
    await sleep(SAVE_DELAY_MS + 50);
    http.expectNone(`${URL}/answers/goroutines`);
  });

  it('a final questionnaire opens on the review step', async () => {
    await open(questionnaire({ status: 'expired', endedAt: '2026-11-27T10:12:00Z', answers: { goroutines: 2 } }));
    expect(el().querySelector('#step-heading')?.textContent).toContain('Review');
    expect(text()).toContain('expired before');
    expect(text()).not.toContain('Not now');
  });

  it('Withdrawn by the agent: shown without a reload, read-only', async () => {
    await open(questionnaire());
    const done = ev.emit({ type: 'questionnaire.cancelled', questionnaire: ID });
    http.expectOne(URL).flush(questionnaire({ status: 'cancelled', endedAt: new Date().toISOString() }));
    await done;
    await settle();
    expect(el().querySelector('[data-testid="final-notice"]')?.textContent).toContain('Your agent withdrew these questions.');
    expect([...el().querySelectorAll<HTMLButtonElement>('kt-scale button')].every((b) => b.disabled)).toBe(true);
  });

  it('Secrets notice on every step', async () => {
    await open(questionnaire());
    for (let i = 0; i <= 4; i++) {
      page().go(i);
      await settle();
      expect(el().querySelector('[data-testid="secrets"]')?.textContent).toContain('Never enter passwords, tokens or other secrets here.');
    }
  });

  const kataQuiz = (over: Partial<Questionnaire> = {}) =>
    questionnaire({
      title: 'Before you change anything',
      quiz: 'prediction',
      kata: 'katalog/go-dejava-zero-values',
      version: 'v1.1.0',
      attempt: '7c1e0000-0000-4000-8000-000000000002',
      ...over,
    });
  const squash = (s: string | null | undefined) => (s ?? '').replace(/\s+/g, ' ').trim();

  it('Kata quiz notice: the header names the quiz, kata and version; every step says where the answers go', async () => {
    await open(kataQuiz());
    const line = squash(el().querySelector('[data-testid="header-line"]')?.textContent);
    expect(line).toContain('Quiz prediction of katalog/go-dejava-zero-values v1.1.0');
    expect(line).toContain('From Claude Code');
    for (let i = 0; i <= 4; i++) {
      page().go(i);
      await settle();
      const footer = squash(el().querySelector('[data-testid="secrets"]')?.textContent);
      expect(footer).toContain("Written by the kata's author.");
      expect(footer).toContain('Never enter passwords, tokens or other secrets here.');
      const notice = squash(el().querySelector('[data-testid="answers-notice"]')?.textContent);
      expect(notice).toContain('commits your answers to answers/prediction.yaml of your attempt');
      expect(notice).toContain('every signed-in user and every reviewer can read');
      expect(notice).toContain('Katalog deletes its own copy 7 days after your agent fetched it.');
    }
  });

  it('Ad-hoc notice: every step says the agent may keep the answers in the private workspace', async () => {
    await open(questionnaire({ quiz: null, version: null }));
    expect(el().querySelector('[data-testid="quiz-line"]')).toBeNull();
    for (let i = 0; i <= 4; i++) {
      page().go(i);
      await settle();
      const footer = squash(el().querySelector('[data-testid="secrets"]')?.textContent);
      expect(footer).toContain('Written by your agent.');
      const notice = squash(el().querySelector('[data-testid="answers-notice"]')?.textContent);
      expect(notice).toContain('may keep them in your private workspace');
      expect(notice).toContain('Katalog deletes its own copy 7 days after your agent fetched it.');
      expect(notice).not.toContain('answers/');
    }
  });

  it('a submitted kata quiz says the agent writes the answers into answers/<quiz>.yaml', async () => {
    await open(kataQuiz({ status: 'submitted', answers: { goroutines: 2 }, submittedAt: '2026-11-26T10:19:41Z', endedAt: '2026-11-26T10:19:41Z' }));
    expect(squash(el().querySelector('[data-testid="final-notice"]')?.textContent)).toContain(
      'Sent to your agent, which writes the answers into answers/prediction.yaml of your attempt.',
    );
  });

  it('Not now declines after confirmation', async () => {
    await open(questionnaire());
    expect(text()).toContain('Not now');
    const p = page().decline();
    await sleep();
    const post = http.expectOne(`${URL}/decline`);
    expect(post.request.method).toBe('POST');
    post.flush(questionnaire({ status: 'declined', endedAt: new Date().toISOString() }));
    await p;
    await settle();
    expect(el().querySelector('[data-testid="final-notice"]')?.textContent).toContain('You declined');
  });

  it('Delete a submitted questionnaire: DELETE, then where it was listed (profile-crumbs Decision 9)', async () => {
    const WS = '0c7a0000-0000-7000-8000-000000000002';
    const A = '0b6f2c1e-0000-7000-8000-000000000001';
    for (const [over, url] of [
      [{}, '/bob'],
      [{ kata: 'katalog/go-worker-pool' }, '/bob'],
      [{ workspace: 'bob/go-practice', workspaceId: WS }, `/bob/workspaces/${WS}`],
      [{ attempt: A }, `/attempts/${A}`],
    ] as const) {
      TestBed.resetTestingModule();
      await open(questionnaire({ status: 'submitted', endedAt: '2026-11-26T10:19:41Z', submittedAt: '2026-11-26T10:19:41Z', ...over }));
      expect(text()).toContain('Delete');
      const p = page().remove();
      await sleep();
      const del = http.expectOne(URL);
      expect(del.request.method).toBe('DELETE');
      del.flush(null, { status: 204, statusText: 'No Content' });
      await p;
      await settle();
      expect(TestBed.inject(Router).url, JSON.stringify(over)).toBe(url);
    }
  });

  it("Other user's questionnaire: the not-found state", async () => {
    await open(null);
    expect(el().querySelector('h1')?.textContent).toContain('Page not found');
  });

  describe('breadcrumb (page-breadcrumbs)', () => {
    const A = '0b6f2c1e-0000-7000-8000-000000000001';
    const WS = '0c7a0000-0000-7000-8000-000000000002';
    const crumbs = () => {
      const nav = el().querySelector('nav[aria-label=Breadcrumb]');
      return [...(nav?.querySelectorAll('li') ?? [])].map((li) => ({
        label: li.textContent?.trim(),
        href: li.querySelector('a')?.getAttribute('href') ?? null,
      }));
    };
    const attempt = (over: object = {}) => ({
      id: A, learner: 'bob', name: 'go-worker-pool-1', kata: { owner: 'katalog', name: 'go-worker-pool', title: 'Worker pool', available: true },
      workspace: 'bob/go-practice', workspaceId: WS, ...over,
    });

    it('a questionnaire of an attempt in a workspace hangs below the workspace and the attempt', async () => {
      await open(questionnaire({ attempt: A, title: 'Prediction' }), '', attempt());
      expect(crumbs()).toEqual([
        { label: '@bob', href: '/bob' },
        { label: 'Workspaces', href: '/bob/workspaces' },
        { label: 'go-practice', href: `/bob/workspaces/${WS}` },
        { label: 'go-worker-pool', href: `/attempts/${A}` },
        { label: 'Prediction', href: null },
      ]);
    });

    it('a questionnaire of an attempt without a workspace hangs below Attempts', async () => {
      await open(questionnaire({ attempt: A, title: 'Prediction' }), '', attempt({ workspace: null, workspaceId: null }));
      expect(crumbs().map((c) => c.label)).toEqual(['@bob', 'Attempts', 'go-worker-pool', 'Prediction']);
      expect(crumbs()[1].href).toBe('/bob/attempts');
    });

    it('a questionnaire of a workspace hangs below the workspace', async () => {
      await open(questionnaire({ workspace: 'bob/go-practice', workspaceId: WS, title: 'Go maps: where am I?' }));
      expect(crumbs()).toEqual([
        { label: '@bob', href: '/bob' },
        { label: 'Workspaces', href: '/bob/workspaces' },
        { label: 'go-practice', href: `/bob/workspaces/${WS}` },
        { label: 'Go maps: where am I?', href: null },
      ]);
    });

    it('a questionnaire of a kata or of nothing hangs below Overview (profile-crumbs)', async () => {
      for (const over of [{ kata: 'katalog/go-worker-pool' }, {}]) {
        TestBed.resetTestingModule();
        await open(questionnaire({ ...over, title: 'Reflection' }));
        expect(crumbs()).toEqual([
          { label: '@bob', href: '/bob' },
          { label: 'Overview', href: '/bob' },
          { label: 'Reflection', href: null },
        ]);
      }
    });

    it('a questionnaire whose attempt cannot be read hangs below Attempts', async () => {
      await open(questionnaire({ attempt: A, title: 'Reflection' }));
      expect(crumbs()).toEqual([
        { label: '@bob', href: '/bob' },
        { label: 'Attempts', href: '/bob/attempts' },
        { label: 'Reflection', href: null },
      ]);
    });
  });
});
