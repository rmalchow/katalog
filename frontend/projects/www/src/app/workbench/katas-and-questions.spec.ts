// workbench-katas-and-questions task 2.4 (and the pure parts of groups 3 and 4): the arrival rule of Decision 4,
// questionnaire addresses from the guest, the typed prompts of Decision 1, the instructions' first paragraph and the
// workspace order of "Open in browser". Against a faked MachineSession (no unkernel, no VM).
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { computed, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Subject } from 'rxjs';
import { Events, type LiveEvent, type Workspace } from '@katalog/shared';
import { MachinePresence } from '../shell/machine-presence';
import { AGENT_QUIET_MS, LOGIN_RECHECK_MS, PROMPTS, WorkbenchKata, firstParagraph, learnerFile, whenQuiet } from './kata/workbench-kata';
import { MachineSession } from './machine/machine-session';
import type { MachineTerminal, RepoState } from './machine/types';
import { orderWorkspaces } from './open-in-browser';
import { isTerminalReply } from './terminal/terminal-view';
import { TYPING_QUIET_MS, WorkbenchUi, mayTakeFront, questionnaireIdOf } from './workbench-ui';

const QID = '7f3c0000-0000-4000-8000-000000000001';

function fakeTerminal(id = 1, kind: 'agent' | 'shell' = 'agent') {
  const listeners = new Set<(b: Uint8Array) => void>();
  const written: string[] = [];
  const history: Uint8Array[] = [];
  const t = {
    id,
    kind,
    title: kind === 'agent' ? 'Claude Code' : 'shell',
    ended: false,
    exited: new Promise<number | null>(() => undefined),
    history: () => history,
    subscribe: (l: (b: Uint8Array) => void) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    write: (d: string | Uint8Array) => void written.push(typeof d === 'string' ? d : new TextDecoder().decode(d)),
    resize: () => undefined,
    close: async () => undefined,
    /** The program prints. */
    print: (s: string) => {
      const b = new TextEncoder().encode(s);
      history.push(b);
      listeners.forEach((l) => l(b));
    },
    written,
  };
  return t;
}

function fakeMachine() {
  return {
    state: signal('running'),
    running: computed(() => true),
    workspace: signal({ id: 'w1', owner: 'bob', name: 'go-practice', agent: 'katalog/claude-code', dir: '/work/h/bob/workspaces/go-practice', objective: '' }),
    repos: signal<RepoState[]>([]),
    agentTitle: computed(() => 'Claude Code'),
    fileChanges: new Subject(),
    openUrl: new Subject<string>(),
    publicUrl: computed(() => location.origin),
    files: null,
    terminal: vi.fn(),
    hasAttempt: vi.fn(() => true),
    resumeAttempt: vi.fn(),
    agentLoggedIn: signal<boolean | null>(true),
    refreshAgentLogin: vi.fn(async () => undefined),
  };
}

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };

function setup() {
  const m = fakeMachine();
  const subs: Sub[] = [];
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      provideHttpClient(),
      provideHttpClientTesting(),
      { provide: MachineSession, useValue: m },
      { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    ],
  });
  const ui = TestBed.inject(WorkbenchUi);
  const http = TestBed.inject(HttpTestingController);
  /** Answers the Questions view's reads (open ones, and the attempt's when there is one). */
  const answerLists = (items: object[] = []) => {
    for (const r of http.match((req) => req.url === '/api/v1/questionnaires')) r.flush({ items, total: items.length, nextOffset: null });
  };
  const emit = async (e: LiveEvent) => {
    const hit = subs.filter((s) => s.types.includes(e.type) && s.match(e));
    const done = Promise.all(hit.map((s) => s.refetch()));
    await Promise.resolve();
    answerLists([{ id: QID, title: 'Prediction', status: 'open', createdAt: '2026-12-07T10:00:00Z', quiz: 'prediction', attempt: null, questions: [] }]);
    await done;
  };
  TestBed.tick();
  answerLists();
  return { m, ui, http, emit };
}

describe('arrival of a questionnaire (Decision 4)', () => {
  afterEach(() => vi.useRealTimers());

  it('the rule: the front only after 3 s without typing', () => {
    expect(mayTakeFront(10_000, 10_000 - TYPING_QUIET_MS)).toBe(true);
    expect(mayTakeFront(10_000, 10_000 - TYPING_QUIET_MS + 1)).toBe(false);
  });

  it('opens a tab and brings it to the front when the learner is not typing; the badge counts it', async () => {
    const { ui, emit } = setup();
    ui.open('/h/bob/workspaces/go-practice/main.go');
    await emit({ type: 'questionnaire.created', questionnaire: QID });
    expect(ui.tabs().map((t) => t.path)).toContain(`q:${QID}`);
    expect(ui.active()).toBe(`q:${QID}`);
    expect(ui.activeTab()?.title).toBe('Prediction');
    expect(ui.unanswered()).toBe(1);
  });

  it('while the learner types it stays in the background, and comes to the front once after a pause', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] });
    const { ui, emit } = setup();
    ui.open('/h/bob/workspaces/go-practice/main.go');
    ui.typed();
    await emit({ type: 'questionnaire.created', questionnaire: QID });
    expect(ui.tabs().map((t) => t.path)).toContain(`q:${QID}`);
    expect(ui.active()).toBe('/h/bob/workspaces/go-practice/main.go');
    vi.advanceTimersByTime(TYPING_QUIET_MS + 600);
    expect(ui.active()).toBe(`q:${QID}`);
    // Once: going back to the file keeps it there.
    ui.active.set('/h/bob/workspaces/go-practice/main.go');
    vi.advanceTimersByTime(10_000);
    expect(ui.active()).toBe('/h/bob/workspaces/go-practice/main.go');
  });

  it("xterm's own replies are not typing; keys are", () => {
    expect(isTerminalReply('\x1b[12;1R')).toBe(true);
    expect(isTerminalReply('\x1b[I')).toBe(true);
    expect(isTerminalReply('\x1b[?1;2c\x1b[O')).toBe(true);
    expect(isTerminalReply('\x1b]11;rgb:ffff/ffff/ffff\x07')).toBe(true);
    expect(isTerminalReply('a')).toBe(false);
    expect(isTerminalReply('\r')).toBe(false);
    expect(isTerminalReply('\x1b[A')).toBe(false); // arrow up
  });

  it('patching a tab with what it has keeps the tabs (an effect that patches must not wake itself)', () => {
    const { ui } = setup();
    ui.openQuestionnaire(QID);
    ui.patch(`q:${QID}`, { title: 'Prediction' });
    const before = ui.tabs();
    ui.patch(`q:${QID}`, { title: 'Prediction' });
    expect(ui.tabs()).toBe(before);
  });

  it('the same questionnaire arriving twice opens one tab', async () => {
    const { ui, emit } = setup();
    await emit({ type: 'questionnaire.created', questionnaire: QID });
    await emit({ type: 'questionnaire.created', questionnaire: QID });
    expect(ui.tabs().filter((t) => t.kind === 'questionnaire')).toHaveLength(1);
  });

  it("the guest's xdg-open of /q/<id> opens the tab; the shell's toasts see it", () => {
    const { m, ui } = setup();
    m.openUrl.next(`${location.origin}/q/${QID}`);
    expect(ui.active()).toBe(`q:${QID}`);
    TestBed.tick();
    expect(TestBed.inject(MachinePresence).questionnaireTabs()).toEqual([QID]);
    expect(TestBed.inject(MachinePresence).workspace()).toBe('go-practice');
  });

  it('only this instance’s /q/<id> addresses are questionnaires', () => {
    expect(questionnaireIdOf(`https://www.katalog.localhost/q/${QID}`, 'https://www.katalog.localhost')).toBe(QID);
    expect(questionnaireIdOf(`https://evil.example/q/${QID}`, 'https://www.katalog.localhost')).toBeNull();
    expect(questionnaireIdOf('https://www.katalog.localhost/katas', 'https://www.katalog.localhost')).toBeNull();
    // The CLI prints the instance's public URL, which on the dev stack is not the page's origin.
    expect(questionnaireIdOf(`https://www.katalog.example/q/${QID}`, ['https://www.katalog.localhost', 'https://www.katalog.example'])).toBe(QID);
  });
});

describe('typed prompts (Decision 1)', () => {
  afterEach(() => vi.useRealTimers());

  it('waits until the agent printed and went quiet, types without Enter, focuses it; Clear types backspaces', async () => {
    vi.useFakeTimers();
    const { m, ui } = setup();
    const t = fakeTerminal();
    m.terminal.mockResolvedValue(t as unknown as MachineTerminal);
    const kata = TestBed.inject(WorkbenchKata);
    const typed = kata.startWithAgent('katalog/go-rate-limiter');
    await vi.advanceTimersByTimeAsync(5000);
    expect(t.written).toEqual([]); // nothing printed yet: not ready
    t.print('Claude Code v2\r\n> ');
    await vi.advanceTimersByTimeAsync(AGENT_QUIET_MS - 200);
    expect(t.written).toEqual([]);
    await vi.advanceTimersByTimeAsync(400);
    await typed;
    expect(t.written).toEqual(['Start the kata katalog/go-rate-limiter.']);
    expect(t.written.join('')).not.toContain('\r');
    expect(ui.terminalId()).toBe(1);
    expect(kata.prompt()?.what).toBe('start katalog/go-rate-limiter');
    kata.clearPrompt();
    expect(t.written[1]).toBe('\x7f'.repeat(PROMPTS.start('katalog/go-rate-limiter').length));
    expect(kata.prompt()).toBeNull();
  });

  it('Enter in the agent terminal takes the strip away', async () => {
    vi.useFakeTimers();
    const { m, ui } = setup();
    const t = fakeTerminal();
    t.print('> ');
    m.terminal.mockResolvedValue(t as unknown as MachineTerminal);
    const kata = TestBed.inject(WorkbenchKata);
    const typed = kata.askToSubmit('go-worker-pool-1');
    await vi.advanceTimersByTimeAsync(AGENT_QUIET_MS + 200);
    await typed;
    expect(t.written).toEqual(['Submit my attempt go-worker-pool-1.']);
    ui.typed(1, '\r');
    expect(kata.prompt()).toBeNull();
  });

  it('before the agent is signed in the prompt waits, and is typed once it is', async () => {
    vi.useFakeTimers();
    const { m } = setup();
    m.agentLoggedIn.set(false);
    const t = fakeTerminal();
    t.print('Choose the text style\r\n');
    m.terminal.mockResolvedValue(t as unknown as MachineTerminal);
    const kata = TestBed.inject(WorkbenchKata);
    await kata.askToSubmit('go-worker-pool-1');
    await vi.advanceTimersByTimeAsync(LOGIN_RECHECK_MS * 2);
    expect(t.written).toEqual([]);
    expect(kata.waiting()?.what).toBe('submit go-worker-pool-1');
    expect(m.refreshAgentLogin).toHaveBeenCalled();
    m.agentLoggedIn.set(true);
    TestBed.tick();
    await vi.advanceTimersByTimeAsync(AGENT_QUIET_MS + 200);
    expect(t.written).toEqual(['Submit my attempt go-worker-pool-1.']);
    expect(kata.waiting()).toBeNull();
  });

  it('Start without agent runs katalog start in a new shell terminal', async () => {
    vi.useFakeTimers();
    const { m } = setup();
    const t = fakeTerminal(2, 'shell');
    t.print('$ ');
    m.terminal.mockResolvedValue(t as unknown as MachineTerminal);
    const done = TestBed.inject(WorkbenchKata).startWithoutAgent('katalog/go-rate-limiter');
    await vi.advanceTimersByTimeAsync(600);
    await done;
    expect(m.terminal).toHaveBeenCalledWith('shell');
    expect(t.written).toEqual(['katalog start katalog/go-rate-limiter\r']);
  });

  it('whenQuiet gives up after its timeout', async () => {
    vi.useFakeTimers();
    let done = false;
    void whenQuiet(fakeTerminal(), 1500, 3000).then(() => (done = true));
    await vi.advanceTimersByTimeAsync(3200);
    expect(done).toBe(true);
  });
});

describe('instructions in the Kata view', () => {
  it('first paragraph: headings, code and lists skipped', () => {
    const md = '# Worker pool with channels\n\n## What is a worker pool?\n\nA worker pool is a fixed number of goroutines.\nSecond line.\n\nMore.';
    expect(firstParagraph(md)).toBe('A worker pool is a fixed number of goroutines.\nSecond line.');
    expect(firstParagraph('```go\nx := 1\n\ny := 2\n```\n\n- a list\n\nText.')).toBe('Text.');
    expect(firstParagraph('# Only a title')).toBeNull();
  });

  it('the learner file from katalog.yaml, README.md by default', () => {
    expect(learnerFile('title: x\ninstructions:\n  learner:\n    file: docs/LEARN.md\n  teacher:\n    file: TEACHER.md\n')).toBe('docs/LEARN.md');
    expect(learnerFile('title: x\n')).toBe('README.md');
    expect(learnerFile(null)).toBe('README.md');
  });
});

describe('Open in browser: the workspace order (Decision 2)', () => {
  const ws = (id: string, at: string) => ({ id, name: id, createdAt: at, generatedAt: null }) as unknown as Workspace;

  it('launched in this browser first (last launched first), then the most recently changed', () => {
    const all = [ws('a', '2026-01-01'), ws('b', '2026-03-01'), ws('c', '2026-02-01'), ws('d', '2026-04-01')];
    expect(orderWorkspaces(all, [{ id: 'c' }, { id: 'a' }]).map((w) => w.id)).toEqual(['c', 'a', 'd', 'b']);
  });
});
