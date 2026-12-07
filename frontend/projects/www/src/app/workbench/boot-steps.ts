import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, signal, viewChild } from '@angular/core';
import { Icon, Progress } from '@katalog/shared';
import { MachineSession } from './machine/machine-session';

const MB = 1024 * 1024;

/**
 * Boot steps (ux.html § 3): named for what the learner gets, a progress bar while downloading, a hint when a step
 * takes long or fails, and the console one click away under Details.
 */
@Component({
  selector: 'kt-boot-steps',
  imports: [Icon, Progress],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h1>Starting {{ machine.workspace()?.name }}</h1>
    <ol class="steps" aria-live="polite">
      @for (s of machine.steps(); track s.id) {
        <li [class]="s.state" [attr.data-step]="s.id" [attr.data-state]="s.state">
          <span class="mark" aria-hidden="true">
            @switch (s.state) {
              @case ('done') { <kt-icon name="ok" /> }
              @case ('cached') { <kt-icon name="ok" /> }
              @case ('active') { <kt-icon name="loader" class="spin" /> }
              @case ('failed') { <kt-icon name="alert" /> }
              @default { <kt-icon name="circle" /> }
            }
          </span>
          <span class="label">{{ s.label }}</span>
          @if (s.state === 'cached') { <span class="muted">cached</span> }
          @if (s.seconds !== undefined && s.state === 'done') { <span class="muted">{{ s.seconds.toFixed(1) }} s</span> }
          @if (s.progress; as p) {
            <span class="bar"><kt-progress [value]="p.done" [max]="p.total" [label]="s.label" /></span>
            <span class="muted">{{ mb(p.done) }} / {{ mb(p.total) }} MB</span>
          }
          @if (s.hint && !(s.state === 'failed' && s.hint === failedMessage())) { <p class="hint">{{ s.hint }}</p> }
        </li>
      }
    </ol>
    <details (toggle)="open.set($any($event.target).open)">
      <summary>Details</summary>
      <pre #console class="console" data-testid="boot-console">{{ machine.console() }}</pre>
    </details>
  `,
  styles: `
    :host { display: block; max-width: 40rem; margin: 0 auto; padding: var(--space-6) var(--space-4); }
    h1 { margin: 0 0 var(--space-4); font-size: var(--font-size-l, 1.25rem); }
    .steps { display: flex; flex-direction: column; gap: var(--space-2); margin: 0 0 var(--space-4); padding: 0; list-style: none; }
    li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .mark { display: inline-flex; width: 1.25rem; color: var(--color-text-muted); }
    .done .mark, .cached .mark { color: var(--tone-ok); }
    .failed .mark { color: var(--color-danger); }
    .active .label { font-weight: 600; }
    .pending .label { color: var(--color-text-muted); }
    .bar { flex: 1 1 10rem; }
    .hint { flex-basis: 100%; margin: 0 0 0 calc(1.25rem + var(--space-2)); font-size: var(--font-size-s); color: var(--color-text-muted); }
    .failed .hint { color: var(--color-danger); }
    .spin { animation: spin 1s linear infinite; }
    @keyframes spin { to { transform: rotate(360deg); } }
    @media (prefers-reduced-motion: reduce) { .spin { animation: none; } }
    .console { max-height: 22rem; overflow: auto; padding: var(--space-3); font-size: var(--font-size-xs); white-space: pre-wrap; background: var(--color-surface-sunken); border: 1px solid var(--color-border); border-radius: var(--radius-m); }
  `,
})
export class BootSteps {
  protected readonly machine = inject(MachineSession);
  protected readonly open = signal(false);
  /** The blocking card already says why the boot failed: the failed step doesn't repeat it (UAT finding 11). */
  protected readonly failedMessage = computed(() => {
    const b = this.machine.blocker();
    return b?.kind === 'failed' ? b.message : null;
  });
  private readonly consoleEl = viewChild<ElementRef<HTMLElement>>('console');

  constructor() {
    effect(() => {
      this.machine.console();
      const el = this.consoleEl()?.nativeElement;
      if (el && this.open()) queueMicrotask(() => (el.scrollTop = el.scrollHeight));
    });
  }

  protected mb(bytes: number): string {
    return (bytes / MB).toFixed(0);
  }
}
