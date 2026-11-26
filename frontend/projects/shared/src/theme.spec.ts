import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Theme } from './theme';

describe('Theme', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
    document.documentElement.removeAttribute('data-theme');
    TestBed.resetTestingModule();
  });

  it('reads the stored choice and applies data-theme', () => {
    localStorage.setItem('katalog.theme', 'dark');
    const t = TestBed.inject(Theme);
    expect(t.choice()).toBe('dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
  });

  it('stores a choice and removes the attribute and key for system', () => {
    const t = TestBed.inject(Theme);
    t.set('light');
    expect(localStorage.getItem('katalog.theme')).toBe('light');
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');
    t.set('system');
    expect(localStorage.getItem('katalog.theme')).toBeNull();
    expect(document.documentElement.hasAttribute('data-theme')).toBe(false);
  });

  it('cycles system, light, dark and back, with labels', () => {
    const t = TestBed.inject(Theme);
    expect(t.label()).toBe('System');
    expect(t.following()).toBe('light');
    t.next();
    expect(t.choice()).toBe('light');
    expect(t.label()).toBe('Light');
    t.next();
    expect(t.choice()).toBe('dark');
    expect(localStorage.getItem('katalog.theme')).toBe('dark');
    expect(t.label('dark')).toBe('Dark');
    t.next();
    expect(t.choice()).toBe('system');
    expect(document.documentElement.hasAttribute('data-theme')).toBe(false);
  });

  it('works when storage throws', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('denied'); });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('denied'); });
    vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => { throw new Error('denied'); });
    const t = TestBed.inject(Theme);
    expect(t.choice()).toBe('system');
    t.set('dark');
    expect(t.choice()).toBe('dark');
    expect(document.documentElement.getAttribute('data-theme')).toBe('dark');
    t.set('system');
    expect(t.choice()).toBe('system');
    t.next();
    expect(t.choice()).toBe('light');
    expect(document.documentElement.getAttribute('data-theme')).toBe('light');
  });

  describe('mode', () => {
    afterEach(() => vi.unstubAllGlobals());

    function stubQuery(matches: boolean) {
      const listeners: ((e: { matches: boolean }) => void)[] = [];
      const q = { matches, addEventListener: (_: string, l: (e: { matches: boolean }) => void) => listeners.push(l) };
      vi.stubGlobal('matchMedia', vi.fn(() => q));
      return (m: boolean) => listeners.forEach((l) => l({ matches: m }));
    }

    it('is the choice for light and dark', () => {
      stubQuery(true);
      const t = TestBed.inject(Theme);
      t.set('light');
      expect(t.mode()).toBe('light');
      t.set('dark');
      expect(t.mode()).toBe('dark');
    });

    it('follows the system preference and its changes for system', () => {
      const change = stubQuery(true);
      const t = TestBed.inject(Theme);
      expect(t.mode()).toBe('dark');
      change(false);
      expect(t.mode()).toBe('light');
      change(true);
      expect(t.mode()).toBe('dark');
    });

    it('is light without matchMedia', () => {
      vi.stubGlobal('matchMedia', undefined);
      expect(TestBed.inject(Theme).mode()).toBe('light');
    });
  });
});
