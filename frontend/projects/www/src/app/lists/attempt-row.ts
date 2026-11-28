import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { ATTEMPT_STATUS, ObjectivesProgress, Status, TECH_ACCENT_HOST, TechTile, Time, leadTech, progressHint, techAccent, type Attempt } from '@katalog/shared';
import { KataHead, ROW_STYLES } from './kata-head';

/**
 * <li ktAttemptRow [attempt]="a" />: an attempt in a list; the row opens `/attempts/<id>`. Every attempt list
 * is the user's own, so an open attempt (not passed) is marked in the warm accent: a wash from the left, its
 * progress bar and count in ember (colour-accents design.md Decision 4).
 */
@Component({
  selector: 'li[ktAttemptRow]',
  imports: [KataHead, ObjectivesProgress, Status, TechTile, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { ...TECH_ACCENT_HOST, '[class.open]': 'open()' },
  template: `
    <div class="media"><kt-tech-tile [value]="lead()" /></div>
    <kt-kata-head [kata]="attempt().kata" [link]="['/attempts', attempt().id]" [version]="false" />
    <div class="end">
      <div class="col">
        <span class="line">
          <kt-status [value]="attempt().status" [map]="STATUS" />
          <span class="kit-num">{{ attempt().version }}</span>
        </span>
        <span class="line">
          <kt-objectives-progress class="count" [met]="attempt().progress.met" [total]="attempt().progress.total" [hint]="hint()" [compact]="true" [tone]="open() ? 'ember' : 'primary'" />
          <kt-time [value]="attempt().lastActivityAt" />
        </span>
      </div>
    </div>
  `,
  styles: [
    ROW_STYLES,
    `
      kt-objectives-progress { --objectives-progress-bar: 4rem; }
      :host(.open) { background: linear-gradient(90deg, var(--color-ember-subtle), transparent 50%); }
      :host(.open:hover) { background: var(--color-surface-hover); }
      :host(.open) .count { color: var(--color-ember); font-weight: 600; }
    `,
  ],
})
export class AttemptRow {
  readonly attempt = input.required<Attempt>();
  protected readonly STATUS = ATTEMPT_STATUS;
  protected readonly lead = computed(() => leadTech(this.attempt().kata));
  protected readonly accent = techAccent(() => this.lead());
  protected readonly open = computed(() => this.attempt().status !== 'passed');
  protected readonly hint = computed(() => progressHint(this.attempt()));
}
