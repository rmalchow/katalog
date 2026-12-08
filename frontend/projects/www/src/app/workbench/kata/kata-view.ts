import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import {
  ATTEMPT_STATUS,
  Action,
  ApiClient,
  Badge,
  Icon,
  ObjectivesProgress,
  Prose,
  Status,
  TechTile,
  Time,
  leadTech,
  type Kata,
  type KataSummary,
  type QuizStatus,
  type SearchResponse,
} from '@katalog/shared';
import { RouterLink } from '@angular/router';
import { renderMarkdown } from '@katalog/shared/markdown';
import { QUIZ_STATE, QUIZ_WHEN } from '../../pages/attempt/attempt-quizzes';
import { named, needLabel, type ToolsNotice } from '../machine/layers';
import { MachineSession } from '../machine/machine-session';
import { WorkbenchUi } from '../workbench-ui';
import { WorkbenchKata } from './workbench-kata';

const SEARCH_DELAY_MS = 300;

/**
 * The Kata view (ux.html § 5–6, workbench-katas-and-questions spec "Kata view"): for the current attempt its title,
 * the first paragraph of the learner instructions (the whole file opens as a rendered tab), objectives progress,
 * quizzes with their moment and state, submissions, and "Ask agent to submit". Without an attempt, or after "Pick
 * another kata", the picker: open attempts to continue, katas for the workspace's objective, and a search. Kata rows
 * are compact (what the machine lacks as a badge); a row expands, one at a time, to the kata's summary, its objectives
 * count and "Start with <agent>" / "Start without agent" (or, when it can't run here, the way to the computer).
 */
@Component({
  selector: 'kt-kata-view',
  imports: [Action, Badge, Icon, ObjectivesProgress, Prose, RouterLink, Status, TechTile, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (kata.current(); as a) {
      @if (!picking()) {
        <section class="attempt" data-testid="kata-attempt" [attr.data-attempt]="a.name">
          <div class="head">
            <kt-tech-tile [value]="lead(a.kata)" />
            <div class="names">
              <h2>{{ a.kata.title || a.kata.name }}</h2>
              <span class="muted kit-mono">{{ a.name }}</span>
            </div>
            <kt-status [value]="a.status" [map]="ATTEMPT_STATUS" />
          </div>

          @if (kata.getting() === a.name) {
            <p class="muted"><kt-icon name="loader" class="spin" /> Getting {{ a.name }} from Katalog…</p>
          } @else if (!kata.folder()) {
            <p class="muted">{{ a.name }} is not in this machine yet.</p>
            <button ktAction icon="download" (click)="kata.ensure(a.name)">Get {{ a.name }}</button>
          }

          @if (kata.instructions(); as ins) {
            <div class="block">
              <h3>Instructions</h3>
              @if (firstHtml(); as html) { <div class="prose first" data-testid="kata-instructions" [ktProse]="html"></div> }
              <button ktAction kind="text" icon="file" data-testid="open-instructions" (click)="openInstructions(ins.path)">Open the instructions</button>
              <button ktAction kind="text" icon="folder" data-testid="show-files" (click)="ui.view.set('files')">Show its files</button>
            </div>
          }

          @if (kata.detail(); as d) {
            <div class="block" data-testid="kata-objectives">
              <h3>Objectives</h3>
              <kt-objectives-progress [met]="d.progress.met" [total]="d.progress.total" [hint]="d.submissions.length ? null : 'not reviewed yet'" />
              <ul class="objectives">
                @for (o of d.objectives; track o.id) {
                  <li [class.met]="o.met" [attr.data-objective]="o.id" [attr.data-met]="o.met">
                    <kt-icon [name]="o.met ? 'ok' : 'circle'" /> <span>{{ o.title }}</span>
                  </li>
                }
              </ul>
            </div>

            @if (d.quizzes?.length) {
              <div class="block" data-testid="kata-quizzes">
                <h3>Quizzes</h3>
                <ul class="quizzes">
                  @for (z of d.quizzes; track z.id) {
                    <li [attr.data-quiz]="z.id">
                      <button type="button" class="row" [disabled]="!questionnaireOf(z)" (click)="openQuiz(z)">
                        <span class="title">{{ z.title || z.id }}</span>
                        <kt-status [value]="z.state" [map]="QUIZ_STATE" />
                      </button>
                      <span class="muted small">{{ QUIZ_WHEN[z.when] ?? z.when }}</span>
                    </li>
                  }
                </ul>
              </div>
            }

            <div class="block">
              <h3>Submissions</h3>
              @if (d.submissions.length) {
                <ul class="subs">
                  @for (s of d.submissions; track s.id) {
                    <li>
                      <span>#{{ s.number }}</span>
                      <kt-time [value]="s.submittedAt" />
                      @if (s.reviews.length) {
                        <span class="muted">{{ s.reviews[s.reviews.length - 1].met }} of {{ s.reviews[s.reviews.length - 1].total }} met</span>
                      } @else {
                        <span class="muted">not reviewed yet</span>
                      }
                    </li>
                  }
                </ul>
              } @else {
                <p class="muted small">None yet. Submitting is your agent's job: it checks the quizzes and objectives first.</p>
              }
              <button ktAction tone="primary" icon="agent" data-testid="ask-submit" (click)="kata.askToSubmit(a.name)">Ask agent to submit</button>
            </div>
          }

          <div class="foot">
            <a ktAction kind="text" icon="external" [href]="'/attempts/' + a.id" target="_blank" rel="noopener">Attempt page</a>
            <button ktAction kind="text" icon="kata" data-testid="pick-another" (click)="picking.set(true)">Pick another kata</button>
          </div>
        </section>
      }
    }

    @if (!kata.current() || picking()) {
      <section class="picker" data-testid="kata-picker">
        <div class="picker-head">
          <h2>Pick a kata</h2>
          @if (picking()) { <button ktAction kind="text" (click)="picking.set(false)">Back</button> }
        </div>

        @if (continuable().length) {
          <h3>Continue</h3>
          <ul class="list">
            @for (a of continuable(); track a.id) {
              @let afit = attemptFits().get(a.id);
              <li class="item" [attr.data-continue]="a.name">
                <kt-tech-tile [value]="lead(a.kata)" />
                <div class="names">
                  <span class="title kit-mono">{{ a.name }}</span>
                  <span class="muted small">{{ a.progress.met }} of {{ a.progress.total }} objectives</span>
                  @if (afit?.unsupported?.length) {
                    <span><kt-badge tone="warn" icon="alert" data-testid="continue-unsupported" title="{{ labels(afit!.unsupported) }} can't run in the browser yet">can't run in the browser</kt-badge></span>
                  } @else if (afit?.add?.length) {
                    <span><kt-badge tone="info" data-testid="continue-needs">needs {{ labels(first(afit!.add)) }} tools +{{ mb(afit!.add) }} MB</kt-badge></span>
                  }
                </div>
                @if (afit?.unsupported?.length) {
                  <a ktAction kind="text" icon="external" data-testid="open-on-computer" [routerLink]="setupLink()" [queryParams]="{ where: 'computer' }">Open on your computer</a>
                } @else {
                  <button ktAction (click)="resume(a.name)" [busy]="kata.getting() === a.name">Resume</button>
                }
              </li>
            }
          </ul>
        }

        <label class="search">
          <kt-icon name="search" />
          <input type="search" placeholder="Search katas…" aria-label="Search katas" data-testid="kata-search" [value]="query()" (input)="query.set($any($event.target).value)" />
        </label>

        <h3>@if (query().trim()) { Results } @else if (objective()) { For your objective "{{ objective() }}" } @else { Popular katas }</h3>
        @if (searching() && !results().length) {
          <p class="muted small">Searching…</p>
        } @else if (!results().length) {
          <p class="muted small">No katas found.</p>
        }
        <ul class="list katas" (keydown)="rowKey($event)">
          @for (k of results(); track k.id) {
            @let fit = fits().get(k.id);
            @let open = expanded() === k.id;
            <li class="kata" [class.open]="open" [attr.data-kata]="k.owner + '/' + k.name">
              <button type="button" class="toggle" [attr.aria-expanded]="open" [attr.aria-controls]="'kata-more-' + k.id" (click)="toggle(k)">
                <kt-tech-tile [value]="lead(k)" />
                <span class="names">
                  <span class="title">{{ k.title || k.name }}</span>
                  <span class="muted small"><span class="kit-mono">{{ k.owner }}/{{ k.name }}</span>@if (k.difficulty) { · {{ k.difficulty }}}@if (k.estimatedMinutes) { · {{ k.estimatedMinutes }} min}</span>
                  @if (fit?.unsupported?.length) {
                    <span><kt-badge tone="warn" icon="alert" data-testid="kata-unsupported-badge">can't run in the browser</kt-badge></span>
                  } @else if (fit?.add?.length) {
                    <span><kt-badge tone="info" data-testid="kata-needs-badge">needs {{ labels(first(fit!.add)) }} tools +{{ mb(fit!.add) }} MB</kt-badge></span>
                  }
                </span>
                <kt-icon class="chev" [name]="open ? 'chevron-down' : 'chevron-right'" />
              </button>
              @if (open) {
                <div class="more" role="region" [id]="'kata-more-' + k.id" [attr.aria-label]="k.title || k.name" data-testid="kata-more">
                  @if (k.summary) { <p class="summary">{{ k.summary }}</p> }
                  <p class="muted small meta">
                    @if (objectiveCount().get(k.id); as n) { <span data-testid="kata-objective-count">{{ n }} {{ n === 1 ? 'objective' : 'objectives' }}</span> · }
                    <a [href]="'/katas/' + k.owner + '/' + k.name" target="_blank" rel="noopener">More on the kata page</a>
                  </p>
                  @if (fit?.unsupported?.length) {
                    <p class="fit warn" data-testid="kata-unsupported"><kt-icon name="alert" /> {{ labels(fit!.unsupported) }} can't run in the browser yet. Work on this kata on your computer with the Katalog CLI.</p>
                    <div class="actions">
                      <a ktAction kind="text" icon="external" [routerLink]="setupLink()" [queryParams]="{ where: 'computer' }">Set up on your computer</a>
                    </div>
                  } @else {
                    @if (fit?.add?.length) {
                      <p class="fit muted" data-testid="kata-needs"><kt-icon name="info" /> Needs {{ labels(first(fit!.add)) }} tools (+{{ mb(fit!.add) }} MB); the machine restarts with them.</p>
                    }
                    <div class="actions">
                      <button ktAction tone="primary" icon="agent" (click)="start(k, true)">Start with {{ machine.agentTitle() }}</button>
                      <button ktAction kind="text" icon="terminal" (click)="start(k, false)">Start without agent</button>
                    </div>
                  }
                </div>
              }
            </li>
          }
        </ul>
        <p class="muted small note">"Start with {{ machine.agentTitle() }}" types the request into its terminal; you press Enter.</p>
      </section>
    }
  `,
  styles: `
    :host { display: block; padding: var(--space-3); font-size: var(--font-size-s); }
    h2 { margin: 0; font-size: var(--font-size-m); }
    h3 { margin: var(--space-3) 0 var(--space-2); font-size: var(--font-size-xs); font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; color: var(--color-text-muted); }
    .head, .item { display: flex; align-items: center; gap: var(--space-2); }
    .names { display: flex; flex-direction: column; min-width: 0; flex: 1; }
    .names > * { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .title { font-weight: 600; }
    .small { font-size: var(--font-size-xs); }
    .block { padding-top: var(--space-1); }
    .first { margin: 0 0 var(--space-1); font-size: var(--font-size-s); line-height: 1.45; }
    .first :is(p, li, code) { font-size: inherit; }
    .objectives, .quizzes, .subs, .list { display: flex; flex-direction: column; gap: var(--space-2); margin: var(--space-2) 0; padding: 0; list-style: none; }
    .objectives li { display: flex; align-items: flex-start; gap: var(--space-1); }
    .objectives li kt-icon { flex: none; margin-top: 0.15em; color: var(--color-text-muted); }
    .objectives li.met kt-icon { color: var(--tone-ok); }
    .quizzes li { display: flex; flex-direction: column; }
    .row { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); min-height: 0; padding: 0; text-align: left; background: none; border: 0; color: inherit; }
    .row:not(:disabled):hover .title { text-decoration: underline; }
    .subs li { display: flex; gap: var(--space-2); }
    .foot { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: var(--space-3); padding-top: var(--space-2); border-top: 1px solid var(--color-border); }
    .picker-head { display: flex; align-items: center; justify-content: space-between; }
    .search { display: flex; align-items: center; gap: var(--space-1); margin-top: var(--space-3); }
    .search input { flex: 1; min-width: 0; }
    /* A visible ring, as everywhere else (UAT round 2, finding 7). */
    .search input:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 1px; }
    .list.katas { gap: 0; }
    .kata { border-bottom: 1px solid var(--color-border); }
    .toggle { display: flex; align-items: center; gap: var(--space-2); width: 100%; min-height: 0; padding: var(--space-1) var(--space-1); text-align: left; background: none; border: 0; border-radius: var(--radius-s, 4px); color: inherit; font: inherit; cursor: pointer; }
    .toggle:hover { background: var(--color-surface-hover, var(--tone-neutral-bg)); }
    .toggle:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
    .names kt-badge { margin-top: 2px; }
    .chev { flex: none; color: var(--color-text-muted); }
    .more { display: flex; flex-direction: column; gap: var(--space-1); padding: 0 var(--space-1) var(--space-2) calc(var(--space-1) + 2.5rem + var(--space-2)); }
    .summary { margin: 0; line-height: 1.45; display: -webkit-box; -webkit-line-clamp: 4; -webkit-box-orient: vertical; overflow: hidden; }
    .meta { margin: 0; }
    .note { margin: var(--space-2) 0 0; }
    .fit { display: flex; align-items: flex-start; gap: var(--space-1); margin: 0; font-size: var(--font-size-xs); }
    .fit kt-icon { flex: none; margin-top: 0.15em; }
    .fit.warn { color: var(--color-warn-text, var(--color-text)); }
    .actions { display: flex; flex-wrap: wrap; gap: var(--space-1); }
    .spin { animation: spin 1s linear infinite; }
    @keyframes spin { to { transform: rotate(360deg); } }
    @media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
  `,
})
export class KataView {
  protected readonly kata = inject(WorkbenchKata);
  protected readonly machine = inject(MachineSession);
  protected readonly ui = inject(WorkbenchUi);
  private readonly api = inject(ApiClient);
  protected readonly ATTEMPT_STATUS = ATTEMPT_STATUS;
  protected readonly QUIZ_STATE = QUIZ_STATE;
  protected readonly QUIZ_WHEN = QUIZ_WHEN;
  protected readonly lead = leadTech;

  protected readonly picking = signal(false);
  protected readonly query = signal('');
  protected readonly results = signal<KataSummary[]>([]);
  protected readonly searching = signal(false);
  protected readonly objective = computed(() => this.machine.workspace()?.objective?.trim() ?? '');
  protected readonly continuable = computed(() => this.kata.open().filter((a) => a.id !== this.kata.current()?.id).slice(0, 5));
  protected readonly firstHtml = computed(() => {
    const f = this.kata.instructions()?.first;
    return f ? renderMarkdown(f, { headingLevel: 4 }) : null;
  });
  /** Per result: what the machine lacks for it (the picker marks it before starting, UAT 6). */
  protected readonly fits = computed(() => {
    this.machine.state();
    return new Map(this.results().map((k) => [k.id, this.machine.fitFor(k)] as const));
  });
  /** Per open attempt: what the machine lacks for its kata (Resume would fail for a language the browser can't run). */
  protected readonly attemptFits = computed(() => {
    this.machine.state();
    return new Map(this.continuable().map((a) => [a.id, this.machine.fitFor(a.kata)] as const));
  });
  /** The expanded kata row (one at a time). */
  protected readonly expanded = signal<string | null>(null);
  /** Objectives per kata id, fetched when its row first expands (search results don't carry them). */
  protected readonly objectiveCount = signal(new Map<string, number>());
  protected readonly setupLink = computed(() => {
    const w = this.machine.workspace();
    return w ? ['/', w.owner, 'workspaces', w.id] : ['/'];
  });
  protected readonly labels = (needs: string[]) => list(needs.map(needLabel));
  /** The first named layer's main need: "Kotlin" for kotlin + its java. */
  protected readonly first = (add: ToolsNotice['add']) => (named(add)[0] ?? add[0])!.provides.slice(0, 1);
  protected readonly mb = (add: { size: number }[]) => Math.round(add.reduce((n, l) => n + l.size, 0) / (1024 * 1024));
  private searchTimer: ReturnType<typeof setTimeout> | undefined;
  private searchSeq = 0;

  constructor() {
    void this.kata.loadAttempts();
    effect(() => {
      const q = this.query().trim() || this.objective();
      const show = !this.kata.current() || this.picking();
      if (!show) return;
      untracked(() => {
        clearTimeout(this.searchTimer);
        this.searchTimer = setTimeout(() => void this.search(q), SEARCH_DELAY_MS);
      });
    });
  }

  /** The search api with the query, or the workspace's objective; popular katas without either. */
  private async search(q: string): Promise<void> {
    const seq = ++this.searchSeq;
    this.searching.set(true);
    try {
      // "katalog/go-worker-pool" searches that owner's katas for the name.
      const ref = /^([a-z0-9-]+)\/([a-z0-9-]*)$/i.exec(q);
      const params: Record<string, string | number> = ref
        ? { owner: ref[1]!, ...(ref[2] ? { q: ref[2] } : {}), limit: 8 }
        : q ? { q, limit: 8 } : { sort: 'popular', limit: 8 };
      const r = await this.api.get<SearchResponse>('/api/v1/search/katas', params);
      if (seq === this.searchSeq) this.results.set(r.results.map((x) => x.kata).filter((k) => !k.draft));
    } catch {
      if (seq === this.searchSeq) this.results.set([]);
    } finally {
      if (seq === this.searchSeq) this.searching.set(false);
    }
  }

  protected async start(k: KataSummary, withAgent: boolean): Promise<void> {
    const ref = `${k.owner}/${k.name}`;
    this.picking.set(false);
    this.kata.wanted.set(null); // the new attempt becomes current once it is in attempts/
    if (withAgent) await this.kata.startWithAgent(ref);
    else await this.kata.startWithoutAgent(ref);
  }

  protected toggle(k: KataSummary): void {
    const open = this.expanded() === k.id;
    this.expanded.set(open ? null : k.id);
    if (!open && !this.objectiveCount().has(k.id)) void this.loadObjectives(k);
  }

  private async loadObjectives(k: KataSummary): Promise<void> {
    try {
      const d = await this.api.get<Kata>(`/api/v1/katas/${k.owner}/${k.name}`);
      if (d.objectives?.length) this.objectiveCount.update((m) => new Map(m).set(k.id, d.objectives!.length));
    } catch {
      // The count is a nicety; the row works without it.
    }
  }

  /** Arrow keys, Home and End move between the kata rows (Enter and Space toggle them, as buttons). */
  protected rowKey(e: KeyboardEvent): void {
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) return;
    const rows = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('button.toggle')];
    const i = rows.indexOf(document.activeElement as HTMLButtonElement);
    if (i < 0) return;
    e.preventDefault();
    const n = rows.length;
    const j = e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : (i + (e.key === 'ArrowDown' ? 1 : -1) + n) % n;
    rows[j]!.focus();
  }

  protected async resume(name: string): Promise<void> {
    this.picking.set(false);
    await this.kata.continueWithAgent(name);
  }

  protected openInstructions(path: string): void {
    this.ui.openMarkdown(path, 'Instructions');
  }

  /** The questionnaire sent for a quiz of the current attempt, the newest first. */
  protected questionnaireOf(z: QuizStatus): string | null {
    const a = this.kata.current();
    return this.ui.questionnaires().find((q) => q.quiz === z.id && q.attempt === a?.id)?.id ?? null;
  }

  protected openQuiz(z: QuizStatus): void {
    const id = this.questionnaireOf(z);
    if (id) this.ui.openQuestionnaire(id);
  }
}

/** "Rust", "Rust and Zig", "C, Rust and Zig". */
function list(xs: string[]): string {
  return xs.length < 2 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`;
}
