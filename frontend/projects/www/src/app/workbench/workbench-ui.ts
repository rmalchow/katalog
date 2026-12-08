import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { Subject } from 'rxjs';
import { ApiClient, Events, Toasts, type Questionnaire } from '@katalog/shared';
import { MachinePresence } from '../shell/machine-presence';
import { DeviceStore, type LayoutPreset } from './machine/device-store';
import { MachineSession } from './machine/machine-session';
import type { MachineTerminal } from './machine/types';
import { whenQuiet } from './terminal/when-quiet';

/**
 * What an editor tab shows: a file of /work in Monaco, a questionnaire's form (workbench-katas-and-questions
 * Decision 3), or a Markdown file of /work rendered (the kata's learner instructions).
 */
export type TabKind = 'file' | 'questionnaire' | 'markdown';

/** An editor tab. `path` is its key: the file's /work path, `q:<id>`, or `md:<path>`. */
export interface EditorTab {
  kind: TabKind;
  path: string;
  title: string;
  /** Edits not yet written to the machine (only this tab, ux.html "three places"). */
  dirty: boolean;
  /** The guest changed the file while the tab had unsaved edits: the learner's text is kept. */
  changedInMachine: boolean;
  /** When the guest last changed it (follow edits). */
  guestEditAt: number | null;
  savedAt: number | null;
  /** questionnaire: its id; markdown: the file's /work path. */
  ref?: string;
}

export type SideView = 'kata' | 'files' | 'questions' | 'sync';

/** Paths the editor never follows: git's own files and dependency folders. */
const IGNORED = /\/(\.git|node_modules|\.cache|vendor)(\/|$)/;

/** A questionnaire comes to the front only when the learner has not typed for this long (Decision 4). */
export const TYPING_QUIET_MS = 3000;
/** How long a questionnaire that arrived while the learner typed may still come to the front. */
const FRONT_WITHIN_MS = 120_000;

/**
 * Who sent a questionnaire, as the learner knows it: the bridged CLI in the machine signs in as the OAuth client
 * "Browser workbench" (backend/internal/oauth/workbench.go), which means the agent or a shell in this machine.
 */
export function sourceName(client: string | null | undefined): string | null {
  if (!client) return null;
  return client === 'Browser workbench' ? 'your machine' : client;
}

/** Decision 4: whether a questionnaire that arrives now may take the front, given when the learner last typed. */
export function mayTakeFront(now: number, lastTypedAt: number): boolean {
  return now - lastTypedAt >= TYPING_QUIET_MS;
}

/**
 * The /q/<id> path of a questionnaire on this instance, or null for any other URL. `origins`: the page's and the
 * instance's public URL (the CLI in the machine prints the latter; on the dev stack they differ).
 */
export function questionnaireIdOf(url: string, origins: string | string[]): string | null {
  const all = (Array.isArray(origins) ? origins : [origins]).filter(Boolean);
  try {
    const u = new URL(url, all[0]);
    if (!all.some((o) => new URL(o).origin === u.origin)) return null;
    return /^\/q\/([0-9a-f-]{36})\/?$/i.exec(u.pathname)?.[1] ?? null;
  } catch {
    return null;
  }
}

/**
 * How a /work path reads in the editor's path bar and tab tooltips: from the attempt or workspace folder on
 * (`go-worker-pool-1/pool.go`, `go-practice/AGENTS.md`), never `/katalog.localhost/bob/attempts/…` (UAT round 3).
 */
export function shownPath(path: string): string {
  return /^\/[^/]+\/[^/]+\/(?:attempts|workspaces)\/(.+)$/.exec(path)?.[1] ?? path;
}

/** The keyboard shortcut for a new shell terminal, as VS Code has it (no browser takes Ctrl+Shift+`). */
export const NEW_TERMINAL_KEYS = 'Ctrl+Shift+`';

/** Whether a key event is the new-terminal shortcut (by key position: on many layouts ` is a dead key). */
export function isNewTerminalKey(e: Pick<KeyboardEvent, 'ctrlKey' | 'shiftKey' | 'altKey' | 'metaKey' | 'code'>): boolean {
  return e.ctrlKey && e.shiftKey && !e.altKey && !e.metaKey && e.code === 'Backquote';
}

/** A guest path quoted for bash. */
function shellQuote(p: string): string {
  return /^[\w./-]+$/.test(p) ? p : `'${p.replace(/'/g, `'\\''`)}'`;
}

/**
 * The workbench frame's state (open tabs, active view, layout), kept in the root injector so that it survives
 * navigating away from the workbench and back, as the machine does. It also receives questionnaires while a machine
 * runs (Decision 4): each new one opens as a background tab and comes to the front once, when the learner is not
 * typing.
 */
@Injectable({ providedIn: 'root' })
export class WorkbenchUi {
  private readonly machine = inject(MachineSession);
  private readonly device = inject(DeviceStore);
  private readonly api = inject(ApiClient);
  private readonly presence = inject(MachinePresence);
  private readonly toasts = inject(Toasts);

  readonly tabs = signal<EditorTab[]>([]);
  readonly active = signal<string | null>(null);
  /** The side bar's view: the Kata view first, which offers a kata while none is open (ux.html § 5). */
  readonly view = signal<SideView | null>('kata');
  readonly preset = signal<LayoutPreset>(this.device.layoutPreset());
  readonly followEdits = signal(this.device.followEdits());
  readonly activeTab = computed(() => this.tabs().find((t) => t.path === this.active()) ?? null);
  /** The terminal shown in the bottom panel (MachineTerminal.id). */
  readonly terminalId = signal<number | null>(null);
  /** Bumped to focus the shown terminal again (a typed prompt). */
  readonly terminalFocus = signal(0);
  /** A terminal to focus once its view exists (a new shell): showTerminal before the view was made. */
  pendingTerminalFocus: number | null = null;
  /**
   * Terminals' tab-focus mode, toggled with Ctrl+M as in the editor: Tab and Shift+Tab move focus out of the terminal
   * instead of reaching the program (UAT round 2, finding 2: a keyboard trap otherwise).
   */
  readonly terminalTabFocus = signal(false);
  /** The workbench address's `q` and `step` (set by the page): the step of the questionnaire tab shown. */
  readonly url = signal<{ q?: string; step?: string }>({});
  /** The step each questionnaire tab was last on, for the tabs not in the address. */
  private readonly steps = new Map<string, string>();
  /** When the learner last typed in the editor or a terminal (Decision 4). */
  private lastTypedAt = 0;
  /** The user's open questionnaires and those of the current attempt (Questions view), refreshed on questionnaire.*. */
  readonly questionnaires = signal<Questionnaire[]>([]);
  /** The attempt the Kata and Questions views are about (its id), set by WorkbenchKata. */
  readonly attemptId = signal<string | null>(null);
  /**
   * The current attempt's clone (MemoryFs path, e.g. /katalog.localhost/bob/attempts/go-worker-pool-1), set by
   * WorkbenchKata: the Files view's root, where new shell terminals start.
   */
  readonly attemptDir = signal<string | null>(null);
  /** Terminals the learner typed in: the page never types a `cd` into those. */
  private readonly touched = new Set<number>();
  /** Attempt folders already revealed (instructions opened, shell moved there) for this workspace. */
  private readonly revealed = new Set<string>();
  readonly unanswered = computed(() => this.questionnaires().filter((q) => q.status === 'open').length);
  /** The workspace whose tabs these are; another workspace starts with none. */
  private workspaceId: string | null = null;
  private burst: string[] = [];
  private burstTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly frontTimers = new Set<ReturnType<typeof setInterval>>();
  private readonly arrived = new Set<string>();

  constructor() {
    const sub = this.machine.fileChanges.subscribe((c) => {
      if (c.by !== 'guest') return;
      const path = c.to ?? c.path;
      this.patch(path, { guestEditAt: Date.now() });
      if (this.followEdits() && (c.type === 'write' || c.type === 'create' || c.type === 'rename') && !IGNORED.test(path)) this.queueFollow(path);
    });
    // The guest's xdg-open of <public>/q/<id> (the CLI's fallback when no following tab showed it) opens the tab.
    const open = this.machine.openUrl.subscribe((url) => {
      const id = questionnaireIdOf(url, [location.origin, this.machine.publicUrl()]);
      if (id) this.openQuestionnaire(id);
    });
    const destroy = inject(DestroyRef);
    destroy.onDestroy(() => {
      sub.unsubscribe();
      open.unsubscribe();
      for (const t of this.frontTimers) clearInterval(t);
    });

    // Arrival (Decision 4): match collects the ids, refetch handles them (as QuestionnaireToasts does).
    const created = new Set<string>();
    const events = inject(Events);
    events.on(
      ['questionnaire.created'],
      (e) => {
        if (!e.questionnaire || !this.machine.running()) return false;
        created.add(e.questionnaire);
        return true;
      },
      async () => {
        const ids = [...created];
        created.clear();
        await this.loadQuestionnaires();
        for (const id of ids) this.arrive(id);
      },
    );
    events.on(
      ['questionnaire.answered', 'questionnaire.submitted', 'questionnaire.declined', 'questionnaire.cancelled', 'questionnaire.expired'],
      () => this.machine.running(),
      () => this.loadQuestionnaires(),
    );
    effect(() => {
      this.attemptId();
      if (this.machine.state() === 'running') untracked(() => void this.loadQuestionnaires());
    });
    // The shell's toasts and the follow mode ask the presence which questionnaire tabs are open.
    effect(() => {
      const ids = this.tabs().filter((t) => t.kind === 'questionnaire').map((t) => t.ref!);
      untracked(() => this.presence.questionnaireTabs.set(ids));
    });
    effect(() => {
      const ws = this.machine.workspace();
      const on = this.machine.running();
      untracked(() => this.presence.workspace.set(on ? (ws?.name ?? null) : null));
    });
  }

  /** Forget the tabs when another workspace launches. */
  forWorkspace(id: string): void {
    if (this.workspaceId === id) return;
    this.workspaceId = id;
    this.tabs.set([]);
    this.active.set(null);
    this.steps.clear();
    this.arrived.clear();
    this.revealed.clear();
    this.touched.clear();
  }

  open(path: string, background = false): void {
    this.add({ kind: 'file', path, title: path.slice(path.lastIndexOf('/') + 1) }, background);
  }

  /** A questionnaire as a tab (its title follows once read). */
  openQuestionnaire(id: string, background = false): void {
    const known = this.questionnaires().find((q) => q.id === id);
    this.add({ kind: 'questionnaire', path: `q:${id}`, ref: id, title: known?.title ?? 'Questions' }, background);
  }

  /** A Markdown file of /work, rendered. */
  openMarkdown(path: string, title?: string): void {
    this.add({ kind: 'markdown', path: `md:${path}`, ref: path, title: title ?? path.slice(path.lastIndexOf('/') + 1) }, false);
  }

  private add(t: Pick<EditorTab, 'kind' | 'path' | 'title' | 'ref'>, background: boolean): void {
    if (!this.tabs().some((x) => x.path === t.path)) {
      const tab: EditorTab = { dirty: false, changedInMachine: false, guestEditAt: null, savedAt: null, ...t };
      this.tabs.update((ts) => [...ts, tab]);
    }
    if (!background || !this.active()) this.active.set(t.path);
  }

  close(path: string): void {
    const ts = this.tabs();
    const i = ts.findIndex((t) => t.path === path);
    if (i < 0) return;
    const next = ts.filter((t) => t.path !== path);
    this.tabs.set(next);
    if (this.active() === path) this.active.set(next[Math.min(i, next.length - 1)]?.path ?? null);
  }

  patch(path: string, p: Partial<EditorTab>): void {
    const tab = untracked(() => this.tabs()).find((t) => t.path === path);
    // Nothing changes: no new tabs array (effects that patch must not wake what reads the tabs).
    if (!tab || (Object.keys(p) as (keyof EditorTab)[]).every((k) => tab[k] === p[k])) return;
    this.tabs.update((ts) => ts.map((t) => (t.path === path ? { ...t, ...p } : t)));
  }

  setPreset(p: LayoutPreset): void {
    this.preset.set(p);
    this.device.setLayoutPreset(p);
  }

  setFollowEdits(on: boolean): void {
    this.followEdits.set(on);
    this.device.setFollowEdits(on);
  }

  toggleView(v: SideView): void {
    this.view.update((cur) => (cur === v ? null : v));
  }

  /** Enter pressed in a terminal (its id). */
  readonly sent = new Subject<number>();

  /** The learner typed in the editor or a terminal (`terminal`: its id, `data`: the keys). */
  typed(terminal?: number, data?: string): void {
    this.lastTypedAt = Date.now();
    if (terminal !== undefined) this.touched.add(terminal);
    if (terminal !== undefined && data?.includes('\r')) this.sent.next(terminal);
  }

  /** Show a terminal and focus it. */
  showTerminal(id: number): void {
    this.pendingTerminalFocus = id;
    this.terminalId.set(id);
    this.terminalFocus.update((n) => n + 1);
  }

  /** A new shell terminal in the current attempt (the workspace without one), shown and focused. */
  async newShell(): Promise<MachineTerminal | null> {
    const dir = this.attemptDir();
    try {
      const t = await this.machine.terminal('shell', { cwd: dir ? `/work${dir}` : undefined });
      this.showTerminal(t.id);
      return t;
    } catch (e) {
      this.toasts.error(e instanceof Error ? e.message : 'Could not start a terminal.');
      return null;
    }
  }

  /**
   * A kata became the current one (started, picked, resumed; UAT round 3): its learner instructions open in the
   * editor, and the first shell terminal, while the learner has not typed in it, changes into its folder.
   * Once per attempt folder and workspace.
   */
  reveal(dir: string, instructions: string | null): void {
    if (this.revealed.has(dir)) return;
    this.revealed.add(dir);
    if (instructions) this.open(instructions);
    void this.moveShell(`/work${dir}`);
  }

  private async moveShell(guest: string): Promise<void> {
    const t = this.machine.terminals().find((x) => x.kind === 'shell' && !x.ended);
    if (!t || t.cwd === guest || this.touched.has(t.id)) return;
    await whenQuiet(t, 300, 20_000);
    if (t.ended || this.touched.has(t.id)) return;
    t.cwd = guest;
    t.write(`cd ${shellQuote(guest)}\r`);
  }

  /** The step a questionnaire tab shows: the address's while it is the one in the address, else its last one. */
  stepOf(id: string): string | undefined {
    const u = this.url();
    return u.q === id ? u.step : this.steps.get(id);
  }

  rememberStep(id: string, step: string): void {
    this.steps.set(id, step);
  }

  /** Decision 4: a background tab, and the front once while the learner is not typing. */
  arrive(id: string): void {
    if (this.arrived.has(id)) return;
    this.arrived.add(id);
    this.openQuestionnaire(id, true);
    const since = Date.now();
    const front = () => {
      if (!this.tabs().some((t) => t.ref === id)) return true; // closed meanwhile
      if (Date.now() - since > FRONT_WITHIN_MS) return true;
      if (!mayTakeFront(Date.now(), this.lastTypedAt)) return false;
      this.active.set(`q:${id}`);
      return true;
    };
    if (front()) return;
    // One timer per questionnaire: a second arrival must not cancel the first one's way to the front.
    const timer = setInterval(() => {
      if (front()) {
        clearInterval(timer);
        this.frontTimers.delete(timer);
      }
    }, 500);
    this.frontTimers.add(timer);
  }

  /** The user's open questionnaires plus every one of the current attempt (Questions view). */
  async loadQuestionnaires(): Promise<void> {
    try {
      const attempt = this.attemptId();
      const [open, ofAttempt] = await Promise.all([
        this.api.get<{ items: Questionnaire[] }>('/api/v1/questionnaires', { status: 'open', limit: 100 }),
        attempt ? this.api.get<{ items: Questionnaire[] }>('/api/v1/questionnaires', { attempt, limit: 100 }) : Promise.resolve({ items: [] }),
      ]);
      const byId = new Map<string, Questionnaire>();
      for (const q of [...ofAttempt.items, ...open.items]) byId.set(q.id, q);
      const list = [...byId.values()].sort((a, b) => b.createdAt.localeCompare(a.createdAt));
      this.questionnaires.set(list);
      // Tab titles follow the questionnaires' titles.
      for (const q of list) this.patch(`q:${q.id}`, { title: q.title });
    } catch {
      // keep what is shown
    }
  }

  /**
   * Follow edits: files the agent writes open in background tabs. A burst of many files (a checkout, a build) opens
   * none: only up to 3 distinct files within 1.5 s are followed.
   */
  private queueFollow(path: string): void {
    if (!this.burst.includes(path)) this.burst.push(path);
    this.burstTimer ??= setTimeout(() => {
      const files = this.burst;
      this.burst = [];
      this.burstTimer = null;
      if (files.length > 3) return;
      const fs = this.machine.files;
      for (const f of files) if (fs?.stat(f)?.type === 'file') this.open(f, true);
    }, 1500);
  }
}
