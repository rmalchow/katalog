import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Events, Toasts, type LiveEvent } from '@katalog/shared';
import { MachinePresence } from './machine-presence';
import { QuestionnaireToasts } from './questionnaire-toasts';

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };

function setup(url = '/katas') {
  const subs: Sub[] = [];
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]), provideHttpClient(), provideHttpClientTesting(),
      { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    ],
  });
  vi.spyOn(TestBed.inject(Router), 'url', 'get').mockReturnValue(url);
  TestBed.inject(QuestionnaireToasts);
  const toasts = TestBed.inject(Toasts);
  const info = vi.spyOn(toasts, 'info');
  const http = TestBed.inject(HttpTestingController);
  /** The service's window: every matching event calls `match`, then one `refetch`. */
  const emit = async (events: LiveEvent[], answers: Record<string, object | null>) => {
    for (const e of events) subs.forEach((s) => s.types.includes(e.type) && s.match(e));
    const done = Promise.all(subs.map((s) => s.refetch()));
    for (const id of Object.keys(answers)) {
      const req = http.expectOne(`/api/v1/questionnaires/${id}`);
      if (answers[id]) req.flush(answers[id]);
      else req.flush({}, { status: 404, statusText: 'Not Found' });
    }
    await done;
  };
  return { emit, info, http };
}
const q = (id: string, n: number, client: string | null = 'Claude Code') => ({
  id, status: 'open', client, questions: Array.from({ length: n }, () => ({})),
});

describe('QuestionnaireToasts', () => {
  it('names the client and the number of questions, with an Answer link', async () => {
    const { emit, info } = setup();
    await emit([{ type: 'questionnaire.created', questionnaire: 'q1' }], { q1: q('q1', 4) });
    expect(info).toHaveBeenCalledWith('Claude Code has 4 questions for you', { action: { label: 'Answer', link: ['/q', 'q1'] } });
  });

  it('a questionnaire made in the browser has no client', async () => {
    const { emit, info } = setup();
    await emit([{ type: 'questionnaire.created', questionnaire: 'q1' }], { q1: q('q1', 2, null) });
    expect(info.mock.calls[0][0]).toBe('You have 2 questions');
  });

  it('two creations in one window give two toasts', async () => {
    const { emit, info } = setup();
    await emit(
      [{ type: 'questionnaire.created', questionnaire: 'q1' }, { type: 'questionnaire.created', questionnaire: 'q2' }],
      { q1: q('q1', 3), q2: q('q2', 1) },
    );
    expect(info.mock.calls.map((c) => c[0])).toEqual(['Claude Code has 3 questions for you', 'Claude Code has 1 question for you']);
  });

  it('nothing when the tab already shows /q/<id>', async () => {
    const { emit, info } = setup('/q/q1?step=2');
    await emit([{ type: 'questionnaire.created', questionnaire: 'q1' }], { q1: q('q1', 4) });
    expect(info).not.toHaveBeenCalled();
  });

  it('after a reconnect (a refetch without events) the open questionnaires created meanwhile are announced once', async () => {
    const { emit, info, http } = setup();
    const later = new Date(Date.now() + 60_000).toISOString();
    const reconnect = async () => {
      const done = emit([], {});
      http.expectOne((r) => r.url === '/api/v1/questionnaires').flush({ items: [{ ...q('q9', 1, null), createdAt: later }, { ...q('q0', 1, null), createdAt: '2000-01-01T00:00:00Z' }] });
      await new Promise((r) => setTimeout(r, 0));
      http.match('/api/v1/questionnaires/q9').forEach((r) => r.flush(q('q9', 1, null)));
      await done;
    };
    await reconnect();
    expect(info).toHaveBeenCalledTimes(1);
    expect(info.mock.calls[0]![0]).toBe('You have 1 question');
    await reconnect();
    expect(info).toHaveBeenCalledTimes(1);
  });

  it('nothing when the questionnaire cannot be fetched', async () => {
    const { emit, info } = setup();
    await emit([{ type: 'questionnaire.created', questionnaire: 'q1' }], { q1: null });
    expect(info).not.toHaveBeenCalled();
  });

  describe('in a tab running a workbench machine (workbench-katas-and-questions Decision 4)', () => {
    it('Answer opens the questionnaire as a workbench tab', async () => {
      const { emit, info } = setup('/katas');
      TestBed.inject(MachinePresence).workspace.set('go-practice');
      await emit([{ type: 'questionnaire.created', questionnaire: 'q1' }], { q1: q('q1', 4) });
      const link = info.mock.calls[0][1]!.action!.link;
      expect(TestBed.inject(Router).serializeUrl(link as never)).toBe('/workbench/go-practice?q=q1');
    });

    it('no toast while the workbench shows: the questionnaire arrives as its tab', async () => {
      const { emit, info } = setup('/workbench/go-practice?attempt=go-worker-pool-1');
      TestBed.inject(MachinePresence).workspace.set('go-practice');
      await emit([{ type: 'questionnaire.created', questionnaire: 'q1' }], { q1: q('q1', 4) });
      expect(info).not.toHaveBeenCalled();
    });
  });
});
