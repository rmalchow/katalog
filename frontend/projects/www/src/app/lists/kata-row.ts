import { ChangeDetectionStrategy, Component, booleanAttribute, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Badge, TECH_ACCENT_HOST, TechTile, leadTech, techAccent, type KataSummary } from '@katalog/shared';
import { KataHead, ROW_STYLES } from './kata-head';

/**
 * <li ktKataRow [kata]="k" />: a kata in a list: head plus stars and attempt counts. `mine` adds the
 * Draft / Private badge and the open review requests link of My katas; `[owner]="false"` hides the owner.
 */
@Component({
  selector: 'li[ktKataRow]',
  imports: [Badge, KataHead, RouterLink, TechTile],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: TECH_ACCENT_HOST,
  template: `
    <div class="media"><kt-tech-tile [value]="lead()" /></div>
    <kt-kata-head [kata]="kata()" [link]="['/katas', kata().owner, kata().name]" [owner]="owner()" />
    <div class="end">
      <div class="col">
        @if (!kata().draft) {
          <!-- Only counts above zero show: no "★ 0 · 0 started · 0 passed" on a new kata. -->
          <span class="line kit-num">
            @if (stars() > 0) {
              <span><span aria-hidden="true">★ {{ stars() }}</span><span class="visually-hidden">{{ stars() }} {{ stars() === 1 ? 'star' : 'stars' }}</span></span>
            }
            @if (kata().stats; as s) {
              @if (s.attemptsStarted > 0) { <span>{{ s.attemptsStarted }} started</span> }
              @if (s.attemptsPassed > 0) { <span>{{ s.attemptsPassed }} passed</span> }
            }
          </span>
        }
        @if (mine()) {
          <span class="line">
            @if (kata().draft) { <kt-badge>Draft</kt-badge> } @else if (kata().visibility === 'private') { <kt-badge>Private</kt-badge> }
            @if (kata().stats?.openReviewRequests; as r) {
              <a [routerLink]="['/katas', kata().owner, kata().name, 'reviews']">{{ r }} review {{ r === 1 ? 'request' : 'requests' }}</a>
            }
          </span>
        }
      </div>
    </div>
  `,
  styles: ROW_STYLES,
})
export class KataRow {
  readonly kata = input.required<KataSummary>();
  readonly owner = input(true, { transform: booleanAttribute });
  readonly mine = input(false, { transform: booleanAttribute });
  protected readonly lead = computed(() => leadTech(this.kata()));
  protected readonly accent = techAccent(() => this.lead());
  protected readonly stars = computed(() => this.kata().stars ?? 0);
}
