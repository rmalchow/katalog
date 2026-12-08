// The page API of the browser workbench (workbench-machine design.md Decision 2). Components consume only these
// types and MachineSession; nothing here imports unkernel, Monaco or xterm.js.

export type MachineState = 'idle' | 'starting' | 'running' | 'stopping' | 'stopped' | 'crashed';

export type BootStepId = 'download' | 'kernel' | 'workspace' | 'attempt' | 'agent';

export interface BootStep {
  id: BootStepId;
  label: string;
  state: 'pending' | 'active' | 'done' | 'cached' | 'failed';
  progress?: { done: number; total: number };
  /** A longer step says so ("taking long…"); a failed step says why. */
  hint?: string;
  /** Seconds the step took, once done. */
  seconds?: number;
}

/** Where a repository's work is (ux.html "three places"): on Katalog, only in this browser, or in conflict. */
export type RepoPlace = 'katalog' | 'browser' | 'conflict';

export interface RepoState {
  /** Guest path, e.g. /work/katalog.localhost/bob/attempts/go-worker-pool-1. */
  path: string;
  kind: 'workspace' | 'attempt';
  name: string;
  place: RepoPlace;
  ahead: number;
  behind: number;
  branch: string | null;
  changed: { path: string; code: string }[];
}

export interface Health {
  online: boolean;
  relay: 'up' | 'down' | 'unknown';
  katalog: 'up' | 'down' | 'signed-out';
}

export interface MachineWorkspace {
  id: string;
  owner: string;
  name: string;
  /** `owner/name` of the workspace's agent definition, e.g. `katalog/claude-code`. */
  agent: string;
  /** Guest path of the workspace clone. */
  dir: string;
  /** What the learner wants to achieve (the Kata view's picker searches for it); '' when unset. */
  objective?: string;
}

/**
 * Why the machine is not running, for the blocking cards of ux.html § 8. `null` while nothing blocks.
 * - `in-use`: another tab of this browser runs this workspace (Web Lock), or holds the agent's home disk.
 * - `version`: the image index was built for another unkernel version.
 * - `unsupported`: this browser cannot run the machine.
 * - `outdated`: the workspace has newer templates; the learner decides before setup.
 * - `failed`: boot failed; `message` says where.
 * - `signed-in-as-other`: the popup signed in as another Katalog user; the machine was stopped.
 */
export type Blocker =
  | { kind: 'in-use'; what: 'workspace' | 'agent-home' }
  | { kind: 'version'; index: string; bundled: string }
  | { kind: 'unsupported'; reason: string }
  | { kind: 'outdated' }
  | { kind: 'failed'; message: string }
  | { kind: 'signed-in-as-other' };

/** Claude Code's own sign-in, as read from the agent terminal's output (ux.html § 4). */
export interface AgentSignIn {
  state: 'unknown' | 'url' | 'connected';
  url: string | null;
}

/** A terminal running in the machine. It lives in MachineSession, so it survives the workbench page. */
export interface MachineTerminal {
  readonly id: number;
  readonly kind: 'agent' | 'shell';
  readonly title: string;
  /** Guest path it started in, or was moved to by a `cd` the page typed. */
  cwd: string | undefined;
  /** Everything it printed so far (capped), to replay into a fresh xterm.js. */
  history(): Uint8Array[];
  /** Output from now on; returns the unsubscribe function. */
  subscribe(listener: (bytes: Uint8Array) => void): () => void;
  write(data: string | Uint8Array): void;
  resize(cols: number, rows: number): void;
  close(): Promise<void>;
  /** Settles with the exit status when the program ended (null: signal or lost). */
  readonly exited: Promise<number | null>;
  /** Whether it already ended. */
  readonly ended: boolean;
}

export interface FileChange {
  /** Path inside /work, starting with "/". */
  path: string;
  type: string;
  by: 'guest' | 'page';
  /** rename: the new path. */
  to?: string;
}

export interface ExecResult {
  stdout: string;
  stderr: string;
  exitCode: number;
}
