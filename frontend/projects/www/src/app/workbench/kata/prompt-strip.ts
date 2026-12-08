import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { Action, Icon } from '@katalog/shared';
import { MachineSession } from '../machine/machine-session';
import { WorkbenchKata } from './workbench-kata';

/**
 * Above the agent terminal while a prompt the page typed is unsent (Decision 1): what pressing Enter asks the agent to
 * do, and Clear, which removes the typed text again. Before the agent is signed in: that the prompt waits for it.
 */
@Component({
  selector: 'kt-prompt-strip',
  imports: [Action, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (kata.waiting(); as w) {
      <div class="strip" role="status" data-testid="agent-first">
        <kt-icon name="info" />
        <span><strong>Connect {{ machine.agentTitle() }} first.</strong> Sign in in the terminal below; then the page types the request to {{ w.what }} for you.</span>
        <button ktAction kind="text" type="button" (click)="kata.cancelWaiting()">Cancel</button>
      </div>
    } @else if (kata.prompt(); as p) {
      <div class="strip" role="status" data-testid="prompt-strip">
        <kt-icon name="info" />
        <span>Press <kbd>Enter</kbd> in the terminal to ask {{ machine.agentTitle() }} to {{ p.what }}.</span>
        <button ktAction kind="text" type="button" (click)="kata.clearPrompt()">Clear</button>
      </div>
    }
  `,
  styles: `
    .strip {
      display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); flex: none;
      padding: var(--space-1) var(--space-3); font-size: var(--font-size-s);
      background: var(--color-ember-subtle, var(--color-surface)); border-bottom: 1px solid var(--color-border);
    }
    .strip > span { flex: 1; min-width: 0; }
    kbd { font-family: inherit; font-weight: 600; padding: 0 4px; border: 1px solid var(--color-border); border-radius: var(--radius-s); background: var(--color-surface); }
  `,
})
export class PromptStrip {
  protected readonly kata = inject(WorkbenchKata);
  protected readonly machine = inject(MachineSession);
}
