import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { Subject } from 'rxjs';
import { ApiClient, ApiError, InstanceInfo, Session, Toasts, type Attempt, type Workspace, type WorkspaceListPage } from '@katalog/shared';
import type { MemoryFs, Pty, WorkerKernel } from 'unkernel/web';
import { MachinePresence } from '../../shell/machine-presence';
import { DeviceStore, dataDiskName } from './device-store';
import { HealthMonitor, reattachTunnel, relayDownLine, relayUpLine } from './health';
import { CHANNEL, acquire, broadcast, lockName, waitFor, type ChannelMessage, type HeldLock } from './locks';
import { describeUnpushed, layout, parsePorcelainV2, repoState, worstPlace } from './sync';
import type {
  AgentSignIn,
  Blocker,
  BootStep,
  BootStepId,
  ExecResult,
  FileChange,
  Health,
  MachineState,
  MachineTerminal,
  MachineWorkspace,
  RepoState,
} from './types';
import { UNKERNEL_VERSION, loadUnkernel, machineCpus, unsupportedReason, type UnkernelModule } from './unkernel';
import { chooseLayers, missingFor, needsOf, provides, rememberLayers, rememberedLayers, type ToolsNotice } from './layers';
import { WorkMirror, repairInterruptedGit, type Restored } from './work-mirror';
import { BROWSER_AGENTS } from '../browser-agents';
import { rememberLaunch } from '../launched';

// The machine of this tab (design.md Decision 2): one root service, so in-app navigation never stops it. It owns the
// unkernel instance, the /work MemoryFs and its OPFS mirror, the terminals, the boot steps, sync state and health.
// Components read its signals; nothing else talks to unkernel.

export { BROWSER_AGENTS } from '../browser-agents';

/**
 * The program of the agent terminal. On the dev stack only (a *.localhost host), localStorage
 * `katalog-workbench:agent-command` replaces it, so that the e2e tests can run a stand-in for an agent nobody signs
 * in to (workbench-katas-and-questions design.md "Tests"). Production hosts never read it.
 */
export function agentCommand(command: string): string {
  if (!location.hostname.endsWith('.localhost')) return command;
  try {
    return localStorage.getItem('katalog-workbench:agent-command') || command;
  } catch {
    return command;
  }
}

/** A performance.measure ending now, replacing the previous one of that name. */
function measure(name: string, ms: number): void {
  try {
    performance.clearMeasures(name);
    performance.measure(name, { start: performance.now() - ms, duration: ms });
  } catch {
    // no User Timing
  }
}

/** A repository found damaged after a restore: put back to the state stored at `at`, or not (null). */
export interface RepoRecovery {
  name: string;
  path: string;
  at: number | null;
  /** When the newest stored state was taken. */
  newest: number;
}

/** The image index at /vm/index.json (workbench-images design.md Decision 4). */
export interface VmIndex {
  format: number;
  version: string;
  unkernel: string;
  images: {
    name: string;
    role: 'distro' | 'layer';
    label: string;
    file: string;
    size: number;
    unpacked: number;
    sha256: string;
    /** Languages and tools the image provides, lowercase as katas declare them (absent from an older index). */
    provides?: string[];
  }[];
}

export class WorkspaceNotFoundError extends Error {}

const MEMORY_MIB = 2048;
const DATA_DISK_BYTES = 4 * 1024 ** 3;
const CONSOLE_MAX = 256 * 1024;
const HISTORY_MAX = 2 * 1024 * 1024;
/** Exit status of the bridged CLI when the Katalog session ended (workbench-bridged-cli). */
const EXIT_SESSION_EXPIRED = 3;
/** How often the agent's home is checked for a login while the connect strip shows. */
const LOGIN_POLL_MS = 1500;
/**
 * Claude Code keeps its OAuth tokens in ~/.claude/.credentials.json and the account in .claude.json (oauthAccount),
 * in $HOME or in $CLAUDE_CONFIG_DIR when set.
 */
const AGENT_LOGIN_CHECK =
  'd="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"; test -s "$d/.credentials.json" || grep -qs \'"oauthAccount"\' "$HOME/.claude.json" "$d/.claude.json"';
const AGENT_SIGN_OUT =
  'd="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"; rm -f "$d/.credentials.json"; for f in "$HOME/.claude.json" "$d/.claude.json"; do [ -f "$f" ] && mv -f "$f" "$f.signed-out"; done; true';
/**
 * An OAuth authorize URL of Claude's or Anthropic's sign-in, on any of their hosts and under any path prefix: Claude Code
 * 2.1.337 signs in at https://claude.com/cai/oauth/authorize, earlier ones at claude.ai/oauth/authorize, the Console
 * flow at platform.claude.com or console.anthropic.com (UAT round 2, finding A).
 */
const SIGN_IN_URL =
  /https:\/\/(?:[a-z0-9-]+\.)*(?:claude\.ai|claude\.com|anthropic\.com)\/(?:[\w.~-]+\/)*oauth\/authorize\?[^\s\x07\x1b"'<>]+/i;
const SIGN_IN_URLS = new RegExp(SIGN_IN_URL.source, 'gi');
/** A whole string that is such a URL (not one that only contains it, as a parameter of another site's address). */
const SIGN_IN_URL_ONLY = new RegExp(`^${SIGN_IN_URL.source}$`, 'i');

/**
 * Claude Code's sign-in URL whose redirect_uri is the machine's own localhost callback server. Opened in the learner's
 * browser it lands on the learner's computer, not the machine, and fails: only the code flow (the URL Claude Code
 * prints, redirecting to a page that shows a code to paste) works in the workbench (UAT finding 4).
 */
export function isLocalCallbackSignIn(url: string): boolean {
  if (!SIGN_IN_URL_ONLY.test(url)) return false;
  try {
    const r = new URL(url).searchParams.get('redirect_uri');
    return !!r && /^https?:\/\/(localhost|127\.0\.0\.1|\[::1\])(:\d+)?\//i.test(r);
  } catch {
    return false;
  }
}

/** What the page says when the machine's network (the relay) can't be reached at boot. */
export const RELAY_UNREACHABLE = "Can't reach Katalog's network relay. Your files are safe in this browser. Try again in a moment.";

/**
 * The bridged CLI's or git's words for a machine without network: no DNS (Go's resolver falls back to [::1]:53 when
 * the guest got no resolver), refused or unreachable connections, the bridge's own 502 (UAT round 2, finding 3).
 */
export function isNetworkFailure(text: string): boolean {
  return /cannot reach http:\/\/katalog\.internal|lookup katalog\.internal|no such host|connection refused|network is unreachable|i\/o timeout|not reachable from the relay|Could not resolve host|bad_gateway/i.test(text);
}

/** Where Claude Code's code flow sends the browser: a page that shows the code to paste into the agent. */
const CODE_FLOW_REDIRECT = 'https://platform.claude.com/oauth/code/callback';

/**
 * The code-flow URL of a local-callback sign-in: Claude Code builds both from one state and PKCE challenge and differs
 * only in redirect_uri (2.1.337: `redirect_uri = isManual ? MANUAL_REDIRECT_URL : http://localhost:PORT/callback`, and
 * the token exchange takes the code with either). The URL it opens comes whole; the one it prints may be wrapped.
 */
export function codeFlowOf(localUrl: string): string | undefined {
  if (!isLocalCallbackSignIn(localUrl)) return undefined;
  const u = new URL(localUrl);
  u.searchParams.set('redirect_uri', CODE_FLOW_REDIRECT);
  return u.toString();
}

/**
 * The code-flow sign-in URL in `text` (the last one, Claude Code reprints it), skipping local-callback ones and pieces
 * of a URL the terminal output wrapped. Claude Code 2.1.337 prints the code-flow URL shortened, as
 * `https://claude.ai/oauth/authorize?<scopes and client, base64url><PKCE challenge, 43 characters>` (claude.ai expands
 * it; CLAUDE_CODE_FULL_SIGN_IN_LINK=1 would print the long form, which wraps); a long form counts only whole, with
 * its state and challenge.
 */
export function codeFlowSignInUrl(text: string): string | undefined {
  const whole = (u: string) =>
    /\?[\w-]{44,}(&|$)/.test(u) || (/[?&]state=[^&]+/.test(u) && /[?&]code_challenge=[\w-]{43}(&|$)/.test(u));
  return [...text.matchAll(SIGN_IN_URLS)]
    .map((m) => m[0])
    .filter((u) => !isLocalCallbackSignIn(u) && whole(u))
    .pop();
}

/**
 * Read once after the agent started, while online: the agent's binary and the attached toolchains' programs. The
 * images are read lazily over HTTP and unkernel keeps what it fetched, so pages of a binary first touched offline
 * cannot be read and the program dies of SIGBUS (UAT finding 3: "Bun has crashed… Bus error"). Reading them ahead
 * moves those bytes into the machine while the network is there. Low priority, in the background.
 */
const WARM_SCRIPT =
  'exec nice -n 19 sh -c \'cat /usr/local/lib/claude/claude /usr/bin/git /usr/libexec/git-core/git-remote-http* ' +
  '/opt/katalog/*/bin/* /opt/katalog/*/go/bin/* /opt/katalog/*/go/pkg/tool/*/* /opt/katalog/*/pkg/tool/*/* >/dev/null 2>&1; true\'';

export async function fetchVmIndex(): Promise<VmIndex> {
  const r = await fetch('/vm/index.json', { cache: 'no-cache' });
  if (!r.ok) throw new Error(`The machine images are not available on this site (GET /vm/index.json: ${r.status}).`);
  return (await r.json()) as VmIndex;
}

const STEP_LABELS: Record<BootStepId, string> = {
  download: 'Download Linux',
  kernel: 'Start the machine',
  workspace: 'Get your workspace from Katalog',
  attempt: 'Get your attempt from Katalog',
  agent: 'Start the agent',
};

/** The title of the n-th shell terminal: "Terminal", "Terminal 2", … (the agent's is its name, "Claude Code"). */
export function shellTitle(n: number): string {
  return n === 1 ? 'Terminal' : `Terminal ${n}`;
}

/** A terminal in the machine: reads its pty all the time (the guest blocks otherwise) and keeps a replay history. */
class Terminal implements MachineTerminal {
  private readonly chunks: Uint8Array[] = [];
  private size = 0;
  private readonly listeners = new Set<(b: Uint8Array) => void>();
  ended = false;
  readonly exited: Promise<number | null>;

  constructor(
    readonly id: number,
    readonly kind: 'agent' | 'shell',
    readonly title: string,
    private readonly pty: Pty,
    /** Guest path it started in (a shell: moved on by WorkbenchUi's `cd` into the current attempt). */
    public cwd: string | undefined,
    onBytes?: (b: Uint8Array) => void,
  ) {
    this.exited = pty.ended.then(
      (e) => (e.type === 'exit' ? e.code : null),
      () => null,
    );
    void this.exited.then(() => (this.ended = true));
    void (async () => {
      const reader = pty.output.getReader();
      try {
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          this.chunks.push(value);
          this.size += value.length;
          while (this.size > HISTORY_MAX && this.chunks.length > 1) this.size -= this.chunks.shift()!.length;
          onBytes?.(value);
          for (const l of this.listeners) l(value);
        }
      } catch {
        // the session ended
      }
    })();
  }

  history(): Uint8Array[] {
    return [...this.chunks];
  }

  subscribe(listener: (bytes: Uint8Array) => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  write(data: string | Uint8Array): void {
    if (!this.ended) void this.pty.write(data).catch(() => undefined);
  }

  resize(cols: number, rows: number): void {
    if (!this.ended && cols > 0 && rows > 0) this.pty.resize(cols, rows);
  }

  async close(): Promise<void> {
    await this.pty.close().catch(() => undefined);
  }
}

@Injectable({ providedIn: 'root' })
export class MachineSession {
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  private readonly instance = inject(InstanceInfo);
  /** The instance's public URL, as the CLI in the machine knows it (KATALOG_INSTANCE). */
  readonly publicUrl = computed(() => this.instance.instance()?.urls.public ?? location.origin);
  private readonly device = inject(DeviceStore);
  private readonly toasts = inject(Toasts);

  readonly state = signal<MachineState>('idle');
  readonly workspace = signal<MachineWorkspace | null>(null);
  readonly steps = signal<BootStep[]>([]);
  readonly console = signal('');
  readonly health = signal<Health>({ online: true, relay: 'unknown', katalog: 'up' });
  readonly repos = signal<RepoState[]>([]);
  readonly cpus = signal(1);
  readonly memory = signal({ usedMiB: 0, totalMiB: MEMORY_MIB });
  /** What keeps the machine from running (ux.html § 8 blocking cards), or null. */
  readonly blocker = signal<Blocker | null>(null);
  readonly agentSignIn = signal<AgentSignIn>({ state: 'unknown', url: null });
  /** The agent's program ended (crashed or quit), with its exit status; null while it runs. */
  readonly agentExit = signal<{ code: number | null } | null>(null);
  /** The agent and tools were read ahead (WARM_SCRIPT): they keep working offline. */
  readonly warmed = signal(false);
  /**
   * Whether the agent holds a login (its credentials in its home): null until checked after the boot. Typed prompts
   * wait for true (workbench-katas-and-questions Decision 1): typed into a theme or sign-in screen they would pick
   * an option.
   */
  readonly agentLoggedIn = signal<boolean | null>(null);
  private loginTimer: ReturnType<typeof setInterval> | null = null;
  private loginChecking = false;
  readonly terminals = signal<MachineTerminal[]>([]);
  /** The /work mirror cannot be written (storage full): ux.html "Storage full". */
  readonly storageFull = signal(false);
  /**
   * Repositories this browser's copy of /work held damaged at launch (design.md "Crash-safe /work mirror"): put back
   * to an earlier stored state (`at`, ms since the epoch), or left as they were when no earlier state was intact.
   */
  readonly recovered = signal<RepoRecovery[] | null>(null);
  /**
   * Tools the workspace's katas need that this machine lacks: layers to restart with (`add`), or languages no image
   * provides (`unsupported`, the CLI on the learner's computer is the way). null when nothing is missing.
   */
  readonly tools = signal<ToolsNotice | null>(null);
  private index: VmIndex | null = null;
  private attachedLayers: string[] = [];
  private knownAttempts = new Set<string>();
  /** Persistent storage was refused: ux.html "Storage may be evicted". */
  readonly persisted = signal<boolean | null>(null);
  /** Boot took this long (ms), for the record. */
  readonly bootMs = signal<number | null>(null);
  /** The agent's display name (e.g. "Claude Code"). */
  readonly agentTitle = computed(() => BROWSER_AGENTS[this.workspace()?.agent ?? '']?.title ?? 'Agent');
  readonly running = computed(() => this.state() === 'running' || this.state() === 'starting');
  readonly unpushed = computed(() => this.repos().filter((r) => r.place !== 'katalog'));

  /** /work as the page sees it; null before the first launch. */
  files: MemoryFs | null = null;
  readonly fileChanges = new Subject<FileChange>();
  readonly openUrl = new Subject<string>();

  private vm: WorkerKernel | null = null;
  private mirror: WorkMirror | null = null;
  private lock: HeldLock | null = null;
  private diskName: string | null = null;
  private tunnel: string | null = null;
  private env: Record<string, string> = {};
  private readonly pullRefused = new Set<string>();
  private readonly healthMonitor = new HealthMonitor((h) => this.health.set(h));
  private repoTimer: ReturnType<typeof setTimeout> | null = null;
  private refreshing: Promise<void> | null = null;
  private refreshAgain = false;
  private memoryTimer: ReturnType<typeof setInterval> | null = null;
  private nextTerminalId = 1;
  private outdatedChoice: ((regenerate: boolean) => void) | null = null;
  private launching: Promise<void> | null = null;
  private generation = 0;
  private agentText = '';
  /** The strip's sign-in URL came from the agent opening it (exact), not from its output. */
  private signInFromOpen = false;

  constructor() {
    if (typeof BroadcastChannel !== 'undefined') {
      const ch = new BroadcastChannel(CHANNEL);
      ch.onmessage = (e: MessageEvent<ChannelMessage>) => void this.onChannel(e.data);
    }
    addEventListener('pagehide', () => void this.mirror?.flush());
    // Hidden is the last moment the page reliably runs: store /work then, not only at pagehide.
    addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'hidden') void this.mirror?.flush();
    });
    // Coming back to the tab is a good moment to notice an ended session or a returned network.
    addEventListener('focus', () => {
      if (!this.vm) return;
      void this.healthMonitor.checkKatalog();
      void this.checkAgentLogin();
    });
    addEventListener('beforeunload', (e) => {
      // design.md Decision 7: armed while a repository's work is not on Katalog.
      // Also while /work has changes not yet stored in this browser (the mirror writes them within a second).
      if (this.mirror?.pending) void this.mirror.flush();
      if (this.running() && (this.unpushed().length || this.mirror?.pending)) e.preventDefault();
    });
    const presence = inject(MachinePresence);
    effect(() => presence.active.set(this.state() === 'running' || this.state() === 'starting' || this.state() === 'stopping' || this.state() === 'crashed'));
    // The workspace page tells from this whether the agent's login is stored (UAT finding 7).
    effect(() => {
      const login = this.agentLoggedIn();
      const me = this.session.me();
      const ws = untracked(() => this.workspace());
      if (login !== null && me && ws) this.device.setAgentLogin(me.id, ws.agent, login);
    });
    // A 401 anywhere in the app signs the shell out; while a machine runs that is the "session ended" notice.
    effect(() => {
      if (this.session.me() === null && this.running()) this.healthMonitor.update({ katalog: 'signed-out' });
    });
  }

  // ---- launching ---------------------------------------------------------------------------------------------

  /** The signed-in user's own workspace of that name, or WorkspaceNotFoundError. */
  async findWorkspace(name: string): Promise<Workspace> {
    const me = this.session.me();
    if (!me) throw new WorkspaceNotFoundError(name);
    const page = await this.api.get<WorkspaceListPage>('/api/v1/workspaces', { q: name, limit: 100 });
    const ws = page.workspaces.find((w) => w.name === name && w.owner === me.handle);
    if (!ws) throw new WorkspaceNotFoundError(name);
    return ws;
  }

  /** Boot the workspace in this tab; a no-op when it already runs (or starts) here. */
  launch(workspaceName: string, opts: { takeOver?: boolean; attempt?: string } = {}): Promise<void> {
    const cur = this.workspace();
    if (cur?.name === workspaceName && (this.state() === 'running' || this.state() === 'starting') && this.launching) return this.launching;
    if (cur?.name === workspaceName && this.state() === 'running') return Promise.resolve();
    this.launching = this.boot(workspaceName, opts).finally(() => (this.launching = null));
    return this.launching;
  }

  /** The learner's answer to the outdated-workspace offer (design.md Decision 3 step 6). */
  resolveOutdated(regenerate: boolean): void {
    this.outdatedChoice?.(regenerate);
  }

  private async boot(name: string, opts: { takeOver?: boolean; attempt?: string }): Promise<void> {
    if (this.vm) await this.stop();
    const gen = ++this.generation;
    const t0 = performance.now();
    this.blocker.set(null);
    this.console.set('');
    this.repos.set([]);
    this.tools.set(null);
    this.knownAttempts = new Set();
    this.terminals.set([]);
    this.agentSignIn.set({ state: 'unknown', url: null });
    this.agentExit.set(null);
    this.warmed.set(false);
    this.agentLoggedIn.set(null);
    this.storageFull.set(false);
    this.recovered.set(null);
    this.bootMs.set(null);
    this.pullRefused.clear();
    this.agentText = '';
    this.signInFromOpen = false;
    const ids: BootStepId[] = opts.attempt ? ['download', 'kernel', 'workspace', 'attempt', 'agent'] : ['download', 'kernel', 'workspace', 'agent'];
    this.steps.set(ids.map((id) => ({ id, label: id === 'attempt' ? `Get ${opts.attempt} from Katalog` : STEP_LABELS[id], state: 'pending' })));

    const me = this.session.me();
    if (!me) throw new WorkspaceNotFoundError(name);
    const ws = await this.findWorkspace(name);
    const agent = `${ws.agent.owner}/${ws.agent.name}`;
    const browserAgent = BROWSER_AGENTS[agent];
    const instance = this.instance.instance()?.urls.public ?? location.origin;
    const paths = layout(instance, me.handle);
    this.workspace.set({ id: ws.id, owner: ws.owner, name: ws.name, agent, dir: paths.workspace(ws.name), objective: ws.objective ?? '' });
    if (browserAgent) this.setStepLabel('agent', `Start ${browserAgent.title}`);

    const unsupported = unsupportedReason() ?? (browserAgent ? null : `${ws.agent.title} cannot run in the browser yet.`);
    if (unsupported) {
      this.block({ kind: 'unsupported', reason: unsupported });
      return;
    }

    // Decision 6: one machine per workspace per browser.
    const lock = await acquire(lockName(me.id, ws.id), !!opts.takeOver);
    if (!lock) {
      this.block({ kind: 'in-use', what: 'workspace' });
      return;
    }
    this.lock = lock;
    this.state.set('starting');
    this.log(`workbench: ${ws.owner}/${ws.name} (${agent}), unkernel ${UNKERNEL_VERSION}\n`);

    try {
      // Step 1–2: downloads and the index check.
      this.step('download', { state: 'active' });
      const sDownload = performance.now();
      const index = await fetchVmIndex();
      if (index.unkernel !== UNKERNEL_VERSION) {
        this.step('download', { state: 'failed', hint: 'The machine images were built for another version of this page.' });
        this.block({ kind: 'version', index: index.unkernel, bundled: UNKERNEL_VERSION });
        return this.release();
      }
      const uk = await loadUnkernel();
      if (gen !== this.generation) return;

      // Step 3: restore /work from the mirror into a new MemoryFs.
      const mem = new uk.MemoryFs();
      this.files = mem;
      const mirror = new WorkMirror(await this.device.mirrorDir(me.id, ws.id), mem as unknown as ConstructorParameters<typeof WorkMirror>[1]);
      mirror.onError = (e) => this.storageFull.set((e as { name?: string }).name === 'QuotaExceededError');
      // For the record (and the durability e2e): change-to-stored latency of the last commit; only the last is kept.
      mirror.onCommit = (_gen, ms) => measure('katalog-mirror-commit', ms);
      const sRestore = performance.now();
      const restored = await mirror.load();
      this.mirror = mirror;
      // No git runs yet: what an interrupted git left (locks, temporary objects, a pack without its index) goes.
      for (const p of repairInterruptedGit(mem as unknown as ConstructorParameters<typeof WorkMirror>[1])) {
        mirror.mark(p);
        this.log(`removed ${p}, left by an interrupted git\n`);
      }
      measure('katalog-mirror-restore', performance.now() - sRestore);
      this.log(
        `restored ${restored.files} file(s) of /work from this browser in ${Math.round(performance.now() - sRestore)} ms` +
          (restored.gen ? ` (stored state ${restored.gen}${restored.skipped ? `; ${restored.skipped} newer incomplete one(s) skipped` : ''})` : '') +
          '\n',
      );
      void navigator.storage?.persisted?.().then((p) => this.persisted.set(p));
      mem.onChange((c) => {
        mirror.mark(c.path);
        if (c.type === 'rename' && c.to) mirror.mark(c.to);
        this.fileChanges.next({ path: c.path, type: c.type, by: 'guest', to: c.type === 'rename' ? c.to : undefined });
        this.scheduleRepoRefresh();
      });

      // Step 4: the kernel.
      const base = index.images.find((i) => i.role === 'distro');
      if (!base) throw new Error('The image index names no distro.');
      // Layers from the languages of the workspace's attempts, plus any chosen earlier on this browser.
      const needs = await this.workspaceNeeds(ws.id);
      const choice = chooseLayers(index, needs, rememberedLayers(me.id, ws.id));
      const layers = choice.layers;
      this.index = index;
      this.attachedLayers = layers.map((l) => l.name);
      this.tools.set(choice.unsupported.length ? { add: [], unsupported: choice.unsupported } : null);
      this.log(`layers: ${this.attachedLayers.join(', ') || 'none'}${needs.length ? ` (for ${[...new Set(needs)].join(', ')})` : ''}\n`);
      const cpus = machineCpus();
      this.cpus.set(cpus);
      this.tunnel = crypto.randomUUID();
      this.diskName = dataDiskName(me.id, agent);
      const wsUrl = `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/relay/wisp?tunnel=${this.tunnel}`;
      this.env = {
        KATALOG_INSTANCE: instance,
        KATALOG_BRIDGE: 'http://katalog.internal',
        KATALOG_BASE_DIR: '/work',
        KATALOG_MCP_URL: 'http://katalog.internal/mcp',
        BROWSER: 'xdg-open',
        CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1',
        DISABLE_AUTOUPDATER: '1',
      };
      this.healthMonitor.update({ relay: 'unknown', katalog: 'up', online: navigator.onLine });
      this.healthMonitor.start();
      const sKernel = performance.now();
      let downloadDone = false;
      const finishDownload = () => {
        if (downloadDone) return;
        downloadDone = true;
        const s = (performance.now() - sDownload) / 1000;
        // "cached" only when this browser booted these images before (a fast first download is still a download).
        const seen = `katalog-workbench:booted:${index.version}`;
        let before = false;
        try {
          before = localStorage.getItem(seen) !== null;
          localStorage.setItem(seen, '1');
        } catch {
          // no localStorage: say done
        }
        this.step('download', { state: before && s < 1.5 ? 'cached' : 'done', seconds: s, progress: undefined });
        this.step('kernel', { state: 'active' });
      };
      const vm = await this.createKernel(uk, {
        worker: true,
        cpus,
        memoryMiB: MEMORY_MIB,
        distro: `/vm/${base.file}`,
        disks: [
          { kind: 'data', template: 'bundled', backend: 'opfs', name: this.diskName, size: DATA_DISK_BYTES },
          ...layers.map((l) => ({ kind: 'http' as const, url: new URL(`/vm/${l.file}`, location.href).href, readOnly: true })),
        ],
        net: { kind: 'net', backend: { kind: 'wisp', servers: wsUrl } },
        mounts: { '/work': mem },
        commands: { 'xdg-open': (ctx) => this.xdgOpen(ctx.args[0]) },
        onProgress: (p) => {
          if (p.stage === 'download' && p.total) this.step('download', { progress: { done: p.loaded, total: p.total } });
          if (p.stage === 'memory' || p.stage === 'instantiate' || p.stage === 'start') finishDownload();
        },
        onOutput: (b) => this.log(new TextDecoder().decode(b)),
        log: (m) => this.onKernelLog(m),
      });
      if (!vm) return;
      if (gen !== this.generation) {
        void vm.stop();
        return;
      }
      finishDownload();
      this.vm = vm;
      void vm.exited.then((r) => this.onExited(gen, r.reason));
      // The terminal server answers once the image's init ran (katalog-home, katalog-layers).
      await vm.exec('true', [], { env: this.env });
      this.step('kernel', { state: 'done', seconds: (performance.now() - sKernel) / 1000 });
      this.startMemoryPoll();
      await this.ensureGitIdentity();
      await this.checkRestoredRepos(mirror, restored);

      // Step 6: the workspace, through the bridged CLI.
      if (ws.outdated && !(await this.askOutdated(ws))) return;
      await this.setUpWorkspace(ws, browserAgent);
      if (gen !== this.generation) return;

      // Step 6b (workbench-katas-and-questions Decision 1): the attempt of ?attempt=, unless it is cloned already.
      if (opts.attempt) {
        this.step('attempt', { state: 'active' });
        const sAttempt = performance.now();
        const had = this.hasAttempt(opts.attempt);
        if (!had) await this.resumeAttempt(opts.attempt);
        this.step('attempt', { state: had ? 'cached' : 'done', seconds: (performance.now() - sAttempt) / 1000 });
        if (gen !== this.generation) return;
      }

      // Step 7: the agent.
      this.step('agent', { state: 'active' });
      const sAgent = performance.now();
      await this.spawnTerminal('agent', browserAgent.title, agentCommand(browserAgent.command), []);
      // A plain shell next to the agent from the start (UAT round 3): in the attempt of ?attempt=, else the workspace;
      // WorkbenchUi moves it into the current attempt once that is known. It needs no agent login.
      const attemptDir = opts.attempt && this.hasAttempt(opts.attempt) ? `${paths.attempts}/${opts.attempt}` : undefined;
      await this.terminal('shell', { cwd: attemptDir });
      this.step('agent', { state: 'done', seconds: (performance.now() - sAgent) / 1000 });
      this.state.set('running');
      void this.refreshAgentLogin();
      void this.warm(gen);
      rememberLaunch(me.id, ws);
      this.bootMs.set(performance.now() - t0);
      this.log(`ready in ${((performance.now() - t0) / 1000).toFixed(1)} s\n`);
      void this.device.persist().then((p) => this.persisted.set(p));
    } catch (e) {
      if (gen !== this.generation) return;
      const message = e instanceof Error ? e.message : String(e);
      const active = this.steps().find((s) => s.state === 'active');
      if (active) this.step(active.id, { state: 'failed', hint: message });
      this.log(`boot failed: ${message}\n`);
      this.block({ kind: 'failed', message });
      await this.teardown();
    }
  }

  /** createKernel, mapping a held agent disk to the in-use blocker. */
  private async createKernel(uk: UnkernelModule, opts: Parameters<UnkernelModule['createKernel']>[0] & { worker: true }): Promise<WorkerKernel | null> {
    try {
      return await uk.createKernel(opts);
    } catch (e) {
      const name = (e as { name?: string } | null)?.name ?? '';
      if (name === 'DiskInUseError' || /in use|DiskInUse/i.test(String((e as Error)?.message ?? e))) {
        this.step('kernel', { state: 'failed', hint: 'The agent’s home is in use by another tab.' });
        this.block({ kind: 'in-use', what: 'agent-home' });
        this.healthMonitor.stop();
        await this.release();
        return null;
      }
      throw e;
    }
  }

  private askOutdated(ws: Workspace): Promise<boolean> {
    this.step('workspace', { state: 'active', hint: 'This workspace has newer templates.' });
    this.blocker.set({ kind: 'outdated' });
    return new Promise<boolean>((resolve) => {
      this.outdatedChoice = (regenerate) => {
        this.outdatedChoice = null;
        this.blocker.set(null);
        if (!regenerate) return resolve(true);
        this.api.post<Workspace>(`/api/v1/workspaces/${ws.id}/regenerate`, {}).then(
          () => resolve(true),
          (e: unknown) => {
            this.toasts.error(e instanceof ApiError ? e.message : 'Regenerating failed; continuing with the current templates.');
            resolve(true);
          },
        );
      };
    });
  }

  /**
   * git refuses to commit without an author. On a learner's computer that is their own setting; in the machine the
   * page sets it once from the Katalog account (in the agent's home on the data disk), unless one is already set.
   * Without an email on the account the address is <handle>@users.noreply.<host>, as forges do. Also: git's
   * housekeeping runs in the foreground.
   */
  private async ensureGitIdentity(): Promise<void> {
    const me = this.session.me();
    if (!me) return;
    const email = me.email ?? `${me.handle}@users.noreply.${location.hostname.replace(/^www\./, '')}`;
    const r = await this.exec('sh', [
      '-c',
      'git config --global user.name >/dev/null || git config --global user.name "$1"; git config --global user.email >/dev/null || git config --global user.email "$2"; ' +
        // Housekeeping in the foreground (design.md "Crash-safe /work mirror"): git's automatic gc and maintenance
        // detach by default, and a detached run racing the next commits broke repositories in this machine (on /work
        // and on the root file system alike) within a few hundred commits. In the foreground none did.
        'git config --global gc.autoDetach false; git config --global maintenance.autoDetach false',
      'sh',
      me.displayName || me.handle,
      email,
    ]);
    if (r.exitCode !== 0) this.log(`git identity: ${r.stderr}\n`);
  }

  /**
   * After a restore, each repository must pass `git fsck --connectivity-only` and `git status`; a damaged one is put
   * back to the newest earlier stored state that passes (design.md "Crash-safe /work mirror"). File contents were
   * checked against their hashes during the restore, so the connectivity check (every object a ref reaches exists
   * and parses) is what is left to check, and it is cheap.
   */
  private async checkRestoredRepos(mirror: WorkMirror, restored: Restored): Promise<void> {
    try {
      if (!restored.gen) return;
      const s = performance.now();
      const repos = await this.discoverRepos();
      const out: RepoRecovery[] = [];
      for (const repo of repos) {
        if (await this.repoIntact(repo.path)) continue;
        const rel = repo.path.slice('/work'.length);
        const name = repo.path.split('/').pop() ?? repo.path;
        this.log(`${repo.path}: damaged in this browser's copy; trying earlier stored states\n`);
        let at: number | null = null;
        for (const g of mirror.history(restored.gen)) {
          if (!(await mirror.restoreFrom(rel, g.gen))) continue;
          await this.forgetGuestCaches();
          if (await this.repoIntact(repo.path)) {
            at = g.time;
            break;
          }
        }
        if (at === null) {
          // None worked: keep the newest state, which holds the most of the learner's files.
          await mirror.restoreFrom(rel, restored.gen);
          await this.forgetGuestCaches();
        }
        this.log(at === null ? `${repo.path}: no earlier state is intact\n` : `${repo.path}: restored as stored at ${new Date(at).toLocaleTimeString()}\n`);
        out.push({ name, path: repo.path, at, newest: restored.time ?? Date.now() });
      }
      this.recovered.set(out.length ? out : null);
      measure('katalog-repo-check', performance.now() - s);
      this.log(`checked ${repos.length} repositor${repos.length === 1 ? 'y' : 'ies'} in ${((performance.now() - s) / 1000).toFixed(2)} s\n`);
    } finally {
      mirror.releaseHistory();
    }
  }

  private async repoIntact(path: string): Promise<boolean> {
    const r = await this.exec('sh', ['-c', 'git -C "$1" fsck --connectivity-only --no-dangling --no-progress >/dev/null 2>&1 && git --no-optional-locks -C "$1" status --porcelain >/dev/null 2>&1', 'sh', path]);
    return r.exitCode === 0;
  }

  /** The guest caches names and pages of /work for up to a second: drop them after the page rewrote a tree. */
  private async forgetGuestCaches(): Promise<void> {
    await new Promise((r) => setTimeout(r, 1100));
    await this.vm?.exec('sh', ['-c', 'echo 3 > /proc/sys/vm/drop_caches'], { user: 'root' }).catch(() => undefined);
  }

  private async setUpWorkspace(ws: Workspace, agent: { harness: string }): Promise<void> {
    this.step('workspace', { state: 'active', hint: undefined });
    const s = performance.now();
    const slow = setTimeout(() => this.step('workspace', { hint: 'Getting your workspace is taking long. Katalog may be slow; still trying.' }), 20_000);
    try {
      const ref = `${ws.owner}/${ws.name}`;
      this.log(`$ katalog setup ${ref} --harness ${agent.harness} --editor none --grant --yes --no-start\n`);
      const r = await this.exec('katalog', ['setup', ref, '--harness', agent.harness, '--editor', 'none', '--grant', '--yes', '--no-start'], { cwd: '/work' });
      this.log(r.stdout + r.stderr);
      if (r.exitCode === EXIT_SESSION_EXPIRED) throw new Error('You were signed out of Katalog. Sign in again, then restart.');
      if (r.exitCode !== 0 && isNetworkFailure(r.stdout + r.stderr)) {
        // The machine has no network (the relay is down or unreachable). A workspace this browser has keeps working,
        // as offline does; without one there is nothing to work on yet (UAT round 2, finding 3).
        this.healthMonitor.update({ relay: 'down' });
        const dir = this.workspace()?.dir.slice('/work'.length);
        if (!dir || !this.files?.exists(`${dir}/.git`)) throw new Error(RELAY_UNREACHABLE);
        this.log('no network: continuing with the copy of the workspace in this browser\n');
        await this.refreshRepos();
        this.step('workspace', { state: 'cached', seconds: (performance.now() - s) / 1000, hint: undefined });
        return;
      }
      if (r.exitCode !== 0) throw new Error(`katalog setup failed (exit ${r.exitCode}): ${(r.stderr || r.stdout).trim().split('\n').pop() ?? ''}`);
      // Fast-forward every repository from Katalog; a refusal marks it conflict (ux.html § 8).
      for (const repo of await this.discoverRepos()) {
        const p = await this.exec('git', ['-C', repo.path, 'pull', '--ff-only', '--quiet'], {});
        if (p.exitCode !== 0) {
          this.pullRefused.add(repo.path);
          this.log(`git pull --ff-only in ${repo.path} refused: ${p.stderr.trim()}\n`);
        }
      }
      await this.refreshRepos();
      this.step('workspace', { state: 'done', seconds: (performance.now() - s) / 1000, hint: undefined });
    } finally {
      clearTimeout(slow);
    }
  }

  /** Whether the attempt is cloned in the machine's attempts folder. */
  hasAttempt(name: string): boolean {
    const ws = this.workspace();
    if (!ws || !this.files) return false;
    const dir = ws.dir.replace(/\/workspaces\/[^/]+$/, '/attempts').slice('/work'.length);
    return this.files.exists(`${dir}/${name}/.git`);
  }

  /** `katalog resume <name>` in the workspace: clones the attempt into attempts/ or fast-forwards it. Throws with the CLI's words. */
  async resumeAttempt(name: string): Promise<void> {
    const ws = this.workspace();
    this.log(`$ katalog resume ${name} --no-editor\n`);
    const r = await this.exec('katalog', ['resume', name, '--no-editor'], { cwd: ws?.dir });
    this.log(r.stdout + r.stderr);
    if (r.exitCode !== 0 && isNetworkFailure(r.stdout + r.stderr)) throw new Error(RELAY_UNREACHABLE);
    if (r.exitCode !== 0) throw new Error(`katalog resume ${name} failed (exit ${r.exitCode}): ${(r.stderr || r.stdout).trim().split('\n').pop() ?? ''}`);
    await this.refreshRepos();
  }

  // ---- stopping ----------------------------------------------------------------------------------------------

  async stop(): Promise<void> {
    if (!this.vm && this.state() !== 'starting') {
      await this.release();
      if (this.state() !== 'idle') this.state.set('stopped');
      return;
    }
    this.generation++;
    this.state.set('stopping');
    await this.teardown();
    this.state.set('stopped');
  }

  /** The languages and tools of the workspace's open attempts (GET /api/v1/attempts); [] when unknown. */
  private async workspaceNeeds(wsId: string): Promise<string[]> {
    try {
      const r = await fetch('/api/v1/attempts?limit=100', { credentials: 'same-origin' });
      if (!r.ok) return [];
      const { attempts } = (await r.json()) as { attempts: Attempt[] };
      return attempts.filter((a) => a.workspaceId === wsId).flatMap((a) => needsOf(a.kata));
    } catch {
      return [];
    }
  }

  /**
   * Before starting a kata (the Kata view's picker): the layers this machine would need to add for it and the needs no
   * image provides; null before the image index is known.
   */
  fitFor(kata: { languages?: string[]; tools?: string[] }): ToolsNotice | null {
    if (!this.index) return null;
    const m = missingFor(this.index, this.attachedLayers, needsOf(kata));
    return { add: m.add.map((l) => ({ name: l.name, size: l.size, provides: provides(l) })), unsupported: m.unsupported };
  }

  /** After a new attempt appeared in the machine: does it need tools the machine lacks? */
  private async checkTools(): Promise<void> {
    const ws = this.workspace();
    if (!ws || !this.index) return;
    const m = missingFor(this.index, this.attachedLayers, await this.workspaceNeeds(ws.id));
    this.tools.set(m.add.length || m.unsupported.length ? { add: m.add.map((l) => ({ name: l.name, size: l.size, provides: provides(l) })), unsupported: m.unsupported } : null);
  }

  /** "Restart with Python tools": remember the layers for this workspace on this browser, then restart. */
  async restartWithTools(): Promise<void> {
    const me = this.session.me();
    const ws = this.workspace();
    const t = this.tools();
    if (!me || !ws || !t?.add.length) return;
    rememberLayers(me.id, ws.id, [...new Set([...rememberedLayers(me.id, ws.id), ...this.attachedLayers, ...t.add.map((l) => l.name)])]);
    this.tools.set(null);
    await this.restart();
  }

  async restart(): Promise<void> {
    const name = this.workspace()?.name;
    if (!name) return this.stop();
    // Straight from the old machine to the boot steps, without the "is stopped" card in between (UAT round 2, finding 3).
    this.generation++;
    this.blocker.set(null);
    this.state.set('stopping');
    await this.teardown();
    this.state.set('idle');
    await this.launch(name);
  }

  private async teardown(): Promise<void> {
    await this.mirror?.flush().catch(() => undefined);
    const vm = this.vm;
    this.vm = null;
    if (vm) {
      for (const t of this.terminals()) await t.close();
      await Promise.race([vm.stop().catch(() => undefined), new Promise((r) => setTimeout(r, 5000))]);
    }
    this.terminals.set([]);
    this.healthMonitor.stop();
    if (this.memoryTimer) clearInterval(this.memoryTimer);
    this.memoryTimer = null;
    this.stopLoginPoll();
    await this.release();
  }

  private async release(): Promise<void> {
    this.lock?.release();
    this.lock = null;
  }

  private block(b: Blocker): void {
    this.blocker.set(b);
    if (this.state() === 'starting') this.state.set('idle');
  }

  private onExited(gen: number, reason: string): void {
    if (gen !== this.generation) return;
    this.log(`\nthe machine stopped: ${reason}\n`);
    this.vm = null;
    void this.mirror?.flush();
    this.healthMonitor.stop();
    this.terminals.set([]);
    void this.release();
    this.state.set('crashed');
  }

  // ---- handover between tabs (Decision 6) --------------------------------------------------------------------

  /** Ask the tab running this workspace to come to the front. */
  switchToOther(): void {
    const me = this.session.me();
    const ws = this.workspace();
    if (me && ws) broadcast({ type: 'focus', lock: lockName(me.id, ws.id) });
  }

  /** Ask the other tab to store its files and stop, then boot here. */
  async runHereInstead(): Promise<void> {
    const me = this.session.me();
    const ws = this.workspace();
    if (!me || !ws) return;
    const what = this.blocker()?.kind === 'in-use' && (this.blocker() as { what: string }).what === 'agent-home' ? 'disk' : 'lock';
    const msg: ChannelMessage = what === 'disk' ? { type: 'release', disk: dataDiskName(me.id, ws.agent) } : { type: 'release', lock: lockName(me.id, ws.id) };
    const released = waitFor((m) => m.type === 'released', 15_000);
    broadcast(msg);
    await released;
    await this.launch(ws.name, { takeOver: true });
  }

  private async onChannel(m: ChannelMessage): Promise<void> {
    if (m.type === 'katalog-signed-in') return this.onSignedIn();
    const mine = (m.type === 'focus' || m.type === 'release') && ((m.lock && m.lock === this.lock?.name) || (m.type === 'release' && m.disk && m.disk === this.diskName && this.vm));
    if (!mine) return;
    if (m.type === 'focus') {
      window.focus();
      this.toasts.info(`Another tab asked for ${this.workspace()?.name}: it runs here.`);
      return;
    }
    if (m.type === 'release') {
      this.toasts.info(`${this.workspace()?.name} moved to another tab. Your files are stored in this browser.`);
      await this.stop();
      broadcast({ type: 'released', lock: m.lock, disk: m.disk });
    }
  }

  // ---- Katalog session (Decision 8) --------------------------------------------------------------------------

  /** Sign in again in a popup; /signin/done tells this tab, which re-attaches the tunnel. */
  openSignIn(): void {
    const w = window.open('/signin?returnTo=%2Fsignin%2Fdone', 'katalog-signin', 'popup,width=520,height=720');
    if (!w) this.toasts.error('The sign-in window was blocked. Allow pop-ups for this site, or sign in in another tab.');
  }

  private async onSignedIn(): Promise<void> {
    const before = this.session.me()?.id ?? null;
    await this.session.load();
    if (!this.tunnel || !this.vm) return;
    const r = await reattachTunnel(this.tunnel);
    if (r === 'other-user' || (before && this.session.me() && this.session.me()!.id !== before)) {
      await this.stop();
      this.blocker.set({ kind: 'signed-in-as-other' });
      return;
    }
    if (r === 'ok') this.toasts.success('Signed in again. The machine kept running.');
    await this.healthMonitor.checkKatalog();
  }

  // ---- terminals ---------------------------------------------------------------------------------------------

  /**
   * The agent terminal, or a new shell terminal ("Terminal", "Terminal 2", …) in `cwd` (a guest path; the workspace
   * folder by default). The agent always starts in the workspace folder: its AGENTS.md, CLAUDE.md and .mcp.json are
   * there (design.md, boot step 7).
   */
  async terminal(kind: 'agent' | 'shell', opts: { cwd?: string } = {}): Promise<MachineTerminal> {
    if (kind === 'agent') {
      const t = this.terminals().find((x) => x.kind === 'agent' && !x.ended);
      if (t) return t;
      const a = BROWSER_AGENTS[this.workspace()?.agent ?? ''];
      return this.spawnTerminal('agent', a?.title ?? 'Agent', agentCommand(a?.command ?? 'bash'), []);
    }
    const taken = new Set(this.terminals().filter((x) => x.kind === 'shell').map((x) => x.title));
    let n = 1;
    while (taken.has(shellTitle(n))) n++;
    return this.spawnTerminal('shell', shellTitle(n), 'bash', [], opts.cwd);
  }

  /** Close a terminal and drop it from the panel. */
  async closeTerminal(t: MachineTerminal): Promise<void> {
    await t.close();
    this.terminals.update((ts) => ts.filter((x) => x !== t));
  }

  private async spawnTerminal(kind: 'agent' | 'shell', title: string, file: string, args: string[], dir?: string): Promise<MachineTerminal> {
    if (!this.vm) throw new Error('The machine is not running.');
    const cwd = (kind === 'shell' && dir) || this.workspace()?.dir;
    // The agent starts through a shell: spawned directly, an executable without a `#!` line (or with a BOM before it)
    // fails with "Exec format error", where a shell falls back to running it as a script. `exec` keeps the pid, so
    // the exit status and signals are the agent's own; env and cwd are unchanged.
    const [f, a] = kind === 'agent' ? ['/bin/sh', ['-c', 'exec "$0" "$@"', file, ...args]] : [file, args];
    const pty = await this.vm.spawn(f, a, { cwd, env: this.env, cols: 120, rows: 30 });
    const decoder = new TextDecoder();
    const t = new Terminal(this.nextTerminalId++, kind, title, pty, cwd, (b) => {
      const text = decoder.decode(b, { stream: true });
      // The bridged CLI's words when the Katalog session ended (workbench-bridged-cli, exit 3 session_expired).
      if (text.includes('session in the browser ended')) this.healthMonitor.update({ katalog: 'signed-out' });
      if (kind === 'agent') this.readAgent(text);
    });
    this.terminals.update((ts) => (kind === 'agent' ? [t, ...ts.filter((x) => x.kind !== 'agent' || !x.ended)] : [...ts, t]));
    if (kind === 'agent') {
      this.agentExit.set(null);
      void t.exited.then((code) => {
        void this.checkAgentLogin();
        // Only the current agent terminal counts, and only while the machine runs (a stop closes it too).
        const current = this.terminals().find((x) => x.kind === 'agent');
        if (current === t && this.vm && this.state() === 'running') {
          this.agentExit.set({ code });
          this.log(`the agent stopped (exit ${code ?? 'signal'})\n`);
        }
      });
    }
    return t;
  }

  /** Close the agent terminal (if it still runs) and start a new one. */
  async restartAgent(): Promise<MachineTerminal> {
    const t = this.terminals().find((x) => x.kind === 'agent' && !x.ended);
    if (t) await this.closeTerminal(t);
    this.terminals.update((ts) => ts.filter((x) => x.kind !== 'agent' || !x.ended));
    this.agentExit.set(null);
    return this.terminal('agent');
  }

  /**
   * "Sign out of Claude Code in this browser": stop the agent, delete its credentials from its home on this browser's
   * agent disk (the account record in .claude.json is moved aside), then start it again at its sign-in.
   */
  async signOutAgent(): Promise<void> {
    if (!this.vm) return;
    const t = this.terminals().find((x) => x.kind === 'agent' && !x.ended);
    if (t) await this.closeTerminal(t);
    await this.vm.exec('sh', ['-c', AGENT_SIGN_OUT], { env: this.env });
    this.stopLoginPoll();
    this.agentText = '';
    this.signInFromOpen = false;
    this.agentSignIn.set({ state: 'unknown', url: null });
    this.agentLoggedIn.set(false);
    await this.restartAgent();
  }

  /** Read the agent's binary and toolchains ahead while online (WARM_SCRIPT). */
  private async warm(gen: number): Promise<void> {
    if (!this.vm || gen !== this.generation) return;
    const s = performance.now();
    try {
      await this.vm.exec('sh', ['-c', WARM_SCRIPT], { env: this.env });
      if (gen === this.generation) this.warmed.set(true);
      if (gen === this.generation) this.log(`read the agent and tools ahead in ${((performance.now() - s) / 1000).toFixed(1)} s (they keep working offline)\n`);
    } catch {
      // the machine stopped meanwhile
    }
  }

  /** Types into the agent's prompt; never presses Enter. */
  typeIntoAgent(text: string): void {
    this.terminals().find((t) => t.kind === 'agent' && !t.ended)?.write(text);
  }

  /** Claude Code's sign-in, read from its output (ux.html § 4): the OAuth URL (also inside OSC 8), then "Login successful". */
  private readAgent(text: string): void {
    this.agentText = (this.agentText + text).slice(-16_384);
    const url = this.signInFromOpen ? undefined : codeFlowSignInUrl(this.agentText);
    if (url && this.agentSignIn().url !== url && this.agentSignIn().state !== 'connected') this.signInUrl(url);
    // eslint-disable-next-line no-control-regex
    const plain = this.agentText.replace(/\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)/g, '');
    if (/Login\s*successful/i.test(plain.replace(/\s+/g, '')) && this.agentSignIn().state === 'url') this.agentConnected();
  }

  /**
   * The agent printed (or opened) its sign-in URL. Its output alone is not a reliable signal for the end of the
   * sign-in (a full-screen TUI redraws in pieces), so the credentials in the agent's home are polled while the
   * strip shows, and checked again when the agent exits and when the tab gets focus.
   */
  private signInUrl(url: string): void {
    this.agentSignIn.set({ state: 'url', url });
    if (this.loginTimer) return;
    this.loginTimer = setInterval(() => void this.checkAgentLogin(), LOGIN_POLL_MS);
  }

  /** Reads whether the agent's home holds a login (agentLoggedIn). */
  async refreshAgentLogin(): Promise<void> {
    if (!this.vm) return;
    try {
      const r = await this.vm.exec('sh', ['-c', AGENT_LOGIN_CHECK], { env: this.env });
      if (this.agentSignIn().state !== 'connected') this.agentLoggedIn.set(r.exitCode === 0);
    } catch {
      // the machine stopped meanwhile
    }
  }

  private agentConnected(): void {
    this.agentLoggedIn.set(true);
    this.agentSignIn.set({ state: 'connected', url: null });
    this.agentText = '';
    this.signInFromOpen = false;
    this.stopLoginPoll();
  }

  private stopLoginPoll(): void {
    if (this.loginTimer) clearInterval(this.loginTimer);
    this.loginTimer = null;
  }

  /** While a sign-in is pending: does the agent's home hold a login now? */
  async checkAgentLogin(): Promise<void> {
    if (!this.vm || this.agentSignIn().state !== 'url' || this.loginChecking) return;
    this.loginChecking = true;
    try {
      const r = await this.vm.exec('sh', ['-c', AGENT_LOGIN_CHECK], { env: this.env });
      if (r.exitCode === 0 && this.agentSignIn().state === 'url') this.agentConnected();
    } catch {
      // the machine stopped meanwhile
    } finally {
      this.loginChecking = false;
    }
  }

  private xdgOpen(url: string | undefined): number {
    if (!url) return 1;
    // The local-callback sign-in is not offered: it cannot work from the learner's browser (isLocalCallbackSignIn). Its
    // code-flow twin is the strip's link: exact, where the printed one may come wrapped (UAT round 2, finding A).
    if (isLocalCallbackSignIn(url)) {
      const code = codeFlowOf(url);
      if (code && this.agentSignIn().state !== 'connected') {
        this.signInFromOpen = true;
        this.signInUrl(code);
      }
      return 0;
    }
    if (SIGN_IN_URL_ONLY.test(url) && this.agentSignIn().state !== 'connected') {
      this.signInFromOpen = true;
      this.signInUrl(url);
    }
    this.openUrl.next(url);
    return 0;
  }

  // ---- running programs --------------------------------------------------------------------------------------

  async exec(file: string, args: string[], opts: { cwd?: string } = {}): Promise<ExecResult> {
    if (!this.vm) throw new Error('The machine is not running.');
    const r = await this.vm.exec(file, args, { cwd: opts.cwd, env: this.env });
    const out = { stdout: r.stdout, stderr: r.stderr, exitCode: r.exitCode ?? -1 };
    if (out.exitCode === EXIT_SESSION_EXPIRED && file === 'katalog') this.healthMonitor.update({ katalog: 'signed-out' });
    if (/session_expired/.test(out.stderr)) this.healthMonitor.update({ katalog: 'signed-out' });
    return out;
  }

  /**
   * Commit and push (design.md Decision 7): every change, or only `paths` (the commit dialog's ticked files); `paths`
   * empty pushes the commits already made. Throws with git's words on failure.
   */
  async commitAndPush(repoPath: string, message: string, paths?: string[]): Promise<void> {
    const add = paths === undefined ? 'git add -A' : paths.length ? 'git add -A -- "$@"' : 'true';
    const commit = paths?.length === 0 ? 'true' : '{ git diff --cached --quiet || git commit -q -m "$m"; }';
    const script = `m="$1"; shift; ${add} && ${commit} && git push -q 2>&1`;
    const r = await this.exec('sh', ['-c', script, 'sh', message, ...(paths ?? [])], { cwd: repoPath });
    this.pullRefused.delete(repoPath);
    await this.refreshRepos();
    if (r.exitCode !== 0) throw new Error((r.stdout + r.stderr).trim() || `git exited with ${r.exitCode}`);
  }

  /** Fast-forward every repository from Katalog (the Sync view's ⟳). */
  async pull(): Promise<void> {
    for (const repo of await this.discoverRepos()) {
      const p = await this.exec('git', ['-C', repo.path, 'pull', '--ff-only', '--quiet'], {});
      if (p.exitCode === 0) this.pullRefused.delete(repo.path);
      else this.pullRefused.add(repo.path);
    }
    await this.refreshRepos();
  }

  /** Write a file from the editor into /work (the guest sees it within a second). `path` is inside /work. */
  writeFile(path: string, text: string): void {
    const fs = this.files;
    if (!fs) return;
    const mode = fs.stat(path)?.mode;
    fs.writeFile(path, new TextEncoder().encode(text), mode === undefined ? undefined : { mode });
    this.mirror?.mark(path);
    this.fileChanges.next({ path, type: 'write', by: 'page' });
    this.scheduleRepoRefresh();
  }

  /** Store the /work mirror now (before leaving, a handover, a reload). */
  async flush(): Promise<void> {
    await this.mirror?.flush();
  }

  // ---- sync state --------------------------------------------------------------------------------------------

  /** The workspace clone and every attempt checkout under /work (MemoryFs paths are /work-relative). */
  private async discoverRepos(): Promise<{ path: string; kind: RepoState['kind'] }[]> {
    const ws = this.workspace();
    const fs = this.files;
    if (!ws || !fs) return [];
    const rel = (p: string) => p.slice('/work'.length);
    const out: { path: string; kind: RepoState['kind'] }[] = [];
    if (fs.exists(`${rel(ws.dir)}/.git`)) out.push({ path: ws.dir, kind: 'workspace' });
    const attempts = ws.dir.replace(/\/workspaces\/[^/]+$/, '/attempts');
    if (fs.stat(rel(attempts))?.type === 'dir') {
      for (const n of fs.list(rel(attempts)).sort()) if (fs.exists(`${rel(attempts)}/${n}/.git`)) out.push({ path: `${attempts}/${n}`, kind: 'attempt' });
    }
    return out;
  }

  private scheduleRepoRefresh(): void {
    if (this.repoTimer) clearTimeout(this.repoTimer);
    this.repoTimer = setTimeout(() => {
      this.repoTimer = null;
      if (this.state() === 'running') void this.refreshRepos();
    }, 2000);
  }

  /** `git status --porcelain=v2 --branch` in every repository; --no-optional-locks so it writes nothing itself. */
  refreshRepos(): Promise<void> {
    if (this.refreshing) {
      this.refreshAgain = true;
      return this.refreshing;
    }
    this.refreshing = (async () => {
      const repos: RepoState[] = [];
      for (const r of await this.discoverRepos()) {
        if (!this.vm) return;
        const s = await this.exec('git', ['--no-optional-locks', '-C', r.path, 'status', '--porcelain=v2', '--branch'], {});
        if (s.exitCode !== 0) continue;
        repos.push(repoState(r.path, r.kind, parsePorcelainV2(s.stdout), this.pullRefused.has(r.path)));
      }
      this.repos.set(repos);
      const fresh = repos.filter((x) => x.kind === 'attempt' && !this.knownAttempts.has(x.path));
      for (const x of repos) this.knownAttempts.add(x.path);
      if (fresh.length) void this.checkTools();
      const me = this.session.me();
      const ws = this.workspace();
      if (me && ws) this.device.setLocalCopySummary(me.id, ws.id, { place: worstPlace(repos), text: describeUnpushed(repos.filter((x) => x.place !== 'katalog')), at: new Date().toISOString() });
    })()
      .catch(() => undefined)
      .finally(() => {
        this.refreshing = null;
        if (this.refreshAgain) {
          this.refreshAgain = false;
          void this.refreshRepos();
        }
      });
    return this.refreshing;
  }

  // ---- misc --------------------------------------------------------------------------------------------------

  private startMemoryPoll(): void {
    const poll = async () => {
      try {
        const r = await this.exec('cat', ['/proc/meminfo']);
        const kb = (k: string) => Number(new RegExp(`^${k}:\\s+(\\d+)`, 'm').exec(r.stdout)?.[1] ?? 0);
        const total = kb('MemTotal');
        if (total) this.memory.set({ usedMiB: Math.round((total - kb('MemAvailable')) / 1024), totalMiB: Math.round(total / 1024) });
      } catch {
        // the machine is going away
      }
    };
    void poll();
    this.memoryTimer = setInterval(() => void poll(), 15_000);
  }

  private onKernelLog(m: string): void {
    this.log(`${m}\n`);
    if (relayDownLine(m)) {
      this.healthMonitor.update({ relay: 'down' });
      void this.healthMonitor.checkRelay().then(() => {
        // The ping may answer while the tunnel itself was refused (401/403/429 at the upgrade): keep it down then.
        if (relayDownLine(m) && /unavailable/.test(m)) this.healthMonitor.update({ relay: 'down' });
      });
    } else if (relayUpLine(m)) {
      this.healthMonitor.update({ relay: 'up', online: true });
    }
  }

  private log(text: string): void {
    if (!text) return;
    this.console.update((c) => {
      const next = c + text;
      return next.length > CONSOLE_MAX ? next.slice(next.length - CONSOLE_MAX) : next;
    });
  }

  private step(id: BootStepId, patch: Partial<BootStep>): void {
    this.steps.update((ss) => ss.map((s) => (s.id === id ? { ...s, ...patch } : s)));
  }

  private setStepLabel(id: BootStepId, label: string): void {
    this.step(id, { label });
  }
}
