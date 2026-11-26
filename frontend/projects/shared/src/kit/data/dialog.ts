import { Dialog as CdkDialog, type DialogRef } from '@angular/cdk/dialog';
import {
  ChangeDetectionStrategy,
  Component,
  OnDestroy,
  TemplateRef,
  ViewContainerRef,
  effect,
  inject,
  input,
  model,
  untracked,
  viewChild,
} from '@angular/core';

let nextId = 0;

/**
 * <kt-dialog [(open)]="creating" heading="New token">body<div actions>…</div></kt-dialog>: the kit's
 * only modal (CDK Dialog). Focus goes to the first field and back to the opener; Escape and the
 * backdrop close it and set `open` to false.
 */
@Component({
  selector: 'kt-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ng-template #tpl>
      <div class="panel" [attr.data-size]="size()">
        <h2 [id]="id">{{ heading() }}</h2>
        <div class="body"><ng-content /></div>
        <div class="actions"><ng-content select="[actions]" /></div>
      </div>
    </ng-template>
  `,
  styles: `
    :host { display: none; }
    .panel {
      display: flex;
      flex-direction: column;
      gap: var(--space-4);
      max-height: calc(100vh - 2rem);
      overflow: auto;
      padding: var(--space-5);
      color: var(--color-text);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-2);
    }
    .panel[data-size='full'] { height: 100%; max-height: none; overflow: hidden; }
    .panel[data-size='full'] .body { flex: 1; min-height: 0; overflow: auto; }
    h2 { margin: 0; font-size: var(--font-size-l); }
    .actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
    .actions:empty { display: none; }
    /* A wrapper projected as [actions] (<div actions>…</div>) lays its children out like the slot does. */
    .actions > ::ng-deep [actions] { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: 0; }
  `,
})
export class Dialog implements OnDestroy {
  readonly open = model(false);
  readonly heading = input.required<string>();
  /** `full` fills the viewport (code lightbox); `m` is the default form-sized dialog. */
  readonly size = input<'m' | 'full'>('m');

  protected readonly id = `kt-dialog-${nextId++}`;
  private readonly tpl = viewChild.required<TemplateRef<unknown>>('tpl');
  private readonly dialog = inject(CdkDialog);
  private readonly vcr = inject(ViewContainerRef);
  private ref: DialogRef | undefined;

  constructor() {
    effect(() => {
      const open = this.open();
      const tpl = this.tpl();
      untracked(() => (open ? this.show(tpl) : this.ref?.close()));
    });
  }

  private show(tpl: TemplateRef<unknown>): void {
    if (this.ref) return;
    const ref = this.dialog.open(tpl, {
      viewContainerRef: this.vcr,
      ariaLabelledBy: this.id,
      // ponytail: a selector instead of 'first-tabbable' (which needs layout, absent in unit tests);
      // document order means a field in the body wins over the action buttons.
      autoFocus: 'input:not([type="hidden"]):not([disabled]), select:not([disabled]), textarea:not([disabled]), button:not([disabled]), [href]',
      restoreFocus: true,
      ...(this.size() === 'full'
        ? { width: 'calc(100vw - 1rem)', maxWidth: '120rem', height: 'calc(100dvh - 1rem)' }
        : { width: 'min(32rem, calc(100vw - 2rem))' }),
    });
    this.ref = ref;
    ref.closed.subscribe(() => {
      if (this.ref === ref) this.ref = undefined;
      this.open.set(false);
    });
  }

  ngOnDestroy(): void {
    this.ref?.close();
  }
}
