import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  Badge,
  Icon,
  Illustration,
  ObjectivesProgress,
  TECH_ACCENT_HOST,
  TechTile,
  Time,
  leadTech,
  progressHint,
  techAccent,
  type Attempt,
  type Trust,
} from '@katalog/shared';

/** "Pass" (platform-reviews Decision 18). */
const PASS_TRUST: Record<Trust, string> = {
  self_reported: 'Self-reported',
  trusted: 'Trusted (platform review)',
  reviewer: 'Reviewer',
};

/**
 * <kt-attempt-summary [attempt]="a" [own]="isLearner()" />: the attempt page's summary card (attempt-summary
 * design.md, made compact by attempt-summary-compact design.md). A neutral card, deliberately unlike the kata
 * page's tinted head band: only a thin strip on its left edge in the kata's lead technology (colour-accents
 * Decision 3; neutral without one). One compact row: the small tech tile, the kata title at body size with
 * `owner/name` and the version under it as a link to the kata (named without a link when the author made it
 * private), the objectives as a small ring with its label (ember for the viewer's own open attempt, the success
 * colour once passed), and the secondary facts as small muted inline text, a `<dl>` of term/value pairs. The
 * parts wrap onto further lines on narrow widths. A passed attempt adds a small pass rosette, a "Passed" fact
 * and the pass trust.
 */
@Component({
  selector: 'kt-attempt-summary',
  imports: [RouterLink, Badge, Icon, Illustration, ObjectivesProgress, TechTile, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { ...TECH_ACCENT_HOST, '[attr.data-passed]': 'passed() || null', '[attr.data-testid]': '"attempt-summary"' },
  template: `
    @let a = attempt();
    <section class="card" aria-labelledby="attempt-summary-title">
      <div class="ident">
        <kt-tech-tile labelled [value]="lead()" />
        <div class="names">
          <h2 id="attempt-summary-title" class="title">{{ a.kata.title || a.kata.name }}</h2>
          @if (a.kata.available !== false) {
            <a class="ref" data-testid="attempt-summary-kata" [routerLink]="['/katas', a.kata.owner, a.kata.name]">
              <span class="slug kit-mono">{{ a.kata.owner }}/{{ a.kata.name }}</span>
              <span class="version kit-mono">{{ a.version }}</span>
              <kt-icon name="chevron-right" class="go" />
            </a>
          } @else {
            <p class="private" data-testid="kata-private">
              <span class="kit-mono">{{ a.kata.owner }}/{{ a.kata.name }}</span> <span class="version kit-mono">{{ a.version }}</span>
              <span class="why">{{ a.kata.title }}. The author has made this kata private.</span>
            </p>
          }
        </div>
      </div>

      <div class="progress">
        @if (passed()) {
          <kt-illustration name="pass" class="rosette" />
        }
        <kt-objectives-progress size="lg" [met]="a.progress.met" [total]="a.progress.total" [hint]="hint()" [tone]="tone()" />
      </div>

      <dl class="facts">
        @if (passed()) {
          <div class="fact fact-passed" data-testid="attempt-summary-passed">
            <dt class="visually-hidden">Status</dt>
            <dd><kt-badge tone="ok" icon="ok">Passed @if (a.passedAt) {<kt-time [value]="a.passedAt" />}</kt-badge></dd>
          </div>
        }
        <div class="fact">
          <dt><kt-icon name="commit" />Submissions</dt>
          <dd class="kit-num">{{ a.submissionCount }}</dd>
        </div>
        <div class="fact">
          <dt><kt-icon name="clock" />Started</dt>
          <dd><kt-time [value]="a.startedAt" /></dd>
        </div>
        <div class="fact">
          <dt><kt-icon name="refresh" />Last activity</dt>
          <dd><kt-time [value]="a.lastActivityAt" /></dd>
        </div>
        @if (passed() && a.passedTrust) {
          <div class="fact">
            <dt><kt-icon name="shield" />Pass</dt>
            <dd>{{ trust[a.passedTrust] }}</dd>
          </div>
        }
      </dl>
    </section>
  `,
  styles: `
    :host { display: block; container: attempt-summary / inline-size; }
    .card {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-3) var(--space-5);
      padding: var(--space-3) var(--space-4);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-left: 3px solid var(--tech-hue, var(--color-border-strong));
      border-radius: var(--radius-m);
    }
    .ident { flex: 1 1 16rem; display: flex; align-items: center; gap: var(--space-3); min-width: 0; }
    .names { display: flex; flex-direction: column; align-items: flex-start; gap: 0.125rem; min-width: 0; }
    .title { margin: 0; font-size: var(--font-size-m); font-weight: 600; line-height: 1.35; overflow-wrap: anywhere; }
    .ref, .private {
      display: inline-flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-1) var(--space-2);
      margin: 0;
      font-size: var(--font-size-xs);
      color: var(--color-link);
    }
    .ref { text-decoration: none; border-radius: var(--radius-s); }
    .slug { text-decoration: underline; text-decoration-color: color-mix(in srgb, currentColor 35%, transparent); text-underline-offset: 3px; }
    .ref:hover .slug { text-decoration-color: currentColor; }
    .go { transition: transform var(--transition-fast); }
    .ref:hover .go { transform: translateX(2px); }
    .private { color: var(--color-text-muted); }
    .why { flex-basis: 100%; }
    .version {
      padding: 0 var(--space-2);
      line-height: 1.125rem;
      color: var(--color-text);
      background: var(--color-surface-sunken);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-pill);
    }
    .progress { flex: none; display: flex; align-items: center; gap: var(--space-2); min-width: 0; }
    .rosette { width: 2.25rem; flex: none; }
    .facts {
      flex: 0 1 auto;
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-1) var(--space-4);
      margin: 0 0 0 auto;
      font-size: var(--font-size-xs);
      color: var(--color-text-muted);
    }
    .fact { display: inline-flex; align-items: center; gap: var(--space-1); white-space: nowrap; }
    .fact-passed kt-badge { font-size: var(--font-size-xs); }
    dt { display: inline-flex; align-items: center; gap: var(--space-1); }
    dt kt-icon { color: var(--color-text-muted); }
    dd { margin: 0; font-weight: 600; color: var(--color-text); }
    @media (prefers-reduced-motion: reduce) { .go { transition: none; } }
    @container attempt-summary (max-width: 36rem) {
      .card { flex-direction: column; align-items: flex-start; gap: var(--space-2); }
      .ident { flex: none; width: 100%; }
      .facts { margin: 0; }
    }
  `,
})
export class AttemptSummary {
  readonly attempt = input.required<Attempt>();
  /** The viewer is the attempt's learner: the open attempt's ring is in the warm accent. */
  readonly own = input(false);

  protected readonly trust = PASS_TRUST;
  protected readonly lead = computed(() => leadTech(this.attempt().kata));
  protected readonly accent = techAccent(() => this.lead());
  protected readonly passed = computed(() => this.attempt().status === 'passed');
  protected readonly hint = computed(() => progressHint(this.attempt()));
  protected readonly tone = computed(() => (this.passed() ? 'ok' : this.own() ? 'ember' : 'primary'));
}
