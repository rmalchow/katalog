import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { Icon } from '../icon';
import type { NavSection } from './nav';

/** The shell's side navigation (internal to <kt-shell>): grouped entries on the dark nav column. */
@Component({
  selector: 'kt-side-nav',
  imports: [NgTemplateOutlet, RouterLink, RouterLinkActive, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @for (section of sections(); track $index; let s = $index) {
      @if (section.label) { <p class="group" [id]="'kt-nav-group-' + s">{{ section.label }}</p> }
      <ul [attr.aria-labelledby]="section.label ? 'kt-nav-group-' + s : null">
        @for (e of section.entries; track e.label) {
          <li>
            @if (e.href) {
              <a [href]="e.href" (click)="picked.emit()">
                <ng-container *ngTemplateOutlet="body; context: { $implicit: e }" />
                <kt-icon class="ext" name="external" />
              </a>
            } @else {
              <a [routerLink]="e.link" routerLinkActive="current" ariaCurrentWhenActive="page"
                 [routerLinkActiveOptions]="{ exact: !!e.exact }" (click)="picked.emit()">
                <ng-container *ngTemplateOutlet="body; context: { $implicit: e }" />
              </a>
            }
          </li>
        }
      </ul>
    }
    <ng-template #body let-e>
      <kt-icon [name]="e.icon" />
      <span class="label">{{ e.label }}</span>
      @if (e.badge) {
        <span class="badge">{{ e.badge }}@if (e.badgeLabel) {<span class="visually-hidden"> {{ e.badgeLabel }}</span>}</span>
      }
    </ng-template>
  `,
  styles: `
    :host { display: block; padding: var(--space-3) var(--space-2); color: var(--color-nav-text); }
    .group {
      margin: var(--space-3) var(--space-3) var(--space-1);
      font-size: var(--font-size-xs);
      text-transform: uppercase;
      letter-spacing: 0.06em;
      color: var(--color-nav-muted);
    }
    .group:first-child { margin-top: 0; }
    ul { list-style: none; margin: 0 0 var(--space-2); padding: 0; display: flex; flex-direction: column; gap: 2px; }
    a {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      padding: 7px var(--space-3);
      border-radius: var(--radius-m);
      color: var(--color-nav-text);
      text-decoration: none;
    }
    a:hover, a.current { background: var(--color-nav-active-bg); color: var(--color-nav-text); }
    a.current { font-weight: 500; }
    a:focus-visible { outline: 2px solid var(--color-nav-text); outline-offset: -2px; }
    .label { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .ext { color: var(--color-nav-muted); }
    .badge {
      min-width: 1.25rem;
      padding: 0 6px;
      font-size: var(--font-size-xs);
      font-weight: 600;
      line-height: 1.25rem;
      text-align: center;
      color: var(--color-text-inverse);
      background: var(--color-danger);
      border-radius: var(--radius-pill);
    }
  `,
})
export class SideNav {
  readonly sections = input<NavSection[]>([]);
  /** An entry was clicked (the shell closes its drawer). */
  readonly picked = output<void>();
}

