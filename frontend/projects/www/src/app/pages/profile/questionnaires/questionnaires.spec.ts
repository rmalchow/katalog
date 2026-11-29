import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Events, Session, type LiveEvent, type Me } from '@katalog/shared';
import { QuestionnairesPage } from './questionnaires';

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  return {
    provider: { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    emit: (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch())),
  };
}

const q = (id: string, extra: object = {}) => ({
  id, title: `Title ${id}`, intro: '', questions: [{}, {}, {}, {}], status: 'submitted', client: 'Claude Code', attempt: null, kata: null,
  createdAt: '2026-11-27T10:00:00Z', expiresAt: '2026-12-04T10:00:00Z', ...extra,
});
const page = (items: object[], total = items.length, nextOffset: number | null = null) => ({ items, total, nextOffset });
const listing = (r: { url: string }) => r.url === '/api/v1/questionnaires';

async function open(query: Record<string, string> = {}) {
  const ev = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), ev.provider] });
  TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
  const f = TestBed.createComponent(QuestionnairesPage);
  for (const [k, v] of Object.entries(query)) f.componentRef.setInput(k, v);
  await f.whenStable();
  const settle = async () => {
    await new Promise((r) => setTimeout(r));
    await f.whenStable();
  };
  return { ev, f, settle, http: TestBed.inject(HttpTestingController), el: f.nativeElement as HTMLElement };
}

describe('QuestionnairesPage', () => {
  it('status=submitted is requested with limit 10 and chosen; rows link to the page', async () => {
    const { el, http, settle } = await open({ status: 'submitted' });
    const req = http.expectOne(listing);
    expect([req.request.params.get('status'), req.request.params.get('limit')]).toEqual(['submitted', '10']);
    req.flush(page([q('a', { kata: 'alice/go-worker-pool' }), q('b', { client: null, status: 'open' })]));
    await settle();
    expect(el.querySelector('kt-section h2')?.textContent).toBe('Questionnaires');
    const radios = [...el.querySelectorAll<HTMLButtonElement>('kt-segmented button')];
    expect(radios.map((b) => b.textContent?.trim())).toEqual(['All', 'Open', 'Submitted']);
    expect(radios[2].getAttribute('aria-checked')).toBe('true');
    const rows = [...el.querySelectorAll('li')];
    expect(rows[0].textContent).toContain('From Claude Code');
    expect(rows[0].textContent).toContain('4 questions');
    expect(rows[0].textContent).toContain('alice/go-worker-pool');
    expect(rows[1].textContent).toContain('From you');
    expect(rows[1].textContent).toContain('left');
    expect(rows[0].querySelector('a')?.getAttribute('href')).toBe('/q/a');
  });

  it('shows the linked workspace (page-breadcrumbs)', async () => {
    const { el, http, settle } = await open();
    http.expectOne(listing).flush(page([q('a', { workspace: 'bob/go-practice', workspaceId: 'w1' })]));
    await settle();
    expect(el.querySelector('li')?.textContent).toContain('workspace bob/go-practice');
  });

  it('All omits the status; choosing Open navigates with status=open', async () => {
    const { el, http, settle } = await open();
    expect(http.expectOne(listing).request.params.has('status')).toBe(false);
    http.expectNone(listing);
    await settle();
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    [...el.querySelectorAll<HTMLButtonElement>('kt-segmented button')][1].click();
    expect(nav).toHaveBeenCalledWith(['/bob/questionnaires'], { queryParams: { status: 'open' } });
  });

  it('arrives live: a questionnaire.created refetch shows the new one on top', async () => {
    const { el, ev, http, settle } = await open();
    http.expectOne(listing).flush(page([q('a')]));
    await settle();
    const done = ev.emit({ type: 'questionnaire.created', questionnaire: 'b' });
    http.expectOne(listing).flush(page([q('b', { status: 'open' }), q('a')]));
    await done;
    await settle();
    const rows = [...el.querySelectorAll('li')];
    expect(rows.map((r) => r.textContent?.includes('Title b'))).toEqual([true, false]);
  });

  it('none yet: says the agent creates them', async () => {
    const { el, http, settle } = await open();
    http.expectOne(listing).flush(page([]));
    await settle();
    expect(el.textContent).toContain('Your agent creates one when it wants to ask you several questions at once');
  });
});
