import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { Events, type LiveEvent, type Questionnaire } from '@katalog/shared';
import { QuestionnairesSection } from './questionnaires-section';

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  return {
    provider: { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    emit: (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch())),
  };
}

const q = (id: string, over: Partial<Questionnaire> = {}): Questionnaire => ({
  id, url: '', title: `Q ${id}`, intro: '', status: 'submitted', client: 'Claude Code', attempt: null, kata: null,
  createdAt: '2026-11-26T10:12:00Z', expiresAt: new Date(Date.now() + 23.5 * 3600_000).toISOString(), questions: [], ...over,
} as Questionnaire);

@Component({
  imports: [QuestionnairesSection],
  template: `<kt-questionnaires-section [params]="params()" [showKata]="kata" />`,
})
class Host {
  readonly params = signal<Record<string, string>>({ workspace: 'w1' });
  kata = false;
}

async function setup(kata = false) {
  const ev = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), ev.provider] });
  const http = TestBed.inject(HttpTestingController);
  const f = TestBed.createComponent(Host);
  f.componentInstance.kata = kata;
  f.detectChanges();
  const tick = async () => {
    await new Promise((r) => setTimeout(r));
    await f.whenStable();
    f.detectChanges();
  };
  return { f, http, ev, tick, el: f.nativeElement as HTMLElement };
}

describe('questionnaires section (profile-crumbs)', () => {
  it('lists with its filter, open ones with the time left, linking to /q/<id>', async () => {
    const { http, tick, el } = await setup();
    const req = http.expectOne((r) => r.url === '/api/v1/questionnaires');
    expect(req.request.params.get('workspace')).toBe('w1');
    expect(req.request.params.get('limit')).toBe('100');
    req.flush({ items: [q('a', { status: 'open', title: 'Go maps: where am I?' }), q('b')], total: 2, nextOffset: null });
    await tick();
    expect(el.querySelector('h2')?.textContent).toContain('Questionnaires');
    const rows = [...el.querySelectorAll('li')];
    expect(rows.length).toBe(2);
    expect(rows[0].textContent).toContain('Go maps: where am I?');
    expect(rows[0].textContent).toContain('Open');
    expect(rows[0].textContent).toMatch(/2[34] h left/);
    expect(rows[1].textContent).toContain('Submitted');
    expect(rows[0].querySelector('a')?.getAttribute('href')).toBe('/q/a');
    expect(el.textContent).not.toContain('Showing the newest');
  });

  it('is absent while it lists nothing, and appears on a questionnaire event', async () => {
    const { http, tick, el, ev } = await setup();
    http.expectOne((r) => r.url === '/api/v1/questionnaires').flush({ items: [], total: 0, nextOffset: null });
    await tick();
    expect(el.querySelector('kt-section')).toBeNull();
    const done = ev.emit({ type: 'questionnaire.created', questionnaire: 'a' } as LiveEvent);
    http.expectOne((r) => r.url === '/api/v1/questionnaires').flush({ items: [q('a', { status: 'open' })], total: 1, nextOffset: null });
    await done;
    await tick();
    expect(el.querySelectorAll('li').length).toBe(1);
  });

  it('names the linked kata when asked, and says when more exist than shown', async () => {
    const { http, tick, el } = await setup(true);
    http.expectOne((r) => r.url === '/api/v1/questionnaires').flush({ items: [q('a', { kata: 'alice/go-worker-pool', title: 'Reflection' })], total: 130, nextOffset: 100 });
    await tick();
    expect(el.querySelector('li')?.textContent).toContain('alice/go-worker-pool');
    expect(el.textContent).toContain('Showing the newest 1 of 130');
  });
});
