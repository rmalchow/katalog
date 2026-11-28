import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { CdkMenu, CdkMenuGroup, CdkMenuItem, CdkMenuItemRadio, CdkMenuTrigger } from '@angular/cdk/menu';
import { RouterLink } from '@angular/router';
import { Icon } from '../icon';
import { Tooltip } from '../tooltip';
import type { MenuItem } from './nav';

/**
 * <kt-menu [items] label="Actions">trigger content</kt-menu>: a button opening a CDK menu (keyboard
 * handling from the CDK). Without projected content the trigger shows the `more` icon. Items with a `group`
 * render as radio choices in a named group, set off by dividers.
 */
@Component({
  selector: 'kt-menu',
  imports: [NgTemplateOutlet, CdkMenuTrigger, CdkMenu, CdkMenuGroup, CdkMenuItem, CdkMenuItemRadio, RouterLink, Icon, Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button type="button" class="trigger" [cdkMenuTriggerFor]="panel" [attr.aria-label]="label()">
      <ng-content><kt-icon name="more" /></ng-content>
    </button>
    <ng-template #panel>
      <div class="panel" cdkMenu>
        @for (b of blocks(); track $index) {
        @if (b.group) {
          <div class="group" cdkMenuGroup [attr.aria-label]="b.group">
            <div class="caption" aria-hidden="true">{{ b.group }}</div>
            @for (item of b.items; track item.label) {
              <button type="button" cdkMenuItemRadio class="item" [cdkMenuItemChecked]="!!item.checked"
                      (cdkMenuItemTriggered)="item.run?.()">
                <ng-container *ngTemplateOutlet="body; context: { $implicit: item }" />
                @if (item.checked) { <kt-icon class="tick" name="check" /> }
              </button>
            }
          </div>
        } @else {
        @for (item of b.items; track item.label) {
          @if (item.href) {
            <a cdkMenuItem class="item" [class.danger]="item.tone === 'danger'" [href]="item.href"
               [cdkMenuItemDisabled]="!!item.disabledReason" [ktTooltip]="item.disabledReason"
               (cdkMenuItemTriggered)="item.run?.()">
              <ng-container *ngTemplateOutlet="body; context: { $implicit: item }" />
            </a>
          } @else if (item.link) {
            <a cdkMenuItem class="item" [class.danger]="item.tone === 'danger'" [routerLink]="item.link"
               [cdkMenuItemDisabled]="!!item.disabledReason" [ktTooltip]="item.disabledReason"
               (cdkMenuItemTriggered)="item.run?.()">
              <ng-container *ngTemplateOutlet="body; context: { $implicit: item }" />
            </a>
          } @else {
            <button type="button" cdkMenuItem class="item" [class.danger]="item.tone === 'danger'"
                    [cdkMenuItemDisabled]="!!item.disabledReason" [ktTooltip]="item.disabledReason"
                    (cdkMenuItemTriggered)="item.run?.()">
              <ng-container *ngTemplateOutlet="body; context: { $implicit: item }" />
            </button>
          }
        }
        }
        }
      </div>
    </ng-template>
    <ng-template #body let-item>
      @if (item.icon) { <kt-icon [name]="item.icon" /> }
      <span>{{ item.label }}</span>
    </ng-template>
  `,
  styles: `
    :host { display: inline-flex; }
    .trigger {
      gap: var(--space-1);
      padding: 0 var(--space-2);
      min-width: var(--control-height);
      color: inherit;
      background: transparent;
      border-color: transparent;
    }
    .trigger:hover, .trigger[aria-expanded='true'] { background: var(--color-surface-hover); color: inherit; }
    .panel {
      display: flex;
      flex-direction: column;
      min-width: 12rem;
      padding: var(--space-1);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-2);
    }
    .item {
      display: flex;
      align-items: center;
      justify-content: flex-start;
      gap: var(--space-2);
      min-height: 0;
      padding: var(--space-2) var(--space-3);
      font-weight: 400;
      color: var(--color-text);
      text-decoration: none;
      background: transparent;
      border: 0;
      border-radius: var(--radius-s);
      cursor: pointer;
    }
    .item:hover, .item:focus { outline: none; background: var(--color-surface-hover); color: var(--color-text); }
    .item:focus-visible { box-shadow: inset 0 0 0 2px var(--color-primary); }
    .item.danger, .item.danger:hover { color: var(--color-danger); }
    .item[aria-disabled='true'] { opacity: 0.55; cursor: not-allowed; }
    .group { display: flex; flex-direction: column; margin: var(--space-1) 0; padding: var(--space-1) 0; border-block: 1px solid var(--color-border); }
    .group:first-child { margin-top: 0; border-top: 0; }
    .group:last-child { margin-bottom: 0; border-bottom: 0; }
    .caption { padding: var(--space-1) var(--space-3); font-size: var(--font-size-xs); font-weight: 600; color: var(--color-text-muted); text-transform: uppercase; }
    .tick { margin-left: auto; color: var(--color-primary); }
  `,
})
export class Menu {
  readonly items = input<MenuItem[]>([]);
  /** The trigger's aria-label. */
  readonly label = input('More actions');
  /** Runs of adjacent items with the same `group` (undefined: plain items). */
  protected readonly blocks = computed(() =>
    this.items().reduce<{ group?: string; items: MenuItem[] }[]>((bs, item) => {
      const last = bs.at(-1);
      if (last && last.group === item.group) last.items.push(item);
      else bs.push({ group: item.group, items: [item] });
      return bs;
    }, []),
  );
}
