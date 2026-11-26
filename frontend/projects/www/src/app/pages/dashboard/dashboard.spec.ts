import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { Events, Session, type LiveEvent, type Me } from '@katalog/shared';
import { DashboardPage } from './dashboard';

const attempt = {
  id: 'a1',
  kata: { owner: 'alice', name: 'go-worker-pool', title: 'Worker pool' },
  version: '1.0.0',
  status: 'needs_corrections',
  progress: { met: 2, total: 3 },
  lastActivityAt: new Date().toISOString(),
  passedAt: null,
};

/** Captures the subscriptions so a test can play the service: match, then refetch. */
type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  const fire = async (e: LiveEvent) => {
    await Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch()));
  };
  return { subs, fire, provider: { provide: Events, useValue: { on: (types: string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } } };
}

async function settle(f: { whenStable(): Promise<unknown>; detectChanges(): void }) {
  await f.whenStable();
  await new Promise((r) => setTimeout(r));
  f.detectChanges();
}

function section(el: HTMLElement, heading: string): HTMLElement {
  return [...el.querySelectorAll<HTMLElement>('kt-section')].find((s) => s.querySelector('h2')?.textContent?.trim() === heading)!;
}

function setup() {
  const events = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), events.provider] });
  TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
  const fixture = TestBed.createComponent(DashboardPage);
  fixture.detectChanges();
  const http = TestBed.inject(HttpTestingController);
  const flush = (url: string, body: object, state?: string) =>
    http.expectOne((r) => r.url === url && (state === undefined || r.params.get('state') === state)).flush(body);
  return { fixture, http, flush, events, el: fixture.nativeElement as HTMLElement };
}

describe('DashboardPage', () => {
  it('shows an open attempt with status label and progress', async () => {
    const { fixture, flush, el } = setup();
    flush('/api/v1/attempts', { attempts: [attempt] }, 'open');
    flush('/api/v1/attempts', { attempts: [] }, 'completed');
    flush('/api/v1/katas', { katas: [] });
    flush('/api/v1/workspaces', { workspaces: [] });
    await settle(fixture);
    fixture.detectChanges();
    expect(el.textContent?.toLowerCase()).toContain('needs corrections');
    expect(el.querySelector('[role=progressbar]')?.getAttribute('aria-valuetext')).toBe('2 of 3');
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeTruthy();
    expect(el.querySelector('h1')?.textContent).toContain('Welcome back, @bob');
  });

  it('keeps attempts visible when workspaces fail', async () => {
    const { fixture, flush, http, el } = setup();
    flush('/api/v1/attempts', { attempts: [attempt] }, 'open');
    flush('/api/v1/attempts', { attempts: [] }, 'completed');
    flush('/api/v1/katas', { katas: [] });
    http.expectOne('/api/v1/workspaces').flush({ error: { code: 'internal', message: 'boom' } }, { status: 500, statusText: 'x' });
    await settle(fixture);
    fixture.detectChanges();
    expect(el.querySelector('[role=progressbar]')?.getAttribute('aria-valuetext')).toBe('2 of 3');
    expect(el.querySelectorAll('[role=alert]').length).toBe(1);
    expect(section(el, 'Workspaces').querySelector('[role=alert]')).toBeTruthy();
  });

  it('links to /katas when there are no attempts and shows author counts', async () => {
    const { fixture, flush, el } = setup();
    flush('/api/v1/attempts', { attempts: [] }, 'open');
    flush('/api/v1/attempts', { attempts: [] }, 'completed');
    flush('/api/v1/katas', {
      katas: [
        { id: 'k1', owner: 'bob', name: 'pool', title: 'Pool', draft: false, latestVersion: { version: '1.0.0' } },
        { id: 'k2', owner: 'bob', name: 'wip', draft: true, latestVersion: null },
      ],
    });
    flush('/api/v1/workspaces', { workspaces: [] });
    await settle(fixture);
    TestBed.inject(HttpTestingController).expectOne((r) => r.url === '/api/v1/katas/bob/pool/attempts').flush({ started: 12, passed: 5, attempts: [] });
    await settle(fixture);
    fixture.detectChanges();
    expect(section(el, 'Open attempts').querySelector('a[href="/katas"]')).toBeTruthy();
    expect(el.textContent).toContain('12 started');
    expect(el.textContent).toContain('5 passed');
    expect(el.textContent).toContain('Draft');
    expect(section(el, 'My katas').querySelector('a[href="/katas/bob/pool"]')).toBeTruthy();
  });

  it('shows an attempt the agent started, without a reload', async () => {
    const { fixture, flush, http, events, el } = setup();
    flush('/api/v1/attempts', { attempts: [] }, 'open');
    flush('/api/v1/attempts', { attempts: [] }, 'completed');
    flush('/api/v1/katas', { katas: [] });
    flush('/api/v1/workspaces', { workspaces: [] });
    await settle(fixture);
    expect(section(el, 'Open attempts').querySelector('a[href="/attempts/a1"]')).toBeNull();

    const done = events.fire({ type: 'attempt.updated', attempt: 'a1', kata: 'alice/go-worker-pool' });
    flush('/api/v1/attempts', { attempts: [attempt] }, 'open');
    flush('/api/v1/attempts', { attempts: [] }, 'completed');
    await done;
    await settle(fixture);
    expect(section(el, 'Open attempts').querySelector('a[href="/attempts/a1"]')).toBeTruthy();
    http.verify(); // not the katas section: a1 is not one of bob's katas
  });

  it('refreshes the counts when an attempt starts at one of the listed katas', async () => {
    const { fixture, flush, http, events, el } = setup();
    const katas = { katas: [{ id: 'k1', owner: 'bob', name: 'pool', title: 'Pool', draft: false, latestVersion: { version: '1.0.0' } }] };
    flush('/api/v1/attempts', { attempts: [] }, 'open');
    flush('/api/v1/attempts', { attempts: [] }, 'completed');
    flush('/api/v1/katas', katas);
    flush('/api/v1/workspaces', { workspaces: [] });
    await settle(fixture);
    http.expectOne((r) => r.url === '/api/v1/katas/bob/pool/attempts').flush({ started: 1, passed: 0, attempts: [] });
    await settle(fixture);
    expect(el.textContent).toContain('1 started');

    const done = events.fire({ type: 'attempt.updated', attempt: 'a9', kata: 'bob/pool' });
    flush('/api/v1/attempts', { attempts: [] }, 'open');
    flush('/api/v1/attempts', { attempts: [] }, 'completed');
    flush('/api/v1/katas', katas);
    await done;
    await settle(fixture);
    http.expectOne((r) => r.url === '/api/v1/katas/bob/pool/attempts').flush({ started: 2, passed: 0, attempts: [] });
    await settle(fixture);
    expect(el.textContent).toContain('2 started');
    http.verify();
  });

  it('refreshes workspaces on workspace.updated only', async () => {
    const { fixture, flush, http, events } = setup();
    flush('/api/v1/attempts', { attempts: [] }, 'open');
    flush('/api/v1/attempts', { attempts: [] }, 'completed');
    flush('/api/v1/katas', { katas: [] });
    flush('/api/v1/workspaces', { workspaces: [] });
    await settle(fixture);
    const done = events.fire({ type: 'workspace.updated', workspace: 'w1' });
    flush('/api/v1/workspaces', { workspaces: [] });
    await done;
    http.verify();
  });

  it('leads attempt and kata rows with the technology logo, else the kata glyph', async () => {
    const { fixture, flush, el } = setup();
    const go = { ...attempt, kata: { ...attempt.kata, languages: ['go'], tools: [] } };
    flush('/api/v1/attempts', { attempts: [go] }, 'open');
    flush('/api/v1/attempts', { attempts: [attempt] }, 'completed');
    flush('/api/v1/katas', { katas: [{ id: 'k1', owner: 'bob', name: 'x', draft: true, latestVersion: null, tools: ['docker'] }] });
    flush('/api/v1/workspaces', { workspaces: [] });
    await settle(fixture);
    fixture.detectChanges();
    expect(section(el, 'Open attempts').querySelector('kt-tech-icon[data-tech="go"]')).toBeTruthy();
    expect(section(el, 'Completed attempts').querySelector('kt-tech-icon')).toBeNull();
    expect(section(el, 'Completed attempts').querySelector('kt-icon[media]')).toBeTruthy();
    expect(section(el, 'My katas').querySelector('kt-tech-icon[data-tech="docker"]')).toBeTruthy();
  });
});
