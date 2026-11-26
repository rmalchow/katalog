import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo } from '@katalog/shared';
import { WorkspacePage } from './workspace';
import { WorkspaceNewPage } from '../workspace-new/workspace-new';

const ws = {
  id: 'w1', owner: 'bob', name: 'my-ws', cloneUrl: 'https://x/git/bob/my-ws.git',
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

function setup() {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  return TestBed.inject(HttpTestingController);
}

describe('workspace pages', () => {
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

  it('shows the install hint and the unchanged message', async () => {
    const http = setup();
    TestBed.inject(InstanceInfo).instance.set({
      name: 'K', passwordAuth: true, selfSignup: true, legal: { imprint: '', privacy: '' }, cliInstall: 'brew install katalog', cliVersion: null, installScript: null,
      urls: { public: 'https://www.katalog.acmealias.org', admin: null },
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

    f.componentInstance.regenerate();
    http.expectOne('/api/v1/workspaces/w1/regenerate').flush({ ...ws, changed: false });
    await tick(f);
    expect(el.textContent).toContain('Already up to date.');
  });

  it('shows the one-line setup with an install script and no Go', async () => {
    const http = setup();
    TestBed.inject(InstanceInfo).instance.set({
      name: 'K', passwordAuth: true, selfSignup: true, legal: { imprint: '', privacy: '' }, cliInstall: 'curl -fsSL https://x/install.sh | sh',
      cliVersion: 'v1', installScript: 'https://x/install.sh', urls: { public: 'https://x', admin: null },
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
    expect(text).toContain('Set it up step by step instead');
    expect(text).not.toContain('go install');
  });
});
