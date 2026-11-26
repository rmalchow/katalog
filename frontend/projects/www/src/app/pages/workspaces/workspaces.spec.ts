import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Events, type LiveEvent } from '@katalog/shared';
import { WorkspacesPage } from './workspaces';

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
/** A stand-in for `Events`: `emit` runs the refetch of every subscription the event matches. */
function fakeEvents() {
  const subs: Sub[] = [];
  return {
    provider: { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    emit: (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch())),
  };
}

const w = (id: string, outdated: boolean) => ({
  id, owner: 'bob', name: `ws-${id}`, persona: { owner: 'k', name: 'p', title: 'Coach' }, agent: { owner: 'k', name: 'a', title: 'Claude Code' },
  generatedAt: null, outdated,
});

describe('WorkspacesPage', () => {
  it('workspace.updated refetches the list quietly and keeps it on failure', async () => {
    const ev = fakeEvents();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), ev.provider] });
    const http = TestBed.inject(HttpTestingController);
    const f = TestBed.createComponent(WorkspacesPage);
    const el = f.nativeElement as HTMLElement;
    http.expectOne('/api/v1/workspaces').flush({ workspaces: [w('1', false)] });
    await f.whenStable();
    f.detectChanges();
    expect(el.textContent).not.toContain('Outdated');

    const done = ev.emit({ type: 'workspace.updated', workspace: '1' });
    http.expectOne('/api/v1/workspaces').flush({ workspaces: [w('1', true)] });
    await done;
    f.detectChanges();
    expect(el.textContent).toContain('Outdated');

    const failed = ev.emit({ type: 'workspace.updated', workspace: '1' });
    http.expectOne('/api/v1/workspaces').flush('x', { status: 502, statusText: 'Bad Gateway' });
    await failed;
    f.detectChanges();
    expect(el.textContent).toContain('Outdated');
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });
});
