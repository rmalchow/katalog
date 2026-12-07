import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Action, Notice } from '@katalog/shared';
import { MachineSession } from './machine/machine-session';

/**
 * The strips of ux.html § 8: states that stop nothing (offline, relay down, Katalog down or signed out, storage full,
 * storage may be evicted). Each keeps the machine running.
 */
@Component({
  selector: 'kt-workbench-notices',
  imports: [Action, Notice],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @let h = machine.health();
    @if (!h.online) {
      <kt-notice tone="warn" icon="offline" data-testid="notice-offline">
        You're offline. The machine keeps running and your files are saved on it; {{ machine.agentTitle() }} and Push wait for the connection.
      </kt-notice>
    } @else if (h.katalog === 'signed-out') {
      <kt-notice tone="warn" icon="lock" data-testid="notice-signed-out">
        You were signed out of Katalog. The machine keeps running; pushing and the CLI wait until you sign in.
        <button ktAction kind="text" icon="external" (click)="machine.openSignIn()">Sign in</button>
      </kt-notice>
    } @else if (h.relay === 'down') {
      <kt-notice tone="warn" icon="offline" data-testid="notice-relay">
        The machine's network is down. {{ machine.agentTitle() }} can't reach Anthropic and downloads stop. Your files are safe.
      </kt-notice>
    } @else if (h.katalog === 'down') {
      <kt-notice tone="warn" icon="alert" data-testid="notice-katalog">
        Katalog can't be reached right now. The machine keeps running; pushing and the CLI wait until it is back.
      </kt-notice>
    }
    @if (machine.storageFull()) {
      <kt-notice tone="bad" icon="storage">
        This browser has no space left for Katalog. Changes on the machine can't be saved here. Push what you have, then free space.
      </kt-notice>
    }
    @if (evictable()) {
      <kt-notice tone="info" icon="storage">
        Your browser may delete Katalog's files when space is low. Pushed work is safe; unpushed work and your agent's login are not.
      </kt-notice>
    }
  `,
  styles: `:host { display: flex; flex-direction: column; gap: 1px; } :host:empty { display: none; }`,
})
export class WorkbenchNotices {
  protected readonly machine = inject(MachineSession);
  protected readonly evictable = computed(() => this.machine.persisted() === false && this.machine.state() === 'running');
}
