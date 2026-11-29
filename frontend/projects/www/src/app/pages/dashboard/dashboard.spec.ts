import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Events, InstanceInfo, Session, type Activity, type ActivityDay, type LiveEvent, type Me } from '@katalog/shared';
import { DashboardPage, duration, lastSevenDays, lastWeeks } from './dashboard';

const day = (date: string, d: Partial<ActivityDay>): ActivityDay => ({ date, started: 0, submitted: 0, passed: 0, published: 0, reviewed: 0, ...d });

function activity(over: Partial<Activity> = {}): Activity {
  return {
    timeZone: 'Europe/Berlin',
    from: '2025-11-24',
    to: '2026-11-28',
    days: [day('2026-11-20', { submitted: 1 }), day('2026-11-25', { submitted: 2, passed: 1 })],
    totals: { katasPassed: 3, openAttempts: 2, submissions: 14, versionsPublished: 0, reviewsPosted: 0, practiceMinutes: 150 },
    streaks: { current: 0, longest: 4 },
    coverage: {
      languages: [{ slug: 'go', katas: 2 }, { slug: 'typescript', katas: 1 }],
      tools: [{ slug: 'docker', katas: 1 }],
      topics: [{ slug: 'concurrency', katas: 2 }],
      difficulty: { beginner: 1, intermediate: 2, advanced: 0 },
    },
    ...over,
  };
}

const empty = activity({
  days: [],
  totals: { katasPassed: 0, openAttempts: 0, submissions: 0, versionsPublished: 0, reviewsPosted: 0, practiceMinutes: 0 },
  streaks: { current: 0, longest: 0 },
  coverage: { languages: [], tools: [], topics: [], difficulty: { beginner: 0, intermediate: 0, advanced: 0 } },
});

const attempt = (id: string) => ({
  id,
  kata: { owner: 'alice', name: 'go-worker-pool', title: 'Worker pool', languages: ['go'] },
  version: '1.0.0',
  status: 'needs_corrections',
  progress: { met: 2, total: 3 },
  lastActivityAt: new Date().toISOString(),
  passedAt: null,
});

/** Captures the subscriptions so a test can play the service: match, then refetch. */
type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  const fire = async (e: LiveEvent) => {
    await Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch()));
  };
  return { fire, provider: { provide: Events, useValue: { on: (types: string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } } };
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
  const flushActivity = (body: Activity) => http.expectOne((r) => r.url.startsWith('/api/v1/me/activity')).flush(body);
  // The api answers at most `limit` (3) rows.
  const flushOpen = (attempts: object[]) =>
    http
      .expectOne((r) => r.url === '/api/v1/attempts' && r.params.get('state') === 'open' && r.params.get('limit') === '3')
      .flush({ attempts: attempts.slice(0, 3), total: attempts.length, nextOffset: attempts.length > 3 ? 3 : null });
  const el = fixture.nativeElement as HTMLElement;
  const cell = (date: string) => el.querySelector<SVGRectElement>(`[data-date="${date}"]`)!;
  const stat = (label: string) => [...el.querySelectorAll('kt-stat')].find((s) => s.querySelector('.label')?.textContent === label)?.querySelector('.value')?.textContent;
  const lastWeekRow = () => [...[...section(el, 'Last 12 weeks').querySelectorAll('tbody tr')].at(-1)!.querySelectorAll('th, td')].map((c) => c.textContent!.trim()).join(' ');
  const load = async (a: Activity = activity(), open: object[] = []) => {
    flushActivity(a);
    flushOpen(open);
    await settle(fixture);
  };
  return { fixture, http, events, el, cell, stat, lastWeekRow, load, flushActivity, flushOpen };
}

describe('DashboardPage', () => {
  afterEach(() => vi.restoreAllMocks());

  it('busy day: names the day and its counts per kind, shaded darker than a one-activity day', async () => {
    const { cell, load } = setup();
    await load();
    const label = cell('2026-11-25').getAttribute('aria-label')!;
    expect(label).toContain('2026-11-25');
    expect(label).toContain('2 submitted');
    expect(label).toContain('1 passed');
    const level = (d: string) => Number(cell(d).getAttribute('class')!.slice(1));
    expect(level('2026-11-25')).toBeGreaterThan(level('2026-11-20'));
  });

  it('keyboard: one tab stop, right arrow moves one week', async () => {
    const { fixture, el, cell, load } = setup();
    await load();
    expect(el.querySelectorAll('[role=gridcell][tabindex="0"]').length).toBe(1);
    cell('2026-11-18').focus();
    await settle(fixture);
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }));
    await settle(fixture);
    expect((document.activeElement as Element).getAttribute('data-date')).toBe('2026-11-25');
    expect(el.querySelectorAll('[role=gridcell][tabindex="0"]').length).toBe(1);
  });

  it('weekly graph: the current week stacks 1 started and 2 published, and its table says so', async () => {
    const { lastWeekRow, load } = setup();
    await load(activity({ days: [day('2026-11-24', { started: 1 }), day('2026-11-27', { published: 2 })] }));
    // columns: week, started, submitted, passed, published, reviewed, total
    expect(lastWeekRow()).toBe('23 Nov 1 0 0 2 0 3');
  });

  it('groups days into 12 Monday-start weeks ending with the week of "to"', () => {
    const w = lastWeeks({ to: '2026-11-28', days: [day('2026-09-06', { started: 5 }), day('2026-09-07', { started: 1 }), day('2026-11-23', { passed: 1 })] });
    expect(w.length).toBe(12);
    expect(w[0].label.startsWith('7 ')).toBe(true); // Monday 7 Sep; the month's short form varies by ICU
    expect(w[0].values['started']).toBe(1); // Sun 6 Sep is before the window
    expect(w[11].values['passed']).toBe(1);
    expect(duration(150)).toBe('2 h 30 min');
    expect(duration(45)).toBe('45 min');
  });

  it('languages covered: Go 2 and TypeScript 1 with their icons', async () => {
    const { el, load } = setup();
    await load();
    const covered = section(el, 'Covered');
    expect(covered.querySelector('kt-tech-icon[data-tech="go"]')).toBeTruthy();
    expect(covered.querySelector('kt-tech-icon[data-tech="typescript"]')).toBeTruthy();
    const tags = [...covered.querySelectorAll<HTMLElement>('kt-tag-cloud .cloud > li')];
    const names = tags.map((li) => li.querySelector('.visually-hidden')!.textContent!.trim());
    // one mixed cloud by count; the zero "advanced" is left out
    expect(names).toEqual([
      'Go, language, 2 katas',
      'concurrency, topic, 2 katas',
      'Intermediate, difficulty, 2 katas',
      'TypeScript, language, 1 kata',
      'Docker, tool, 1 kata',
      'Beginner, difficulty, 1 kata',
    ]);
    const href = (i: number) => tags[i].querySelector('a')!.getAttribute('href');
    expect([0, 1, 2, 4].map(href)).toEqual(['/katas?language=go', '/katas?topic=concurrency', '/katas?difficulty=intermediate', '/katas?tool=docker']);
    expect(tags[0].style.getPropertyValue('--tag-color')).toBe(tags[3].style.getPropertyValue('--tag-color'));
    expect(tags[0].textContent!.replace(/\s+/g, '')).toContain('Go2');
    expect(tags[3].textContent!.replace(/\s+/g, '')).toContain('TypeScript1');
  });

  it('continue: requests limit=3, shows those attempts as attempt rows and links to /katas/attempts', async () => {
    const { el, load } = setup();
    await load(activity(), ['a1', 'a2', 'a3', 'a4', 'a5'].map(attempt));
    const strip = section(el, 'Continue');
    expect(strip.querySelectorAll('li').length).toBe(3);
    expect(strip.querySelector('a[href="/attempts/a1"]')).toBeTruthy();
    expect(strip.querySelector('a[href="/attempts/a4"]')).toBeNull();
    expect(strip.querySelector('a[href="/katas/attempts"]')).toBeTruthy();
    expect(strip.textContent?.toLowerCase()).toContain('needs corrections');
    expect(strip.querySelector('[role=progressbar]')?.getAttribute('aria-valuetext')).toBe('2 of 3');
    expect(strip.querySelector('kt-tech-icon[data-tech="go"]')).toBeTruthy();
  });

  it('way to the catalogue: "Browse katas" to /katas comes before the activity sections', async () => {
    const { el, load } = setup();
    await load();
    const browse = [...el.querySelectorAll('a')].find((a) => a.textContent?.trim() === 'Browse katas')!;
    expect(browse.getAttribute('href')).toBe('/katas');
    expect(browse.compareDocumentPosition(el.querySelector('kt-section')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('new learner: empty cells, and coverage and Continue link to /katas', async () => {
    const { el, stat, load } = setup();
    await load(empty);
    expect(el.querySelectorAll('[role=gridcell]').length).toBeGreaterThan(365);
    expect(el.querySelectorAll('[role=gridcell]:not(.l0)').length).toBe(0);
    expect(section(el, 'Covered').querySelector('a[href="/katas"]')).toBeTruthy();
    expect(section(el, 'Continue').querySelector('a[href="/katas"]')).toBeTruthy();
    expect(section(el, 'Continue').querySelector('kt-illustration[data-name="empty"]')).toBeTruthy();
    expect(section(el, 'Covered').querySelector('kt-illustration')).toBeNull();
    expect(stat('Versions published')).toBeUndefined();
    expect(stat('Practice (estimated)')).toBe('0 min');
  });

  it('shows the authoring tiles only when non-zero', async () => {
    const { stat, load } = setup();
    await load(activity({ totals: { ...activity().totals, versionsPublished: 2, reviewsPosted: 0 } }));
    expect(stat('Versions published')).toBe('2');
    expect(stat('Reviews posted')).toBeUndefined();
    expect(stat('Katas passed')).toBe('3');
    expect(stat('Practice (estimated)')).toBe('2 h 30 min');
  });

  it('streak tile: ember, with the last seven days ending with "to"; the other tiles carry an accent bar', async () => {
    const { el, load } = setup();
    await load(activity({ streaks: { current: 2, longest: 4 }, days: [day('2026-11-22', { started: 1 }), day('2026-11-27', { passed: 1 }), day('2026-11-28', { submitted: 1 })] }));
    const streak = [...el.querySelectorAll<HTMLElement>('kt-stat')].find((s) => s.querySelector('.label')?.textContent === 'Streak')!;
    expect(streak.getAttribute('data-tone')).toBe('ember');
    expect(streak.querySelector('kt-icon[data-icon="flame"]')).toBeTruthy();
    const week = streak.querySelector('.week')!;
    expect(week.getAttribute('aria-label')).toBe('Active on 3 of the last 7 days');
    expect([...week.querySelectorAll('i')].map((i) => (i.classList.contains('on') ? 1 : 0))).toEqual([1, 0, 0, 0, 0, 1, 1]);
    const passed = [...el.querySelectorAll<HTMLElement>('kt-stat')].find((s) => s.querySelector('.label')?.textContent === 'Katas passed')!;
    expect(passed.style.getPropertyValue('--stat-accent')).toBe('var(--chart-3)');
  });

  it('last seven days: oldest first, a day counts when any kind is non-zero', () => {
    const w = lastSevenDays({ to: '2026-11-28', days: [day('2026-11-21', { started: 1 }), day('2026-11-22', {}), day('2026-11-28', { reviewed: 1 })] });
    expect(w.map((d) => d.date)).toEqual(['2026-11-22', '2026-11-23', '2026-11-24', '2026-11-25', '2026-11-26', '2026-11-27', '2026-11-28']);
    expect(w.filter((d) => d.active).map((d) => d.date)).toEqual(['2026-11-28']);
  });

  it('section failure: the open attempts show, only the activity shows an error', async () => {
    const { fixture, http, el, flushOpen } = setup();
    http.expectOne((r) => r.url.startsWith('/api/v1/me/activity')).flush({ error: { code: 'internal', message: 'boom' } }, { status: 500, statusText: 'x' });
    flushOpen([attempt('a1')]);
    await settle(fixture);
    expect(section(el, 'Continue').querySelector('a[href="/attempts/a1"]')).toBeTruthy();
    expect(el.querySelectorAll('[role=alert]').length).toBe(1);
    expect(section(el, 'Activity').querySelector('[role=alert]')).toBeTruthy();
  });

  it('agent submits: today, the submissions number and the current week grow without a reload', async () => {
    const { fixture, http, events, cell, stat, lastWeekRow, load, flushActivity, flushOpen } = setup();
    await load();
    expect(stat('Submissions')).toBe('14');
    expect(cell('2026-11-28').getAttribute('class')).toBe('l0');

    const done = events.fire({ type: 'submission.created', attempt: 'a1', kata: 'alice/go-worker-pool' });
    const a = activity();
    flushActivity({ ...a, days: [...a.days, day('2026-11-28', { submitted: 1 })], totals: { ...a.totals, submissions: 15 } });
    flushOpen([attempt('a1')]);
    await done;
    await settle(fixture);
    expect(stat('Submissions')).toBe('15');
    expect(cell('2026-11-28').getAttribute('class')).not.toBe('l0');
    expect(lastWeekRow()).toContain(' 0 3 1 0 0 4'); // 2 + 1 submitted, 1 passed
    http.verify();
  });

  it.each(['attempt.updated', 'review.posted', 'kata.version.published'])('refetches both on %s', async (type) => {
    const { fixture, http, events, load } = setup();
    await load();
    const done = events.fire({ type } as LiveEvent);
    await load();
    await done;
    await settle(fixture);
    http.verify();
  });

  it('installation: the last section, with the one line, no login or git step, and uninstall', async () => {
    const { fixture, el, load } = setup();
    TestBed.inject(InstanceInfo).instance.set({
      cliInstall: 'curl -fsSL https://k.test/install.sh | sh', cliVersion: 'v0.1.0', installScript: 'https://k.test/install.sh',
      urls: { public: 'https://k.test', admin: 'https://k.test/admin' },
    } as never);
    await load();
    fixture.detectChanges();
    const sections = [...el.querySelectorAll<HTMLElement>('kt-section')];
    const install = sections.at(-1)!;
    expect(install.querySelector('h2')?.textContent?.trim()).toBe('Installation');
    const commands = [...install.querySelectorAll('kt-copy-command')].map((c) => c.textContent?.trim() ?? '');
    expect(commands).toHaveLength(2);
    expect(commands[0]).toContain('curl -fsSL https://k.test/install.sh | sh');
    expect(commands[1]).toContain('curl -fsSL https://k.test/uninstall.sh | sh');
    expect(install.textContent).toContain('(v0.1.0)');
    expect(install.textContent).toContain('starts your coding agent in a workspace');
    expect(install.textContent).not.toContain('katalog login');
    expect(install.textContent).not.toContain('setup-git');
  });

  it('installation without install script: the install hint and katalog setup', async () => {
    const { fixture, el, load } = setup();
    TestBed.inject(InstanceInfo).instance.set({
      cliInstall: 'brew install katalog', cliVersion: null, installScript: null,
      urls: { public: 'https://k.test', admin: 'https://k.test/admin' },
    } as never);
    await load();
    fixture.detectChanges();
    const install = [...el.querySelectorAll<HTMLElement>('kt-section')].at(-1)!;
    const commands = [...install.querySelectorAll('kt-copy-command')].map((c) => c.textContent?.trim() ?? '');
    expect(commands[0]).toContain('brew install katalog');
    expect(commands[1]).toContain('katalog setup --instance ' + location.origin);
    expect(commands).toHaveLength(2);
  });

  it("time zone: asks for the browser's zone", async () => {
    vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockReturnValue({ timeZone: 'Europe/Berlin' } as Intl.ResolvedDateTimeFormatOptions);
    const { http } = setup();
    const req = http.expectOne((r) => r.url.startsWith('/api/v1/me/activity'));
    expect(req.request.urlWithParams).toBe('/api/v1/me/activity?tz=Europe%2FBerlin');
  });

  it('time zone unknown to the server: retries once without tz', async () => {
    vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockReturnValue({ timeZone: 'Mars/Olympus' } as Intl.ResolvedDateTimeFormatOptions);
    const { fixture, http, stat, flushOpen } = setup();
    http.expectOne((r) => r.url.startsWith('/api/v1/me/activity')).flush({ error: { code: 'bad_request', message: 'unknown tz' } }, { status: 400, statusText: 'x' });
    flushOpen([]);
    await settle(fixture);
    const retry = http.expectOne((r) => r.url.startsWith('/api/v1/me/activity'));
    expect(retry.request.urlWithParams).toBe('/api/v1/me/activity');
    retry.flush(activity());
    await settle(fixture);
    expect(stat('Katas passed')).toBe('3');
    http.verify();
  });
});
