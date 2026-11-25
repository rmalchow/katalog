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
});
