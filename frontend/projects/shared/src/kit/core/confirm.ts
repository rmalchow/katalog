import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  InjectionToken,
  Injector,
  OnDestroy,
  afterNextRender,
  booleanAttribute,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import type { IconName } from '../icons';
import { Action, type ActionTone } from './action';

/** Clicks on the confirm button this soon after it appeared are ignored (a double click must not confirm). */
export const CONFIRM_GUARD_MS = 400;
/** The armed state reverts on its own after this long. */
export const CONFIRM_TIMEOUT_MS = 8000;

/**
 * Where the slot holding a kt-confirm aligns it. `end` (a right-aligned slot, e.g. kt-danger-op)
 * puts Cancel first, so the armed pair grows away from the edge and the confirm button, not Cancel,
 * lands where the first click was. Provided by the slot's component; `start` without one.
 */
export const CONFIRM_ALIGN = new InjectionToken<'start' | 'end'>('kt-confirm alignment');

/**
 * <kt-confirm label="Delete" confirmLabel="Delete token laptop git" (confirmed)="remove()" />: an
 * in-place confirmation. The first click swaps the button for [✓ confirmLabel] [Cancel] with focus on
 * the confirm button; Escape, Cancel or 8 s revert. `confirmed` fires only on the second click.
 * Clicks on either armed button within CONFIRM_GUARD_MS of arming are ignored, so a double click
 * neither confirms nor cancels.
 */
@Component({
  selector: 'kt-confirm',
  imports: [Action],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (armed()) {
      <span class="armed" (keydown.escape)="revert()">
        @if (align === 'end') { <button ktAction type="button" [kind]="kind()" (click)="cancel()">Cancel</button> }
        <button #yes ktAction type="button" icon="check" [tone]="tone()" [kind]="kind()" (click)="confirm()">{{ confirmLabel() }}</button>
        @if (align !== 'end') { <button ktAction type="button" [kind]="kind()" (click)="cancel()">Cancel</button> }
      </span>
    } @else {
      <button #start ktAction type="button" [tone]="tone()" [kind]="kind()" [icon]="icon()" [busy]="busy()" (click)="arm()">{{ label() }}</button>
    }
  `,
  styles: `
    :host { display: inline-flex; }
    .armed { display: inline-flex; flex-wrap: wrap; gap: var(--space-2); }
  `,
})
export class Confirm implements OnDestroy {
  readonly label = input.required<string>();
  readonly confirmLabel = input('Confirm');
  readonly tone = input<ActionTone>('danger');
  readonly icon = input<IconName>();
  readonly kind = input<'button' | 'text'>('button');
  readonly busy = input(false, { transform: booleanAttribute });
  readonly confirmed = output<void>();

  protected readonly armed = signal(false);
  protected readonly align = inject(CONFIRM_ALIGN, { optional: true }) ?? 'start';
  private readonly start = viewChild('start', { read: ElementRef<HTMLElement> });
  private readonly yes = viewChild('yes', { read: ElementRef<HTMLElement> });
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  private armedAt = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;

  protected arm(): void {
    this.armed.set(true);
    this.armedAt = Date.now();
    this.timer = setTimeout(() => this.revert(), CONFIRM_TIMEOUT_MS);
    afterNextRender(() => this.yes()?.nativeElement.focus(), { injector: this.injector });
  }

  protected confirm(): void {
    if (Date.now() - this.armedAt < CONFIRM_GUARD_MS) return;
    this.revert();
    this.confirmed.emit();
  }

  protected cancel(): void {
    if (Date.now() - this.armedAt < CONFIRM_GUARD_MS) return;
    this.revert();
  }

  revert(): void {
    if (!this.armed()) return;
    clearTimeout(this.timer);
    // Take focus back only if it is still ours (the timeout must not pull focus from elsewhere).
    const active = document.activeElement;
    const ours = !active || active === document.body || this.host.contains(active);
    this.armed.set(false);
    if (ours) afterNextRender(() => this.start()?.nativeElement.focus(), { injector: this.injector });
  }

  ngOnDestroy(): void {
    clearTimeout(this.timer);
  }
}
