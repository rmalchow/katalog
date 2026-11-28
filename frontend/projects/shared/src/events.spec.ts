import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { DestroyRef, EnvironmentInjector, createEnvironmentInjector } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { EVENT_SOURCE, Events, type EventSourceLike, type LiveEvent } from './events';
import type { Me } from './models';
import { Session } from './session';

/** A stream the test drives: `emit` an event, `fail` like a network (CONNECTING) or HTTP (CLOSED) error. */
class FakeSource implements EventSourceLike {
  readyState = 0;
  onerror: ((ev: Event) => unknown) | null = null;
  private readonly listeners = new Map<string, ((ev: MessageEvent) => void)[]>();
  constructor(readonly url: string) {}
  addEventListener(type: string, l: (ev: MessageEvent) => void): void {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), l]);
  }
  close(): void {
    this.readyState = 2;
  }
  emit(type: string, data: object = {}): void {
    this.readyState = 1;
    for (const l of this.listeners.get(type) ?? []) l({ data: JSON.stringify(data) } as MessageEvent);
  }
  fail(state: 0 | 2 = 2): void {
    this.readyState = state;
    this.onerror?.(new Event('error'));
  }
}

const BOB = { handle: 'bob' } as Me;
const ATTEMPT_TYPES = ['attempt.updated', 'submission.created', 'review.posted'];

describe('Events', () => {
  let sources: FakeSource[];
  let session: Session;
  let visibility: DocumentVisibilityState;
  /** What the next Session.load() answers. */
  let loads: Me | null;

  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(Math, 'random').mockReturnValue(0.5); // jitter factor 1.0
    visibility = 'visible';
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => visibility });
    sources = [];
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([]),
        {
          provide: EVENT_SOURCE,
          useValue: (url: string) => {
            const s = new FakeSource(url);
            sources.push(s);
            return s;
          },
        },
      ],
    });
    session = TestBed.inject(Session);
    loads = BOB;
    vi.spyOn(session, 'load').mockImplementation(async () => session.me.set(loads ? { ...loads } : null));
  });
  afterEach(() => {
    TestBed.resetTestingModule();
    vi.useRealTimers();
    vi.restoreAllMocks();
    delete (document as { visibilityState?: unknown }).visibilityState;
  });

  function start(me: Me | null = BOB): Events {
    session.me.set(me);
    const events = TestBed.inject(Events);
    TestBed.tick();
    return events;
  }
  function last<T>(xs: T[]): T {
    return xs[xs.length - 1];
  }
  /** A subscription counting its runs. */
  function sub(events: Events, types = ATTEMPT_TYPES, match: (e: LiveEvent) => boolean = (e) => e.attempt === 'a1') {
    const runs = { n: 0 };
    const off = TestBed.runInInjectionContext(() => events.on(types, match, () => runs.n++));
    return { runs, off };
  }

  it('opens one stream for a signed-in user without any subscription', () => {
    start();
    expect(sources.map((s) => s.url)).toEqual(['/api/v1/events']);
  });

  it('opens no stream for an anonymous visitor', () => {
    start(null);
    expect(sources).toEqual([]);
  });

  it('closes on sign-out and opens again after the next sign-in', () => {
    start();
    session.me.set(null);
    TestBed.tick();
    expect(sources[0].readyState).toBe(2);
    session.me.set({ ...BOB });
    TestBed.tick();
    expect(sources.length).toBe(2);
    // A new `me` object for the same signed-in user does not open another stream.
    session.me.set({ ...BOB });
    TestBed.tick();
    expect(sources.length).toBe(2);
  });

  it('runs a matching subscription once, 300 ms after the event', async () => {
    const events = start();
    const { runs } = sub(events);
    sources[0].emit('hello', { stream: 's1' });
    sources[0].emit('review.posted', { attempt: 'a1', submission: 's', kata: 'alice/go-worker-pool' });
    await vi.advanceTimersByTimeAsync(299);
    expect(runs.n).toBe(0);
    await vi.advanceTimersByTimeAsync(1);
    expect(runs.n).toBe(1);
  });

  it('ignores events of other types or that do not match', async () => {
    const events = start();
    const { runs } = sub(events);
    sources[0].emit('review.posted', { attempt: 'other' });
    sources[0].emit('workspace.updated', { workspace: 'w1' });
    await vi.advanceTimersByTimeAsync(1000);
    expect(runs.n).toBe(0);
  });

  it('coalesces a burst into one refetch (submit, then a review 200 ms later)', async () => {
    const events = start();
    const { runs } = sub(events);
    sources[0].emit('submission.created', { attempt: 'a1' });
    await vi.advanceTimersByTimeAsync(200);
    sources[0].emit('review.posted', { attempt: 'a1' });
    await vi.advanceTimersByTimeAsync(1000);
    expect(runs.n).toBe(1);
  });

  it('runs once more after a refetch during which events arrived', async () => {
    const events = start();
    let finish!: () => void;
    let n = 0;
    TestBed.runInInjectionContext(() =>
      events.on(ATTEMPT_TYPES, () => true, () => {
        n++;
        return new Promise<void>((r) => (finish = r));
      }),
    );
    sources[0].emit('attempt.updated', { attempt: 'a1' });
    await vi.advanceTimersByTimeAsync(300);
    expect(n).toBe(1);
    sources[0].emit('attempt.updated', { attempt: 'a1' });
    sources[0].emit('review.posted', { attempt: 'a1' });
    await vi.advanceTimersByTimeAsync(1000);
    expect(n).toBe(1); // still running
    finish();
    await vi.advanceTimersByTimeAsync(300);
    expect(n).toBe(2);
    finish();
    await vi.advanceTimersByTimeAsync(1000);
    expect(n).toBe(2);
  });

  it('keeps running after a refetch fails', async () => {
    const events = start();
    let n = 0;
    TestBed.runInInjectionContext(() => events.on(ATTEMPT_TYPES, () => true, () => (n++, Promise.reject(new Error('502')))));
    sources[0].emit('attempt.updated', {});
    await vi.advanceTimersByTimeAsync(300);
    sources[0].emit('attempt.updated', {});
    await vi.advanceTimersByTimeAsync(300);
    expect(n).toBe(2);
  });

  it('runs nothing on the first hello and every subscription on each later one', async () => {
    const events = start();
    const a = sub(events);
    const b = sub(events, ['workspace.updated'], () => false);
    sources[0].emit('hello', { stream: 's1' });
    await vi.advanceTimersByTimeAsync(1000);
    expect([a.runs.n, b.runs.n]).toEqual([0, 0]);
    sources[0].emit('hello', { stream: 's1' }); // e.g. after a hub resync
    await vi.advanceTimersByTimeAsync(300);
    expect([a.runs.n, b.runs.n]).toEqual([1, 1]);
  });

  it('refetches every subscription once when a re-established stream says hello', async () => {
    const events = start();
    const { runs } = sub(events);
    sources[0].emit('hello');
    sources[0].fail(0); // network error: EventSource reconnects by itself
    expect(sources.length).toBe(1);
    sources[0].emit('hello');
    await vi.advanceTimersByTimeAsync(300);
    expect(runs.n).toBe(1);
  });

  it('defers due refetches while the tab is hidden and runs them once when visible', async () => {
    const events = start();
    const { runs } = sub(events);
    visibility = 'hidden';
    sources[0].emit('attempt.updated', { attempt: 'a1' });
    await vi.advanceTimersByTimeAsync(300);
    sources[0].emit('review.posted', { attempt: 'a1' });
    await vi.advanceTimersByTimeAsync(5000);
    expect(runs.n).toBe(0);
    expect(sources[0].readyState).not.toBe(2); // the stream stays open
    visibility = 'visible';
    document.dispatchEvent(new Event('visibilitychange'));
    await vi.advanceTimersByTimeAsync(1000);
    expect(runs.n).toBe(1);
  });

  it('stops when the subscription ends (returned function or destroyed context)', async () => {
    const events = start();
    const first = sub(events);
    first.off();
    const parent = TestBed.inject(EnvironmentInjector);
    const child = createEnvironmentInjector([], parent);
    let n = 0;
    events.on(ATTEMPT_TYPES, () => true, () => n++, { destroyRef: child.get(DestroyRef) });
    child.destroy();
    sources[0].emit('attempt.updated', { attempt: 'a1' });
    await vi.advanceTimersByTimeAsync(1000);
    expect([first.runs.n, n]).toEqual([0, 0]);
  });

  it('closes on session.ended, reloads the session and does not reconnect', async () => {
    const events = start();
    loads = null;
    sources[0].emit('hello');
    sources[0].emit('session.ended');
    await vi.advanceTimersByTimeAsync(0);
    TestBed.tick();
    expect(sources[0].readyState).toBe(2);
    expect(session.load).toHaveBeenCalledOnce();
    expect(session.me()).toBeNull();
    await vi.advanceTimersByTimeAsync(120_000);
    expect(sources.length).toBe(1);
    expect(events.reconnecting()).toBe(false);
  });

  it('stops without a hint when a closed stream turns out to be signed out', async () => {
    const events = start();
    loads = null;
    sources[0].emit('hello');
    sources[0].fail(); // 401
    await vi.advanceTimersByTimeAsync(0);
    expect(session.load).toHaveBeenCalledOnce();
    await vi.advanceTimersByTimeAsync(120_000);
    expect(sources.length).toBe(1);
    expect(events.reconnecting()).toBe(false);
  });

  it('reconnects a closed stream with backoff from 1 s doubling to 60 s, reset by hello', async () => {
    start();
    sources[0].emit('hello');
    const delays: number[] = [];
    for (let i = 0; i < 8; i++) {
      last(sources).fail(); // 502 while the api restarts
      const before = sources.length;
      let waited = 0;
      while (sources.length === before) {
        await vi.advanceTimersByTimeAsync(100);
        waited += 100;
      }
      delays.push(waited);
    }
    expect(delays).toEqual([1000, 2000, 4000, 8000, 16000, 32000, 60000, 60000]);
    last(sources).emit('hello');
    last(sources).fail();
    await vi.advanceTimersByTimeAsync(1000);
    expect(sources.length).toBe(10);
  });

  it('jitters the backoff by up to 20 %', async () => {
    start();
    vi.mocked(Math.random).mockReturnValue(0); // factor 0.8
    sources[0].fail();
    await vi.advanceTimersByTimeAsync(799);
    expect(sources.length).toBe(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(sources.length).toBe(2);
  });

  it('shows reconnecting after 10 s without a stream, and hides it on the next hello', async () => {
    const events = start();
    sources[0].emit('hello');
    sources[0].fail();
    await vi.advanceTimersByTimeAsync(9_999);
    expect(events.reconnecting()).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(events.reconnecting()).toBe(true);
    last(sources).emit('hello');
    expect(events.reconnecting()).toBe(false);
  });

  it('shows no hint for a short blip', async () => {
    const events = start();
    sources[0].emit('hello');
    sources[0].fail(0);
    await vi.advanceTimersByTimeAsync(5000);
    sources[0].emit('hello');
    await vi.advanceTimersByTimeAsync(60_000);
    expect(events.reconnecting()).toBe(false);
  });

  it('shows the hint when the first stream never opens', async () => {
    const events = start();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(events.reconnecting()).toBe(true);
  });

  // follow-agent design.md Decision 6
  it('reconnects at once with ?follow=1 on setFollow(true), and back without it', () => {
    const events = start();
    sources[0].emit('hello');
    events.setFollow(true);
    expect(events.follow()).toBe(true);
    expect(sources[0].readyState).toBe(2);
    expect(last(sources).url).toBe('/api/v1/events?follow=1');
    events.setFollow(true);
    expect(sources.length).toBe(2);
    events.setFollow(false);
    expect(sources.map((s) => s.url)).toEqual(['/api/v1/events', '/api/v1/events?follow=1', '/api/v1/events']);
  });

  it('opens no stream on setFollow for an anonymous visitor, and follows on the next sign-in', () => {
    const events = start(null);
    events.setFollow(true);
    expect(sources).toEqual([]);
    session.me.set({ ...BOB });
    TestBed.tick();
    expect(sources.map((s) => s.url)).toEqual(['/api/v1/events?follow=1']);
  });

  it('keeps follow over sign-out (FollowAgent turns it off)', () => {
    const events = start();
    events.setFollow(true);
    session.me.set(null);
    TestBed.tick();
    expect(events.follow()).toBe(true);
  });

  it('calls onNavigate for each navigate event at once, also in a hidden tab, never for hello', () => {
    const events = start();
    events.setFollow(true);
    const got: unknown[] = [];
    const off = events.onNavigate((e) => got.push(e));
    visibility = 'hidden';
    last(sources).emit('hello', { stream: 's1', follow: true });
    last(sources).emit('navigate', { path: '/dashboard', label: 'Dashboard', client: 'Claude Code' });
    last(sources).emit('navigate', { path: '/katas/mine', label: 'My katas', client: null });
    expect(got).toEqual([
      { path: '/dashboard', label: 'Dashboard', client: 'Claude Code' },
      { path: '/katas/mine', label: 'My katas', client: null },
    ]);
    off();
    last(sources).emit('navigate', { path: '/dashboard', label: 'Dashboard', client: null });
    expect(got.length).toBe(2);
  });

  it('listens to navigate on every new stream and ignores navigate without a path', () => {
    const events = start();
    const got: unknown[] = [];
    events.onNavigate((e) => got.push(e));
    events.setFollow(true);
    last(sources).emit('navigate', { label: 'x' });
    expect(got).toEqual([]);
    last(sources).emit('navigate', { path: '/dashboard', label: 'Dashboard', client: null });
    expect(got.length).toBe(1);
  });
});
