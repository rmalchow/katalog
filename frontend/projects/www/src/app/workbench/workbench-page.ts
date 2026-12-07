import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Action, Session } from '@katalog/shared';
import { NotFoundPage } from '../pages/not-found/not-found';
import { BootSteps } from './boot-steps';
import { WorkbenchFrame } from './frame';
import { MachineSession, WorkspaceNotFoundError } from './machine/machine-session';
import { describeUnpushed } from './machine/sync';
import { WorkbenchKata } from './kata/workbench-kata';
import { WorkbenchUi } from './workbench-ui';

/** xterm.js's and Monaco's global CSS: a non-injected style bundle (angular.json), linked when the workbench opens. */
function loadWorkbenchStyles(): void {
  if (document.querySelector('link[data-workbench-styles]')) return;
  const l = document.createElement('link');
  l.rel = 'stylesheet';
  l.href = 'workbench.css';
  l.dataset['workbenchStyles'] = '';
  document.head.appendChild(l);
}

/**
 * /workbench/:workspace (ux.html § 3–8, design.md Decision 3): the signed-in user's own workspace of that name,
 * booted in this tab, or the not-found state. The machine belongs to MachineSession, so leaving this page keeps it.
 */
@Component({
  selector: 'kt-workbench-page',
  imports: [RouterLink, Action, NotFoundPage, BootSteps, WorkbenchFrame],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.frame]': 'showFrame()' },
  template: `
    @if (notFound()) {
      <div class="pad"><kt-not-found-page /></div>
    } @else if (other(); as o) {
      <div class="card" role="alert">
        <h1>{{ o }} is running in this tab</h1>
        <p>One tab runs one machine. Stop {{ o }} to open {{ workspace() }} here; its files stay in this browser.</p>
        @if (machine.unpushed().length) {
          <p data-testid="other-unpushed"><strong>{{ unpushedText() }} not on Katalog.</strong> They stay in this browser and come back when you launch {{ o }} here again.</p>
        }
        <div class="actions">
          <button ktAction tone="primary" (click)="switchWorkspace()">Stop {{ o }} and open {{ workspace() }}</button>
          <a ktAction kind="text" [routerLink]="['/workbench', o]">Back to {{ o }}</a>
        </div>
      </div>
    } @else if (machine.blocker(); as b) {
      <div class="card" role="alert" [attr.data-blocker]="b.kind">
        @switch (b.kind) {
          @case ('in-use') {
            @if (b.what === 'workspace') {
              <h1>{{ workspace() }} is running in another tab</h1>
              <p>One browser runs one machine per workspace, so your files don't diverge.</p>
            } @else {
              <h1>{{ machine.agentTitle() }}'s home is in use by another tab</h1>
              <p>Another tab runs a workspace with the same agent. Its login and history are one disk, used by one tab at a time.</p>
            }
            <div class="actions">
              <button ktAction (click)="machine.switchToOther()">Switch to it</button>
              <button ktAction tone="primary" [busy]="taking()" (click)="takeOver()">Run here instead</button>
            </div>
            <p class="muted">"Run here instead" stops the other tab's machine after it saves.</p>
          }
          @case ('version') {
            <h1>This page and the machine images don't match</h1>
            <p>The images on this site were built for unkernel {{ b.index }}; this page runs {{ b.bundled }}. Reload the page; if it stays, the site is being updated.</p>
            <div class="actions"><button ktAction tone="primary" icon="refresh" (click)="reload()">Reload</button></div>
          }
          @case ('unsupported') {
            <h1>This browser can't run the Linux machine</h1>
            <p>{{ b.reason }}</p>
            <div class="actions"><a ktAction tone="primary" [routerLink]="setupLink()">Set up on your computer</a></div>
          }
          @case ('outdated') {
            <h1>{{ workspace() }} has newer templates</h1>
            <p>Regenerating brings the browser's Katalog connection into the workspace (a new commit on Katalog). Your own files are kept.</p>
            <div class="actions">
              <button ktAction tone="primary" icon="refresh" (click)="machine.resolveOutdated(true)">Regenerate and continue</button>
              <button ktAction kind="text" (click)="machine.resolveOutdated(false)">Continue without</button>
            </div>
          }
          @case ('failed') {
            <h1>The machine could not start</h1>
            <p>{{ b.message }}</p>
            <div class="actions">
              <button ktAction tone="primary" icon="refresh" (click)="machine.restart()">Try again</button>
              <button ktAction kind="text" icon="copy" (click)="copyDetails()">Copy error details</button>
            </div>
          }
          @case ('signed-in-as-other') {
            <h1>You signed in as another account</h1>
            <p>The machine was stopped; its files stay in this browser for the account that ran it.</p>
            <div class="actions"><a ktAction tone="primary" routerLink="/dashboard">Go to your dashboard</a></div>
          }
        }
      </div>
      @if (b.kind === 'outdated' || b.kind === 'failed') { <kt-boot-steps /> }
    } @else if (machine.state() === 'crashed') {
      <div class="card" role="alert" data-blocker="crashed">
        <h1>The machine stopped</h1>
        <p>Your files on this browser are kept{{ keptText() }}. {{ machine.agentTitle() }}'s conversation is lost.</p>
        <div class="actions">
          <button ktAction tone="primary" icon="refresh" (click)="machine.restart()">Restart</button>
          <button ktAction kind="text" icon="copy" (click)="copyDetails()">Copy error details</button>
        </div>
      </div>
    } @else if (machine.state() === 'stopped' && mine()) {
      <div class="card">
        <h1>{{ workspace() }} is stopped</h1>
        <p>Your files are kept in this browser.</p>
        <div class="actions"><button ktAction tone="primary" icon="play" (click)="start()">Launch again</button></div>
      </div>
    } @else if (showFrame()) {
      <kt-workbench-frame />
    } @else {
      <kt-boot-steps />
    }
  `,
  styles: `
    :host { display: block; height: 100%; overflow: auto; }
    :host(.frame) { overflow: hidden; }
    .pad { padding: var(--space-5) var(--space-6); }
    .card { max-width: 36rem; margin: var(--space-6) auto var(--space-4); padding: var(--space-5); background: var(--color-surface); border: 1px solid var(--color-border); border-radius: var(--radius-l, var(--radius-m)); box-shadow: var(--shadow-1, none); }
    .card h1 { margin: 0 0 var(--space-2); font-size: var(--font-size-l, 1.25rem); }
    .card p { margin: 0 0 var(--space-3); }
    .actions { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-bottom: var(--space-2); }
  `,
})
export class WorkbenchPage {
  protected readonly machine = inject(MachineSession);
  private readonly ui = inject(WorkbenchUi);
  private readonly session = inject(Session);
  /** Route parameter: the workspace's name. */
  readonly workspace = input.required<string>();
  /** ?file=<path relative to the workspace>: the Files view's links. */
  readonly file = input<string>();
  /** ?start=<owner>/<kata>: type the start prompt once the agent is ready (workbench-katas-and-questions Decision 2). */
  readonly startRef = input<string | undefined>(undefined, { alias: 'start' });
  /** ?attempt=<name>: the attempt to work on, got into the machine at boot unless it is there. */
  readonly attempt = input<string>();
  /** ?q=<id>&step=: the questionnaire tab shown and its step (Decision 3). */
  readonly q = input<string>();
  readonly step = input<string>();
  private readonly router = inject(Router);
  private readonly kata = inject(WorkbenchKata);


  protected readonly notFound = signal(false);
  protected readonly taking = signal(false);
  /** Another workspace runs in this tab. */
  protected readonly other = signal<string | null>(null);
  protected readonly mine = computed(() => this.machine.workspace()?.name === this.workspace());
  protected readonly showFrame = computed(() => this.mine() && this.machine.state() === 'running' && !this.machine.blocker());
  protected readonly unpushedText = computed(() => describeUnpushed(this.machine.unpushed()));
  protected readonly keptText = computed(() => {
    const u = this.machine.unpushed();
    return u.length ? `: ${describeUnpushed(u)} in ${u.map((r) => r.name).join(', ')}` : '';
  });
  protected readonly setupLink = computed(() => {
    const me = this.session.me();
    const id = this.machine.workspace()?.id;
    return me && id ? ['/', me.handle, 'workspaces', id] : ['/dashboard'];
  });

  constructor() {
    loadWorkbenchStyles();
    effect(() => {
      const name = this.workspace();
      untracked(() => void this.open(name));
    });
    effect(() => {
      const f = this.file();
      const ws = this.machine.workspace();
      if (f && ws && this.showFrame()) untracked(() => this.openFile(ws.dir, f));
    });
    effect(() => {
      const ws = this.machine.workspace();
      if (ws && this.mine()) untracked(() => this.ui.forWorkspace(ws.id));
    });
    // The address's q and step: the questionnaire tab shown and its step.
    effect(() => this.ui.url.set({ q: this.q(), step: this.step() }));
    effect(() => {
      const q = this.q();
      if (q && this.showFrame()) untracked(() => this.ui.openQuestionnaire(q));
    });
    // The other way round: the active tab decides whether the address names a questionnaire.
    effect(() => {
      const t = this.ui.activeTab();
      if (!this.showFrame()) return;
      const want = t?.kind === 'questionnaire' ? t.ref! : undefined;
      untracked(() => {
        if (want === this.q()) return;
        const step = want ? this.ui.stepOf(want) : undefined;
        void this.router.navigate([], { queryParams: { q: want ?? null, step: step ?? null }, queryParamsHandling: 'merge', replaceUrl: true });
      });
    });
    // ?attempt= and ?start= once the machine runs (Decision 2): the continue or start prompt, typed, not sent.
    effect(() => {
      const ws = this.machine.workspace();
      const attempt = this.attempt();
      const start = this.startRef();
      if (!this.showFrame() || !ws) return;
      untracked(() => {
        if (attempt) this.kata.wanted.set(attempt);
        const key = `${ws.id}|${attempt ?? ''}|${start ?? ''}`;
        if ((!attempt && !start) || this.kata.handled.has(key)) return;
        this.kata.handled.add(key);
        this.ui.view.set('kata');
        void this.kata.handleParams({ start, attempt });
        // A reload must not type the start or continue prompt again (the attempt stays current: kata.wanted).
        void this.router.navigate([], { queryParams: { start: null, attempt: null }, queryParamsHandling: 'merge', replaceUrl: true });
      });
    });
  }

  private async open(name: string): Promise<void> {
    this.notFound.set(false);
    this.other.set(null);
    const cur = this.machine.workspace();
    if (cur && cur.name !== name && this.machine.running()) {
      this.other.set(cur.name);
      return;
    }
    if (cur?.name === name && this.machine.running()) return; // no reboot (spec "Machine in the app shell")
    await this.start();
  }

  protected async start(): Promise<void> {
    try {
      await this.machine.launch(this.workspace(), { attempt: this.attempt() });
    } catch (e) {
      if (e instanceof WorkspaceNotFoundError) this.notFound.set(true);
      else throw e;
    }
  }

  protected async switchWorkspace(): Promise<void> {
    await this.machine.stop();
    this.other.set(null);
    await this.start();
  }

  protected async takeOver(): Promise<void> {
    this.taking.set(true);
    try {
      await this.machine.runHereInstead();
    } finally {
      this.taking.set(false);
    }
  }

  protected reload(): void {
    location.reload();
  }

  protected copyDetails(): void {
    void navigator.clipboard?.writeText(this.machine.console().slice(-20_000));
  }

  /** ?file=attempts/go-worker-pool-1/pool.go → the MemoryFs path (attempts folded in). */
  private openFile(dir: string, rel: string): void {
    const root = dir.slice('/work'.length);
    const path = rel.startsWith('attempts/') ? `${root.replace(/\/workspaces\/[^/]+$/, '/attempts')}/${rel.slice('attempts/'.length)}` : `${root}/${rel}`;
    if (this.machine.files?.stat(path)?.type === 'file') this.ui.open(path);
  }
}
