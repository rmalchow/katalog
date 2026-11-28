import { ChangeDetectionStrategy, Component, afterNextRender, booleanAttribute, computed, input, model, signal } from '@angular/core';
import { Action } from '../core/action';
import { Illustration } from '../core/illustration';
import { Icon } from '../icon';
import { TECH_ACCENT_HOST, techAccent } from '../tech/tech-tile';

/** The learner's current streak; `today`: today is one of its days (shown as "+1 today"). */
export interface PassedStreak {
  days: number;
  today: boolean;
}

const WORDS = ['zero', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten', 'eleven', 'twelve'];
const ORDINALS = ['', 'first', 'second', 'third', 'fourth', 'fifth', 'sixth', 'seventh', 'eighth', 'ninth', 'tenth'];

/** "All four objectives met on your second submission.": the line under the heading. */
export function passedSentence(met: number, total: number, submissions: number): string {
  const n = (x: number) => WORDS[x] ?? String(x);
  const what = met === total ? (total === 1 ? 'The objective' : `All ${n(total)} objectives`) : `${n(met)} of ${n(total)} objectives`;
  const on = submissions < 1 ? '' : submissions <= 10 ? ` on your ${ORDINALS[submissions]} submission` : ` after ${submissions} submissions`;
  return `${what[0].toUpperCase()}${what.slice(1)} met${on}.`;
}

let nextId = 0;

/**
 * <kt-passed heading="…" [met]="4" [total]="4" [(expanded)]="open"><a ktAction actions …>…</a></kt-passed>: the
 * "kata passed" moment (passed-moment design.md). Expanded: the pass rosette, "Passed." and the kata title, a
 * sentence, facts (objectives, estimated practice time, the streak in ember), the topics in the lead technology's
 * tint, and the projected `[actions]`; a few decorative sparks drift once (not under reduced motion). Collapsed: one
 * line. A text toggle switches between the two; the consumer decides the initial state and remembers it. Each part
 * without data (`minutes`, `streak`, `topics`) is left out. Created expanded with `announce`, it says
 * "Kata passed: …" once through a polite live region and never moves focus.
 */
@Component({
  selector: 'kt-passed',
  imports: [Action, Icon, Illustration],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { ...TECH_ACCENT_HOST, '[class.expanded]': 'expanded()', '[attr.data-testid]': '"passed"' },
  template: `
    <p class="visually-hidden" role="status">{{ said() }}</p>
    <button ktAction kind="text" type="button" class="toggle" [attr.aria-expanded]="expanded()" [attr.aria-controls]="bodyId" (click)="expanded.set(!expanded())">
      {{ expanded() ? 'Hide' : 'Show details' }}
    </button>
    <div [id]="bodyId">
      @if (expanded()) {
        <span class="spark s1" aria-hidden="true"></span><span class="spark s2" aria-hidden="true"></span><span class="spark s3" aria-hidden="true"></span>
        <span class="spark s4" aria-hidden="true"></span><span class="spark s5" aria-hidden="true"></span><span class="spark s6" aria-hidden="true"></span>
        <kt-illustration name="pass" class="medal" />
        <h2><span class="ok">Passed.</span> {{ heading() }}</h2>
        <p class="sub">{{ sentence() }}</p>
        <ul class="facts">
          <li class="fact"><b class="kit-num">{{ met() }}/{{ total() }}</b> objectives</li>
          @if (minutes(); as m) { <li class="fact"><b class="kit-num">~{{ m }} min</b> practice (estimated)</li> }
          @if (streak(); as s) {
            <li class="fact ember" data-testid="passed-streak">
              <b class="kit-num"><kt-icon name="flame" />{{ s.days }} {{ s.days === 1 ? 'day' : 'days' }}</b> streak@if (s.today) {<span class="inc">, +1 today</span>}
            </li>
          }
        </ul>
        @if (topics().length) {
          <ul class="covered" aria-label="Topics covered">
            @for (t of topics(); track t) { <li>#{{ t }}</li> }
          </ul>
        }
        <div class="acts"><ng-content select="[actions]" /></div>
      } @else {
        <p class="line"><kt-icon name="ok" [solid]="true" class="ok" /><span><strong class="ok">Passed.</strong> {{ heading() }}</span></p>
      }
    </div>
  `,
  styles: `
    :host {
      position: relative;
      display: block;
      overflow: hidden;
      padding: var(--space-3) var(--space-4);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-left: 4px solid var(--tone-ok);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-1);
    }
    :host(.expanded) {
      padding: var(--space-6) var(--space-5) var(--space-5);
      text-align: center;
      border-left-width: 1px;
      border-top: 4px solid var(--tone-ok);
      box-shadow: var(--shadow-2);
    }
    .toggle { position: absolute; top: var(--space-2); right: var(--space-2); z-index: 1; }
    .ok { color: var(--tone-ok); }
    .line { display: flex; align-items: center; gap: var(--space-2); margin: 0; padding-right: 7rem; min-height: var(--control-height); }
    .line span { min-width: 0; overflow-wrap: anywhere; }
    .medal { width: 11.875rem; margin: 0 auto var(--space-3); }
    h2 { margin: 0; font-size: clamp(1.375rem, 5vw, 1.875rem); line-height: 1.2; overflow-wrap: anywhere; }
    .sub { margin: var(--space-2) 0 0; color: var(--color-text-muted); }
    ul { list-style: none; margin: 0; padding: 0; display: flex; justify-content: center; flex-wrap: wrap; }
    .facts { gap: var(--space-3); margin: var(--space-5) 0; }
    .fact {
      padding: var(--space-2) var(--space-4);
      font-size: var(--font-size-s);
      color: var(--color-text-muted);
      background: var(--color-surface-sunken);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
    }
    .fact b { display: flex; align-items: center; justify-content: center; gap: var(--space-1); font-size: var(--font-size-xl); color: var(--color-text); }
    .fact.ember b, .inc { color: var(--color-ember); }
    .inc { font-weight: 600; }
    .covered { gap: var(--space-2); margin-bottom: var(--space-5); }
    .covered li {
      padding: 0.1875rem 0.625rem;
      font-size: var(--font-size-xs);
      font-weight: 500;
      color: var(--tech-ink, var(--color-primary));
      background: var(--tech-tint, var(--color-primary-subtle));
      border-radius: var(--radius-pill);
    }
    .acts { display: flex; justify-content: center; flex-wrap: wrap; gap: var(--space-3); }
    .acts:empty { display: none; }
    /* the mockup's sparks, drifting once instead of looping (Decision 4) */
    .spark {
      position: absolute;
      width: 8px;
      height: 8px;
      border-radius: 2px;
      opacity: 0.9;
      pointer-events: none;
      animation: kt-spark 2.4s ease-out both;
    }
    .s1 { left: 12%; top: 18%; background: var(--color-ember); }
    .s2 { left: 22%; top: 60%; background: var(--chart-3); animation-delay: 0.6s; }
    .s3 { right: 14%; top: 22%; background: var(--color-primary); animation-delay: 0.3s; }
    .s4 { right: 20%; top: 66%; background: var(--tone-advanced); animation-delay: 1s; }
    .s5 { left: 30%; top: 10%; background: var(--tone-ok); animation-delay: 1.4s; border-radius: 50%; }
    .s6 { right: 32%; top: 8%; background: var(--chart-4); animation-delay: 0.9s; border-radius: 50%; }
    @keyframes kt-spark {
      from { opacity: 0; transform: translateY(12px) rotate(0); }
      30% { opacity: 0.9; }
      to { opacity: 0.9; transform: translateY(-10px) rotate(40deg); }
    }
    @media (prefers-reduced-motion: reduce) {
      .spark { animation: none; transform: translateY(-10px) rotate(40deg); }
    }
    @media (max-width: 40rem) {
      :host(.expanded) { padding: var(--space-6) var(--space-4) var(--space-4); }
      .line { padding-right: 6.5rem; }
    }
  `,
})
export class Passed {
  /** The kata title. */
  readonly heading = input.required<string>();
  readonly met = input.required<number>();
  readonly total = input.required<number>();
  /** The attempt's submissions so far (for "on your second submission"). */
  readonly submissions = input(0);
  /** The kata's estimated minutes; left out when null or 0. */
  readonly minutes = input<number | null | undefined>(null);
  readonly streak = input<PassedStreak | null>(null);
  readonly topics = input<readonly string[]>([]);
  /** The lead technology, for the topics' tint (neutral without one). */
  readonly tech = input<string | null | undefined>(null);
  readonly expanded = model(true);
  /** Created expanded, say "Kata passed: …" once through the live region. */
  readonly announce = input(true, { transform: booleanAttribute });

  protected readonly bodyId = `kt-passed-${nextId++}`;
  protected readonly accent = techAccent(() => this.tech());
  protected readonly sentence = computed(() => passedSentence(this.met(), this.total(), this.submissions()));
  /** Filled after the first render, so the already present live region announces it. */
  protected readonly said = signal('');

  constructor() {
    afterNextRender(() => {
      if (this.expanded() && this.announce()) setTimeout(() => this.said.set(`Kata passed: ${this.heading()}. ${this.sentence()}`), 100);
    });
  }
}
