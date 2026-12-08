import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, effect, inject, input, output, viewChild } from '@angular/core';
import { Theme } from '@katalog/shared';
import { ClipboardAddon } from '@xterm/addon-clipboard';
import { FitAddon } from '@xterm/addon-fit';
import { Terminal } from '@xterm/xterm';
import type { MachineTerminal } from '../machine/types';
import { WorkbenchUi } from '../workbench-ui';

const LIGHT = { background: '#fbfcfd', foreground: '#1b2130', cursor: '#2557d6', selectionBackground: '#cfdcff' };
const DARK = { background: '#0b0e12', foreground: '#d7dce4', cursor: '#7ea2ff', selectionBackground: '#2a3a66' };

/**
 * One machine terminal in xterm.js. The terminal itself lives in MachineSession; this view replays its history into a
 * fresh xterm.js and follows its output, so leaving the workbench and coming back shows the same session. Links:
 * OSC 8 hyperlinks (Claude Code's sign-in URL, which wraps below 80 columns) and plain URLs go to `link`, never
 * opened by the terminal itself; OSC 52 ("c to copy") reaches the clipboard through the clipboard add-on.
 */
/**
 * What xterm answers by itself (cursor position and device reports, focus in/out, OSC and DCS replies): not the
 * learner typing.
 */
export function isTerminalReply(d: string): boolean {
  return /^(?:\x1b\[[0-9;?>]*[RcnIOt]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1bP[^\x1b]*\x1b\\)+$/.test(d);
}

@Component({
  selector: 'kt-terminal-view',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<div class="host" #host></div>`,
  styles: `
    :host { display: block; height: 100%; min-height: 0; padding: 4px 0 0 8px; background: var(--color-surface-sunken); }
    .host { height: 100%; }
  `,
})
export class TerminalView {
  readonly terminal = input.required<MachineTerminal>();
  readonly active = input(true);
  /** A link was activated in the terminal. */
  readonly link = output<string>();

  private readonly host = viewChild.required<ElementRef<HTMLElement>>('host');
  private readonly theme = inject(Theme);
  private readonly ui = inject(WorkbenchUi);
  private xterm: Terminal | null = null;
  private fit: FitAddon | null = null;

  constructor() {
    const destroy = inject(DestroyRef);
    let unsubscribe: (() => void) | null = null;
    let observer: ResizeObserver | null = null;
    afterNextRender(() => {
      const t = this.terminal();
      const xterm = new Terminal({
        fontFamily: 'JetBrains Mono Variable, JetBrains Mono, ui-monospace, monospace',
        fontSize: 13,
        cursorBlink: true,
        allowProposedApi: true,
        scrollback: 5000,
        theme: this.theme.mode() === 'dark' ? DARK : LIGHT,
        linkHandler: { activate: (_e, uri) => this.link.emit(uri), allowNonHttpProtocols: false },
      });
      const fit = new FitAddon();
      xterm.loadAddon(fit);
      xterm.loadAddon(new ClipboardAddon());
      xterm.open(this.host().nativeElement);
      this.xterm = xterm;
      this.fit = fit;
      // Replay what the terminal printed so far. While replaying, xterm.js answers old terminal queries
      // (device attributes, cursor position): those answers must not reach the program again.
      let replaying = true;
      for (const chunk of t.history()) xterm.write(chunk);
      xterm.write('', () => {
        replaying = false;
        this.refit();
      });
      unsubscribe = t.subscribe((b) => xterm.write(b));
      xterm.onData((d) => {
        if (replaying) return;
        t.write(d);
        if (!isTerminalReply(d)) this.ui.typed(t.id, d);
      });
      xterm.onBinary((d) => !replaying && t.write(Uint8Array.from(d, (c) => c.charCodeAt(0))));
      xterm.onResize(({ cols, rows }) => t.resize(cols, rows));
      // Ctrl+M toggles the terminals' tab-focus mode (as in the editor); in it Tab and Shift+Tab go to the page, so
      // keyboard users can leave the terminal. Ctrl+M is Enter to a terminal program, so nothing is lost.
      xterm.attachCustomKeyEventHandler((e) => {
        if (e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey && e.code === 'KeyM') {
          if (e.type === 'keydown') {
            e.preventDefault();
            this.ui.terminalTabFocus.update((on) => !on);
          }
          return false;
        }
        return !(e.key === 'Tab' && !e.ctrlKey && !e.altKey && !e.metaKey && this.ui.terminalTabFocus());
      });
      observer = new ResizeObserver(() => this.refit());
      observer.observe(this.host().nativeElement);
      // Not focused on load (UAT round 2, finding 2): only a terminal asked for (a new shell, a typed prompt).
      if (this.active() && this.ui.pendingTerminalFocus === t.id) {
        this.ui.pendingTerminalFocus = null;
        xterm.focus();
      }
    });
    effect(() => {
      const dark = this.theme.mode() === 'dark';
      if (this.xterm) this.xterm.options.theme = dark ? DARK : LIGHT;
    });
    // Focus follows a tab switch or a request (terminalFocus), never the first render.
    let first = true;
    effect(() => {
      this.ui.terminalFocus();
      const active = this.active();
      if (first) {
        first = false;
        return;
      }
      if (active) queueMicrotask(() => {
        this.refit();
        if (!this.xterm) return;
        if (this.ui.pendingTerminalFocus === this.terminal().id) this.ui.pendingTerminalFocus = null;
        this.xterm.focus();
      });
    });
    destroy.onDestroy(() => {
      unsubscribe?.();
      observer?.disconnect();
      this.xterm?.dispose();
      this.xterm = null;
    });
  }

  private refit(): void {
    const el = this.host().nativeElement;
    if (!this.fit || !this.xterm || el.clientWidth === 0 || el.clientHeight === 0) return;
    try {
      this.fit.fit();
      this.terminal().resize(this.xterm.cols, this.xterm.rows);
    } catch {
      // not laid out yet
    }
  }
}
