import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Icon } from '../icon';
import { Menu } from './menu';
import type { MenuItem } from './nav';

/** The signed-in user's menu in the top bar: account icon, @handle, chevron. */
@Component({
  selector: 'kt-user-menu',
  imports: [Menu, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-menu label="Account menu" [items]="items()">
      <kt-icon name="account" />
      <span class="name">&#64;{{ handle() }}</span>
      <kt-icon name="chevron-down" />
    </kt-menu>
  `,
  styles: `
    :host { display: inline-flex; }
    .name { max-width: 12rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    @media (max-width: 30rem) {
      .name { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
    }
  `,
})
export class UserMenu {
  readonly handle = input.required<string>();
  readonly items = input<MenuItem[]>([]);
}
