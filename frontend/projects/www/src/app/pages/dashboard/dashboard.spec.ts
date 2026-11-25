import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { Session, type Me } from '@katalog/shared';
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

async function settle(f: { whenStable(): Promise<unknown>; detectChanges(): void }) {
  await f.whenStable();
  await new Promise((r) => setTimeout(r));
  f.detectChanges();
}

function section(el: HTMLElement, heading: string): HTMLElement {
  return [...el.querySelectorAll<HTMLElement>('kt-section')].find((s) => s.querySelector('h2')?.textContent?.trim() === heading)!;
}

function setup() {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
  const fixture = TestBed.createComponent(DashboardPage);
  fixture.detectChanges();
  const http = TestBed.inject(HttpTestingController);
  const flush = (url: string, body: object, state?: string) =>
    http.expectOne((r) => r.url === url && (state === undefined || r.params.get('state') === state)).flush(body);
  return { fixture, http, flush, el: fixture.nativeElement as HTMLElement };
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
});
