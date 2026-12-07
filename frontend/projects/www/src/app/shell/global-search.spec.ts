import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import type { QuickSearch } from '@katalog/shared';
import { GlobalSearch } from './global-search';

@Component({ template: '<a href="/x">link</a><input id="tagline" />' })
class Stub {}

@Component({
  imports: [GlobalSearch],
  template: '<kt-global-search /><a id="link" href="/x">link</a><input id="tagline" />',
})
class Host {}

const ANSWER: QuickSearch = {
  katas: [
    { id: '1', owner: 'alice', name: 'go-worker-pool', title: 'Worker pool with channels', languages: ['go'], draft: false, latestVersion: null },
    { id: '2', owner: 'carol', name: 'rust-channels', title: 'Rust channels', languages: ['rust'], draft: false, latestVersion: null },
  ],
  users: [{ handle: 'chandra', displayName: 'Chandra Rao' }],
};

describe('kt-global-search', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter([{ path: '**', component: Stub }]), provideHttpClient(), provideHttpClientTesting()],
    });
  });
  afterEach(() => vi.useRealTimers());

  async function setup() {
    const f = TestBed.createComponent(Host);
    await f.whenStable();
    vi.useFakeTimers();
    const el = f.nativeElement as HTMLElement;
    const http = TestBed.inject(HttpTestingController);
    const router = TestBed.inject(Router);
    const nav = vi.spyOn(router, 'navigateByUrl');
    const input = el.querySelector<HTMLInputElement>('kt-global-search input')!;
    const toggle = el.querySelector<HTMLButtonElement>('kt-global-search .toggle')!;
    const settle = async (ms = 0) => {
      await vi.advanceTimersByTimeAsync(ms);
      f.detectChanges();
    };
    const type = async (t: string, ms = 200) => {
      input.focus();
      input.value = t;
      input.dispatchEvent(new Event('input'));
      await settle(ms);
    };
    const key = async (k: string, target: Element = input) => {
      const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true });
      target.dispatchEvent(e);
      await settle();
      return e;
    };
    const answer = async (q: string, body: QuickSearch = ANSWER) => {
      http.expectOne((r) => r.url === '/api/v1/search' && r.params.get('q') === q).flush(body);
      await settle();
    };
    const options = () => [...document.querySelectorAll<HTMLElement>('[role=option]')];
    return { f, el, http, nav, input, toggle, settle, type, key, answer, options };
  }

  it('requests on typing and shows Katas, People and "Search all katas"', async () => {
    const { type, answer, options, input } = await setup();
    expect(input.labels?.[0]?.textContent).toBe('Search katas and people');
    expect(input.placeholder).toBe('Search');
    await type('chan');
    await answer('chan');
    const groups = [...document.querySelectorAll('[role=group]')].map((g) => document.getElementById(g.getAttribute('aria-labelledby')!)!.textContent);
    expect(groups).toEqual(['Katas', 'People']);
    // The avatar's letter is aria-hidden.
    expect(options().map((o) => [...o.querySelectorAll('.txt, .meta')].map((x) => x.textContent!.trim()).join(' '))).toEqual([
      'Worker pool with channels @alice',
      'Rust channels @carol',
      '@chandra Chandra Rao',
      'Search all katas for “chan”',
    ]);
  });

  it('discards a superseded answer', async () => {
    const { type, http, settle, options } = await setup();
    await type('cha');
    const stale = http.expectOne((r) => r.params.get('q') === 'cha');
    await type('chan');
    http.expectOne((r) => r.params.get('q') === 'chan').flush(ANSWER);
    await settle();
    stale.flush({ katas: [], users: [] });
    await settle();
    expect(options().length).toBe(4);
  });

  it('choosing a kata, a person or the last option navigates and empties the box', async () => {
    const { type, answer, options, nav, input, settle } = await setup();
    for (const [i, url] of [[0, '/katas/alice/go-worker-pool'], [2, '/chandra'], [3, '/katas?q=chan']] as const) {
      await type('chan');
      await answer('chan');
      options()[i].click();
      await settle();
      expect(nav).toHaveBeenLastCalledWith(url);
      expect(input.value).toBe('');
    }
  });

  it('Enter on typed text opens the catalogue search; Enter on the empty box opens /katas', async () => {
    const { type, key, nav, input, http } = await setup();
    await type('worker pool', 0);
    await key('Enter');
    expect(nav).toHaveBeenLastCalledWith('/katas?q=worker%20pool');
    expect(input.value).toBe('');
    await key('Enter');
    expect(nav).toHaveBeenLastCalledWith('/katas');
    http.match(() => true);
  });

  it('Enter on an active option opens it, not the catalogue', async () => {
    const { type, answer, key, nav } = await setup();
    await type('chan');
    await answer('chan');
    await key('ArrowDown');
    await key('ArrowDown');
    await key('ArrowDown');
    await key('Enter');
    expect(nav).toHaveBeenCalledTimes(1);
    expect(nav).toHaveBeenCalledWith('/chandra');
  });

  it('/ focuses the box from a link, not from text fields, editors, terminals or with a dialog open', async () => {
    const { el, key, input } = await setup();
    const link = el.querySelector<HTMLElement>('#link')!;
    link.focus();
    const e = await key('/', link);
    expect(e.defaultPrevented).toBe(true);
    expect(document.activeElement).toBe(input);

    const field = el.querySelector<HTMLInputElement>('#tagline')!;
    field.focus();
    expect((await key('/', field)).defaultPrevented).toBe(false);
    expect(document.activeElement).toBe(field);

    // Monaco types through an EditContext div, xterm through a textarea inside .xterm: neither may lose '/'.
    for (const cls of ['monaco-editor', 'xterm']) {
      const host = el.appendChild(document.createElement('div'));
      host.className = cls;
      const surface = host.appendChild(document.createElement('div'));
      surface.tabIndex = 0;
      surface.focus();
      expect((await key('/', surface)).defaultPrevented).toBe(false);
      expect(document.activeElement).toBe(surface);
      host.remove();
    }

    const dialog = document.body.appendChild(document.createElement('div'));
    dialog.setAttribute('role', 'dialog');
    link.focus();
    expect((await key('/', link)).defaultPrevented).toBe(false);
    expect(document.activeElement).toBe(link);
    dialog.remove();
  });

  it('phone: the Search button expands the box; Escape on the empty box collapses and returns focus', async () => {
    // jsdom matches no media query: show the phone button as below 40rem (a hidden button takes no focus).
    const phone = document.head.appendChild(document.createElement('style'));
    phone.textContent = 'kt-global-search .toggle { display: inline-flex !important; }';
    onTestFinished(() => phone.remove());
    const { toggle, input, key, settle } = await setup();
    expect(toggle.getAttribute('aria-label')).toBe('Search');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(document.getElementById(toggle.getAttribute('aria-controls')!)?.contains(input)).toBe(true);
    toggle.click();
    await settle();
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(document.activeElement).toBe(input);
    await key('Escape');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(toggle);
  });
});
