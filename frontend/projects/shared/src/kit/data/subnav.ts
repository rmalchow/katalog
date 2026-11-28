import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { type IsActiveMatchOptions, RouterLink, RouterLinkActive, type UrlTree } from '@angular/router';

export interface SubnavLink {
  label: string;
  /** A UrlTree carries query parameters (e.g. the kata page's `version`). */
  link: string | readonly unknown[] | UrlTree;
  /** Current only on its own path, not below it (a parent route's tab such as the kata Overview). */
  exact?: boolean;
}

const EXACT: IsActiveMatchOptions = { paths: 'exact', queryParams: 'ignored', matrixParams: 'ignored', fragment: 'ignored' };
const SUBSET: IsActiveMatchOptions = { paths: 'subset', queryParams: 'ignored', matrixParams: 'ignored', fragment: 'ignored' };

/**
 * <kt-subnav label="Account" [links]="links" />: a tab-styled row of router links (aria-current on the current one).
 * A row wider than its box scrolls sideways and keeps the current tab in view whenever it becomes current: on load,
 * after a navigation, and when the links arrive late (colour-accents design.md Decision 8). The current tab's
 * underline is `--subnav-accent` (default the primary colour), the row's bottom rule `--subnav-border`, its side inset
 * `--subnav-inset` (default none).
 */
@Component({
  selector: 'kt-subnav',
  imports: [RouterLink, RouterLinkActive],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <nav [attr.aria-label]="label()">
      <ul>
        @for (l of links(); track l.label) {
          <li><a #a [routerLink]="l.link" routerLinkActive="current" [routerLinkActiveOptions]="l.exact ? EXACT : SUBSET" ariaCurrentWhenActive="page" (isActiveChange)="$event && reveal(a)">{{ l.label }}</a></li>
        }
      </ul>
    </nav>
  `,
  styles: `
    :host { display: block; }
    ul { display: flex; gap: var(--space-1); margin: 0; padding: 0 var(--subnav-inset, 0); list-style: none; overflow-x: auto; scrollbar-width: thin; border-bottom: 1px solid var(--subnav-border, var(--color-border)); }
    a {
      display: inline-flex;
      align-items: center;
      min-height: var(--control-height);
      padding: 0 var(--space-3);
      color: var(--color-text-muted);
      font-weight: 500;
      text-decoration: none;
      white-space: nowrap;
      border-bottom: 2px solid transparent;
      margin-bottom: -1px;
    }
    a:hover { color: var(--color-text); }
    a:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
    a.current { color: var(--color-text); border-bottom-color: var(--subnav-accent, var(--color-primary)); }
  `,
})
export class Subnav {
  readonly label = input.required<string>();
  readonly links = input.required<readonly SubnavLink[]>();
  protected readonly EXACT = EXACT;
  protected readonly SUBSET = SUBSET;

  /**
   * Scrolls only the row, never the page (focus moves to the page heading after a navigation): the current tab
   * is centred when it lies partly outside the row. Instant, so nothing moves under reduced motion either.
   */
  protected reveal(a: HTMLElement): void {
    // RouterLinkActive reports from a microtask; the frame after it has the final layout (late labels such as "Inbox (3)").
    requestAnimationFrame(() => {
      const row = a.closest('ul');
      if (!row || row.scrollWidth <= row.clientWidth) return;
      const r = row.getBoundingClientRect();
      const t = a.getBoundingClientRect();
      if (t.left >= r.left && t.right <= r.right) return;
      row.scrollLeft += t.left + t.width / 2 - (r.left + r.width / 2);
    });
  }
}
