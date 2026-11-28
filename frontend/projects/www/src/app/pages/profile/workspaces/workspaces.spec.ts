import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Events, Session, type LiveEvent, type Me } from '@katalog/shared';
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
  generatedAt: null, outdated, objective: '',
});

const page = (ws: ReturnType<typeof w>[], total = ws.length, nextOffset: number | null = null) => ({ workspaces: ws, total, nextOffset });
const many = (from: number, n: number) => Array.from({ length: n }, (_, i) => w(String(from + i), false));
const listing = (r: { url: string }) => r.url === '/api/v1/workspaces';

async function open(query: Record<string, string> = {}) {
  const ev = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), ev.provider] });
  TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
  const f = TestBed.createComponent(WorkspacesPage);
  for (const [k, v] of Object.entries(query)) f.componentRef.setInput(k, v);
  await f.whenStable();
  const settle = async () => {
    await new Promise((r) => setTimeout(r));
    await f.whenStable();
  };
  return { ev, f, settle, http: TestBed.inject(HttpTestingController), el: f.nativeElement as HTMLElement };
}

describe('WorkspacesPage', () => {
  it('section card, 1–10 of 12; Next page navigates to page 2, which sends offset=10', async () => {
    const { f, el, http, settle } = await open();
    const req = http.expectOne(listing);
    const p = req.request.params;
    expect([p.get('offset'), p.get('limit'), p.has('q'), p.has('outdated')]).toEqual(['0', '10', false, false]);
    req.flush(page(many(0, 10), 12, 10));
    await settle();
    expect(el.querySelector('kt-section h2')?.textContent).toBe('Workspaces');
    expect(el.querySelector('kt-section .actions a[href="/bob/workspaces/new"]')).not.toBeNull();
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 12');
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.click();
    expect(nav).toHaveBeenCalledWith(['/', 'bob', 'workspaces'], { queryParams: { page: 2 }, replaceUrl: false });

    f.componentRef.setInput('page', '2'); // the router binds the new URL
    await f.whenStable();
    const second = http.expectOne(listing);
    expect([second.request.params.get('offset'), second.request.params.get('limit')]).toEqual(['10', '10']);
    second.flush(page(many(10, 2), 12, null));
    await settle();
    expect(el.querySelectorAll('li').length).toBe(2);
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 11–12 of 12');
  });

  it('opens ?page=2&size=20 with one request of offset 20, limit 20', async () => {
    const { http } = await open({ page: '2', size: '20' });
    const p = http.expectOne(listing).request.params;
    expect([p.get('offset'), p.get('limit')]).toEqual(['20', '20']);
  });

  it('linked q and outdated are requested and fill the controls', async () => {
    const { el, http, settle } = await open({ q: 'coach', outdated: 'true' });
    const p = http.expectOne(listing).request.params;
    expect([p.get('q'), p.get('outdated'), p.get('offset')]).toEqual(['coach', 'true', '0']);
    http.expectNone(listing);
    await settle();
    expect(el.querySelector<HTMLInputElement>('kt-search-input input')?.value).toBe('coach');
    const radios = [...el.querySelectorAll<HTMLButtonElement>('kt-segmented[aria-label="Show"] button')];
    expect(radios.map((b) => b.textContent?.trim())).toEqual(['All', 'Outdated', 'Up to date']);
    expect(radios[1].getAttribute('aria-checked')).toBe('true');
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    radios[2].click();
    expect(nav).toHaveBeenCalledWith(['/bob/workspaces'], { queryParams: { q: 'coach', outdated: 'false' } });
    radios[0].click();
    expect(nav).toHaveBeenLastCalledWith(['/bob/workspaces'], { queryParams: { q: 'coach' } });
  });

  it('nothing matches: says so and Clear goes to /bob/workspaces', async () => {
    const { el, http, settle } = await open({ q: 'cobol' });
    http.expectOne(listing).flush(page([]));
    await settle();
    expect(el.textContent).toContain('No workspaces match.');
    expect(el.textContent).not.toContain('No workspaces yet.');
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Clear filters')!.click();
    expect(nav).toHaveBeenCalledWith(['/bob/workspaces'], { queryParams: {} });
  });

  it('workspace.updated refetches the page shown quietly with the filters, keeps the list on failure', async () => {
    const { ev, el, http, settle } = await open({ q: 'coach', page: '2' });
    http.expectOne(listing).flush(page(many(10, 10), 21, 20));
    await settle();
    expect(el.querySelector('li kt-badge')).toBeNull();

    const done = ev.emit({ type: 'workspace.updated', workspace: '10' });
    const req = http.expectOne(listing);
    expect([req.request.params.get('q'), req.request.params.get('offset'), req.request.params.get('limit')]).toEqual(['coach', '10', '10']);
    req.flush(page([w('10', true), ...many(11, 9)], 21, 20));
    await done;
    await settle();
    expect(el.querySelectorAll('li').length).toBe(10);
    expect(el.querySelector('li kt-badge')?.textContent).toContain('Outdated');

    const failed = ev.emit({ type: 'workspace.updated', workspace: '10' });
    http.expectOne(listing).flush('x', { status: 502, statusText: 'Bad Gateway' });
    await failed;
    await settle();
    expect(el.querySelectorAll('li').length).toBe(10);
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });

  it('shows the objective in the row and refreshes on workspace.deleted', async () => {
    const { el, http, settle, ev } = await open();
    http.expectOne(listing).flush(page([{ ...w('1', false), objective: 'I want to learn Python' }, { ...w('2', false), objective: '' }]));
    await settle();
    const rows = [...el.querySelectorAll('li')].map((li) => li.textContent ?? '');
    expect(rows[0]).toContain('I want to learn Python · Coach · Claude Code');
    expect(rows[1]).not.toContain(' · Coach · Claude Code · ');
    const done = ev.emit({ type: 'workspace.deleted', workspace: '1' });
    http.expectOne(listing).flush(page([{ ...w('2', false), objective: '' }]));
    await done;
    await settle();
    expect(el.querySelectorAll('li').length).toBe(1);
  });
});
