import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Action, Dialog, Menu, Session, Toasts, type MenuItem } from '@katalog/shared';
import { MachineSession } from '../workbench/machine/machine-session';
import { describeUnpushed, suggestMessage } from '../workbench/machine/sync';

/**
 * The session pill (ux.html § 6, spec "Machine in the app shell"): in the top bar on every page while this tab runs a
 * machine, with Back to workbench and Stop machine. Stopping, and signing out, with work not on Katalog ask first
 * (ux.html § 8 "Leaving with work not on Katalog").
 */
@Component({
  selector: 'kt-session-pill',
  imports: [Action, Dialog, Menu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-menu [items]="items()" [label]="label()">
      <span class="pill" [class]="tone()" data-testid="session-pill"><span class="dot" aria-hidden="true"></span><span class="text">{{ label() }}</span></span>
    </kt-menu>
    <kt-dialog [(open)]="asking" [heading]="question()">
      <p>They stay in this browser and come back next time you launch here. Other devices won't see them until you push.</p>
      @if (error(); as e) { <p class="error">{{ e }}</p> }
      <div actions>
        <button ktAction kind="text" (click)="answer('stay')">Stay</button>
        <button ktAction (click)="answer('leave')">Leave</button>
        <button ktAction tone="primary" icon="upload" [busy]="pushing()" (click)="answer('push')">Push and leave</button>
      </div>
    </kt-dialog>
  `,
  styles: `
    :host { display: inline-flex; min-width: 0; }
    .pill { display: inline-flex; align-items: center; gap: var(--space-2); padding: 0 var(--space-1); font-size: var(--font-size-s); font-weight: 600; white-space: nowrap; color: var(--tone-ok); }
    .pill.starting { color: var(--color-text-muted); }
    .pill.bad { color: var(--tone-warn); }
    .dot { width: 0.5rem; height: 0.5rem; border-radius: 50%; background: currentColor; }
    .error { color: var(--color-danger); }
    .pill { max-width: 100%; min-width: 0; }
    .text { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
    /* Up to tablets the top bar has no room for the words next to the inbox (UAT finding 11): the dot, the menu's label says it. */
    @media (max-width: 52rem) { .text { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); } }
  `,
})
export class SessionPill {
  private readonly machine = inject(MachineSession);
  private readonly router = inject(Router);
  private readonly session = inject(Session);
  private readonly toasts = inject(Toasts);
  protected readonly asking = signal(false);
  protected readonly pushing = signal(false);
  protected readonly error = signal<string | null>(null);
  private resolve: ((go: boolean) => void) | null = null;

  protected readonly tone = computed(() => {
    const s = this.machine.state();
    const h = this.machine.health();
    if (s === 'crashed' || !h.online || h.relay === 'down' || h.katalog !== 'up') return 'bad';
    return s === 'running' ? 'ok' : 'starting';
  });
  protected readonly label = computed(() => {
    const s = this.machine.state();
    const h = this.machine.health();
    const name = this.machine.workspace()?.name ?? '';
    if (s === 'crashed') return `${name}: machine stopped`;
    if (s === 'starting') return `Starting ${name}`;
    if (s === 'stopping') return `Stopping ${name}`;
    if (!h.online) return `${name}: offline`;
    return `${name}: machine running`;
  });
  protected readonly question = computed(() => {
    const d = describeUnpushed(this.machine.unpushed());
    // "1 changed file is", "2 commits and 1 changed file are" (UAT finding 11).
    return `${d} ${/^1 (commit|changed file)$/.test(d) || d === 'nothing' ? 'is' : 'are'} not on Katalog`;
  });
  protected readonly items = computed<MenuItem[]>(() => {
    const name = this.machine.workspace()?.name;
    return [
      { label: 'Back to workbench', icon: 'terminal', run: () => void this.router.navigate(['/workbench', name]) },
      { label: 'Stop machine', icon: 'stop', tone: 'danger', run: () => void this.stop() },
    ];
  });

  constructor() {
    this.session.beforeSignOut = () => this.leaveCheck();
    // Escape or the backdrop closed the dialog: that is Stay.
    effect(() => {
      if (!this.asking() && this.resolve) {
        this.resolve(false);
        this.resolve = null;
      }
    });
    inject(DestroyRef).onDestroy(() => {
      if (this.session.beforeSignOut) this.session.beforeSignOut = null;
    });
  }

  private async stop(): Promise<void> {
    if (await this.leaveCheck()) await this.machine.stop();
  }

  /** Resolves true when leaving is fine: nothing unpushed, or the learner chose Leave or Push and leave. */
  private leaveCheck(): Promise<boolean> {
    if (!this.machine.running() || !this.machine.unpushed().length) return Promise.resolve(true);
    this.error.set(null);
    this.asking.set(true);
    return new Promise((r) => (this.resolve = r));
  }

  protected async answer(a: 'stay' | 'leave' | 'push'): Promise<void> {
    if (a === 'push') {
      this.pushing.set(true);
      try {
        for (const r of this.machine.unpushed()) if (r.place === 'browser') await this.machine.commitAndPush(r.path, suggestMessage(r));
        this.toasts.success('Pushed to Katalog.');
      } catch (e) {
        this.error.set(e instanceof Error ? e.message : String(e));
        return;
      } finally {
        this.pushing.set(false);
      }
    }
    this.asking.set(false);
    this.resolve?.(a !== 'stay');
    this.resolve = null;
  }
}
