import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Action, Confirm, Dialog, Icon, Notice, Session, Toasts, type Workspace } from '@katalog/shared';
import { DeviceStore, type Leftover, type StorageState } from '../../../workbench/machine/device-store';
import { pingRelay } from '../../../workbench/machine/health';
import { BROWSER_AGENTS, MachineSession, fetchVmIndex, type VmIndex } from '../../../workbench/machine/machine-session';
import { hasJspi, isMobileDevice, unsupportedReason } from '../../../workbench/machine/unkernel';
import { chooseLayers, needsOf } from '../../../workbench/machine/layers';

const MB = 1024 * 1024;
const mb = (bytes: number) => `${Math.round(bytes / MB)} MB`;

/**
 * What a first launch of the workspace downloads at most: the base, and the layers its attempts' languages need. The
 * setup dialog and the panel both say this one number (UAT round 2: "up to 240 MB" in one, "up to 601 MB" in the other).
 */
function firstImages(index: VmIndex, needs: string[]): VmIndex['images'] {
  return [...index.images.filter((x) => x.role === 'distro'), ...(needs.length ? chooseLayers(index, needs).layers : [])];
}

/** The languages and tools of the workspace's attempts (empty before the first one, or when they can't be read). */
async function workspaceNeeds(workspaceId: string): Promise<string[]> {
  try {
    const r = await fetch('/api/v1/attempts?limit=100', { credentials: 'same-origin' });
    if (!r.ok) return [];
    const { attempts } = (await r.json()) as { attempts: { workspaceId?: string; kata: { languages?: string[]; tools?: string[] } }[] };
    return attempts.filter((a) => a.workspaceId === workspaceId).flatMap((a) => needsOf(a.kata));
  } catch {
    return [];
  }
}

interface Check {
  label: string;
  state: 'ok' | 'warn' | 'bad' | 'running';
  detail: string;
}

/**
 * The first-time dialog of ux.html § 2: Check this browser, consent to storing data (sizes from /vm/index.json,
 * persistent storage requested), Ready.
 */
@Component({
  selector: 'kt-browser-setup-dialog',
  imports: [Action, Dialog, Icon, Notice],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-dialog [(open)]="open" [heading]="heading()">
      <ol class="stepper" aria-label="Steps">
        @for (s of ['Check', 'Storage', 'Ready']; track s) {
          <li [class.current]="$index === step()" [class.done]="$index < step()" [attr.aria-current]="$index === step() ? 'step' : null">{{ $index + 1 }} {{ s }}</li>
        }
      </ol>
      @switch (step()) {
        @case (0) {
          <ul class="checks" data-testid="setup-checks">
            @for (c of checks(); track c.label) {
              <li [class]="c.state">
                <kt-icon [name]="c.state === 'ok' ? 'ok' : c.state === 'running' ? 'loader' : c.state === 'warn' ? 'warn' : 'alert'" />
                <span class="label">{{ c.label }}</span><span class="detail">{{ c.detail }}</span>
              </li>
            }
          </ul>
          @if (blocked()) { <kt-notice tone="bad" icon="alert">This browser can't run the machine. Set the workspace up on your computer instead.</kt-notice> }
          @else if (lowSpace()) { <p class="muted">Enough to start. A kata that needs more tools may need more space later.</p> }
        }
        @case (1) {
          <table class="sizes">
            @for (i of images(); track i.name) {
              <tr><td>{{ imageLabel(i.name) }}</td><td class="num">up to {{ mb(i.size) }}</td></tr>
            }
            <tr><td>Your workspace and attempts</td><td class="num">a few MB, from Katalog</td></tr>
            <tr class="total"><td>Downloads, as used</td><td class="num">up to {{ mb(total()) }}</td></tr>
            @if (onDemand().length) {
              <tr class="more"><td colspan="2">More on demand, when a kata needs it: {{ onDemand() }}</td></tr>
            }
          </table>
          <p class="muted">Only what the machine reads is downloaded: a Go kata with {{ agentTitle() }} reads about 150 MB the first time,
            and the agent is read in full once so it keeps working offline.</p>
          <p>Your agent's login will be stored <strong>in this browser only</strong>. Katalog's servers never receive it.
            Don't set this up on a computer you share.</p>
          <label class="persist"><input type="checkbox" [checked]="persist()" (change)="persist.set($any($event.target).checked)" />
            Keep it when the browser runs low on space (asks your browser for persistent storage)</label>
        }
        @case (2) {
          <p><kt-icon name="ok" /> {{ workspace().name }} is ready to launch in this browser.</p>
          @if (persisted() === false) {
            <kt-notice tone="warn" icon="storage">Your browser may delete these files when space is low. Pushed work is always safe on Katalog; you may need to sign in to {{ agentTitle() }} again.</kt-notice>
          }
        }
      }
      <div actions>
        @switch (step()) {
          @case (0) {
            <button ktAction kind="text" (click)="open.set(false)">Cancel</button>
            <button ktAction tone="primary" [disabled]="blocked() || running()" (click)="step.set(1)">Continue</button>
          }
          @case (1) {
            <button ktAction kind="text" (click)="step.set(0)">Back</button>
            <button ktAction tone="primary" [busy]="storing()" (click)="store()" data-testid="store-and-download">Store and download</button>
          }
          @case (2) {
            <button ktAction tone="primary" icon="play" (click)="launch()" data-testid="launch-after-setup">Launch</button>
          }
        }
      </div>
    </kt-dialog>
  `,
  styles: `
    .stepper { display: flex; gap: var(--space-4); margin: 0 0 var(--space-3); padding: 0; list-style: none; font-size: var(--font-size-s); color: var(--color-text-muted); }
    .stepper .current { color: var(--color-primary); font-weight: 600; }
    .stepper .done { color: var(--color-text); }
    .checks { display: flex; flex-direction: column; gap: var(--space-2); margin: 0; padding: 0; list-style: none; }
    .checks li { display: flex; align-items: center; gap: var(--space-2); }
    .checks .label { flex: 1; }
    .checks .detail { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .ok kt-icon { color: var(--tone-ok); }
    .warn kt-icon { color: var(--tone-warn); }
    .bad kt-icon { color: var(--color-danger); }
    .sizes { width: 100%; border-collapse: collapse; margin-bottom: var(--space-3); }
    .sizes td { padding: 4px 0; border-bottom: 1px solid var(--color-border); }
    .sizes .num { text-align: right; color: var(--color-text-muted); }
    .sizes .total td { font-weight: 600; color: var(--color-text); }
    .sizes .more td { border-bottom: 0; font-size: var(--font-size-s); color: var(--color-text-muted); }
    .persist { display: flex; gap: var(--space-2); align-items: flex-start; }
    p { margin: 0 0 var(--space-3); }
  `,
})
export class BrowserSetupDialog {
  private readonly device = inject(DeviceStore);
  private readonly session = inject(Session);
  private readonly router = inject(Router);
  readonly workspace = input.required<Workspace>();
  /** Where the workbench goes after Launch: `start` or `attempt` (workbench-katas-and-questions Decision 2). */
  readonly then = input<Record<string, string>>({});
  /** Consent was given and stored. */
  readonly stored = output<void>();
  readonly open = signal(false);
  protected readonly step = signal(0);
  protected readonly checks = signal<Check[]>([]);
  protected readonly index = signal<VmIndex | null>(null);
  protected readonly persist = signal(true);
  protected readonly storing = signal(false);
  protected readonly persisted = signal<boolean | null>(null);
  protected readonly mb = mb;
  protected readonly heading = computed(() => `Set up ${this.workspace().name} in this browser`);
  protected readonly running = computed(() => this.checks().some((c) => c.state === 'running'));
  protected readonly blocked = computed(() => this.checks().some((c) => c.state === 'bad'));
  protected readonly lowSpace = computed(() => this.checks().some((c) => c.state === 'warn'));
  /** The languages and tools of this workspace's attempts (empty before the first one). */
  private readonly needs = signal<string[]>([]);
  /** What this workspace needs: the base, and the layers its attempts' languages need (none before the first). */
  protected readonly images = computed(() => {
    const i = this.index();
    if (!i) return [];
    return firstImages(i, this.needs());
  });
  protected readonly onDemand = computed(() => {
    const shown = new Set(this.images().map((x) => x.name));
    return (this.index()?.images ?? []).filter((x) => x.role === 'layer' && !shown.has(x.name)).map((x) => this.imageLabel(x.name)).join(', ');
  });
  protected readonly total = computed(() => this.images().reduce((n, i) => n + i.size, 0));
  protected readonly agentTitle = computed(() => BROWSER_AGENTS[`${this.workspace().agent.owner}/${this.workspace().agent.name}`]?.title ?? this.workspace().agent.title);

  start(): void {
    this.step.set(0);
    this.open.set(true);
    void this.runChecks();
  }

  protected imageLabel(name: string): string {
    const labels: Record<string, string> = {
      base: `Linux (Alpine), git, ${this.agentTitle()}`, go: 'Go toolchain', node: 'Node.js', python: 'Python', java: 'Java (JDK, Maven)', rust: 'Rust',
    };
    return labels[name] ?? name.charAt(0).toUpperCase() + name.slice(1);
  }

  private async runChecks(): Promise<void> {
    const cores = navigator.hardwareConcurrency || 0;
    const memGb = (navigator as { deviceMemory?: number }).deviceMemory;
    const ua = navigator.userAgent.match(/(Chrome|Edg|Firefox|Version)\/(\d+)/);
    const checks: Check[] = [
      {
        label: 'Browser can run Linux (WebAssembly JSPI)',
        state: hasJspi() && !isMobileDevice() ? 'ok' : 'bad',
        detail: hasJspi() ? (ua ? `${ua[1] === 'Edg' ? 'Edge' : ua[1]} ${ua[2]}` : 'supported') : (unsupportedReason() ?? 'not available'),
      },
      {
        label: 'Cores and memory',
        state: cores >= 2 && (memGb === undefined || memGb >= 4) ? 'ok' : 'warn',
        detail: `${cores || '?'} cores${memGb ? ` · ${memGb} GB` : ''}${globalThis.crossOriginIsolated ? '' : ' · 1 CPU (page not isolated)'}`,
      },
      { label: 'Network relay reachable', state: 'running', detail: '…' },
      { label: 'Space available to this site', state: 'running', detail: '…' },
    ];
    this.checks.set(checks);
    const patch = (i: number, c: Partial<Check>) => this.checks.update((cs) => cs.map((x, j) => (j === i ? { ...x, ...c } : x)));
    const [ms, storage, index, needs] = await Promise.all([pingRelay(), this.device.storage(), fetchVmIndex().catch(() => null), workspaceNeeds(this.workspace().id)]);
    patch(2, ms === null ? { state: 'bad', detail: 'not reachable' } : { state: 'ok', detail: `${ms} ms` });
    this.needs.set(needs);
    this.index.set(index);
    const need = index ? this.total() : 500 * MB;
    const free = storage.free;
    patch(3, free === null ? { state: 'ok', detail: 'unknown' } : { state: free < need ? 'bad' : free < 4 * need ? 'warn' : 'ok', detail: `${(free / 1024 ** 3).toFixed(1)} GB` });
    if (!index) patch(2, { state: 'bad', detail: 'machine images not available' });
  }

  protected async store(): Promise<void> {
    const me = this.session.me();
    if (!me) return;
    this.storing.set(true);
    try {
      const persisted = this.persist() ? await this.device.persist() : false;
      this.persisted.set(persisted);
      this.device.setConsent(me.id, { at: new Date().toISOString(), persisted });
      this.stored.emit();
      this.step.set(2);
    } finally {
      this.storing.set(false);
    }
  }

  protected launch(): void {
    this.open.set(false);
    void this.router.navigate(['/workbench', this.workspace().name], { queryParams: this.then() });
  }
}

/**
 * "This browser" (ux.html § 1): what this browser keeps for the signed-in user (agent login, the local copy of this
 * workspace, downloads, storage), each with a control to forget it; and leftover storage of earlier experiments.
 */
@Component({
  selector: 'kt-browser-storage-card',
  imports: [Confirm],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="card" aria-labelledby="this-browser" data-testid="this-browser">
      <h3 id="this-browser">This browser</h3>
      <dl>
        <div class="row">
          <dt>{{ agentTitle() }} login</dt>
          <dd data-testid="agent-login">{{ loginText() }}</dd>
          <!-- Offered only for a login there is or may be (UAT round 2, finding 7: offered when not signed in). -->
          @if (disk()?.exists && loginText() !== 'not signed in') {
            <kt-confirm kind="text" [label]="'Forget ' + agentTitle() + ' login'" [confirmLabel]="'Forget ' + agentTitle() + ' login now'"
                        [busy]="busy() === 'login'" (confirmed)="forgetLogin()" />
          }
        </div>
        <div class="row">
          <dt>Local copy of {{ workspace().name }}</dt>
          <dd>
            @if (copy()?.exists) {
              {{ mb(copy()!.bytes) }}{{ copy()!.summary && copy()!.summary!.place !== 'katalog' ? ' · ' + copy()!.summary!.text + ' not on Katalog' : '' }}
            } @else { none }
          </dd>
          @if (copy()?.exists) {
            <kt-confirm kind="text" [label]="'Forget local copy of ' + workspace().name" [confirmLabel]="forgetCopyLabel()"
                        [busy]="busy() === 'copy'" (confirmed)="forgetCopy()" />
          }
        </div>
        <div class="row">
          <dt>Downloads (Linux, tools, {{ agentTitle() }})</dt>
          <dd>kept in the browser's cache; clear it in the browser's site settings</dd>
        </div>
        <div class="row">
          <dt>Storage</dt>
          <dd>{{ storage()?.persisted ? 'persistent' : 'may be cleared when space is low' }}{{ storage()?.free != null ? ' · ' + gb(storage()!.free!) + ' free' : '' }}</dd>
          <kt-confirm kind="text" label="Forget everything in this browser" confirmLabel="Forget everything now"
                      [busy]="busy() === 'all'" (confirmed)="forgetAll()" />
        </div>
        @if (leftovers().length) {
          <div class="row">
            <dt>Old data</dt>
            <dd>{{ leftovers().length }} disk{{ leftovers().length === 1 ? '' : 's' }} of an earlier version of the machine, not used by the workbench</dd>
            <kt-confirm kind="text" label="Delete old data" confirmLabel="Delete old data" (confirmed)="deleteLeftovers()" />
          </div>
        }
      </dl>
    </section>
  `,
  styles: `
    .card { padding: var(--space-3) var(--space-4); border: 1px solid var(--color-border); border-radius: var(--radius-m); background: var(--color-surface); }
    h3 { margin: 0 0 var(--space-2); font-size: var(--font-size-m); }
    dl { margin: 0; display: flex; flex-direction: column; gap: var(--space-2); }
    .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-3); font-size: var(--font-size-s); }
    dt { font-weight: 600; min-width: 12rem; }
    dd { flex: 1; margin: 0; color: var(--color-text-muted); }
  `,
})
export class BrowserStorageCard {
  private readonly device = inject(DeviceStore);
  private readonly session = inject(Session);
  private readonly machine = inject(MachineSession);
  private readonly toasts = inject(Toasts);
  readonly workspace = input.required<Workspace>();
  readonly agent = computed(() => `${this.workspace().agent.owner}/${this.workspace().agent.name}`);
  protected readonly agentTitle = computed(() => BROWSER_AGENTS[this.agent()]?.title ?? this.workspace().agent.title);
  protected readonly disk = signal<{ exists: boolean; bytes: number } | null>(null);
  /** The last login state a workbench saw in the agent's home (DeviceStore.agentLogin). */
  private readonly login = signal<boolean | null>(null);
  protected readonly busy = signal<'login' | 'copy' | 'all' | null>(null);
  /** Never "stored" from the disk's mere existence: the disk holds a login only once the agent signed in (UAT finding 7). */
  protected readonly loginText = computed(() => {
    const d = this.disk();
    if (!d) return '…';
    const ws = this.machine.workspace();
    const live = ws && this.machine.running() && `${ws.agent}` === this.agent() ? this.machine.agentLoggedIn() : null;
    const l = live ?? this.login();
    if (!d.exists || l === false) return 'not signed in';
    if (l === true) return 'signed in, stored in this browser only';
    return 'not known until the workbench starts';
  });
  protected readonly copy = signal<Awaited<ReturnType<DeviceStore['localCopy']>> | null>(null);
  protected readonly storage = signal<StorageState | null>(null);
  protected readonly leftovers = signal<Leftover[]>([]);
  protected readonly mb = mb;
  protected readonly forgetCopyLabel = computed(() => {
    const s = this.copy()?.summary;
    return s && s.place !== 'katalog' ? `${s.text} not on Katalog. Forget anyway` : `Forget local copy of ${this.workspace().name}`;
  });

  constructor() {
    effect(() => {
      this.workspace();
      untracked(() => void this.load());
    });
  }

  protected gb(bytes: number): string {
    return `${(bytes / 1024 ** 3).toFixed(1)} GB`;
  }

  private async load(): Promise<void> {
    const me = this.session.me();
    if (!me) return;
    const [disk, copy, storage, leftovers] = await Promise.all([
      this.device.dataDisk(me.id, this.agent()),
      this.device.localCopy(me.id, this.workspace().id),
      this.device.storage(),
      this.device.leftovers().catch(() => []),
    ]);
    this.disk.set(disk);
    this.login.set(disk.exists ? this.device.agentLogin(me.id, this.agent()) : null);
    this.copy.set(copy);
    this.storage.set(storage);
    this.leftovers.set(leftovers);
  }

  /** Stop this tab's machine when it uses what is about to be deleted. */
  private async stopIfUsing(agentOnly: boolean): Promise<void> {
    const ws = this.machine.workspace();
    if (!ws || !this.machine.running()) return;
    if (agentOnly ? ws.agent === this.agent() : ws.id === this.workspace().id) await this.machine.stop();
  }

  protected async forgetLogin(): Promise<void> {
    const me = this.session.me();
    if (!me) return;
    this.busy.set('login');
    try {
      await this.stopIfUsing(true);
      await this.device.resetDataDisk(me.id, this.agent());
      this.device.setAgentLogin(me.id, this.agent(), null);
      this.toasts.success(`${this.agentTitle()} login removed from this browser.`);
    } catch (e) {
      this.toasts.error(e instanceof Error && e.name === 'DiskInUseError' ? 'Another tab uses it: stop the machine there first.' : 'Could not remove the login.');
    } finally {
      this.busy.set(null);
    }
    await this.load();
  }

  protected async forgetCopy(): Promise<void> {
    const me = this.session.me();
    if (!me) return;
    this.busy.set('copy');
    try {
      await this.stopIfUsing(false);
      await this.device.deleteLocalCopy(me.id, this.workspace().id);
      this.toasts.success(`Local copy of ${this.workspace().name} removed from this browser.`);
    } finally {
      this.busy.set(null);
    }
    await this.load();
  }

  protected async forgetAll(): Promise<void> {
    const me = this.session.me();
    if (!me) return;
    this.busy.set('all');
    if (this.machine.running()) await this.machine.stop();
    await this.device.forgetEverything(me.id);
    this.toasts.success('Everything of yours in this browser was removed.');
    location.reload();
  }

  protected async deleteLeftovers(): Promise<void> {
    await this.device.deleteLeftovers(this.leftovers());
    this.toasts.success('Old data deleted.');
    await this.load();
  }
}

/**
 * The "In your browser" tab of the workspace page's set-up section (ux.html § 1, spec "Browser setup on the
 * workspace page").
 */
@Component({
  selector: 'kt-browser-setup-panel',
  imports: [Action, Icon, Notice, RouterLink, BrowserSetupDialog, BrowserStorageCard],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (agentMissing()) {
      <kt-notice tone="info" icon="info" data-testid="agent-no-browser">
        {{ workspace().agent.title }} cannot run in the browser yet. Choose Claude Code under Regenerate to use this workspace here, or set it up on your computer.
      </kt-notice>
    } @else if (unsupported(); as why) {
      <div class="unsupported" data-testid="browser-unsupported">
        <p><strong>This browser can't run the Linux machine.</strong> {{ why }} Phones and tablets are not supported.</p>
        <button ktAction tone="primary" icon="play" disabled>Launch in browser</button>
      </div>
    } @else {
      <p>A Linux machine runs in this tab with your workspace, its tools and {{ agentTitle() }}. Nothing to install.</p>
      <div class="launch">
        @if (consented()) {
          @if (runningHere()) {
            <a ktAction tone="primary" icon="terminal" [routerLink]="['/workbench', workspace().name]" data-testid="launch-in-browser">Back to the workbench</a>
            <span class="muted">Running in this tab</span>
          } @else {
            <a ktAction tone="primary" icon="play" [routerLink]="['/workbench', workspace().name]" data-testid="launch-in-browser">Launch in browser</a>
            <span class="muted">Ready on this browser</span>
          }
        } @else {
          <button ktAction tone="primary" icon="play" (click)="dialog.start()" data-testid="setup-in-browser">Set up in this browser</button>
          <span class="muted">up to {{ firstTime() }} the first time, downloaded as used</span>
        }
      </div>
      <p class="muted small"><kt-icon name="lock" /> Your agent's login is stored in this browser only. Katalog's servers never receive it.
        <a href="/docs/learn/browser-workbench/#your-agents-login-stays-in-this-browser" target="_blank" rel="noopener">How this works</a></p>
      @if (consented()) { <kt-browser-storage-card [workspace]="workspace()" /> }
      <kt-browser-setup-dialog #dialog [workspace]="workspace()" [then]="then()" (stored)="version.set(version() + 1)" />
    }
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-3); }
    p { margin: 0; }
    .launch { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); }
    .unsupported { display: flex; flex-direction: column; gap: var(--space-2); align-items: flex-start; }
    .small { font-size: var(--font-size-s); display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1); }
  `,
})
export class BrowserSetupPanel {
  private readonly device = inject(DeviceStore);
  private readonly session = inject(Session);
  private readonly machine = inject(MachineSession);
  readonly workspace = input.required<Workspace>();
  /**
   * `?setup=1` with `start` or `attempt` (from "Open in browser" without a workspace set up in this browser,
   * Decision 2): the setup dialog opens by itself, or the workbench straight away when the browser is set up.
   */
  readonly autoSetup = input(false);
  readonly then = input<Record<string, string>>({});
  private readonly dialog = viewChild<BrowserSetupDialog>('dialog');
  private readonly router = inject(Router);
  private autoDone = false;
  protected readonly unsupported = signal(unsupportedReason());
  private readonly agent = computed(() => `${this.workspace().agent.owner}/${this.workspace().agent.name}`);
  protected readonly agentMissing = computed(() => !BROWSER_AGENTS[this.agent()]);
  protected readonly agentTitle = computed(() => BROWSER_AGENTS[this.agent()]?.title ?? this.workspace().agent.title);
  protected readonly version = signal(0);
  protected readonly consented = computed(() => {
    this.version();
    const me = this.session.me();
    return !!me && !!this.device.consent(me.id);
  });
  protected readonly runningHere = computed(() => this.machine.running() && this.machine.workspace()?.id === this.workspace().id);
  private readonly index = signal<VmIndex | null>(null);
  private readonly needs = signal<string[]>([]);
  protected readonly firstTime = computed(() => {
    const i = this.index();
    return i ? mb(firstImages(i, this.needs()).reduce((n, x) => n + x.size, 0)) : 'a few hundred MB';
  });

  constructor() {
    void fetchVmIndex().then((i) => this.index.set(i), () => undefined);
    effect(() => {
      const id = this.workspace().id;
      untracked(() => void workspaceNeeds(id).then((n) => this.needs.set(n)));
    });
    effect(() => {
      const d = this.dialog();
      if (!this.autoSetup() || this.autoDone || this.agentMissing() || this.unsupported()) return;
      if (this.consented()) {
        this.autoDone = true;
        untracked(() => void this.router.navigate(['/workbench', this.workspace().name], { queryParams: this.then() }));
      } else if (d) {
        this.autoDone = true;
        untracked(() => d.start());
      }
    });
  }
}

/** Whether "In your browser" is the tab to select first: a capable device and an agent with a browser build. */
export function browserTabFirst(w: Workspace): boolean {
  return !unsupportedReason() && !!BROWSER_AGENTS[`${w.agent.owner}/${w.agent.name}`];
}
