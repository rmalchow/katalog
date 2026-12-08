// workbench-machine task 3.9: the workbench's components against a faked MachineSession (no unkernel, no VM).
import { NO_ERRORS_SCHEMA, computed, signal, type Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Subject } from 'rxjs';
import { MachineSession, codeFlowOf, codeFlowSignInUrl, isLocalCallbackSignIn, shellTitle, type RepoRecovery } from './machine/machine-session';
import { WorkbenchKata } from './kata/workbench-kata';
import type { Health, RepoState } from './machine/types';
import type { ToolsNotice } from './machine/layers';
import { WorkbenchNotices } from './notices';
import { StatusBar } from './status-bar';
import { SyncView } from './views/sync-view';
import { FilesView } from './views/files-view';
import { TerminalPanel } from './terminal/terminal-panel';
import { TerminalView } from './terminal/terminal-view';
import { WorkbenchUi, isNewTerminalKey, shownPath } from './workbench-ui';

function fakeMachine() {
  const repos = signal<RepoState[]>([]);
  return {
    state: signal('running'),
    workspace: signal({ id: 'w1', owner: 'bob', name: 'my-ws', agent: 'katalog/claude-code', dir: '/work/x/bob/workspaces/my-ws' }),
    health: signal<Health>({ online: true, relay: 'up', katalog: 'up' }),
    persisted: signal<boolean | null>(true),
    storageFull: signal(false),
    recovered: signal<RepoRecovery[] | null>(null),
    tools: signal<ToolsNotice | null>(null),
    repos,
    cpus: signal(4),
    memory: signal({ usedMiB: 512, totalMiB: 2048 }),
    agentSignIn: signal({ state: 'unknown', url: null as string | null }),
    agentLoggedIn: signal<boolean | null>(null),
    agentExit: signal<{ code: number | null } | null>(null),
    warmed: signal(false),
    terminals: signal<{ kind: string }[]>([{ kind: 'agent' }]),
    restartAgent: vi.fn(),
    signOutAgent: vi.fn(),
    agentTitle: computed(() => 'Claude Code'),
    fileChanges: new Subject(),
    openUrl: new Subject<string>(),
    publicUrl: computed(() => location.origin),
    running: computed(() => true),
    openSignIn: vi.fn(),
    restartWithTools: vi.fn(),
    commitAndPush: vi.fn().mockResolvedValue(undefined),
    pull: vi.fn().mockResolvedValue(undefined),
    typeIntoAgent: vi.fn(),
    terminal: vi.fn(),
    closeTerminal: vi.fn(),
  };
}

const repo = (over: Partial<RepoState>): RepoState => ({
  path: '/work/x/bob/workspaces/my-ws', kind: 'workspace', name: 'my-ws', place: 'katalog', ahead: 0, behind: 0, branch: 'main', changed: [], ...over,
});

let m = fakeMachine();
const current = signal<{ kata: { languages?: string[]; tools?: string[] } } | null>(null);
function setup<T>(c: Type<T>) {
  m = fakeMachine();
  current.set(null);
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]), provideHttpClient(), provideHttpClientTesting(),
      { provide: MachineSession, useValue: m },
      { provide: WorkbenchKata, useValue: { current } },
    ],
  });
  const f = TestBed.createComponent(c);
  f.detectChanges();
  return f;
}
const text = (f: { nativeElement: HTMLElement }) => f.nativeElement.textContent ?? '';
const q = (f: { nativeElement: HTMLElement }, s: string) => f.nativeElement.querySelector(s) as HTMLElement | null;

describe('workbench notices', () => {
  it('show nothing while all is well and storage is persistent', () => {
    const f = setup(WorkbenchNotices);
    expect(q(f, 'kt-notice')).toBeNull();
  });
  it('offline wins over the other health strips', () => {
    const f = setup(WorkbenchNotices);
    m.health.set({ online: false, relay: 'down', katalog: 'signed-out' });
    f.detectChanges();
    expect(q(f, '[data-testid="notice-offline"]')).not.toBeNull();
    expect(q(f, '[data-testid="notice-signed-out"]')).toBeNull();
  });
  it('signed out offers the sign-in popup', () => {
    const f = setup(WorkbenchNotices);
    m.health.set({ online: true, relay: 'up', katalog: 'signed-out' });
    f.detectChanges();
    (q(f, '[data-testid="notice-signed-out"] button') as HTMLButtonElement).click();
    expect(m.openSignIn).toHaveBeenCalled();
  });
  it('relay down and Katalog down', () => {
    const f = setup(WorkbenchNotices);
    m.health.set({ online: true, relay: 'down', katalog: 'up' });
    f.detectChanges();
    expect(text(f)).toContain("The machine's network is down");
    m.health.set({ online: true, relay: 'up', katalog: 'down' });
    f.detectChanges();
    expect(q(f, '[data-testid="notice-katalog"]')).not.toBeNull();
  });
  it('missing tools: restart with the layer, or the CLI for the current attempt\'s unsupported language', () => {
    const f = setup(WorkbenchNotices);
    m.tools.set({ add: [{ name: 'python', size: 60 * 1024 * 1024, provides: ['python'] }], unsupported: ['rust'] });
    f.detectChanges();
    const restart = q(f, '[data-testid="notice-tools"] button') as HTMLButtonElement;
    expect(restart.textContent).toContain('Restart with Python tools (+60 MB)');
    restart.click();
    expect(m.restartWithTools).toHaveBeenCalled();
    // Rust is another attempt's language: not shown while a Go attempt is current.
    current.set({ kata: { languages: ['go'] } });
    f.detectChanges();
    expect(q(f, '[data-testid="notice-unsupported"]')).toBeNull();
    current.set({ kata: { languages: ['rust'] } });
    f.detectChanges();
    expect(q(f, '[data-testid="notices-more"]')?.textContent).toContain('+1 more notice');
    (q(f, '[data-testid="notices-more"]') as HTMLButtonElement).click();
    f.detectChanges();
    expect(text(f)).toContain("Rust can't run in the browser yet");
  });
  it('one notice at a time: the others behind "N more"', () => {
    const f = setup(WorkbenchNotices);
    m.health.set({ online: false, relay: 'down', katalog: 'up' });
    m.persisted.set(false);
    m.storageFull.set(true);
    f.detectChanges();
    expect(f.nativeElement.querySelectorAll('kt-notice').length).toBe(1);
    expect(q(f, '[data-testid="notice-offline"]')?.textContent).toContain('the editor, terminals');
    (q(f, '[data-testid="notices-more"]') as HTMLButtonElement).click();
    f.detectChanges();
    expect(f.nativeElement.querySelectorAll('kt-notice').length).toBe(3);
  });
  it('the agent stopped: says so and offers a restart', () => {
    const f = setup(WorkbenchNotices);
    m.agentExit.set({ code: 135 });
    f.detectChanges();
    expect(q(f, '[data-testid="notice-agent-stopped"]')?.textContent).toContain('Claude Code stopped (exit 135)');
    (q(f, '[data-testid="restart-agent"]') as HTMLButtonElement).click();
    expect(m.restartAgent).toHaveBeenCalled();
  });
  it('storage that may be evicted', () => {
    const f = setup(WorkbenchNotices);
    m.persisted.set(false);
    f.detectChanges();
    expect(text(f)).toContain('Your browser may delete');
  });

  it('a repository put back after a restore: which one, from when, and OK dismisses it', () => {
    const f = setup(WorkbenchNotices);
    const newest = new Date(2026, 11, 7, 14, 3, 11).getTime();
    m.recovered.set([
      { name: 'go-worker-pool-1', path: '/work/h/bob/attempts/go-worker-pool-1', at: newest - 40_000, newest },
      { name: 'go-practice', path: '/work/h/bob/workspaces/go-practice', at: null, newest },
    ]);
    f.detectChanges();
    const n = q(f, '[data-testid="notice-recovered"]');
    expect(n?.textContent).toContain('go-worker-pool-1 was damaged');
    expect(n?.textContent).toContain('(40 s before the newest copy)');
    expect(n?.textContent).toContain('go-practice is damaged and no earlier copy is intact');
    (q(f, '[data-testid="dismiss-recovered"]') as HTMLElement).click();
    f.detectChanges();
    expect(q(f, '[data-testid="notice-recovered"]')).toBeNull();
  });
});

describe('sync view', () => {
  it('one card per repository with its place; Commit & push commits with the message', async () => {
    const f = setup(SyncView);
    m.repos.set([
      repo({ place: 'browser', changed: [{ code: '.M', path: 'CLAUDE.md' }] as RepoState['changed'] }),
      repo({ path: '/work/x/bob/attempts/k-1', kind: 'attempt', name: 'k-1' }),
    ]);
    f.detectChanges();
    expect(q(f, '[data-repo="my-ws"]')?.textContent).toContain('not on Katalog');
    expect(q(f, '[data-repo="k-1"]')?.textContent).toContain('on Katalog');
    (q(f, '[data-repo="my-ws"] button') as HTMLButtonElement).click();
    f.detectChanges();
    await f.whenStable();
    const input = document.querySelector('[data-testid="commit-message"]') as HTMLInputElement;
    input.value = 'my message';
    input.dispatchEvent(new Event('input'));
    f.detectChanges();
    const buttons = [...document.querySelectorAll('.cdk-overlay-container button')] as HTMLButtonElement[];
    buttons.find((b) => b.textContent?.includes('Commit'))!.click();
    await f.whenStable();
    expect(m.commitAndPush).toHaveBeenCalledWith('/work/x/bob/workspaces/my-ws', 'my message', undefined);
  });
  it('the commit dialog lists the files, new ones too; only the ticked ones are committed', async () => {
    const f = setup(SyncView);
    m.repos.set([
      repo({ place: 'browser', changed: [{ code: '.M', path: 'main.go' }, { code: '??', path: 'notes.txt' }] as RepoState['changed'] }),
    ]);
    f.detectChanges();
    (q(f, '[data-repo="my-ws"] button') as HTMLButtonElement).click();
    f.detectChanges();
    await f.whenStable();
    const files = document.querySelector('[data-testid="commit-files"]') as HTMLElement;
    expect(files.textContent).toContain('notes.txt');
    expect(files.textContent).toContain('new');
    const boxes = [...files.querySelectorAll('input[type="checkbox"]')] as HTMLInputElement[];
    expect(boxes.map((b) => b.checked)).toEqual([true, true]);
    boxes[1].click();
    f.detectChanges();
    const buttons = [...document.querySelectorAll('.cdk-overlay-container button')] as HTMLButtonElement[];
    buttons.find((b) => b.textContent?.includes('Commit'))!.click();
    await f.whenStable();
    expect(m.commitAndPush).toHaveBeenCalledWith('/work/x/bob/workspaces/my-ws', 'Update main.go, notes.txt', ['main.go']);
  });
  it('only commits to push: a plain Push, no message asked (UAT round 2, finding 6)', async () => {
    const f = setup(SyncView);
    m.repos.set([repo({ place: 'browser', ahead: 1 })]);
    f.detectChanges();
    const push = q(f, '[data-testid="push-only"]') as HTMLButtonElement;
    expect(push.textContent).toContain('Push');
    expect(text(f)).not.toContain('Commit & push');
    push.click();
    await f.whenStable();
    expect(m.commitAndPush).toHaveBeenCalledWith('/work/x/bob/workspaces/my-ws', '', []);
  });
  it('a conflict asks the agent to merge', () => {
    const f = setup(SyncView);
    m.repos.set([repo({ place: 'conflict' })]);
    f.detectChanges();
    (q(f, '[data-repo="my-ws"] button') as HTMLButtonElement).click();
    expect(m.typeIntoAgent).toHaveBeenCalled();
  });
});

describe('status bar', () => {
  it('summarizes the worst sync state and the health dots', () => {
    const f = setup(StatusBar);
    expect(q(f, '[data-testid="sync-status"]')?.textContent).toContain('Everything on Katalog');
    m.repos.set([repo({ place: 'browser', ahead: 2 })]);
    m.health.set({ online: true, relay: 'down', katalog: 'up' });
    f.detectChanges();
    expect(q(f, '[data-testid="sync-status"]')?.textContent).toContain('my-ws: 2 commits not on Katalog');
    expect(q(f, '[data-testid="relay-dot"]')?.classList).toContain('off');
    expect(q(f, '[data-testid="katalog-dot"]')?.classList).not.toContain('off');
  });
  it('shows a pending agent sign-in, and a stopped agent, in the menu\'s accessible name', () => {
    const f = setup(StatusBar);
    m.agentSignIn.set({ state: 'url', url: 'https://claude.ai/oauth/authorize?x' });
    f.detectChanges();
    expect(text(f)).toContain('Claude Code: not signed in');
    m.agentExit.set({ code: 135 });
    f.detectChanges();
    expect(text(f)).toContain('Claude Code: stopped');
  });
  it('signed out of Katalog: no green Katalog dot, no "Everything on Katalog"', () => {
    const f = setup(StatusBar);
    m.health.set({ online: true, relay: 'up', katalog: 'signed-out' });
    f.detectChanges();
    expect(q(f, '[data-testid="katalog-dot"]')?.classList).toContain('off');
    expect(q(f, '[data-testid="sync-status"]')?.textContent).not.toContain('Everything on Katalog');
    // UAT round 2, B: it says why, offers the sign-in, and does not claim "nothing to push".
    expect(q(f, '[data-testid="sync-status"]')?.textContent).toContain('Signed out of Katalog');
    expect(text(f)).not.toContain('Nothing to push');
    expect(text(f)).not.toContain('not reachable');
    (q(f, '[data-testid="status-sign-in"]') as HTMLButtonElement).click();
    expect(m.openSignIn).toHaveBeenCalled();
    m.repos.set([repo({ place: 'browser', ahead: 1 })]);
    f.detectChanges();
    expect(q(f, '[data-testid="sync-status"]')?.textContent).toContain('my-ws: 1 commit not on Katalog · Signed out of Katalog');
  });
});

describe('Claude Code sign-in URLs', () => {
  const local = 'https://claude.ai/oauth/authorize?code=true&client_id=x&redirect_uri=http%3A%2F%2Flocalhost%3A45123%2Fcallback&state=s';
  const code = 'https://claude.ai/oauth/authorize?code=true&client_id=x&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback&code_challenge=Fz2d1q3kq0Xv2hS5n1oQm0B3cXw8Ykq3n0QJb2zT4aE&state=s';
  // The shapes Claude Code 2.1.337 builds (its binary: CLAUDE_AI_AUTHORIZE_URL "https://claude.com/cai/oauth/authorize").
  const params = (redirect: string) =>
    'code=true&client_id=9d1c250a-e61b-44d9-88ed-5944d1962f5e&response_type=code&redirect_uri=' + encodeURIComponent(redirect) +
    '&scope=org%3Acreate_api_key+user%3Aprofile+user%3Ainference+user%3Asessions%3Aclaude_code+user%3Amcp_servers' +
    '&code_challenge=Fz2d1q3kq0Xv2hS5n1oQm0B3cXw8Ykq3n0QJb2zT4aE&code_challenge_method=S256&state=Qm9vbGVhbi1zdGF0ZS12YWx1ZQ';
  const cai = (redirect: string) => `https://claude.com/cai/oauth/authorize?${params(redirect)}`;
  it('tells the local-callback flow from the code flow', () => {
    expect(isLocalCallbackSignIn(local)).toBe(true);
    expect(isLocalCallbackSignIn(code)).toBe(false);
    expect(isLocalCallbackSignIn('https://example.com/?redirect_uri=http://localhost/')).toBe(false);
  });
  it('knows every host and path prefix of Claude\'s and Anthropic\'s sign-in', () => {
    for (const host of ['https://claude.com/cai', 'https://claude.ai', 'https://platform.claude.com', 'https://console.anthropic.com', 'https://claude.com']) {
      expect(isLocalCallbackSignIn(`${host}/oauth/authorize?${params('http://localhost:39401/callback')}`), host).toBe(true);
      expect(isLocalCallbackSignIn(`${host}/oauth/authorize?${params('http://127.0.0.1:39401/callback')}`), host).toBe(true);
      expect(isLocalCallbackSignIn(`${host}/oauth/authorize?${params('https://platform.claude.com/oauth/code/callback')}`), host).toBe(false);
    }
    expect(isLocalCallbackSignIn(`https://claude.com.evil.example/oauth/authorize?${params('http://localhost:1/callback')}`)).toBe(false);
    expect(isLocalCallbackSignIn(`https://claude.com/cai/settings?${params('http://localhost:1/callback')}`)).toBe(false);
    expect(isLocalCallbackSignIn(`https://evil.example/?u=${cai('http://localhost:1/callback')}`)).toBe(false);
  });
  it('turns the local-callback URL into its code-flow twin', () => {
    const twin = codeFlowOf(cai('http://localhost:39401/callback'))!;
    const u = new URL(twin);
    expect(u.origin + u.pathname).toBe('https://claude.com/cai/oauth/authorize');
    expect(u.searchParams.get('redirect_uri')).toBe('https://platform.claude.com/oauth/code/callback');
    expect(u.searchParams.get('state')).toBe('Qm9vbGVhbi1zdGF0ZS12YWx1ZQ');
    expect(u.searchParams.get('code_challenge')).toBe('Fz2d1q3kq0Xv2hS5n1oQm0B3cXw8Ykq3n0QJb2zT4aE');
    expect(isLocalCallbackSignIn(twin)).toBe(false);
    expect(codeFlowOf(cai('https://platform.claude.com/oauth/code/callback'))).toBeUndefined();
  });
  it('takes the code-flow URL from the agent\'s output, never the local one, nor a wrapped piece', () => {
    expect(codeFlowSignInUrl(`Opening ${local}\r\nBrowser didn't open? Use the url below\r\n${code}\r\n`)).toBe(code);
    expect(codeFlowSignInUrl(`Opening ${local}\r\n`)).toBeUndefined();
    const manual = cai('https://platform.claude.com/oauth/code/callback');
    expect(codeFlowSignInUrl(`Browser didn't open? Use the URL below to sign in\r\n\x1b]8;;${manual}\x07${manual.slice(0, 118)}\x1b]8;;\x07`)).toBe(manual);
    expect(codeFlowSignInUrl(`Use the URL below to sign in\r\n${manual.slice(0, 118)}\r\n${manual.slice(118)}`)).toBeUndefined();
    // 2.1.337 prints it shortened (its Okt(): scopes and client as base64url bits, then the 43-character challenge).
    const short = 'https://claude.ai/oauth/authorize?z-LlSudKYptEwQn8N6ggwY3EbwQmU5IH2JvyG-4KjY_R8';
    expect(codeFlowSignInUrl(`Browser didn't open? Use the URL below to sign in\r\n\x1b[4m${short}\x1b[24m\r\n`)).toBe(short);
    expect(codeFlowSignInUrl(`\r\n${short.slice(0, 60)}\r\n`)).toBeUndefined();
  });
});

describe('the current kata and a plain shell (UAT round 3)', () => {
  /** A MemoryFs over a few paths (files; folders implied). */
  function fakeFs(files: string[]) {
    const dirs = new Set<string>();
    for (const f of files) for (let p = f.slice(0, f.lastIndexOf('/')); p; p = p.slice(0, p.lastIndexOf('/'))) dirs.add(p);
    return {
      list: (d: string) => [...new Set([...files, ...dirs].filter((p) => p.startsWith(`${d}/`)).map((p) => p.slice(d.length + 1).split('/')[0]))],
      stat: (p: string) => (files.includes(p) ? { type: 'file', size: 10 } : dirs.has(p) ? { type: 'dir' } : null),
      readlink: () => '',
      exists: (p: string) => files.includes(p) || dirs.has(p),
    };
  }
  const ATTEMPT = '/x/bob/attempts/go-worker-pool-1';

  function fakeShell(id: number, cwd = '/work/x/bob/workspaces/my-ws') {
    return { id, kind: 'shell', title: 'Terminal', cwd, ended: false, history: () => [new Uint8Array([36])], subscribe: () => () => undefined, write: vi.fn() };
  }

  it('paths read from the attempt or workspace folder on; Ctrl+Shift+` by key position; shells are "Terminal", "Terminal 2"', () => {
    expect(shownPath('/katalog.localhost/bob/attempts/go-worker-pool-1/pool.go')).toBe('go-worker-pool-1/pool.go');
    expect(shownPath('/katalog.localhost/bob/workspaces/go-practice/AGENTS.md')).toBe('go-practice/AGENTS.md');
    expect(shownPath('/elsewhere/a.txt')).toBe('/elsewhere/a.txt');
    const k = { ctrlKey: true, shiftKey: true, altKey: false, metaKey: false, code: 'Backquote' };
    expect(isNewTerminalKey(k)).toBe(true);
    expect(isNewTerminalKey({ ...k, shiftKey: false })).toBe(false);
    expect(isNewTerminalKey({ ...k, code: 'KeyT' })).toBe(false);
    expect([shellTitle(1), shellTitle(2)]).toEqual(['Terminal', 'Terminal 2']);
  });

  it('the Files view puts the current attempt on top, the workspace folded below', () => {
    const f = TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: MachineSession, useValue: (m = fakeMachine()) }, { provide: WorkbenchKata, useValue: { current } }],
    });
    (m as unknown as { files: unknown }).files = fakeFs([`${ATTEMPT}/README.md`, `${ATTEMPT}/pool.go`, '/x/bob/workspaces/my-ws/AGENTS.md']);
    f.inject(WorkbenchUi).attemptDir.set(ATTEMPT);
    const c = TestBed.createComponent(FilesView);
    c.detectChanges();
    const top = q(c, '[data-testid="files-attempt"]')!;
    expect(top.getAttribute('data-attempt')).toBe('go-worker-pool-1');
    expect(top.querySelector('[data-path="pool.go"]')).not.toBeNull();
    expect(top.querySelector('[data-path="README.md"]')).not.toBeNull();
    const ws = q(c, '[data-testid="files-workspace"]') as HTMLDetailsElement;
    expect(ws.open).toBe(false);
    expect(ws.textContent).toContain('Workspace · my-ws');
    // A click opens the file by its /work path.
    (top.querySelector('[data-path="pool.go"]') as HTMLElement).click();
    expect(f.inject(WorkbenchUi).active()).toBe(`${ATTEMPT}/pool.go`);
  });

  it('a new shell starts in the current attempt; reveal opens the instructions and moves only an untouched shell there', async () => {
    m = fakeMachine();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: MachineSession, useValue: m }] });
    const ui = TestBed.inject(WorkbenchUi);
    const shell = fakeShell(7);
    m.terminal.mockResolvedValue(shell);
    ui.attemptDir.set(ATTEMPT);
    await ui.newShell();
    expect(m.terminal).toHaveBeenCalledWith('shell', { cwd: `/work${ATTEMPT}` });
    expect(ui.terminalId()).toBe(7);

    vi.useFakeTimers();
    try {
      const untouched = fakeShell(8);
      m.terminals.set([{ kind: 'agent' }, untouched] as never);
      ui.reveal(ATTEMPT, `${ATTEMPT}/README.md`);
      expect(ui.active()).toBe(`${ATTEMPT}/README.md`);
      await vi.advanceTimersByTimeAsync(1000);
      expect(untouched.write).toHaveBeenCalledWith(`cd /work${ATTEMPT}\r`);
      expect(untouched.cwd).toBe(`/work${ATTEMPT}`);

      const typedIn = fakeShell(9);
      m.terminals.set([{ kind: 'agent' }, typedIn] as never);
      ui.typed(9, 'ls');
      ui.reveal('/x/bob/attempts/other-1', null);
      await vi.advanceTimersByTimeAsync(1000);
      expect(typedIn.write).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it('the terminal panel: "Claude Code" and "Terminal" tabs, a labelled New terminal button', () => {
    m = fakeMachine();
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: MachineSession, useValue: m },
        { provide: WorkbenchKata, useValue: { current, waiting: signal(null), prompt: signal(null) } }],
    });
    TestBed.overrideComponent(TerminalPanel, { remove: { imports: [TerminalView] }, add: { schemas: [NO_ERRORS_SCHEMA] } });
    const f = TestBed.createComponent(TerminalPanel);
    m.terminals.set([{ id: 1, kind: 'agent', title: 'Claude Code', history: () => [], subscribe: () => () => undefined }, { id: 2, kind: 'shell', title: 'Terminal', history: () => [], subscribe: () => () => undefined }] as never);
    f.detectChanges();
    const tabs = [...f.nativeElement.querySelectorAll('[role="tab"]')].map((t) => (t as HTMLElement).textContent!.trim());
    expect(tabs).toEqual(['Claude Code', 'Terminal']);
    const add = q(f, '[data-testid="new-terminal"]')!;
    expect(add.textContent).toContain('New terminal');
    expect(add.getAttribute('title')).toContain('Ctrl+Shift+`');
  });
});
