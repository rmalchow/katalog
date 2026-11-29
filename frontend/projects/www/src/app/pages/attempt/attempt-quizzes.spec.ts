import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Events, Session, type AttemptDetail, type KataVersion, type LiveEvent, type Me, type QuizStatus } from '@katalog/shared';
import { AttemptPage } from './attempt';

const VERSION_URL = '/api/v1/katas/katalog/go-dejava-zero-values/versions/v1.1.0';

const prediction = (over: Partial<QuizStatus> = {}): QuizStatus => ({
  id: 'prediction',
  title: 'Before you change anything',
  when: 'before_work',
  path: 'answers/prediction.yaml',
  state: 'answered',
  submittedAt: '2026-11-29T10:42:07Z',
  answers: { panics: 'a', why: 'In Java the field would be null…', confidence: 4 },
  problems: [],
  ...over,
});

const reflection = (over: Partial<QuizStatus> = {}): QuizStatus => ({
  id: 'reflection',
  title: 'Looking back',
  when: 'after_pass',
  path: 'answers/reflection.yaml',
  state: 'unanswered',
  submittedAt: null,
  answers: null,
  problems: [],
  ...over,
});

const attempt = (quizzes: QuizStatus[]): AttemptDetail => ({
  id: 'a1',
  learner: 'bob',
  kata: { owner: 'katalog', name: 'go-dejava-zero-values', title: 'Zero values instead of null' },
  version: 'v1.1.0',
  name: 'go-dejava-zero-values-1',
  branch: 'main',
  cloneUrl: 'https://www.example/git/bob/go-dejava-zero-values-1.git',
  status: 'in_progress',
  progress: { met: 0, total: 1 },
  startedAt: '2026-11-29T10:00:00Z',
  lastActivityAt: '2026-11-29T10:42:07Z',
  passedAt: null,
  submissionCount: 0,
  objectives: [{ id: 'zero-values', title: 'Uses zero values instead of nil checks', met: null }],
  submissions: [],
  quizzes,
});

const version = {
  owner: 'katalog',
  name: 'go-dejava-zero-values',
  version: 'v1.1.0',
  quizzes: [
    {
      id: 'prediction',
      when: 'before_work',
      file: 'quizzes/prediction.yaml',
      answerPath: 'answers/prediction.yaml',
      title: 'Before you change anything',
      questions: [
        {
          id: 'panics',
          type: 'single',
          label: 'Which line panics?',
          required: true,
          prompt: 'Which of these panics?\n\n```go\nvar m map[string]int\nm[k]++\n```',
          options: [
            { id: 'a', label: 'm[k]++ on a nil map' },
            { id: 'b', label: 'len(s) on a nil slice' },
            { id: 'c', label: 'none of them' },
          ],
          other: false,
        },
        { id: 'why', type: 'text', required: false, prompt: 'Why?', multiline: true, maxLength: 2000 },
        { id: 'confidence', type: 'scale', label: 'Confidence', required: true, prompt: 'How sure are you?', min: 1, max: 5 },
      ],
    },
    {
      id: 'reflection',
      when: 'after_pass',
      file: 'quizzes/reflection.yaml',
      answerPath: 'answers/reflection.yaml',
      title: 'Looking back',
      questions: [{ id: 'learned', type: 'text', required: true, prompt: 'What did you learn?' }],
    },
  ],
} as unknown as KataVersion;

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  const fire = (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch()));
  return { fire, provider: { provide: Events, useValue: { on: (types: string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } } };
}

async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

/** Opens the attempt page as `handle`; `v` answers the version read (null: it fails). */
async function open(handle: string, quizzes: QuizStatus[], v: KataVersion | null = version) {
  const events = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), events.provider] });
  TestBed.inject(Session).me.set({ handle, role: 'user' } as Me);
  const http = TestBed.inject(HttpTestingController);
  const fixture = TestBed.createComponent(AttemptPage);
  fixture.componentRef.setInput('id', 'a1');
  await fixture.whenStable();
  http.expectOne('/api/v1/attempts/a1').flush(attempt(quizzes));
  await settle(fixture);
  http.match((r) => r.url === '/api/v1/questionnaires').forEach((r) => r.flush({ items: [], total: 0, nextOffset: null }));
  const reads = http.match(VERSION_URL);
  for (const r of reads) {
    if (v) r.flush(v);
    else r.flush({ error: { code: 'unavailable', message: 'Down.' } }, { status: 503, statusText: 'Service Unavailable' });
  }
  await settle(fixture);
  await settle(fixture);
  const el = fixture.nativeElement as HTMLElement;
  const section = () => el.querySelector<HTMLElement>('[data-testid="quizzes"]');
  const quiz = (id: string) => el.querySelector<HTMLElement>(`[data-testid="quiz"][data-quiz="${id}"]`);
  const squash = (n: Element | null | undefined) => (n?.textContent ?? '').replace(/\s+/g, ' ').trim();
  return { fixture, http, events, el, section, quiz, squash, versionReads: reads.length };
}

describe('Quizzes on the attempt page', () => {
  it('Answered prediction: another reader sees the prompt with the option label as the answer', async () => {
    const { quiz, squash, versionReads, el, http } = await open('carol', [prediction(), reflection()]);
    expect(versionReads).toBe(1);
    const q = quiz('prediction')!;
    expect(q.querySelector('h3')?.textContent).toContain('Before you change anything');
    expect(squash(q.querySelector('kt-status'))).toBe('Answered');
    expect(squash(q)).toContain('Asked before the work starts');
    const panics = q.querySelector('[data-question="panics"]')!;
    // The prompt under the Markdown and code block rules; the answer as the option's label, plain text.
    expect(panics.querySelector('.prompt')?.textContent).toContain('Which of these panics?');
    expect(panics.querySelector('kt-code-block')).not.toBeNull();
    expect(panics.querySelector('[data-testid="answer"]')?.textContent?.trim()).toBe('m[k]++ on a nil map');
    expect(q.querySelector('[data-question="why"] [data-testid="answer"]')?.textContent).toContain('In Java the field would be null');
    expect(q.querySelector('[data-question="confidence"] [data-testid="answer"]')?.textContent?.trim()).toBe('4');
    // Not the learner: no hint on how to answer.
    expect(el.querySelector('[data-testid="quiz-how"]')).toBeNull();
    expect(squash(quiz('reflection'))).toContain('Unanswered');
    http.verify();
  });

  it('answers stay plain text', async () => {
    const { quiz } = await open('carol', [prediction({ answers: { why: '<b>bold</b> and **stars**' } })]);
    const why = quiz('prediction')!.querySelector('[data-question="why"] [data-testid="answer"]')!;
    expect(why.textContent).toBe('<b>bold</b> and **stars**');
    expect(why.querySelector('b')).toBeNull();
  });

  it('Learner sees how to answer: an unanswered quiz shows the command', async () => {
    const { quiz, squash } = await open('bob', [prediction(), reflection()]);
    const r = quiz('reflection')!;
    expect(squash(r)).toContain('Unanswered');
    expect(squash(r.querySelector('[data-testid="quiz-how"]'))).toContain('Your agent sends this quiz');
    expect([...r.querySelectorAll('pre')].map((p) => p.textContent?.trim())).toContain('katalog questionnaire create --from answers/reflection.yaml');
    // An answered quiz needs no hint.
    expect(quiz('prediction')!.querySelector('[data-testid="quiz-how"]')).toBeNull();
  });

  it('Problem shown: a partly answered prediction names the question', async () => {
    const { quiz, squash } = await open('bob', [
      prediction({
        state: 'partial',
        answers: { why: 'no idea', confidence: 2 },
        problems: [{ file: 'answers/prediction.yaml', line: 22, question: 'panics', message: '"d" is not an option (a, b, c)' }],
      }),
    ]);
    const q = quiz('prediction')!;
    expect(squash(q)).toContain('Partly answered');
    expect(squash(q.querySelector('[data-testid="quiz-problems"]'))).toContain('answers/prediction.yaml:22: panics: "d" is not an option (a, b, c)');
    expect(squash(q.querySelector('[data-question="panics"]'))).toContain('Not answered');
  });

  it('State unknown: the section says the answers cannot be shown and the rest of the page works', async () => {
    const { quiz, squash, el, section } = await open('bob', [
      prediction({ state: 'unknown', answers: null, submittedAt: null }),
      reflection({ state: 'unknown' }),
    ]);
    expect(squash(section()?.querySelector('[data-testid="quizzes-unknown"]'))).toContain('The answers cannot be shown right now.');
    expect(quiz('prediction')!.querySelector('[data-testid="quiz-answer"]')).toBeNull();
    expect(el.querySelector('[data-testid="quiz-how"]')).toBeNull();
    const codes = [...el.querySelectorAll('pre')].map((p) => p.textContent?.trim());
    expect(codes).toContain('katalog resume go-dejava-zero-values-1');
    expect(el.textContent).toContain('Uses zero values instead of nil checks');
  });

  it('a failed version read shows the answers without prompts', async () => {
    const { quiz } = await open('carol', [prediction()], null);
    const panics = quiz('prediction')!.querySelector('[data-question="panics"]')!;
    expect(panics.querySelector('.prompt')).toBeNull();
    expect(panics.querySelector('[data-testid="answer"]')?.textContent?.trim()).toBe('a');
  });

  it('no section for a version without quizzes, and no version read', async () => {
    const { section, versionReads } = await open('bob', []);
    expect(section()).toBeNull();
    expect(versionReads).toBe(0);
  });

  it('refreshes with the page on attempt.updated, without reading the version again', async () => {
    const { fixture, http, events, quiz, squash } = await open('bob', [prediction(), reflection()]);
    expect(quiz('reflection')!.querySelector('[data-testid="quiz-how"]')).not.toBeNull();
    const done = events.fire({ type: 'attempt.updated', attempt: 'a1' } as LiveEvent);
    http.expectOne('/api/v1/attempts/a1').flush(
      attempt([prediction(), reflection({ state: 'answered', submittedAt: '2026-11-29T12:00:00Z', answers: { learned: 'maps need make' } })]),
    );
    await done;
    await settle(fixture);
    const r = quiz('reflection')!;
    expect(r.dataset['state']).toBe('answered');
    expect(squash(r.querySelector('kt-status'))).toBe('Answered');
    expect(r.querySelector('[data-question="learned"] [data-testid="answer"]')?.textContent).toBe('maps need make');
    expect(r.querySelector('[data-testid="quiz-how"]')).toBeNull();
    http.expectNone(VERSION_URL);
  });
});
