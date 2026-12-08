// The Kata view's picker: compact rows that expand one at a time to the summary and the start actions; katas and open
// attempts the browser can't run are marked, and their actions lead to the computer. Against faked services.
import { computed, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { ApiClient, type Attempt, type KataSummary } from '@katalog/shared';
import { MachineSession } from '../machine/machine-session';
import { WorkbenchUi } from '../workbench-ui';
import { KataView } from './kata-view';
import { WorkbenchKata } from './workbench-kata';

const kata = (name: string, languages: string[], summary = `About ${name}.`) =>
  ({ id: `id-${name}`, owner: 'katalog', name, title: name, summary, languages, tools: [], draft: false, difficulty: 'beginner', estimatedMinutes: 30, latestVersion: null }) as KataSummary;

const RESULTS = [kata('python-a', ['python']), kata('go-b', ['go']), kata('rust-c', ['rust'])];

function attempt(name: string, languages: string[]): Attempt {
  return {
    id: `a-${name}`,
    name,
    kata: { owner: 'katalog', name, title: name, languages },
    status: 'in_progress',
    progress: { met: 0, total: 2 },
    lastActivityAt: '2026-12-01T00:00:00Z',
  } as unknown as Attempt;
}

async function render() {
  vi.useFakeTimers();
  const startWithAgent = vi.fn(async () => undefined);
  const startWithoutAgent = vi.fn(async () => undefined);
  const get = vi.fn(async (path: string) =>
    path.startsWith('/api/v1/search/katas') ? { results: RESULTS.map((k) => ({ kata: k })) } : { objectives: [{ id: 'o1' }, { id: 'o2' }, { id: 'o3' }] },
  );
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      { provide: ApiClient, useValue: { get } },
      {
        provide: WorkbenchKata,
        useValue: {
          current: signal(null),
          open: signal([attempt('rust-c-1', ['rust']), attempt('python-a-1', ['python'])]),
          getting: signal(null),
          wanted: signal(null),
          loadAttempts: vi.fn(async () => undefined),
          startWithAgent,
          startWithoutAgent,
          continueWithAgent: vi.fn(async () => undefined),
        },
      },
      {
        provide: MachineSession,
        useValue: {
          state: signal('running'),
          workspace: signal({ id: 'w1', owner: 'bob', name: 'py', objective: '' }),
          agentTitle: computed(() => 'Claude Code'),
          fitFor: (k: { languages?: string[] }) =>
            k.languages?.includes('rust')
              ? { add: [], unsupported: ['rust'] }
              : k.languages?.includes('go')
                ? { add: [{ name: 'go', size: 125 * 1024 * 1024, provides: ['go'] }], unsupported: [] }
                : { add: [], unsupported: [] },
        },
      },
      { provide: WorkbenchUi, useValue: { view: signal('kata'), questionnaires: signal([]) } },
    ],
  });
  const f = TestBed.createComponent(KataView);
  f.detectChanges();
  await vi.advanceTimersByTimeAsync(400);
  f.detectChanges();
  const el = f.nativeElement as HTMLElement;
  const row = (name: string) => el.querySelector<HTMLElement>(`[data-kata="katalog/${name}"]`)!;
  return { f, el, row, startWithAgent, get };
}

afterEach(() => vi.useRealTimers());

describe('Kata view picker', () => {
  it('collapsed rows carry no start buttons; constraints show as badges', async () => {
    const { el, row } = await render();
    expect(el.querySelectorAll('[data-kata]').length).toBe(3);
    expect(el.textContent).not.toContain('Start without agent');
    expect(row('go-b').querySelector('[data-testid="kata-needs-badge"]')?.textContent).toContain('needs Go tools +125 MB');
    expect(row('rust-c').querySelector('[data-testid="kata-unsupported-badge"]')?.textContent).toContain("can't run in the browser");
    expect(row('python-a').querySelector('kt-badge')).toBeNull();
    expect(row('python-a').querySelector('button.toggle')!.getAttribute('aria-expanded')).toBe('false');
  });

  it('a click expands one row at a time: summary, objectives count, actions', async () => {
    const { f, row, startWithAgent } = await render();
    row('python-a').querySelector<HTMLButtonElement>('button.toggle')!.click();
    await vi.advanceTimersByTimeAsync(0);
    f.detectChanges();
    const a = row('python-a');
    expect(a.querySelector('button.toggle')!.getAttribute('aria-expanded')).toBe('true');
    expect(a.textContent).toContain('About python-a.');
    expect(a.querySelector('[data-testid="kata-objective-count"]')?.textContent).toContain('3 objectives');
    expect(a.querySelector('a[href="/katas/katalog/python-a"]')?.textContent).toContain('More on the kata page');
    expect([...a.querySelectorAll('button')].some((b) => b.textContent?.includes('Start with Claude Code'))).toBe(true);
    expect([...a.querySelectorAll('button')].some((b) => b.textContent?.includes('Start without agent'))).toBe(true);

    row('go-b').querySelector<HTMLButtonElement>('button.toggle')!.click();
    f.detectChanges();
    expect(row('python-a').querySelector('[data-testid="kata-more"]')).toBeNull();
    expect(row('go-b').querySelector('[data-testid="kata-needs"]')).not.toBeNull();

    row('python-a').querySelector<HTMLButtonElement>('button.toggle')!.click();
    f.detectChanges();
    [...row('python-a').querySelectorAll('button')].find((b) => b.textContent?.includes('Start with Claude Code'))!.click();
    expect(startWithAgent).toHaveBeenCalledWith('katalog/python-a');
  });

  it('an unsupported kata shows the reason instead of start buttons', async () => {
    const { f, row } = await render();
    row('rust-c').querySelector<HTMLButtonElement>('button.toggle')!.click();
    f.detectChanges();
    const r = row('rust-c');
    expect(r.querySelector('[data-testid="kata-unsupported"]')?.textContent).toContain("Rust can't run in the browser yet");
    expect(r.textContent).not.toContain('Start with');
    expect(r.querySelector('a[href^="/bob/workspaces/w1"]')?.textContent).toContain('Set up on your computer');
  });

  it('arrow keys, Home and End move between rows', async () => {
    const { el } = await render();
    const rows = [...el.querySelectorAll<HTMLButtonElement>('button.toggle')];
    rows[0]!.focus();
    const key = (k: string) => document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
    key('ArrowDown');
    expect(document.activeElement).toBe(rows[1]);
    key('End');
    expect(document.activeElement).toBe(rows[2]);
    key('ArrowDown');
    expect(document.activeElement).toBe(rows[0]);
    key('ArrowUp');
    expect(document.activeElement).toBe(rows[2]);
    key('Home');
    expect(document.activeElement).toBe(rows[0]);
  });

  it('an open attempt the browser cannot run offers the computer instead of Resume', async () => {
    const { el } = await render();
    const rust = el.querySelector<HTMLElement>('[data-continue="rust-c-1"]')!;
    expect(rust.querySelector('[data-testid="continue-unsupported"]')).not.toBeNull();
    expect(rust.textContent).not.toContain('Resume');
    expect(rust.querySelector('a[href^="/bob/workspaces/w1"]')?.textContent).toContain('Open on your computer');
    const py = el.querySelector<HTMLElement>('[data-continue="python-a-1"]')!;
    expect(py.textContent).toContain('Resume');
  });
});
