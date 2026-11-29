import { Component, signal, type WritableSignal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Events, Session, Toasts, UnsavedInput, type Me, type NavigateEvent } from '@katalog/shared';
import { FollowAgent, followablePath } from './follow-agent';

@Component({ template: '<h1>Page</h1>' })
class Stub {}

const ATTEMPT = '0b6f2c1e-0000-4000-8000-000000000001';

/** follow-agent design.md Decision 6. */
describe('FollowAgent', () => {
  let follow: WritableSignal<boolean>;
  let navigate: ((e: NavigateEvent) => void) | undefined;
  let setFollow: ReturnType<typeof vi.fn>;

  function setup(stored: string | null = null) {
    if (stored) sessionStorage.setItem('katalog.follow', stored);
    follow = signal(false);
    navigate = undefined;
    setFollow = vi.fn((on: boolean) => follow.set(on));
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{ path: '**', component: Stub }]),
        provideHttpClient(),
        provideHttpClientTesting(),
        {
          provide: Events,
          useValue: { follow: follow.asReadonly(), setFollow, onNavigate: (cb: (e: NavigateEvent) => void) => ((navigate = cb), () => undefined) },
        },
      ],
    });
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    const agent = TestBed.inject(FollowAgent);
    TestBed.tick();
    return { agent, router: TestBed.inject(Router), info: vi.spyOn(TestBed.inject(Toasts), 'info') };
  }
  afterEach(() => sessionStorage.removeItem('katalog.follow'));

  it('restores following from sessionStorage', () => {
    const { agent } = setup('1');
    expect(setFollow).toHaveBeenCalledWith(true);
    expect(agent.following()).toBe(true);
  });

  it('is off without a stored choice', () => {
    const { agent } = setup();
    expect(setFollow).toHaveBeenCalledWith(false);
    expect(agent.following()).toBe(false);
  });

  it('is off when sessionStorage throws', () => {
    const get = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    const { agent } = setup();
    expect(agent.following()).toBe(false);
    get.mockRestore();
  });

  it('toggle writes the choice; sign-out turns it off and clears storage', () => {
    const { agent } = setup();
    agent.toggle();
    expect(agent.following()).toBe(true);
    expect(sessionStorage.getItem('katalog.follow')).toBe('1');
    TestBed.inject(Session).me.set(null);
    TestBed.tick();
    expect(agent.following()).toBe(false);
    expect(sessionStorage.getItem('katalog.follow')).toBeNull();
  });

  it('navigates to an allowed path and shows the notice; a later navigation of the user clears it', async () => {
    const { agent, router } = setup('1');
    await router.navigateByUrl('/dashboard');
    navigate!({ path: `/attempts/${ATTEMPT}`, label: 'Attempt go-worker-pool-1', client: 'Claude Code' });
    await vi.waitFor(() => expect(router.url).toBe(`/attempts/${ATTEMPT}`), { timeout: 10_000 });
    expect(agent.notice()).toEqual({ label: 'Attempt go-worker-pool-1', client: 'Claude Code' });
    await router.navigateByUrl('/katas');
    expect(agent.notice()).toBeNull();
  });

  it('does nothing when the tab already shows the path', async () => {
    const { agent, router, info } = setup('1');
    await router.navigateByUrl('/katas?q=worker%20pool');
    const nav = vi.spyOn(router, 'navigateByUrl');
    navigate!({ path: '/katas?q=worker%20pool', label: 'Katas matching “worker pool”', client: null });
    expect(nav).not.toHaveBeenCalled();
    expect(info).not.toHaveBeenCalled();
    expect(agent.notice()).toBeNull();
  });

  it('offers a toast instead of navigating over unsaved input', async () => {
    const { agent, router, info } = setup('1');
    await router.navigateByUrl(`/attempts/${ATTEMPT}`);
    TestBed.runInInjectionContext(() => TestBed.inject(UnsavedInput).track(() => true));
    const nav = vi.spyOn(router, 'navigateByUrl');
    navigate!({ path: '/dashboard', label: 'Dashboard', client: 'Claude Code' });
    expect(nav).not.toHaveBeenCalled();
    expect(agent.notice()).toBeNull();
    expect(info).toHaveBeenCalledTimes(1);
    const [message, options] = info.mock.calls[0];
    expect(message).toBe('Your agent wants to show Dashboard');
    expect(options?.action?.label).toBe('Open');
    expect(router.serializeUrl(options!.action!.link as ReturnType<Router['parseUrl']>)).toBe('/dashboard');
  });

  it('ignores a path that is not one of the shapes', async () => {
    const { router, info } = setup('1');
    await router.navigateByUrl('/dashboard');
    const nav = vi.spyOn(router, 'navigateByUrl');
    navigate!({ path: '/device?user_code=WDJB-MJHT', label: 'Device', client: null });
    expect(nav).not.toHaveBeenCalled();
    expect(info).not.toHaveBeenCalled();
  });

  it('dismissNotice clears the notice', async () => {
    const { agent, router } = setup('1');
    await router.navigateByUrl('/dashboard');
    navigate!({ path: '/katas/mine', label: 'My katas', client: null });
    await vi.waitFor(() => expect(router.url).toBe('/katas/mine'), { timeout: 10_000 });
    agent.dismissNotice();
    expect(agent.notice()).toBeNull();
  });
});

describe('followablePath', () => {
  it.each([
    '/dashboard', '/katas', '/katas?q=worker+pool', '/katas/mine', '/katas/attempts', '/katas/alice/go-worker-pool',
    '/katas/alice/go-worker-pool/files', '/katas/alice/go-worker-pool/reviews', `/attempts/${ATTEMPT}`, `/q/${ATTEMPT}`,
    '/alice', '/alice/workspaces', '/alice/questionnaires', `/alice/workspaces/${ATTEMPT}`,
  ])('accepts %s', (p) => expect(followablePath(p)).toBe(true));

  it.each([
    '/device', '/device?user_code=WDJB-MJHT', '/signin', '/account', '/admin', '/settings', '/a', '/alice/settings',
    '/alice/settings/tokens', '/alice/inbox', '/alice/workspaces/new', '/katas/alice/go-worker-pool/settings',
    '//evil.example', '/%2e%2e/admin', 'https://evil.example/dashboard', '/dashboard#x', '/-bad', '/device/workspaces',
  ])('rejects %s', (p) => expect(followablePath(p)).toBe(false));
});
