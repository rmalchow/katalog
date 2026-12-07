// workbench-machine task 3.9: the workbench's components against a faked MachineSession (no unkernel, no VM).
import { computed, signal, type Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Subject } from 'rxjs';
import { MachineSession, codeFlowSignInUrl, isLocalCallbackSignIn, type RepoRecovery } from './machine/machine-session';
import { WorkbenchKata } from './kata/workbench-kata';
import type { Health, RepoState } from './machine/types';
import type { ToolsNotice } from './machine/layers';
import { WorkbenchNotices } from './notices';
import { StatusBar } from './status-bar';
import { SyncView } from './views/sync-view';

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
    expect(m.commitAndPush).toHaveBeenCalledWith('/work/x/bob/workspaces/my-ws', 'my message');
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
  });
});

describe('Claude Code sign-in URLs', () => {
  const local = 'https://claude.ai/oauth/authorize?code=true&client_id=x&redirect_uri=http%3A%2F%2Flocalhost%3A45123%2Fcallback&state=s';
  const code = 'https://claude.ai/oauth/authorize?code=true&client_id=x&redirect_uri=https%3A%2F%2Fplatform.claude.com%2Foauth%2Fcode%2Fcallback&state=s';
  it('tells the local-callback flow from the code flow', () => {
    expect(isLocalCallbackSignIn(local)).toBe(true);
    expect(isLocalCallbackSignIn(code)).toBe(false);
    expect(isLocalCallbackSignIn('https://example.com/?redirect_uri=http://localhost/')).toBe(false);
  });
  it('takes the code-flow URL from the agent\'s output, never the local one', () => {
    expect(codeFlowSignInUrl(`Opening ${local}\r\nBrowser didn't open? Use the url below\r\n${code}\r\n`)).toBe(code);
    expect(codeFlowSignInUrl(`Opening ${local}\r\n`)).toBeUndefined();
  });
});
