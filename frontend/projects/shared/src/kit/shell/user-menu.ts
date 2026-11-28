import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { Session } from '../../session';
import { Theme, type ThemeChoice } from '../../theme';
import { Avatar } from '../core/avatar';
import { Icon } from '../icon';
import type { IconName } from '../icons';
import { Menu } from './menu';
import type { MenuItem } from './nav';

const THEMES: [ThemeChoice, IconName][] = [['system', 'system'], ['light', 'sun'], ['dark', 'moon']];

/**
 * The signed-in user's menu in the top bar (top-bar design.md Decision 2): avatar, @handle, chevron. The
 * app's `items` come first, then the Theme choices (System, Light, Dark) and Sign out, the same in both apps.
 */
@Component({
  selector: 'kt-user-menu',
  imports: [Menu, Icon, Avatar],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-menu [label]="'Account menu, @' + handle()" [items]="all()">
      <kt-avatar [handle]="handle()" />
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
  private readonly theme = inject(Theme);
  private readonly session = inject(Session);
  protected readonly all = computed<MenuItem[]>(() => [
    ...this.items(),
    ...THEMES.map(([c, icon]) => ({
      label: this.theme.label(c), icon, group: 'Theme', checked: this.theme.choice() === c, run: () => this.theme.set(c),
    })),
    { label: 'Sign out', icon: 'logout', run: () => void this.session.signOut() },
  ]);
}
