import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';
import { Router, TitleStrategy, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Session, type KataSummary, type Me, type Profile } from '@katalog/shared';
import { routes } from '../../app.routes';
import { NotificationsService } from '../../shell/notifications';
import { PageTitle } from '../../title-strategy';

const profile = (handle: string, extra: Partial<Profile> = {}): Profile => ({
  handle, displayName: '', tagline: '', createdAt: '2019-12-15T12:00:00Z', ...extra,
});
const kata = (i: number): KataSummary => ({
  id: `k${i}`, owner: 'alice', name: `kata-${i}`, draft: false, title: `Kata ${i}`,
  latestVersion: { version: 'v1.0.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z' },
});
const isProfile = (h: string) => (r: { url: string }) => r.url === `/api/v1/users/${h}`;
const isKatas = (r: { url: string }) => r.url === '/api/v1/katas';

async function open(url: string, me: Me | null, unread = 0) {
  TestBed.configureTestingModule({
    providers: [
      provideRouter(routes, withComponentInputBinding()),
      provideHttpClient(),
      provideHttpClientTesting(),
      { provide: TitleStrategy, useExisting: PageTitle },
      { provide: NotificationsService, useValue: { unread: signal(unread) } },
    ],
  });
  TestBed.inject(Session).me.set(me);
  const harness = await RouterTestingHarness.create(url);
  const http = TestBed.inject(HttpTestingController);
  const el = () => harness.routeNativeElement!;
  const tick = async () => {
    await new Promise((r) => setTimeout(r));
    harness.detectChanges();
    await harness.fixture.whenStable();
  };
  const tabs = () => [...el().querySelectorAll<HTMLAnchorElement>('kt-subnav a')].map((a) => [a.textContent?.trim(), a.getAttribute('href')]);
  /** The profile answers, and the Overview's three newest katas (if it is the active tab). */
  const answer = async (p: Profile, katas: KataSummary[] | null = []) => {
    http.expectOne(isProfile(p.handle.toLowerCase())).flush(p);
    await tick();
    if (katas) http.expectOne(isKatas).flush({ katas });
    await tick();
  };
  return { harness, http, el, tick, tabs, answer, router: TestBed.inject(Router) };
}

describe('Profile layout', () => {
  it('another user\'s profile: header, tabs Overview and Katas only, Overview current', async () => {
    const { el, tabs, answer } = await open('/alice', { handle: 'bob' } as Me, 3);
    await answer(profile('alice', { displayName: 'Alice Example' }));
    expect(el().querySelector('h1')?.textContent).toContain('Alice Example');
    expect(el().textContent).toContain('@alice');
    expect(tabs()).toEqual([['Overview', '/alice'], ['Katas', '/alice/katas']]);
    expect(el().querySelector('kt-subnav a[aria-current="page"]')?.textContent?.trim()).toBe('Overview');
    // profile-crumbs: `@alice / Overview`, `@alice` linking to the profile; the tab row in kt-page's [tabs].
    const crumbs = el().querySelector('nav[aria-label=Breadcrumb]')!;
    expect([...crumbs.querySelectorAll('li')].map((li) => [li.textContent?.trim(), li.querySelector('a')?.getAttribute('href') ?? null]))
      .toEqual([['@alice', '/alice'], ['Overview', null]]);
    expect(el().querySelector('kt-page .tabs kt-subnav')).toBeTruthy();
  });

  it('own profile: six tabs, Inbox labelled with the unread count', async () => {
    const { tabs, answer } = await open('/bob', { handle: 'bob' } as Me, 3);
    await answer(profile('bob'));
    expect(tabs()).toEqual([
      ['Overview', '/bob'], ['Katas', '/bob/katas'], ['Inbox (3)', '/bob/inbox'],
      ['Attempts', '/bob/attempts'], ['Workspaces', '/bob/workspaces'], ['Settings', '/bob/settings'],
    ]);
  });

  it('own profile without unread: Inbox without a count', async () => {
    const { tabs, answer } = await open('/bob', { handle: 'bob' } as Me, 0);
    await answer(profile('bob'));
    expect(tabs()[2]).toEqual(['Inbox', '/bob/inbox']);
  });

  it('/alice/inbox as bob: the not-found page, no header, no request', async () => {
    for (const url of ['/alice/inbox', '/alice/settings', '/alice/workspaces/new', '/nobody/inbox']) {
      const { el, http, tick } = await open(url, { handle: 'bob' } as Me);
      await tick();
      expect(el().querySelector('kt-not-found')).not.toBeNull();
      expect(el().querySelector('kt-subnav')).toBeNull();
      http.verify();
      TestBed.resetTestingModule();
    }
  });

  it('signed out, an own-only tab goes to sign-in whatever the handle', async () => {
    const { router } = await open('/alice/settings', null);
    expect(router.url).toBe('/signin?returnTo=%2Falice%2Fsettings');
  });

  it('/Alice/katas becomes /alice/katas without a history entry', async () => {
    const { http, tick, router } = await open('/Alice/katas?page=2', null);
    http.expectOne(isProfile('alice')).flush(profile('alice'));
    await tick();
    expect(router.url).toBe('/alice/katas?page=2');
    http.match(isKatas);
  });

  it('a 404 profile and an invalid handle show the not-found page', async () => {
    const { el, http, tick } = await open('/carol/katas', null);
    http.expectOne(isProfile('carol')).flush({ error: { code: 'not_found', message: 'x' } }, { status: 404, statusText: 'Not Found' });
    await tick();
    expect(el().querySelector('kt-not-found')).not.toBeNull();
    expect(TestBed.inject(Title).getTitle()).toBe('Not found · Katalog');
    http.expectNone(isKatas);
    TestBed.resetTestingModule();

    const bad = await open('/al_ice', null);
    await bad.tick();
    expect(bad.el().querySelector('kt-not-found')).not.toBeNull();
    bad.http.verify();
  });

  it('/alice/stars: the not-found page without requesting the profile', async () => {
    const { el, http, tick } = await open('/alice/stars', null);
    await tick();
    expect(el().querySelector('kt-not-found')).not.toBeNull();
    http.verify();
  });

  it('overview: stats and the three newest katas, link to all katas', async () => {
    const { el, http, tick } = await open('/alice', null);
    http.expectOne(isProfile('alice')).flush(profile('alice', { stats: { katas: 3, stars: 41, attemptsStarted: 120 } }));
    await tick();
    const req = http.expectOne(isKatas);
    expect(req.request.params.get('owner')).toBe('alice');
    expect(req.request.params.get('limit')).toBe('3');
    req.flush({ katas: [kata(1), kata(2), kata(3)] });
    await tick();
    const text = el().textContent!.replace(/\s+/g, ' ');
    expect(text).toContain('3 katas');
    expect(text).toContain('41 stars');
    expect(text).toContain('120 attempts');
    expect(el().querySelectorAll('li[ktKataRow]').length).toBe(3);
    expect(el().querySelector('li[ktKataRow]')?.textContent).not.toContain('alice/');
    expect(el().querySelector('a[href="/alice/katas"]:not(kt-subnav a)')?.textContent).toContain('All katas');
  });

  /* jsdom has no layout: this asserts the computed styles that produce the rhythm, not rendered pixels. */
  it('overview spacing: outlet takes no gap slot, overview stacks tiles and section with the page gap', async () => {
    const { el, http, tick } = await open('/alice', null);
    http.expectOne(isProfile('alice')).flush(profile('alice', { stats: { katas: 3, stars: 1, attemptsStarted: 1 } }));
    await tick();
    http.expectOne(isKatas).flush({ katas: [] });
    await tick();
    const css = (e: Element) => getComputedStyle(e);
    expect(css(el().querySelector('router-outlet')!).display).toBe('none');
    const host = el().querySelector('kt-profile-layout kt-section')!.parentElement!;
    expect(css(host).display).toBe('flex');
    expect(css(host).flexDirection).toBe('column');
    // jsdom drops the `gap` shorthand from computed style, so read the rule text.
    expect([...document.querySelectorAll('style')].some((st) => st.textContent!.includes('flex-direction:column;gap:var(--space-5)') || /flex-direction: column;\s*gap: var\(--space-5\)/.test(st.textContent!))).toBe(true);
    expect(css(el().querySelector('.stats')!).marginBottom).toBe('0px');
  });

  it('katas tab: section card, page 1 of 2 shows 1–10 of 12, Next page goes to ?page=2 with offset=10', async () => {
    const { el, http, tick, router } = await open('/alice/katas', null);
    http.expectOne(isProfile('alice')).flush(profile('alice'));
    await tick();
    const first = http.expectOne(isKatas);
    const p = first.request.params;
    expect([p.get('owner'), p.get('offset'), p.get('limit'), p.has('after'), p.has('sort')]).toEqual(['alice', '0', '10', false, false]);
    first.flush({ katas: Array.from({ length: 10 }, (_, i) => kata(i)), total: 12, nextOffset: 10 });
    await tick();
    expect(el().querySelector('kt-section h2')?.textContent).toBe('Katas');
    expect(el().querySelectorAll('kt-section li[ktKataRow]').length).toBe(10);
    expect(el().querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 12');
    el().querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.click();
    await tick();
    expect(router.url).toBe('/alice/katas?page=2');
    const second = http.expectOne(isKatas);
    expect([second.request.params.get('offset'), second.request.params.get('limit')]).toEqual(['10', '10']);
    second.flush({ katas: [kata(10), kata(11)], total: 12, nextOffset: null });
    await tick();
    expect(el().querySelectorAll('li[ktKataRow]').length).toBe(2);
    expect(el().querySelector('kt-pager .range')?.textContent).toContain('Showing 11–12 of 12');
    expect(el().querySelector('button[aria-label="Page 2"]')?.getAttribute('aria-current')).toBe('page');
  });

  it('katas tab: opens ?page=2&size=20 with one request of offset 20, limit 20', async () => {
    const { http, tick } = await open('/alice/katas?page=2&size=20', null);
    http.expectOne(isProfile('alice')).flush(profile('alice'));
    await tick();
    const req = http.expectOne(isKatas);
    expect([req.request.params.get('offset'), req.request.params.get('limit')]).toEqual(['20', '20']);
  });

  it('katas tab: linked filters are requested and fill the form; facets carry owner and q', async () => {
    const { el, http, tick } = await open('/alice/katas?q=pool&language=go&sort=title', { handle: 'bob' } as Me);
    http.expectOne(isProfile('alice')).flush(profile('alice'));
    await tick();
    const req = http.expectOne(isKatas);
    const p = req.request.params;
    expect([p.get('owner'), p.get('q'), p.get('language'), p.get('sort'), p.get('offset')]).toEqual(['alice', 'pool', 'go', 'title', '0']);
    req.flush({ katas: [kata(1)], total: 1, nextOffset: null });
    await tick();
    expect(el().querySelector<HTMLInputElement>('kt-search-input input')?.value).toBe('pool');
    expect(el().querySelector('button[aria-label="Remove Language filter"]')).not.toBeNull();
    const radios = [...el().querySelectorAll<HTMLButtonElement>('kt-segmented[aria-label="Sort"] button')];
    expect(radios[1].getAttribute('aria-checked')).toBe('true');

    vi.useFakeTimers();
    try {
      const input = [...el().querySelectorAll('kt-combobox')].find((c) => c.querySelector('label')?.textContent === 'Language')!.querySelector('input')!;
      input.focus();
      input.value = 'r';
      input.dispatchEvent(new Event('input'));
      await vi.advanceTimersByTimeAsync(200);
    } finally {
      vi.useRealTimers();
    }
    const f = http.expectOne((r) => r.url === '/api/v1/katas/facets').request.params;
    expect([f.get('field'), f.get('term'), f.get('owner'), f.get('q')]).toEqual(['language', 'r', 'alice', 'pool']);
  });

  it('katas tab: nothing matches says so and Clear goes to /alice/katas', async () => {
    const { el, http, tick, router } = await open('/alice/katas?language=cobol', null);
    http.expectOne(isProfile('alice')).flush(profile('alice'));
    await tick();
    http.expectOne(isKatas).flush({ katas: [], total: 0, nextOffset: null });
    await tick();
    expect(el().textContent).toContain('No katas match.');
    [...el().querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Clear filters')!.click();
    await tick();
    expect(router.url).toBe('/alice/katas');
    http.expectOne(isKatas);
  });

  it('katas tab: own drafts filtered are listed and marked', async () => {
    const { el, http, tick } = await open('/alice/katas?q=lifetimes', { handle: 'alice' } as Me);
    http.expectOne(isProfile('alice')).flush(profile('alice'));
    await tick();
    const req = http.expectOne(isKatas);
    expect(req.request.params.get('q')).toBe('lifetimes');
    req.flush({ katas: [{ ...kata(1), name: 'rust-lifetimes', draft: true, title: '', latestVersion: null }], total: 1, nextOffset: null });
    await tick();
    const row = el().querySelector('li[ktKataRow]')!;
    expect(row.textContent).toContain('rust-lifetimes');
    expect(row.querySelector('kt-badge')?.textContent).toContain('Draft');
  });

  it('keeps the header while switching tabs', async () => {
    const { harness, el, http, tick, answer } = await open('/alice', null);
    await answer(profile('alice'));
    const h1 = el().querySelector('h1');
    await harness.navigateByUrl('/alice/katas');
    await tick();
    http.expectNone(isProfile('alice'));
    http.expectOne(isKatas);
    expect(el().querySelector('h1')).toBe(h1);
  });

  it('titles a user without display name "@handle"', async () => {
    const { answer } = await open('/smoke', null);
    await answer(profile('smoke'));
    expect(TestBed.inject(Title).getTitle()).toBe('@smoke · Katalog');
  });

  async function line(tagline: string) {
    const { el, answer } = await open('/alice', null);
    await answer(profile('alice', { displayName: 'Alice', tagline }));
    return el();
  }

  it('shows "tagline | Joined Mon YYYY" under the name', async () => {
    expect((await line('I like trains')).textContent!.replace(/\s+/g, ' ')).toContain('I like trains | Joined Dec 2019');
  });

  it('shows only "Joined ..." without a tagline', async () => {
    const root = await line('');
    expect(root.textContent).toContain('Joined Dec 2019');
    expect(root.querySelector('.line')?.textContent).not.toContain('|');
  });

  it('shows markup in the tagline literally', async () => {
    const root = await line('<b>hi</b> **x**');
    expect(root.textContent).toContain('<b>hi</b> **x** | Joined');
    expect(root.querySelector('b')).toBeNull();
  });
});

describe('breadcrumb below a tab (page-breadcrumbs)', () => {
  const crumbs = (el: HTMLElement) =>
    [...el.querySelectorAll('nav[aria-label=Breadcrumb] li')].map((li) => [li.textContent?.trim(), li.querySelector('a')?.getAttribute('href') ?? null]);
  const ws = {
    id: 'w1', owner: 'bob', name: 'go-practice', objective: '', cloneUrl: 'https://x/git/bob/go-practice.git',
    persona: { owner: 'katalog', name: 'p', title: 'P' }, agent: { owner: 'katalog', name: 'a', title: 'A' },
    generatedCommit: null, generatedAt: null, outdated: false, createdAt: '2026-11-26T10:00:00Z',
  };
  /** Answers every request but the profile's with what the page needs to render. */
  const flushRest = (http: HttpTestingController) => {
    for (const r of http.match(() => true)) {
      if (r.request.url === '/api/v1/workspaces/w1') r.flush(ws);
      else if (r.request.url === '/api/v1/personas') r.flush({ personas: [] });
      else if (r.request.url === '/api/v1/agents') r.flush({ agents: [] });
      else if (r.request.url === '/api/v1/workspaces') r.flush({ workspaces: [], total: 0, nextOffset: null });
      else r.flush({});
    }
  };

  it('Workspace pages: `@bob / Workspaces / go-practice`, then `@bob / Workspaces / New workspace`; the tab `@bob / Workspaces`', async () => {
    const { el, http, tick, router } = await open('/bob/workspaces/w1', { handle: 'bob' } as Me);
    http.expectOne(isProfile('bob')).flush(profile('bob'));
    await tick();
    flushRest(http);
    await tick();
    await tick();
    expect(crumbs(el())).toEqual([['@bob', '/bob'], ['Workspaces', '/bob/workspaces'], ['go-practice', null]]);

    await router.navigateByUrl('/bob/workspaces/new');
    await tick();
    flushRest(http);
    await tick();
    expect(crumbs(el())).toEqual([['@bob', '/bob'], ['Workspaces', '/bob/workspaces'], ['New workspace', null]]);

    await router.navigateByUrl('/bob/workspaces');
    await tick();
    flushRest(http);
    await tick();
    expect(crumbs(el())).toEqual([['@bob', '/bob'], ['Workspaces', null]]);
  });

  it('profile-crumbs: every tab `@bob / <Tab>`, a settings section `@bob / Settings / <Section>`', async () => {
    const { el, http, tick, router } = await open('/bob/attempts', { handle: 'bob' } as Me);
    http.expectOne(isProfile('bob')).flush(profile('bob'));
    await tick();
    for (const [url, want] of [
      ['/bob/attempts', [['@bob', '/bob'], ['Attempts', null]]],
      ['/bob/katas', [['@bob', '/bob'], ['Katas', null]]],
      ['/bob/inbox', [['@bob', '/bob'], ['Inbox', null]]],
      ['/bob/settings/tokens', [['@bob', '/bob'], ['Settings', '/bob/settings'], ['Tokens', null]]],
      ['/bob', [['@bob', '/bob'], ['Overview', null]]],
    ] as const) {
      if (router.url !== url) await router.navigateByUrl(url);
      await tick();
      const empty = { items: [], katas: [], attempts: [], workspaces: [], preferences: [], tokens: [], total: 0, nextOffset: null };
      for (const r of http.match(() => true)) {
        if (r.request.url.includes('/activity')) r.flush({ error: { code: 'not_found', message: 'x' } }, { status: 404, statusText: 'Not Found' });
        else r.flush(empty);
      }
      await tick();
      expect(crumbs(el()), url).toEqual(want as unknown as [string, string | null][]);
    }
  });

  it('profile-crumbs: an inbox item `@bob / Inbox / <title>`', async () => {
    const { el, http, tick } = await open('/bob/inbox/n1', { handle: 'bob' } as Me);
    http.expectOne(isProfile('bob')).flush(profile('bob'));
    await tick();
    const n = { id: 'n1', type: 't', title: 'Claude Code has 4 questions for you', text: '', read: true, createdAt: '2026-11-29T10:00:00Z', link: { label: 'Answer', href: '/q/x' }, links: [] };
    for (const r of http.match(() => true)) {
      if (r.request.url === '/api/v1/me/notifications/n1') r.flush(n);
      else if (r.request.url === '/api/v1/me/notifications') r.flush({ items: [n], total: 1, nextOffset: null });
      else r.flush({});
    }
    await tick();
    await tick();
    expect(crumbs(el())).toEqual([['@bob', '/bob'], ['Inbox', '/bob/inbox'], ['Claude Code has 4 questions for you', null]]);
  });

  it('profile-crumbs: /bob/questionnaires redirects to /bob, also for another handle', async () => {
    const { router, http } = await open('/bob/questionnaires?status=open', { handle: 'bob' } as Me);
    expect(router.url).toBe('/bob');
    http.match(() => true);
    TestBed.resetTestingModule();
    const other = await open('/alice/questionnaires', { handle: 'bob' } as Me);
    expect(other.router.url).toBe('/alice');
    other.http.match(() => true);
  });
});
