import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Session, type Me, type SharedActivity } from '@katalog/shared';
import { routes } from '../../app.routes';
import { NotificationsService } from '../../shell/notifications';
import { PageTitle } from '../../title-strategy';

const activity: SharedActivity = {
  timeZone: 'Europe/Berlin', from: '2025-11-24', to: '2026-11-28',
  days: [{ date: '2026-11-25', started: 0, submitted: 2, passed: 1, published: 0, reviewed: 0 }],
  streaks: { current: 4, longest: 9 },
};
const isActivity = (r: { url: string }) => r.url.startsWith('/api/v1/users/alice/activity');

async function open(me: Me | null, handle = 'alice') {
  TestBed.configureTestingModule({
    providers: [
      provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting(),
      { provide: TitleStrategy, useExisting: PageTitle },
      { provide: NotificationsService, useValue: { unread: signal(0) } },
    ],
  });
  TestBed.inject(Session).me.set(me);
  const harness = await RouterTestingHarness.create(`/${handle}`);
  const http = TestBed.inject(HttpTestingController);
  const tick = async () => {
    await new Promise((r) => setTimeout(r));
    harness.detectChanges();
    await harness.fixture.whenStable();
  };
  http.expectOne((r) => r.url === `/api/v1/users/${handle}`).flush({ handle, displayName: '', tagline: '', createdAt: '2019-12-15T12:00:00Z' });
  await tick();
  http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: [] });
  const act = http.expectOne((r) => r.url.startsWith(`/api/v1/users/${handle}/activity`));
  return { el: harness.routeNativeElement!, act, tick };
}

describe('Profile overview activity', () => {
  it('shows the heatmap with counts per kind in the tooltip, streaks, and sends the browser tz', async () => {
    const { el, act, tick } = await open({ handle: 'bob' } as Me);
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    expect(act.request.urlWithParams).toBe(`/api/v1/users/alice/activity?tz=${encodeURIComponent(tz)}`);
    act.flush(activity);
    await tick();
    expect(el.querySelector('h2')?.textContent).toBeDefined();
    expect(el.textContent).toContain('Activity');
    const cell = el.querySelector('kt-heatmap [data-date="2026-11-25"]')!;
    expect(cell.getAttribute('aria-label')).toContain('2026-11-25');
    expect(cell.getAttribute('aria-label')).toContain('2 submitted');
    expect(cell.getAttribute('aria-label')).toContain('1 passed');
    expect(el.textContent).toContain('4 days');
    expect(el.textContent).toContain('9 days');
    expect(el.textContent).not.toContain('Only you can see this');
  });

  it('404 hides the section and keeps the rest', async () => {
    const { el, act, tick } = await open({ handle: 'bob' } as Me);
    act.flush({ error: { code: 'not_found', message: 'x' } }, { status: 404, statusText: 'Not Found' });
    await tick();
    expect(el.querySelector('kt-heatmap')).toBeNull();
    expect(el.textContent).not.toContain('Activity');
    expect(el.textContent).toContain('Newest katas');
  });

  it('500 shows an error with retry in the section only', async () => {
    const { el, act, tick } = await open(null);
    act.flush({ error: { code: 'internal', message: 'boom' } }, { status: 500, statusText: 'Server Error' });
    await tick();
    expect(el.querySelector('kt-heatmap')).toBeNull();
    expect(el.textContent).toContain('Retry');
    expect(el.textContent).toContain('Newest katas');
  });

  it('own profile with sharing off shows the note and settings link; with sharing on, no note', async () => {
    for (const showActivity of [false, true]) {
      const { el, act, tick } = await open({ handle: 'alice', showActivity } as Me);
      act.flush(activity);
      await tick();
      expect(el.textContent?.includes('Only you can see this')).toBe(!showActivity);
      const a = el.querySelector<HTMLAnchorElement>('p.note a');
      if (showActivity) expect(a).toBeNull();
      else expect(a?.getAttribute('href')).toBe('/alice/settings/profile');
      TestBed.resetTestingModule();
    }
  });
});
