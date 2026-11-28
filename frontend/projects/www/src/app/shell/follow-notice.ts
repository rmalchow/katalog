import { Location } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { Action, Icon } from '@katalog/shared';
import { FollowAgent } from './follow-agent';

/**
 * "Opened by your agent (Claude Code)." above the page after an agent navigation, with Go back and ✕
 * (follow-agent design.md Decision 6). Gone on the next navigation of the user.
 */
@Component({
  selector: 'kt-follow-notice',
  imports: [Action, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (follow.notice(); as n) {
      <div class="bar" role="status">
        <kt-icon class="mark" name="external" />
        <span class="text">{{ n.client ? 'Opened by your agent (' + n.client + ').' : 'Opened by your agent.' }}</span>
        <button ktAction type="button" kind="text" icon="chevron-left" (click)="back()">Go back</button>
        <button ktAction type="button" kind="icon" icon="close" aria-label="Dismiss" (click)="follow.dismissNotice()"></button>
      </div>
    }
  `,
  styles: `
    :host { display: block; }
    .bar {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-1) var(--space-2);
      max-width: var(--content-max-width);
      margin: 0 auto var(--space-3);
      padding: var(--space-1) var(--space-1) var(--space-1) var(--space-3);
      background: var(--color-ember-subtle);
      color: var(--color-text);
      border-radius: var(--radius-m);
      font-size: var(--font-size-s);
    }
    .mark { color: var(--color-ember); }
    .text { flex: 1 1 12rem; }
  `,
})
export class FollowNotice {
  protected readonly follow = inject(FollowAgent);
  private readonly location = inject(Location);

  protected back(): void {
    this.follow.dismissNotice();
    this.location.back();
  }
}
