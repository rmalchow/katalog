import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  Injector,
  afterNextRender,
  computed,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import { Action } from '../core/action';
import { CONFIRM_ALIGN } from '../core/confirm';
import { Section } from '../core/section';

/**
 * <kt-danger-zone name="carol" entity="user"><kt-danger-op …>…</kt-danger-op></kt-danger-zone>: the
 * last section of an entity page. Starts locked; typing the name (trimmed, any case) reveals the ops;
 * "Lock" hides them again.
 */
@Component({
  selector: 'kt-danger-zone',
  imports: [Action, Section],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-section heading="Danger zone" icon="alert" tone="danger">
      <div actions class="lock">
        @if (unlocked()) {
          <button #lockBtn ktAction kind="text" type="button" icon="lock" (click)="lock()">Lock</button>
        } @else {
          <span class="muted" aria-hidden="true">Type <code>{{ name() }}</code> to unlock</span>
          <input #box type="text" autocomplete="off" spellcheck="false" [attr.aria-label]="'Type ' + name() + ' to unlock the ' + entity() + ' danger zone'"
                 [value]="typed()" (input)="type(box.value)" />
        }
      </div>
      @if (unlocked()) { <ng-content /> }
    </kt-section>
  `,
  styles: `
    :host { display: block; container-type: inline-size; }
    .lock { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    input { width: 16rem; max-width: 100%; }
    /* Narrow: the unlock control drops below the heading instead of squeezing it. */
    @container (max-width: 36rem) {
      :host ::ng-deep .head { flex-wrap: wrap; }
      :host ::ng-deep .head > .actions { flex: 1 1 100%; }
      .lock { flex: 1 1 100%; }
      input { flex: 1 1 12rem; width: auto; }
    }
  `,
})
export class DangerZone {
  /** What to type to unlock, e.g. the handle. */
  readonly name = input.required<string>();
  /** What the zone acts on, e.g. "user". */
  readonly entity = input('entity');

  protected readonly typed = signal('');
  protected readonly unlocked = computed(() => {
    const want = this.name().trim().toLowerCase();
    return want !== '' && this.typed().trim().toLowerCase() === want;
  });
  private readonly lockBtn = viewChild('lockBtn', { read: ElementRef<HTMLElement> });
  private readonly box = viewChild<ElementRef<HTMLInputElement>>('box');
  private readonly injector = inject(Injector);

  protected type(v: string): void {
    this.typed.set(v);
    // The input disappears on unlock; keep focus in the zone.
    if (this.unlocked()) afterNextRender(() => this.lockBtn()?.nativeElement.focus(), { injector: this.injector });
  }

  protected lock(): void {
    this.typed.set('');
    afterNextRender(() => this.box()?.nativeElement.focus(), { injector: this.injector });
  }
}

/**
 * <kt-danger-op heading="Disable account" text="…"><kt-confirm …/></kt-danger-op>: one operation in a
 * danger zone. Its controls sit at the right edge, so a kt-confirm in it arms as [Cancel] [✓ …]: the
 * confirm button lands under the pointer, not Cancel.
 */
@Component({
  selector: 'kt-danger-op',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [{ provide: CONFIRM_ALIGN, useValue: 'end' }],
  template: `
    <div class="text">
      <h3>{{ heading() }}</h3>
      @if (text()) { <p>{{ text() }}</p> }
    </div>
    <div class="op"><ng-content /></div>
  `,
  styles: `
    :host { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3); }
    :host(:not(:first-of-type)) { padding-top: var(--space-3); border-top: 1px solid var(--color-border); }
    .text { flex: 1 1 16rem; }
    h3 { margin: 0; font-size: var(--font-size-m); }
    p { margin: var(--space-1) 0 0; color: var(--color-text-muted); font-size: var(--font-size-s); }
    .op { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-left: auto; }
  `,
})
export class DangerOp {
  readonly heading = input.required<string>();
  readonly text = input<string>();
}
