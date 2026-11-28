import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Icon, Illustration, TechTile, techAccent } from '@katalog/shared';

/**
 * <kt-example-attempt />: the home page's hero element (landing-story design.md Decision 3): an example attempt
 * card in front of the desk drawing. Fixed content, not live data. Named once by its caption; the visible parts are
 * hidden from assistive technology. The base styles are the end state (3 of 4 met); the second and third objectives
 * tick once on load towards it, and under reduced motion nothing animates.
 */
@Component({
  selector: 'kt-example-attempt',
  imports: [Icon, Illustration, TechTile],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'figure', 'aria-labelledby': 'example-attempt-caption' },
  template: `
    <p id="example-attempt-caption" class="visually-hidden">
      Example: an attempt at the Go kata Worker pool with channels, with 3 of 4 objectives met and a 6-day streak.
    </p>
    <kt-illustration name="desk" class="desk" />
    <div class="attempt" aria-hidden="true" [style.--tech-hue]="go()?.hue ?? null">
      <div class="head">
        <kt-tech-tile value="go" />
        <div>
          <p class="title">Worker pool with channels</p>
          <p class="small">Your attempt · 1.0.0 · started 40 min ago</p>
        </div>
      </div>
      <div class="bar"><i></i></div>
      <ul>
        @for (o of objectives; track o.title) {
          <li [class.met]="o.met" [class.tick]="o.tick" [style.--delay]="o.tick"><span class="ck"><kt-icon name="check" /></span>{{ o.title }}</li>
        }
      </ul>
      <div class="agent">
        <span class="av"><kt-icon name="agent" /></span>
        <span><b>Your agent:</b> the workers block on a full results channel. Let's close it after <code>wg.Wait()</code> instead.</span>
      </div>
      <div class="foot"><code>go test ./...</code><code class="ok">ok · 3 of 4 objectives</code></div>
    </div>
    <div class="streak" aria-hidden="true"><span class="fl"><kt-icon name="flame" /></span>6-day streak</div>
  `,
  styles: `
    /* the example attempt (Decision 3): the base styles are the end state; the ticks animate once towards it */
    :host { position: relative; display: block; min-height: 38rem; }
    p { margin: 0; }
    .desk { position: absolute; top: 0; right: 0; width: 92%; max-width: 470px; }
    .attempt {
      position: absolute;
      top: 11rem;
      left: 0;
      width: min(100%, 26.25rem);
      overflow: hidden;
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-2);
    }
    .attempt .head { display: flex; align-items: center; gap: 0.875rem; padding: var(--space-4) 1.125rem; border-left: 4px solid var(--tech-hue, var(--color-border-strong)); }
    .attempt .title { font-size: 1.125rem; font-weight: 700; line-height: 1.2; }
    .attempt .small { font-size: var(--font-size-xs); color: var(--color-text-muted); }
    .bar { height: 6px; background: var(--color-surface-hover); }
    .bar i { display: block; width: 75%; height: 100%; background: linear-gradient(90deg, var(--color-primary), var(--color-ember)); animation: fill 2.8s ease-in-out backwards; }
    .attempt ul { display: grid; gap: var(--space-2); margin: 0; padding: var(--space-3) 1.125rem var(--space-1); list-style: none; }
    .attempt li { display: flex; align-items: center; gap: 0.625rem; font-size: var(--font-size-m); }
    .ck {
      flex: none;
      display: grid;
      place-items: center;
      width: 20px;
      height: 20px;
      color: var(--color-text-inverse);
      border: 2px solid var(--color-border-strong);
      border-radius: 50%;
    }
    .ck kt-icon { width: 12px; height: 12px; font-size: 12px; opacity: 0; }
    li.met .ck { background: var(--tone-ok); border-color: var(--tone-ok); }
    li.met .ck kt-icon { opacity: 1; }
    li.tick .ck { animation: tick 0.35s ease-out backwards; animation-delay: var(--delay); }
    li.tick .ck kt-icon { animation: tickmark 0.35s ease-out backwards; animation-delay: var(--delay); }
    .agent {
      display: flex;
      gap: 0.625rem;
      margin: 0.625rem 1.125rem var(--space-4);
      padding: 0.625rem var(--space-3);
      font-size: var(--font-size-s);
      color: var(--color-text-muted);
      background: var(--color-surface-sunken);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
    }
    .agent b { color: var(--color-text); }
    .av { flex: none; display: grid; place-items: center; width: 24px; height: 24px; color: var(--color-text-inverse); background: var(--color-primary); border-radius: 6px; }
    .av kt-icon { width: 16px; height: 16px; font-size: 16px; }
    .attempt .foot {
      display: flex;
      justify-content: space-between;
      gap: var(--space-2);
      padding: 0.625rem 1.125rem;
      font-size: var(--font-size-xs);
      color: var(--color-text-muted);
      border-top: 1px solid var(--color-border);
    }
    .foot .ok { font-weight: 600; color: var(--tone-ok); }
    .streak {
      position: absolute;
      right: 0;
      bottom: 0;
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      padding: var(--space-2) 0.875rem var(--space-2) 0.625rem;
      font-size: var(--font-size-s);
      font-weight: 600;
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-pill);
      box-shadow: var(--shadow-2);
    }
    .fl { display: grid; place-items: center; width: 26px; height: 26px; color: var(--color-ember); background: var(--color-ember-subtle); border-radius: 50%; }
    .fl kt-icon { width: 16px; height: 16px; font-size: 16px; }
    @keyframes fill { 0%, 40% { width: 25%; } 46%, 84% { width: 50%; } 90%, 100% { width: 75%; } }
    @keyframes tick { from { background: transparent; border-color: var(--color-border-strong); } to { background: var(--tone-ok); border-color: var(--tone-ok); } }
    @keyframes tickmark { from { opacity: 0; } to { opacity: 1; } }
    @media (prefers-reduced-motion: reduce) {
      .bar i, li.tick .ck, li.tick .ck kt-icon { animation: none; }
    }
    @media (max-width: 45rem) {
      :host { min-height: 0; }
      .desk { position: relative; width: 100%; margin-bottom: -2.5rem; }
      .attempt { position: relative; top: 0; }
      .streak { position: relative; margin-top: 0.875rem; }
    }
  `,
})
export class ExampleAttempt {
  /** The example attempt (Decision 3): fixed content; `tick` is the delay of an objective that ticks on load. */
  protected readonly objectives: { title: string; met: boolean; tick: string | null }[] = [
    { title: 'At most N jobs run at the same time', met: true, tick: null },
    { title: 'Every job produces exactly one result', met: true, tick: '1.2s' },
    { title: 'Errors are reported, not swallowed', met: true, tick: '2.4s' },
    { title: 'Cancellation stops the pool without leaks', met: false, tick: null },
  ];

  /** The example's Go accent, for the card's edge. */
  protected readonly go = techAccent(() => 'go');
}
