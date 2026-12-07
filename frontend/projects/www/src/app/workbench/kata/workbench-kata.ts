import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { ApiClient, Events, Toasts, type Attempt, type AttemptDetail } from '@katalog/shared';
import { MachineSession } from '../machine/machine-session';
import type { MachineTerminal } from '../machine/types';
import { WorkbenchUi } from '../workbench-ui';

/** How often a waiting prompt checks the agent's login. */
export const LOGIN_RECHECK_MS = 3000;

/** The agent counts as ready once its terminal printed something and then stayed quiet this long (Decision 1). */
export const AGENT_QUIET_MS = 1500;

/** The fixed prompts of Decision 1; the learner sends them. */
export const PROMPTS = {
  start: (ref: string) => `Start the kata ${ref}.`,
  continue: (name: string) => `Continue my attempt ${name}.`,
  submit: (name: string) => `Submit my attempt ${name}.`,
};

/** A prompt typed into the agent terminal and not sent: what the strip above the terminals says. */
export interface TypedPrompt {
  text: string;
  /** "start katalog/go-rate-limiter", "continue go-worker-pool-1", "submit go-worker-pool-1". */
  what: string;
}

/**
 * Resolves once `t` has printed something and then printed nothing for `quietMs` (or after `timeoutMs` anyway).
 * Output replayed from its history counts as printed just now.
 */
export function whenQuiet(t: Pick<MachineTerminal, 'history' | 'subscribe' | 'ended'>, quietMs: number, timeoutMs = 180_000): Promise<void> {
  return new Promise((resolve) => {
    let last = t.history().length ? Date.now() : 0;
    const off = t.subscribe(() => (last = Date.now()));
    const start = Date.now();
    const timer = setInterval(() => {
      const now = Date.now();
      if ((last && now - last >= quietMs) || now - start > timeoutMs || t.ended) {
        clearInterval(timer);
        off();
        resolve();
      }
    }, 100);
  });
}

/** The first paragraph of a Markdown text: headings, code, lists and HTML skipped. */
export function firstParagraph(md: string): string | null {
  const blocks = md.replace(/\r\n/g, '\n').split(/\n\s*\n/);
  let fence = false;
  for (const raw of blocks) {
    const b = raw.trim();
    if (!b) continue;
    const fences = (b.match(/^```/gm) ?? []).length;
    if (fence || b.startsWith('```')) {
      if (fences % 2 === 1) fence = !fence;
      continue;
    }
    if (/^(#|<|[-*+] |\d+\. |>|\||!\[)/.test(b)) continue;
    return b;
  }
  return null;
}

/** The learner instructions file a kata's `katalog.yaml` names (`instructions.learner.file`), README.md by default. */
export function learnerFile(manifest: string | null): string {
  const m = manifest && /^instructions:\s*\n(?:[ \t]+.*\n)*?[ \t]+learner:\s*\n[ \t]+file:\s*["']?([^"'\s#]+)/m.exec(manifest);
  return m?.[1] ?? 'README.md';
}

/**
 * The kata side of the workbench (workbench-katas-and-questions Decisions 1, 2): which attempt the Kata view is
 * about, its detail and instructions, and the prompts typed into the agent terminal. Root-scoped like the machine.
 */
@Injectable({ providedIn: 'root' })
export class WorkbenchKata {
  private readonly machine = inject(MachineSession);
  private readonly ui = inject(WorkbenchUi);
  private readonly api = inject(ApiClient);
  private readonly toasts = inject(Toasts);

  /** The attempt the address names (?attempt=), or the one the learner picked. */
  readonly wanted = signal<string | null>(null);
  /** The user's attempts (GET /api/v1/attempts). */
  readonly attempts = signal<Attempt[]>([]);
  readonly detail = signal<AttemptDetail | null>(null);
  readonly prompt = signal<TypedPrompt | null>(null);
  /** A prompt waiting for the agent's login (UAT: typed into its theme or sign-in screen it picked an option). */
  readonly waiting = signal<TypedPrompt | null>(null);
  private loginPoll: ReturnType<typeof setInterval> | null = null;
  /** Set while an attempt is being got into the machine (resume). */
  readonly getting = signal<string | null>(null);
  /** `start`/`attempt` addresses already acted on in this tab (workspace|attempt|start), so coming back types nothing. */
  readonly handled = new Set<string>();
  private promptTyped: { terminal: MachineTerminal; length: number } | null = null;

  /** Names of the attempts cloned in the machine. */
  readonly cloned = computed(() => this.machine.repos().filter((r) => r.kind === 'attempt').map((r) => r.name));

  /** The attempt being worked on: the wanted one, else the most recently active one cloned in attempts/. */
  readonly current = computed<Attempt | null>(() => {
    const all = this.attempts();
    const w = this.wanted();
    if (w) {
      const a = all.find((x) => x.name === w);
      if (a) return a;
    }
    const here = new Set(this.cloned());
    return all.filter((a) => here.has(a.name)).sort((a, b) => b.lastActivityAt.localeCompare(a.lastActivityAt))[0] ?? null;
  });

  /** Open attempts to continue (not passed, not abandoned), most recent first. */
  readonly open = computed(() =>
    this.attempts()
      .filter((a) => a.status !== 'passed' && !a.abandonedAt)
      .sort((a, b) => b.lastActivityAt.localeCompare(a.lastActivityAt)),
  );

  /** The current attempt's clone in the machine (MemoryFs path), or null when it is not cloned. */
  readonly folder = computed(() => {
    const a = this.current();
    const repo = a && this.machine.repos().find((r) => r.kind === 'attempt' && r.name === a.name);
    return repo ? repo.path.slice('/work'.length) : null;
  });

  /** The instructions file in the attempt's clone and its first paragraph (Markdown), once the clone is there. */
  readonly instructions = computed(() => {
    const dir = this.folder();
    const fs = this.machine.files;
    this.machine.repos(); // re-read after a pull
    if (!dir || !fs) return null;
    const read = (p: string) => (fs.stat(p)?.type === 'file' ? new TextDecoder().decode(fs.readFile(p)) : null);
    const path = `${dir}/${learnerFile(read(`${dir}/katalog.yaml`))}`;
    const text = read(path);
    return text === null ? null : { path, first: firstParagraph(text) };
  });

  constructor() {
    effect(() => {
      const a = this.current();
      untracked(() => this.ui.attemptId.set(a?.id ?? null));
      if (a) untracked(() => void this.loadDetail(a.id));
      else this.detail.set(null);
    });
    effect(() => {
      // A new attempt appeared in the machine (the agent or a shell started one): read the attempts again.
      const names = this.cloned();
      const known = new Set(untracked(this.attempts).map((a) => a.name));
      if (this.machine.state() === 'running' && (names.some((n) => !known.has(n)) || !untracked(this.attempts).length)) untracked(() => void this.loadAttempts());
    });
    const events = inject(Events);
    events.on(
      ['attempt.updated', 'submission.created', 'review.posted', 'review.requested', 'review.request.withdrawn', 'ai.job.updated'],
      (e) => !!e.attempt && e.attempt === this.current()?.id,
      () => this.refresh(),
    );
    events.on(['attempt.updated', 'attempt.deleted'], () => this.machine.running(), () => this.loadAttempts());
    // Enter in the agent terminal sent the typed prompt (or what the learner made of it): the strip goes.
    const sent = this.ui.sent.subscribe((id) => {
      if (this.promptTyped?.terminal.id === id) this.dismissPrompt();
    });
    // The agent signed in: the waiting prompt is typed now.
    effect(() => {
      const w = this.waiting();
      if (!w || this.machine.agentLoggedIn() !== true) return;
      untracked(() => {
        this.stopLoginPoll();
        this.waiting.set(null);
        void this.typePrompt(w.text, w.what);
      });
    });
    inject(DestroyRef).onDestroy(() => {
      sent.unsubscribe();
      this.stopLoginPoll();
    });
  }

  async loadAttempts(): Promise<void> {
    try {
      const r = await this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', { limit: 100 });
      this.attempts.set(r.attempts);
    } catch {
      // keep what is shown
    }
  }

  private async loadDetail(id: string): Promise<void> {
    try {
      const d = await this.api.get<AttemptDetail>(`/api/v1/attempts/${encodeURIComponent(id)}`);
      if (this.current()?.id === id) this.detail.set(d);
    } catch {
      // keep what is shown
    }
  }

  /** Live: the attempt and its list item. */
  async refresh(): Promise<void> {
    const a = this.current();
    if (!a) return;
    await Promise.all([this.loadDetail(a.id), this.loadAttempts()]);
  }

  // ---- prompts (Decision 1) ----

  /** Types `text` into the agent terminal once the agent is ready, focuses it, and shows the strip. Never sends. */
  async typePrompt(text: string, what: string): Promise<void> {
    const t = await this.machine.terminal('agent');
    this.ui.showTerminal(t.id);
    if (this.machine.agentLoggedIn() !== true) {
      // Not signed in (or not known yet): wait for the login, checking the agent's home every few seconds.
      this.clearPrompt();
      this.waiting.set({ text, what });
      if (!this.loginPoll) this.loginPoll = setInterval(() => void this.machine.refreshAgentLogin(), LOGIN_RECHECK_MS);
      void this.machine.refreshAgentLogin();
      return;
    }
    await whenQuiet(t, AGENT_QUIET_MS);
    if (t.ended) return;
    this.clearPrompt();
    t.write(text);
    this.promptTyped = { terminal: t, length: text.length };
    this.prompt.set({ text, what });
    this.ui.showTerminal(t.id);
  }

  /** Cancel a prompt that waits for the agent's login. */
  cancelWaiting(): void {
    this.waiting.set(null);
    this.stopLoginPoll();
  }

  private stopLoginPoll(): void {
    if (this.loginPoll) clearInterval(this.loginPoll);
    this.loginPoll = null;
  }

  /** Clear: as many backspaces as were typed. */
  clearPrompt(): void {
    const p = this.promptTyped;
    if (p && !p.terminal.ended) p.terminal.write('\x7f'.repeat(p.length));
    this.promptTyped = null;
    this.prompt.set(null);
  }

  /** The learner sent or edited the prompt: the strip goes, the text stays where it is. */
  dismissPrompt(): void {
    this.promptTyped = null;
    this.prompt.set(null);
  }

  startWithAgent(ref: string): Promise<void> {
    return this.typePrompt(PROMPTS.start(ref), `start ${ref}`);
  }

  /** "Start without agent": `katalog start <ref>` in a new shell terminal, visibly. */
  async startWithoutAgent(ref: string): Promise<void> {
    const t = await this.machine.terminal('shell');
    this.ui.showTerminal(t.id);
    await whenQuiet(t, 300, 20_000);
    t.write(`katalog start ${ref}\r`);
  }

  /** Continue an attempt: get it into the machine unless it is there, make it current, type the prompt. */
  async continueWithAgent(name: string): Promise<void> {
    this.wanted.set(name);
    if (!(await this.ensure(name))) return;
    await this.typePrompt(PROMPTS.continue(name), `continue ${name}`);
  }

  askToSubmit(name: string): Promise<void> {
    return this.typePrompt(PROMPTS.submit(name), `submit ${name}`);
  }

  /** `katalog resume <name>` unless the attempt is cloned; false (with a toast) when that failed. */
  async ensure(name: string): Promise<boolean> {
    if (this.machine.hasAttempt(name)) return true;
    this.getting.set(name);
    try {
      await this.machine.resumeAttempt(name);
      return true;
    } catch (e) {
      this.toasts.error(e instanceof Error ? e.message : `Could not get ${name}.`);
      return false;
    } finally {
      this.getting.set(null);
    }
  }

  /**
   * The address's `start` and `attempt` (Decision 2), once per value while the machine runs: `attempt` is resumed
   * into the machine at boot (MachineSession.launch) or here, then the continue prompt; `start` types the start prompt.
   */
  async handleParams(p: { start?: string; attempt?: string }): Promise<void> {
    if (p.attempt) await this.continueWithAgent(p.attempt);
    else if (p.start) await this.startWithAgent(p.start);
  }
}
