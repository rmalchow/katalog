import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';
import { Action, Icon, Menu, type MenuItem } from '@katalog/shared';
import { MachineSession, isLocalCallbackSignIn } from '../machine/machine-session';
import type { MachineTerminal } from '../machine/types';
import { NEW_TERMINAL_KEYS, WorkbenchUi } from '../workbench-ui';
import { PromptStrip } from '../kata/prompt-strip';
import { TerminalView } from './terminal-view';

/**
 * The bottom panel (ux.html § 4, § 6): the agent terminal ("Claude Code") first, then shell terminals ("Terminal",
 * one from the boot on, UAT round 3), "+ New terminal" (also Ctrl+Shift+` and the panel's menu) for another. Above
 * the agent terminal, while the agent is not signed in on this browser, the connect strip guides its sign-in.
 */
@Component({
  selector: 'kt-terminal-panel',
  imports: [Action, Icon, Menu, TerminalView, PromptStrip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="tabs" role="tablist" aria-label="Terminals">
      @for (t of machine.terminals(); track t.id) {
        <button type="button" role="tab" class="tab" [class.active]="t.id === activeId()" [attr.aria-selected]="t.id === activeId()"
                [attr.data-terminal]="t.kind" (click)="activeId.set(t.id)">
          <kt-icon [name]="t.kind === 'agent' ? 'agent' : 'terminal'" />{{ t.title }}
          @if (t.kind === 'shell') {
            <span class="x" role="button" tabindex="-1" [attr.aria-label]="'Close ' + t.title" (click)="close(t, $event)"><kt-icon name="close" /></span>
          }
        </button>
      }
      <button type="button" class="tab add" data-testid="new-terminal" [title]="'New terminal (' + keys + ')'" (click)="ui.newShell()"><kt-icon name="add" />New terminal</button>
      <kt-menu class="more" [items]="menu()" label="Terminal actions" data-testid="terminal-menu" />
      <span class="keys" data-testid="terminal-keys" [class.on]="ui.terminalTabFocus()">
        {{ ui.terminalTabFocus() ? 'Tab moves focus · Ctrl+M: Tab to the terminal' : 'Ctrl+M: Tab moves focus' }}
      </span>
    </div>
    @if (active()?.kind === 'agent' && strip(); as s) {
      <div class="strip" role="status" data-testid="agent-connect">
        @if (s === 'connected') {
          <kt-icon name="ok" />
          <span><strong>{{ machine.agentTitle() }} is connected.</strong> Its login is stored in this browser only.</span>
          <button ktAction kind="text" (click)="dismissed.set(true)">Got it</button>
        } @else {
          <strong>Connect {{ machine.agentTitle() }}</strong>
          <ol class="steps">
            <li class="done">Started</li>
            <li [class.current]="!opened()" [class.done]="opened()">Sign in on claude.ai</li>
            <li [class.current]="opened()">Paste the code below</li>
          </ol>
          @if (machine.agentSignIn().url; as url) {
            <a ktAction [tone]="opened() ? 'neutral' : 'primary'" icon="external" [href]="url" target="_blank" rel="noopener" data-testid="open-sign-in"
               (click)="openedUrl.set(url)">{{ opened() ? 'Open sign-in page again' : 'Open sign-in page' }}</a>
          }
          <span class="muted">Your agent's login is stored in this browser only. Katalog's servers never receive it.</span>
        }
      </div>
    }
    @if (active()?.kind === 'agent') { <kt-prompt-strip /> }
    <div class="views">
      @for (t of machine.terminals(); track t.id) {
        <kt-terminal-view [terminal]="t" [active]="t.id === activeId()" [class.shown]="t.id === activeId()" (link)="openLink($event)" />
      }
      @if (!machine.terminals().length) { <p class="muted none">No terminal is running.</p> }
    </div>
  `,
  styles: `
    :host { display: flex; flex-direction: column; height: 100%; min-height: 0; background: var(--color-surface-sunken); }
    .tabs { display: flex; align-items: stretch; flex: none; border-bottom: 1px solid var(--color-border); background: var(--color-surface); overflow-x: auto; }
    .tab {
      display: inline-flex; align-items: center; gap: var(--space-1); min-height: 2rem; padding: 0 var(--space-3);
      font-size: var(--font-size-s); color: var(--color-text-muted); background: transparent; border: 0; border-radius: 0; white-space: nowrap;
    }
    .tab.active { color: var(--color-text); box-shadow: inset 0 -2px 0 var(--color-primary); }
    .tab:hover { background: var(--color-surface-hover); }
    .keys { margin-left: auto; align-self: center; padding: 0 var(--space-3); font-size: var(--font-size-xs); color: var(--color-text-muted); white-space: nowrap; }
    .keys.on { color: var(--color-text); font-weight: 600; }
    @media (max-width: 64rem) { .keys:not(.on) { display: none; } }
    .add { color: var(--color-text); }
    .more { align-self: center; }
    .x { display: inline-flex; margin-left: 2px; border-radius: var(--radius-s); }
    .x:hover { background: var(--color-surface-hover); }
    .strip {
      display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-4); flex: none;
      padding: var(--space-2) var(--space-3); font-size: var(--font-size-s);
      background: var(--color-primary-subtle, var(--color-surface)); border-bottom: 1px solid var(--color-border);
    }
    .steps { display: flex; gap: var(--space-3); margin: 0; padding: 0; list-style: none; counter-reset: s; }
    .steps li { counter-increment: s; color: var(--color-text-muted); }
    .steps li::before { content: counter(s) ' '; font-weight: 600; }
    .steps li.done { color: var(--tone-ok); }
    .steps li.done::before { content: '✓ '; }
    .steps li.current { color: var(--color-text); font-weight: 600; }
    .views { position: relative; flex: 1; min-height: 0; }
    kt-terminal-view { position: absolute; inset: 0; visibility: hidden; }
    kt-terminal-view.shown { visibility: visible; }
    .none { padding: var(--space-3); }
  `,
})
export class TerminalPanel {
  protected readonly machine = inject(MachineSession);
  protected readonly ui = inject(WorkbenchUi);
  /** The terminal shown: WorkbenchUi's, so that a typed prompt can show and focus the agent terminal. */
  protected readonly activeId = this.ui.terminalId;
  protected readonly active = computed(() => this.machine.terminals().find((t) => t.id === this.activeId()) ?? null);
  protected readonly dismissed = signal(false);
  /** The sign-in URL the learner opened from the strip: only then is "Sign in on claude.ai" ticked (UAT finding 4). */
  protected readonly openedUrl = signal<string | null>(null);
  protected readonly opened = computed(() => !!this.openedUrl() && this.openedUrl() === this.machine.agentSignIn().url);
  /** The connect strip: waiting for the URL, URL detected, connected (until Got it), or hidden. */
  protected readonly strip = computed<'waiting' | 'url' | 'connected' | null>(() => {
    const s = this.machine.agentSignIn();
    if (s.state === 'connected') return this.dismissed() ? null : 'connected';
    if (s.state === 'url') return 'url';
    return null;
  });

  constructor() {
    // The agent terminal comes first and is selected while nothing else is.
    effect(() => {
      const ts = this.machine.terminals();
      if (!ts.some((t) => t.id === this.activeId())) this.activeId.set(ts[0]?.id ?? null);
    });
  }

  protected readonly keys = NEW_TERMINAL_KEYS;
  protected readonly menu = computed<MenuItem[]>(() => {
    const items: MenuItem[] = [{ label: `New terminal (${this.keys})`, icon: 'terminal', run: () => void this.ui.newShell() }];
    const agent = this.machine.terminals().find((t) => t.kind === 'agent' && !t.ended);
    if (agent) items.push({ label: `Show ${this.machine.agentTitle()}`, icon: 'agent', run: () => this.ui.showTerminal(agent.id) });
    else items.push({ label: `Start ${this.machine.agentTitle()}`, icon: 'agent', run: () => void this.machine.terminal('agent').then((t) => this.ui.showTerminal(t.id)) });
    return items;
  });

  protected close(t: MachineTerminal, e: Event): void {
    e.stopPropagation();
    void this.machine.closeTerminal(t);
  }

  /** A link in a terminal: a new browser tab, so the machine keeps running. */
  protected openLink(url: string): void {
    if (!/^https?:\/\//i.test(url)) return;
    // Claude Code's local-callback sign-in can't work from this browser: the code-flow URL instead (UAT finding 4).
    if (isLocalCallbackSignIn(url)) {
      const code = this.machine.agentSignIn().url;
      if (!code) return;
      url = code;
      this.openedUrl.set(code);
    } else if (url === this.machine.agentSignIn().url) this.openedUrl.set(url);
    window.open(url, '_blank', 'noopener');
  }
}
