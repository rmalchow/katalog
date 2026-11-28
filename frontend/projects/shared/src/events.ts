import { DOCUMENT, DestroyRef, Injectable, InjectionToken, effect, inject, signal, untracked } from '@angular/core';
import { Session } from './session';

/** An event of the live stream: its type plus the ids it carries (design.md Decision 1). */
export type LiveEvent = {
  type: string;
  attempt?: string;
  submission?: string;
  kata?: string;
  version?: string;
  workspace?: string;
  user?: string;
  notification?: string;
  questionnaire?: string;
  question?: string;
  /** ai.job.updated of a kata check (kata-checks Decision 3): the kata's id, which survives a rename, and the check. */
  kataId?: string;
  check?: string;
};

/** The part of `EventSource` the service uses; tests provide a fake through `EVENT_SOURCE`. */
export interface EventSourceLike {
  readonly readyState: number;
  onerror: ((ev: Event) => unknown) | null;
  addEventListener(type: string, listener: (ev: MessageEvent) => void): void;
  close(): void;
}

/**
 * Creates a stream. Same-origin (`/api/v1/events` on www. and admin. alike, like `ApiClient`), so the
 * session cookie goes along without `withCredentials`. Null where there is no `EventSource` (jsdom in
 * unit tests that render the shell without a fake): the tab then simply has no live updates.
 */
export const EVENT_SOURCE = new InjectionToken<(url: string) => EventSourceLike | null>('EVENT_SOURCE', {
  providedIn: 'root',
  factory: () => (url) => (typeof EventSource === 'undefined' ? null : new EventSource(url)),
});

const STREAM_URL = '/api/v1/events';
const FOLLOW_URL = '/api/v1/events?follow=1';
const WINDOW = 300;
const HINT_AFTER = 10_000;
const BACKOFF_MIN = 1_000;
const BACKOFF_MAX = 60_000;
const CLOSED = 2; // EventSource.CLOSED

/** A `navigate` event of a following stream (follow-agent design.md Decision 6). */
export type NavigateEvent = { path: string; label: string; client: string | null };

interface Sub {
  types: readonly string[];
  match: (e: LiveEvent) => boolean;
  refetch: () => unknown;
  timer?: ReturnType<typeof setTimeout>;
  running: boolean;
  again: boolean;
  deferred: boolean;
}

/**
 * The tab's live event stream (design.md Decision 9), shared by every page through `on()`. Opens as
 * soon as `Session.me()` is a user (kt-shell instantiates it at app start), closes when it becomes
 * null; anonymous visitors never open one.
 */
@Injectable({ providedIn: 'root' })
export class Events {
  private readonly session = inject(Session);
  private readonly create = inject(EVENT_SOURCE);
  private readonly doc = inject(DOCUMENT);
  private readonly subs = new Set<Sub>();
  private readonly hint = signal(false);
  private readonly following = signal(false);
  private readonly navigateCbs = new Set<(e: NavigateEvent) => void>();

  private wanted = false;
  private source: EventSourceLike | null = null;
  private listened = new Set<string>();
  private helloSeen = false;
  private failures = 0;
  private retryTimer?: ReturnType<typeof setTimeout>;
  private hintTimer?: ReturnType<typeof setTimeout>;

  /** True after 10 s without an open stream while one is wanted; drives the "Reconnecting…" hint. */
  readonly reconnecting = this.hint.asReadonly();

  /** Whether the stream is (to be) opened with `?follow=1` (follow-agent design.md Decision 6). */
  readonly follow = this.following.asReadonly();

  constructor() {
    effect(() => {
      const me = this.session.me();
      untracked(() => (me ? this.want() : me === null && this.stop()));
    });
    const visible = () => {
      if (this.doc.visibilityState === 'hidden') return;
      for (const s of this.subs) {
        if (!s.deferred) continue;
        s.deferred = false;
        this.run(s);
      }
    };
    this.doc.addEventListener('visibilitychange', visible);
    inject(DestroyRef).onDestroy(() => {
      this.doc.removeEventListener('visibilitychange', visible);
      this.stop();
    });
  }

  /**
   * Runs `refetch` when an event of one of `types` arrives for which `match` is true (coalesced per
   * 300 ms), and on every `hello` after the tab's first. Lives as long as the calling injection
   * context, or `opts.destroyRef`; the returned function ends it earlier.
   */
  on(
    types: readonly string[],
    match: (e: LiveEvent) => boolean,
    refetch: () => unknown,
    opts?: { destroyRef?: DestroyRef },
  ): () => void {
    const sub: Sub = { types, match, refetch, running: false, again: false, deferred: false };
    this.subs.add(sub);
    types.forEach((t) => this.listen(t));
    const off = () => {
      this.subs.delete(sub);
      clearTimeout(sub.timer);
    };
    const unregister = (opts?.destroyRef ?? inject(DestroyRef)).onDestroy(off);
    return () => {
      unregister();
      off();
    };
  }

  /**
   * Switches between a normal and a following stream; reconnects at once when a stream is open or
   * wanted. Sign-out does not reset it: `FollowAgent` (www) owns that (follow-agent design.md Decision 6).
   */
  setFollow(on: boolean): void {
    if (this.following() === on) return;
    this.following.set(on);
    if (!this.wanted) return;
    this.source?.close();
    this.source = null;
    clearTimeout(this.retryTimer);
    this.retryTimer = undefined;
    this.connect();
  }

  /**
   * Calls `cb` for every `navigate` event: not coalesced, not deferred in hidden tabs, never for
   * `hello`. The returned function ends it (follow-agent design.md Decision 6).
   */
  onNavigate(cb: (e: NavigateEvent) => void): () => void {
    this.navigateCbs.add(cb);
    return () => this.navigateCbs.delete(cb);
  }

  private want(): void {
    if (this.wanted) return;
    this.wanted = true;
    this.armHint();
    this.connect();
  }

  private stop(): void {
    this.wanted = false;
    this.source?.close();
    this.source = null;
    clearTimeout(this.retryTimer);
    clearTimeout(this.hintTimer);
    this.retryTimer = this.hintTimer = undefined;
    this.failures = 0;
    this.hint.set(false);
  }

  private connect(): void {
    this.retryTimer = undefined;
    const source = this.create(this.following() ? FOLLOW_URL : STREAM_URL);
    if (!source) {
      this.stop();
      return;
    }
    this.source = source;
    this.listened = new Set();
    this.listen('hello');
    this.listen('session.ended');
    this.listen('navigate');
    for (const s of this.subs) s.types.forEach((t) => this.listen(t));
    source.onerror = () => {
      if (this.source !== source) return;
      this.armHint();
      // CONNECTING: the browser retries by itself. CLOSED (an HTTP error): it never will.
      if (source.readyState === CLOSED) void this.recover(source);
    };
  }

  /** Named SSE events need a listener each; added once per type and stream. */
  private listen(type: string): void {
    if (!this.source || this.listened.has(type)) return;
    this.listened.add(type);
    const source = this.source;
    source.addEventListener(type, (ev) => {
      if (this.source === source) this.receive(type, ev.data);
    });
  }

  private receive(type: string, data: unknown): void {
    if (type === 'hello') {
      clearTimeout(this.hintTimer);
      this.hintTimer = undefined;
      this.hint.set(false);
      this.failures = 0;
      if (this.helloSeen) this.subs.forEach((s) => this.trigger(s));
      this.helloSeen = true;
      return;
    }
    if (type === 'session.ended') {
      this.stop();
      void this.session.load();
      return;
    }
    if (type === 'navigate') {
      this.navigate(data);
      return;
    }
    let e: LiveEvent;
    try {
      e = { ...JSON.parse(String(data)), type };
    } catch {
      e = { type };
    }
    for (const s of this.subs) {
      try {
        if (s.types.includes(type) && s.match(e)) this.trigger(s);
      } catch {
        // a throwing match is the page's bug; it must not stop the other subscriptions
      }
    }
  }

  private navigate(data: unknown): void {
    let d: { path?: unknown; label?: unknown; client?: unknown };
    try {
      d = JSON.parse(String(data));
    } catch {
      return;
    }
    if (typeof d?.path !== 'string') return;
    const e: NavigateEvent = {
      path: d.path,
      label: typeof d.label === 'string' ? d.label : '',
      client: typeof d.client === 'string' && d.client ? d.client : null,
    };
    for (const cb of this.navigateCbs) {
      try {
        cb(e);
      } catch {
        // a throwing callback must not stop the others
      }
    }
  }

  /** Starts the subscription's 300 ms window; events inside it are absorbed. */
  private trigger(s: Sub): void {
    if (!this.subs.has(s) || s.timer) return;
    if (s.running) {
      s.again = true;
      return;
    }
    s.timer = setTimeout(() => {
      s.timer = undefined;
      if (this.doc.visibilityState === 'hidden') s.deferred = true;
      else this.run(s);
    }, WINDOW);
  }

  private async run(s: Sub): Promise<void> {
    if (s.running) {
      s.again = true;
      return;
    }
    s.running = true;
    try {
      // ponytail: only a Promise result is awaited (pages refetch through ApiClient, which returns
      // Promises); anything else, an Observable included, counts as done when refetch returns.
      await s.refetch();
    } catch {
      // a failed live refetch keeps what is shown (the page's job); the next event tries again
    } finally {
      s.running = false;
      if (s.again) {
        s.again = false;
        this.trigger(s);
      }
    }
  }

  /** The stream closed for good: signed out stops, anything else retries with backoff. */
  private async recover(source: EventSourceLike): Promise<void> {
    source.close();
    this.source = null;
    await this.session.load();
    if (!this.wanted || this.source || this.retryTimer) return;
    if (!this.session.me()) {
      this.stop();
      return;
    }
    const delay = Math.min(BACKOFF_MAX, BACKOFF_MIN * 2 ** this.failures++);
    this.retryTimer = setTimeout(() => this.connect(), delay * (0.8 + Math.random() * 0.4));
  }

  private armHint(): void {
    this.hintTimer ??= setTimeout(() => this.hint.set(true), HINT_AFTER);
  }
}
