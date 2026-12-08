import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action, Notice } from '@katalog/shared';
import { WorkbenchKata } from './kata/workbench-kata';
import { named, needLabel, needsOf } from './machine/layers';
import { MachineSession } from './machine/machine-session';

type NoticeId = 'health' | 'agent-stopped' | 'narrow' | 'storage-full' | 'recovered' | 'tools' | 'unsupported' | 'evictable';

/**
 * The strips of ux.html § 8: states that stop nothing (offline, relay down, Katalog down or signed out, the agent
 * stopped, storage full, storage may be evicted, missing tools). Each keeps the machine running. They share one
 * area: the most pressing one shows, the others behind "N more" (UAT finding 11: stacked strips ate the editor).
 */
@Component({
  selector: 'kt-workbench-notices',
  imports: [Action, Notice, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @let h = machine.health();
    @if (shown('health')) {
      @if (!h.online) {
        <kt-notice tone="warn" icon="offline" data-testid="notice-offline">
          You're offline. The machine keeps running: the editor, terminals, and running and testing your code with the tools
          already used keep working, and your files are saved in this browser. {{ machine.agentTitle() }} can't answer and Push waits
          until you're back.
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
    }
    @if (shown('agent-stopped')) {
      <kt-notice tone="warn" icon="agent" data-testid="notice-agent-stopped">
        {{ machine.agentTitle() }} stopped{{ exitText() }}. The machine and your files are fine.
        @if (!h.online) { It needs the network to work; restart it when you're back online. }
        <button ktAction kind="text" icon="refresh" data-testid="restart-agent" (click)="machine.restartAgent()">Restart {{ machine.agentTitle() }}</button>
      </kt-notice>
    }
    @if (shown('narrow')) {
      <kt-notice tone="info" icon="alert" data-testid="notice-narrow">
        The workbench needs a larger screen. Phones and tablets are not supported; work on a computer, in the browser or with the Katalog CLI.
        <a ktAction kind="text" [routerLink]="setupLink()" [queryParams]="{ where: 'computer' }">Set up on your computer</a>
      </kt-notice>
    }
    @if (shown('storage-full')) {
      <kt-notice tone="bad" icon="storage">
        This browser has no space left for Katalog. Changes on the machine can't be saved here. Push what you have, then free space.
      </kt-notice>
    }
    @if (shown('recovered')) {
      <kt-notice tone="warn" icon="storage" data-testid="notice-recovered">
        @for (r of machine.recovered() ?? []; track r.path) {
          @if (r.at !== null) {
            This browser's copy of {{ r.name }} was damaged when the page closed while it was being saved. It was put back
            to how it was at {{ time(r.at) }}{{ ago(r) }}; changes after that are lost.
          } @else {
            This browser's copy of {{ r.name }} is damaged and no earlier copy is intact. Push what you can, or remove
            it and start it again from Katalog.
          }
        }
        <button ktAction kind="text" icon="check" data-testid="dismiss-recovered" (click)="machine.recovered.set(null)">OK</button>
      </kt-notice>
    }
    @if (shown('tools')) {
      <kt-notice tone="info" icon="cpu" data-testid="notice-tools">
        A kata in this workspace needs {{ addLabel() }}, which this machine was started without.
        <button ktAction kind="text" icon="refresh" (click)="machine.restartWithTools()">Restart with {{ addLabel() }} tools (+{{ addMb() }} MB)</button>
      </kt-notice>
    }
    @if (shown('unsupported')) {
      <kt-notice tone="warn" icon="alert" data-testid="notice-unsupported">
        {{ unsupportedLabel() }} can't run in the browser yet. Work on that kata on your computer with the Katalog CLI.
        <a ktAction kind="text" [routerLink]="setupLink()" [queryParams]="{ where: 'computer' }">Set up on your computer</a>
      </kt-notice>
    }
    @if (shown('evictable')) {
      <kt-notice tone="info" icon="storage">
        Your browser may delete Katalog's files when space is low. Pushed work is safe; unpushed work and your agent's login are not.
      </kt-notice>
    }
    @if (active().length > 1) {
      <button type="button" class="more" data-testid="notices-more" [attr.aria-expanded]="expanded()" (click)="expanded.set(!expanded())">
        {{ expanded() ? 'Show fewer notices' : '+' + (active().length - 1) + ' more notice' + (active().length > 2 ? 's' : '') }}
      </button>
    }
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: 1px; position: relative; }
    :host:empty { display: none; }
    .more {
      align-self: flex-end; min-height: 0; margin: 2px var(--space-3); padding: 0 var(--space-2); font-size: var(--font-size-xs);
      color: var(--color-text-muted); background: transparent; border: 0;
    }
    .more:hover { color: var(--color-text); text-decoration: underline; }
  `,
})
export class WorkbenchNotices {
  protected readonly machine = inject(MachineSession);
  private readonly kata = inject(WorkbenchKata);
  protected readonly expanded = signal(false);
  private readonly narrow = signal(false);

  constructor() {
    if (typeof matchMedia === 'function') {
      const mq = matchMedia('(max-width: 40rem)');
      this.narrow.set(mq.matches);
      const on = (e: MediaQueryListEvent) => this.narrow.set(e.matches);
      mq.addEventListener?.('change', on);
      inject(DestroyRef).onDestroy(() => mq.removeEventListener?.('change', on));
    }
  }

  /** Unsupported languages of the attempt being worked on (not of the whole workspace). */
  private readonly unsupported = computed(() => {
    const a = this.kata.current();
    const u = this.machine.tools()?.unsupported ?? [];
    if (!a || !u.length) return [];
    const needs = new Set(needsOf(a.kata));
    return u.filter((n) => needs.has(n));
  });

  /** The notices that apply, most pressing first. */
  protected readonly active = computed<NoticeId[]>(() => {
    const h = this.machine.health();
    const out: NoticeId[] = [];
    if (!h.online || h.katalog !== 'up' || h.relay === 'down') out.push('health');
    if (this.machine.agentExit()) out.push('agent-stopped');
    if (this.machine.storageFull()) out.push('storage-full');
    if (this.machine.recovered()?.length) out.push('recovered');
    if (this.narrow()) out.push('narrow');
    if (this.unsupported().length) out.push('unsupported');
    if (this.machine.tools()?.add.length) out.push('tools');
    if (this.machine.persisted() === false && this.machine.state() === 'running') out.push('evictable');
    return out;
  });

  protected shown(id: NoticeId): boolean {
    const a = this.active();
    return a.includes(id) && (this.expanded() || a[0] === id);
  }

  protected time(at: number): string {
    return new Date(at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
  }

  protected ago(r: { at: number | null; newest: number }): string {
    const s = Math.round((r.newest - (r.at ?? r.newest)) / 1000);
    return s >= 1 ? ` (${s < 120 ? `${s} s` : `${Math.round(s / 60)} min`} before the newest copy)` : '';
  }

  protected readonly exitText = computed(() => {
    const c = this.machine.agentExit()?.code;
    return c === null || c === undefined ? '' : ` (exit ${c})`;
  });
  /** "Python", "Python and Rust": what the layers to add provide, by the needs they cover. */
  protected readonly addLabel = computed(() => list(named(this.machine.tools()?.add ?? []).map((l) => needLabel(l.provides[0] ?? l.name))));
  protected readonly addMb = computed(() => Math.round((this.machine.tools()?.add ?? []).reduce((n, l) => n + l.size, 0) / 1024 / 1024));
  protected readonly unsupportedLabel = computed(() => list(this.unsupported().map(needLabel)));
  protected readonly setupLink = computed(() => {
    const w = this.machine.workspace();
    return w ? ['/', w.owner, 'workspaces', w.id] : ['/'];
  });
}

function list(xs: string[]): string {
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`;
}
