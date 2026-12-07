import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Icon, Menu, type MenuItem } from '@katalog/shared';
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
  template: `
    <button type="button" class="item sync" [class]="place()" data-testid="sync-status" (click)="ui.view.set('sync')">
      <span class="dot"></span>{{ syncText() }}
    </button>
    @if (ui.activeTab(); as t) {
      <span class="item muted">{{ t.title }}: {{ t.dirty ? 'unsaved (this tab)' : 'saved to machine' }}</span>
    }
    <span class="spacer"></span>
    <kt-menu [items]="agentMenu()" label="Agent">
      <span class="item"><kt-icon name="agent" />Agent: {{ machine.agentTitle() }}{{ signInText() }}</span>
    </kt-menu>
    <span class="presets" role="group" aria-label="Layout">
      <button type="button" [class.on]="ui.preset() === 'agent'" [attr.aria-pressed]="ui.preset() === 'agent'" (click)="ui.setPreset('agent')">Agent</button>
      <button type="button" [class.on]="ui.preset() === 'code'" [attr.aria-pressed]="ui.preset() === 'code'" (click)="ui.setPreset('code')">Code</button>
    </span>
    <span class="item muted" [title]="cpuTitle()"><kt-icon name="cpu" />{{ machine.cpus() }} CPU{{ machine.cpus() === 1 ? '' : 's' }} · {{ mem() }}</span>
    <span class="item health" [class.off]="machine.health().relay === 'down' || !machine.health().online" data-testid="relay-dot"
          title="Relay: the machine's network (agent, downloads)">Relay <span class="dot"></span></span>
    <span class="item health" [class.off]="machine.health().katalog !== 'up' || !machine.health().online" data-testid="katalog-dot"
          title="Katalog: git, CLI, live events">Katalog <span class="dot"></span></span>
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
    .presets { display: inline-flex; border: 1px solid var(--color-border); border-radius: var(--radius-s); overflow: hidden; }
    .presets button { min-height: 0; padding: 0 6px; border: 0; border-radius: 0; background: transparent; font: inherit; color: var(--color-text-muted); }
    .presets button.on { background: var(--color-primary-subtle, var(--color-surface-hover)); color: var(--color-text); }
    kt-menu { font-size: inherit; }
  `,
})
export class StatusBar {
  protected readonly machine = inject(MachineSession);
  protected readonly ui = inject(WorkbenchUi);
  protected readonly place = computed(() => worstPlace(this.machine.repos()));
  protected readonly syncText = computed(() => {
    const bad = this.machine.repos().filter((r) => r.place !== 'katalog');
    if (!bad.length) return 'Everything on Katalog';
    const r = bad[0];
    if (r.place === 'conflict') return `${r.name}: conflict with Katalog`;
    const what = r.ahead ? `${r.ahead} commit${r.ahead === 1 ? '' : 's'}` : `${r.changed.length} change${r.changed.length === 1 ? '' : 's'}`;
    return `${r.name}: ${what} not on Katalog${bad.length > 1 ? ` (+${bad.length - 1})` : ''}`;
  });
  protected readonly mem = computed(() => {
    const m = this.machine.memory();
    return `${(m.usedMiB / 1024).toFixed(1)} / ${(m.totalMiB / 1024).toFixed(0)} GB`;
  });
  protected readonly cpuTitle = computed(() =>
    globalThis.crossOriginIsolated ? 'CPUs of the machine' : 'This page is not cross-origin isolated, so the machine runs on 1 CPU',
  );
  protected readonly signInText = computed(() => {
    const s = this.machine.agentSignIn().state;
    return s === 'url' ? ' · not signed in' : '';
  });
  protected readonly agentMenu = computed<MenuItem[]>(() => [
    { label: `Restart ${this.machine.agentTitle()}`, icon: 'refresh', run: () => void this.restartAgent() },
    { label: `New ${this.machine.agentTitle()} terminal`, icon: 'add', run: () => void this.machine.terminal('agent') },
  ]);

  private async restartAgent(): Promise<void> {
    const t = this.machine.terminals().find((x) => x.kind === 'agent' && !x.ended);
    if (t) await this.machine.closeTerminal(t);
    await this.machine.terminal('agent');
  }
}
