import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action, Notice } from '@katalog/shared';
import { needLabel } from './machine/layers';
import { MachineSession } from './machine/machine-session';

/**
 * The strips of ux.html § 8: states that stop nothing (offline, relay down, Katalog down or signed out, storage full,
 * storage may be evicted). Each keeps the machine running.
 */
@Component({
  selector: 'kt-workbench-notices',
  imports: [Action, Notice, RouterLink],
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
    @if (machine.tools(); as t) {
      @if (t.add.length) {
        <kt-notice tone="info" icon="cpu" data-testid="notice-tools">
          A kata in this workspace needs {{ addLabel() }}, which this machine was started without.
          <button ktAction kind="text" icon="refresh" (click)="machine.restartWithTools()">Restart with {{ addLabel() }} tools (+{{ addMb() }} MB)</button>
        </kt-notice>
      }
      @if (t.unsupported.length) {
        <kt-notice tone="warn" icon="alert" data-testid="notice-unsupported">
          {{ unsupportedLabel() }} can't run in the browser yet. Work on that kata on your computer with the Katalog CLI.
          <a ktAction kind="text" [routerLink]="setupLink()" [queryParams]="{ where: 'computer' }">Set up on your computer</a>
        </kt-notice>
      }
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
  /** "Python", "Python and Rust": what the layers to add provide, by the needs they cover. */
  protected readonly addLabel = computed(() => list((this.machine.tools()?.add ?? []).map((l) => needLabel(l.provides[0] ?? l.name))));
  protected readonly addMb = computed(() => Math.round((this.machine.tools()?.add ?? []).reduce((n, l) => n + l.size, 0) / 1024 / 1024));
  protected readonly unsupportedLabel = computed(() => list((this.machine.tools()?.unsupported ?? []).map(needLabel)));
  protected readonly setupLink = computed(() => {
    const w = this.machine.workspace();
    return w ? ['/', w.owner, 'workspaces', w.id] : ['/'];
  });
  protected readonly evictable = computed(() => this.machine.persisted() === false && this.machine.state() === 'running');
}

function list(xs: string[]): string {
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`;
}
