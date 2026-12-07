import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Icon, Menu, Session, type MenuItem } from '@katalog/shared';
import { MachineSession } from './machine/machine-session';
import { worstPlace } from './machine/sync';
import { WorkbenchUi } from './workbench-ui';

/**
 * The status bar (ux.html § 6). Left: the worst sync state, then the active editor's state (unsaved in this tab /
 * saved to machine). Right: the agent menu, the Agent | Code layout presets, resources, and the Relay and Katalog dots.
 */
@Component({
  selector: 'kt-status-bar',
  imports: [Icon, Menu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.data-warmed]': 'machine.warmed()' },
  template: `
    <button type="button" class="item sync" [class]="place()" data-testid="sync-status" (click)="ui.view.set('sync')">
      <span class="dot"></span>{{ syncText() }}
    </button>
    @if (ui.activeTab(); as t) {
      <span class="item muted">{{ t.title }}: {{ t.dirty ? 'unsaved (this tab)' : 'saved to machine' }}</span>
    }
    <span class="spacer"></span>
    <kt-menu [items]="agentMenu()" [label]="agentLabel()" data-testid="agent-menu">
      <span class="item" [class.stopped]="agentState() === 'stopped'"><kt-icon name="agent" />{{ agentLabel() }}</span>
    </kt-menu>
    <span class="presets" role="group" aria-label="Layout">
      <button type="button" [class.on]="ui.preset() === 'agent'" [attr.aria-pressed]="ui.preset() === 'agent'" title="Large terminal panel"
              (click)="ui.setPreset('agent')">Terminal focus</button>
      <button type="button" [class.on]="ui.preset() === 'code'" [attr.aria-pressed]="ui.preset() === 'code'" title="Large editor"
              (click)="ui.setPreset('code')">Editor focus</button>
    </span>
    <span class="item muted" [title]="cpuTitle()"><kt-icon name="cpu" />{{ machine.cpus() }} CPU{{ machine.cpus() === 1 ? '' : 's' }} · {{ mem() }}</span>
    <span class="item health" [class.off]="machine.health().relay === 'down' || !machine.health().online" data-testid="relay-dot"
          title="Relay: the machine's network (agent, downloads)">Relay <span class="dot"></span></span>
    <span class="item health" [class.off]="!katalogUp()" data-testid="katalog-dot"
          [title]="katalogTitle()">Katalog <span class="dot"></span></span>
  `,
  styles: `
    :host {
      display: flex; align-items: center; gap: var(--space-3); height: 1.6rem; padding: 0 var(--space-2); flex: none;
      font-size: var(--font-size-xs); background: var(--color-surface); border-top: 1px solid var(--color-border); overflow: hidden; white-space: nowrap;
    }
    .item { display: inline-flex; align-items: center; gap: 4px; }
    button.item { min-height: 0; padding: 0 4px; background: transparent; border: 0; font: inherit; color: inherit; }
    .spacer { flex: 1; }
    .dot { width: 0.5rem; height: 0.5rem; border-radius: 50%; background: var(--tone-ok); }
    .sync.browser { color: var(--color-ember); font-weight: 600; }
    .sync.browser .dot { background: var(--color-ember); }
    .sync.conflict { color: var(--color-danger); font-weight: 600; }
    .sync.conflict .dot { background: var(--color-danger); }
    .health.off .dot { background: transparent; border: 1px solid var(--color-text-muted); }
    .sync.unknown { color: var(--color-text-muted); }
    .sync.unknown .dot { background: transparent; border: 1px solid var(--color-text-muted); }
    .stopped { color: var(--color-danger); font-weight: 600; }
    .presets { display: inline-flex; border: 1px solid var(--color-border); border-radius: var(--radius-s); overflow: hidden; }
    .presets button { min-height: 0; padding: 0 6px; border: 0; border-radius: 0; background: transparent; font: inherit; color: var(--color-text-muted); }
    .presets button.on { background: var(--color-primary-subtle, var(--color-surface-hover)); color: var(--color-text); }
    kt-menu { font-size: inherit; }
  `,
})
export class StatusBar {
  protected readonly machine = inject(MachineSession);
  protected readonly ui = inject(WorkbenchUi);
  private readonly session = inject(Session);
  /** Katalog answers and this tab is signed in (a sign-out in the shell counts before the next probe notices it). */
  protected readonly katalogUp = computed(() => {
    const h = this.machine.health();
    return h.online && h.katalog === 'up' && this.session.me() !== null;
  });
  protected readonly katalogTitle = computed(() => {
    const h = this.machine.health();
    if (!h.online) return 'Katalog: offline';
    if (h.katalog === 'signed-out' || this.session.me() === null) return 'Katalog: signed out';
    return h.katalog === 'down' ? 'Katalog: not reachable' : 'Katalog: git, CLI, live events';
  });
  protected readonly place = computed(() => {
    const p = worstPlace(this.machine.repos());
    return p === 'katalog' && !this.katalogUp() ? 'unknown' : p;
  });
  protected readonly syncText = computed(() => {
    const bad = this.machine.repos().filter((r) => r.place !== 'katalog');
    if (!bad.length) {
      if (this.katalogUp()) return 'Everything on Katalog';
      return 'Nothing to push · Katalog not reachable';
    }
    const r = bad[0];
    if (r.place === 'conflict') return `${r.name}: conflict with Katalog`;
    const what = r.ahead ? `${r.ahead} commit${r.ahead === 1 ? '' : 's'}` : `${r.changed.length} change${r.changed.length === 1 ? '' : 's'}`;
    return `${r.name}: ${what} not on Katalog${bad.length > 1 ? ` (+${bad.length - 1})` : ''}`;
  });
  /** running, stopped (its program ended), not-signed-in, or starting. */
  protected readonly agentState = computed(() => {
    if (this.machine.agentExit()) return 'stopped';
    if (!this.machine.terminals().some((t) => t.kind === 'agent')) return 'starting';
    if (this.machine.agentSignIn().state === 'url' || this.machine.agentLoggedIn() === false) return 'not-signed-in';
    return 'running';
  });
  protected readonly agentLabel = computed(() => {
    const t = this.machine.agentTitle();
    switch (this.agentState()) {
      case 'stopped': return `${t}: stopped`;
      case 'starting': return `${t}: starting`;
      case 'not-signed-in': return `${t}: not signed in`;
      default: return this.machine.agentLoggedIn() ? `${t}: signed in` : t;
    }
  });
  protected readonly mem = computed(() => {
    const m = this.machine.memory();
    return `${(m.usedMiB / 1024).toFixed(1)} / ${(m.totalMiB / 1024).toFixed(0)} GB`;
  });
  protected readonly cpuTitle = computed(() =>
    globalThis.crossOriginIsolated ? 'CPUs of the machine' : 'This page is not cross-origin isolated, so the machine runs on 1 CPU',
  );
  protected readonly agentMenu = computed<MenuItem[]>(() => {
    const t = this.machine.agentTitle();
    const items: MenuItem[] = [{ label: `Restart ${t}`, icon: 'refresh', run: () => void this.machine.restartAgent() }];
    if (this.agentState() !== 'stopped') items.push({ label: `New ${t} terminal`, icon: 'add', run: () => void this.machine.terminal('agent') });
    if (this.machine.agentLoggedIn() || this.machine.agentSignIn().state === 'connected') {
      items.push({ label: `Sign out of ${t} in this browser`, icon: 'lock', run: () => void this.machine.signOutAgent() });
    }
    return items;
  });
}
