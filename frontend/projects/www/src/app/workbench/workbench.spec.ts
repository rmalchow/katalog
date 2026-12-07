// workbench-machine task 3.9: the workbench's components against a faked MachineSession (no unkernel, no VM).
import { computed, signal, type Type } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Subject } from 'rxjs';
import { MachineSession } from './machine/machine-session';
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
    tools: signal<ToolsNotice | null>(null),
    repos,
    cpus: signal(4),
    memory: signal({ usedMiB: 512, totalMiB: 2048 }),
    agentSignIn: signal({ state: 'unknown', url: null as string | null }),
    terminals: signal([]),
    agentTitle: computed(() => 'Claude Code'),
    fileChanges: new Subject(),
    openUrl: new Subject<string>(),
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
function setup<T>(c: Type<T>) {
  m = fakeMachine();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: MachineSession, useValue: m }] });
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
  it('missing tools: restart with the layer, or the CLI for an unsupported language', () => {
    const f = setup(WorkbenchNotices);
    m.tools.set({ add: [{ name: 'python', size: 60 * 1024 * 1024, provides: ['python'] }], unsupported: ['rust'] });
    f.detectChanges();
    const restart = q(f, '[data-testid="notice-tools"] button') as HTMLButtonElement;
    expect(restart.textContent).toContain('Restart with Python tools (+60 MB)');
    restart.click();
    expect(m.restartWithTools).toHaveBeenCalled();
    expect(text(f)).toContain("Rust can't run in the browser yet");
  });
  it('storage that may be evicted', () => {
    const f = setup(WorkbenchNotices);
    m.persisted.set(false);
    f.detectChanges();
    expect(text(f)).toContain('Your browser may delete');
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
  it('shows a pending agent sign-in', () => {
    const f = setup(StatusBar);
    m.agentSignIn.set({ state: 'url', url: 'https://claude.ai/oauth/authorize?x' });
    f.detectChanges();
    expect(text(f)).toContain('not signed in');
  });
});
