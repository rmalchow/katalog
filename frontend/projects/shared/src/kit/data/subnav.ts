import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';

export interface SubnavLink {
  label: string;
  link: string | readonly unknown[];
}

/** <kt-subnav label="Account" [links]="links" />: a tab-styled row of router links (aria-current on the current one). */
@Component({
  selector: 'kt-subnav',
  imports: [RouterLink, RouterLinkActive],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <nav [attr.aria-label]="label()">
      <ul>
        @for (l of links(); track l.label) {
          <li><a [routerLink]="l.link" routerLinkActive="current" ariaCurrentWhenActive="page">{{ l.label }}</a></li>
        }
      </ul>
    </nav>
  `,
  styles: `
    :host { display: block; }
    ul { display: flex; gap: var(--space-1); margin: 0; padding: 0; list-style: none; overflow-x: auto; border-bottom: 1px solid var(--color-border); }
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
    a.current { color: var(--color-text); border-bottom-color: var(--color-primary); }
  `,
})
export class Subnav {
  readonly label = input.required<string>();
  readonly links = input.required<readonly SubnavLink[]>();
}
