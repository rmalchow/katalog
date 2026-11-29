import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter } from '@angular/router';
import { Events, InstanceInfo, Session, type LiveEvent, type Me } from '@katalog/shared';
import { WorkspacePage } from './workspace';
import { WorkspaceNewPage } from './workspace-new';

const ws = {
  id: 'w1', owner: 'bob', name: 'my-ws', objective: '', cloneUrl: 'https://x/git/bob/my-ws.git',
  persona: { owner: 'katalog', name: 'socratic-questioner', title: 'Socratic questioner' },
  agent: { owner: 'katalog', name: 'claude-code', title: 'Claude Code' },
  generatedCommit: '5c0ffee1234', generatedAt: '2026-11-26T10:00:00Z', outdated: false, createdAt: '2026-11-26T10:00:00Z',
};
const personas = { personas: [
  { owner: 'katalog', name: 'patient-coach', title: 'Patient coach', summary: '' },
  { owner: 'katalog', name: 'socratic-questioner', title: 'Socratic questioner', summary: '' },
] };
const agents = { agents: [{ owner: 'katalog', name: 'claude-code', title: 'Claude Code', summary: '' }] };

const tick = async (f: { whenStable(): Promise<unknown>; detectChanges(): void }) => {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
  f.detectChanges();
};


type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
/** A stand-in for `Events`: `emit` runs the refetch of every subscription the event matches. */
function fakeEvents() {
  const subs: Sub[] = [];
  return {
    provider: { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    emit: (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch())),
  };
}

let ev = fakeEvents();
function setup() {
  ev = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), ev.provider] });
  return TestBed.inject(HttpTestingController);
}

describe('workspace pages', () => {
  it('creating a workspace lands on /<me>/workspaces/<id>', async () => {
    const http = setup();
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const f = TestBed.createComponent(WorkspaceNewPage);
    http.expectOne('/api/v1/personas').flush(personas);
    http.expectOne('/api/v1/agents').flush(agents);
    await f.whenStable();
    f.componentInstance.form.controls.name.setValue('my-ws');
    const p = f.componentInstance.submit();
    http.expectOne((r) => r.method === 'POST' && r.url === '/api/v1/workspaces').flush(ws);
    await p;
    expect(nav).toHaveBeenCalledWith(['/', 'bob', 'workspaces', 'w1']);
  });

  it('preselects the persona from the query', async () => {
    const http = setup();
    const f = TestBed.createComponent(WorkspaceNewPage);
    f.componentRef.setInput('persona', 'katalog/socratic-questioner');
    http.expectOne('/api/v1/personas').flush(personas);
    http.expectOne('/api/v1/agents').flush(agents);
    await f.whenStable();
    expect(f.componentInstance.form.controls.persona.value).toBe('katalog/socratic-questioner');
    expect(f.componentInstance.form.controls.agent.value).toBe('katalog/claude-code');
  });

  it('lists the questionnaires linked to the workspace (profile-crumbs)', async () => {
    const http = setup();
    const f = TestBed.createComponent(WorkspacePage);
    f.componentRef.setInput('id', 'w1');
    await f.whenStable();
    http.expectOne('/api/v1/workspaces/w1').flush(ws);
    http.expectOne('/api/v1/personas').flush(personas);
    http.expectOne('/api/v1/agents').flush(agents);
    await tick(f);
    const req = http.expectOne((r) => r.url === '/api/v1/questionnaires');
    expect(req.request.params.get('workspace')).toBe('w1');
    req.flush({ items: [{ id: 'q1', title: 'Go maps: where am I?', status: 'open', createdAt: '2026-11-26T10:12:00Z',
      expiresAt: new Date(Date.now() + 3600_000).toISOString(), questions: [] }], total: 1, nextOffset: null });
    await tick(f);
    const el = f.nativeElement as HTMLElement;
    const row = el.querySelector<HTMLAnchorElement>('kt-questionnaires-section li a');
    expect(row?.textContent).toContain('Go maps: where am I?');
    expect(row?.getAttribute('href')).toBe('/q/q1');
  });

  it('shows the install hint and the unchanged message', async () => {
    const http = setup();
    TestBed.inject(InstanceInfo).instance.set({
      name: 'K', passwordAuth: true, selfSignup: true, legal: { imprint: '', privacy: '' }, cliInstall: 'brew install katalog', cliVersion: null, installScript: null,
      urls: { public: 'https://www.katalog.acmealias.org', admin: 'https://www.katalog.acmealias.org/admin' },
    });
    const f = TestBed.createComponent(WorkspacePage);
    f.componentRef.setInput('id', 'w1');
    await f.whenStable();
    http.expectOne('/api/v1/workspaces/w1').flush(ws);
    http.expectOne('/api/v1/personas').flush(personas);
    http.expectOne('/api/v1/agents').flush(agents);
    await tick(f);
    const el = f.nativeElement as HTMLElement;
    expect(el.textContent).toContain('brew install katalog');
    expect(el.textContent).toContain('katalog setup --instance ' + location.origin + ' bob/my-ws');
    expect(el.textContent).not.toContain('katalog login');
    expect(el.textContent).not.toContain('git clone');

    f.componentInstance.regenerate();
    http.expectOne('/api/v1/workspaces/w1/regenerate').flush({ ...ws, changed: false });
    await tick(f);
    expect(el.textContent).toContain('Already up to date.');
  });

  it('shows the one-line setup with an install script and no Go', async () => {
    const http = setup();
    TestBed.inject(InstanceInfo).instance.set({
      name: 'K', passwordAuth: true, selfSignup: true, legal: { imprint: '', privacy: '' }, cliInstall: 'curl -fsSL https://x/install.sh | sh',
      cliVersion: 'v1', installScript: 'https://x/install.sh', urls: { public: 'https://x', admin: 'https://x/admin' },
    });
    const f = TestBed.createComponent(WorkspacePage);
    f.componentRef.setInput('id', 'w1');
    await f.whenStable();
    http.expectOne('/api/v1/workspaces/w1').flush(ws);
    http.expectOne('/api/v1/personas').flush(personas);
    http.expectOne('/api/v1/agents').flush(agents);
    await tick(f);
    const text = (f.nativeElement as HTMLElement).textContent!;
    expect(text).toContain('curl -fsSL https://x/install.sh | sh -s -- bob/my-ws');
    expect(text).toContain('curl -fsSL https://x/uninstall.sh | sh');
    expect(text).toContain('Set it up step by step instead');
    expect(text).toContain('Asks a few questions');
    expect(text).toContain('Starts your coding agent in it.');
    expect(text).toContain('katalog setup --instance ' + location.origin + ' bob/my-ws');
    expect(text).not.toContain('setup-git');
    expect(text).not.toContain('go install');
  });

  it('regenerated by the agent: refetches for its own id, keeps choices and the outcome message', async () => {
    const http = setup();
    const f = TestBed.createComponent(WorkspacePage);
    f.componentRef.setInput('id', 'w1');
    await f.whenStable();
    http.expectOne('/api/v1/workspaces/w1').flush(ws);
    http.expectOne('/api/v1/personas').flush(personas);
    http.expectOne('/api/v1/agents').flush(agents);
    await tick(f);
    const el = f.nativeElement as HTMLElement;
    f.componentInstance.regenerate();
    http.expectOne('/api/v1/workspaces/w1/regenerate').flush({ ...ws, changed: false });
    await tick(f);
    f.componentInstance.form.controls.persona.setValue('katalog/patient-coach');

    await ev.emit({ type: 'workspace.updated', workspace: 'other' });
    http.expectNone('/api/v1/workspaces/w1');
    const done = ev.emit({ type: 'workspace.updated', workspace: 'w1' });
    http.expectOne('/api/v1/workspaces/w1').flush({ ...ws, generatedCommit: 'abcdef01234', outdated: false });
    await done;
    await tick(f);
    expect(el.textContent).toContain('abcdef0');
    expect(el.textContent).toContain('Already up to date.');
    expect(f.componentInstance.form.controls.persona.value).toBe('katalog/patient-coach');

    const failed = ev.emit({ type: 'workspace.updated', workspace: 'w1' });
    http.expectOne('/api/v1/workspaces/w1').flush('x', { status: 502, statusText: 'Bad Gateway' });
    await failed;
    await tick(f);
    expect(el.textContent).toContain('abcdef0');
    expect(f.componentInstance.error()).toBeNull();
  });

  it('creating a workspace sends the trimmed objective', async () => {
    const http = setup();
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const f = TestBed.createComponent(WorkspaceNewPage);
    http.expectOne('/api/v1/personas').flush(personas);
    http.expectOne('/api/v1/agents').flush(agents);
    await tick(f);
    expect((f.nativeElement as HTMLElement).textContent).toContain('What do you want to achieve?');
    f.componentInstance.form.patchValue({ name: 'py-start', objective: '  I want to learn Python  ' });
    const p = f.componentInstance.submit();
    const req = http.expectOne((r) => r.method === 'POST' && r.url === '/api/v1/workspaces');
    expect(req.request.body).toEqual({ name: 'py-start', persona: 'katalog/patient-coach', agent: 'katalog/claude-code', objective: 'I want to learn Python' });
    req.flush({ ...ws, name: 'py-start', objective: 'I want to learn Python' });
    await p;
  });

  async function openPage(w = ws) {
    const http = setup();
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    const f = TestBed.createComponent(WorkspacePage);
    f.componentRef.setInput('id', 'w1');
    await f.whenStable();
    http.expectOne('/api/v1/workspaces/w1').flush(w);
    http.expectOne('/api/v1/personas').flush(personas);
    http.expectOne('/api/v1/agents').flush(agents);
    await tick(f);
    return { http, f, el: f.nativeElement as HTMLElement };
  }

  it('shows the objective and saves a new one, which marks the workspace outdated', async () => {
    const { http, f, el } = await openPage({ ...ws, objective: 'I want to learn Python' });
    expect(el.querySelector('.objective')?.textContent).toContain('I want to learn Python');
    const input = el.querySelector<HTMLInputElement>('input[formcontrolname="objective"]')!;
    expect(input.value).toBe('I want to learn Python');
    input.value = ' I want to automate spreadsheets ';
    input.dispatchEvent(new Event('input'));
    await tick(f);
    const p = f.componentInstance.saveObjective();
    const req = http.expectOne((r) => r.method === 'PATCH' && r.url === '/api/v1/workspaces/w1');
    expect(req.request.body).toEqual({ objective: 'I want to automate spreadsheets' });
    req.flush({ ...ws, objective: 'I want to automate spreadsheets', outdated: true });
    await p;
    await tick(f);
    expect(el.querySelector('.objective')?.textContent).toContain('I want to automate spreadsheets');
    expect(el.textContent).toContain('Outdated');
    expect(el.textContent).toContain('Regenerate to update this workspace');
  });

  it('a live refetch does not overwrite an objective being typed', async () => {
    const { http, f } = await openPage();
    f.componentInstance.objectiveForm.controls.objective.setValue('Typing this');
    const done = ev.emit({ type: 'workspace.updated', workspace: 'w1' });
    http.expectOne('/api/v1/workspaces/w1').flush({ ...ws, objective: 'Set elsewhere' });
    await done;
    await tick(f);
    expect(f.componentInstance.objectiveForm.controls.objective.value).toBe('Typing this');
  });

  it('danger zone: typing the name unlocks Delete workspace; confirming deletes and shows the list', async () => {
    const { http, f, el } = await openPage();
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    expect(el.textContent).not.toContain('Delete workspace');
    const box = el.querySelector<HTMLInputElement>('kt-danger-zone input')!;
    box.value = 'my-ws';
    box.dispatchEvent(new Event('input'));
    await tick(f);
    expect(el.textContent).toContain('Delete workspace');
    const p = f.componentInstance.remove(f.componentInstance.ws()!);
    http.expectOne((r) => r.method === 'DELETE' && r.url === '/api/v1/workspaces/w1').flush(null, { status: 204, statusText: 'No Content' });
    await p;
    expect(nav).toHaveBeenCalledWith(['/', 'bob', 'workspaces'], { replaceUrl: true });
  });

  it('deleted elsewhere: workspace.deleted for its id says so and links to the list', async () => {
    const { http, f, el } = await openPage();
    await ev.emit({ type: 'workspace.deleted', workspace: 'other' });
    await tick(f);
    expect(el.textContent).not.toContain('This workspace was deleted.');
    // The page confirms with the api before saying so (a stream reconnect also runs the callback);
    // the handler waits for that request, so it is flushed before awaiting the emit.
    const done = ev.emit({ type: 'workspace.deleted', workspace: 'w1' });
    await tick(f);
    http.expectOne('/api/v1/workspaces/w1').flush({ error: 'not_found' }, { status: 404, statusText: 'Not Found' });
    await done;
    await tick(f);
    expect(el.textContent).toContain('This workspace was deleted.');
    expect(el.querySelector('a[href="/bob/workspaces"]')).not.toBeNull();
  });

  it('a stream reconnect does not claim a deletion when the workspace still exists', async () => {
    const { http, f, el } = await openPage();
    const done = ev.emit({ type: 'workspace.deleted', workspace: 'w1' });
    await tick(f);
    http.expectOne('/api/v1/workspaces/w1').flush(ws);
    await done;
    await tick(f);
    expect(el.textContent).not.toContain('This workspace was deleted.');
  });
});
