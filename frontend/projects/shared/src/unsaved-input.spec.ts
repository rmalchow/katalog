import { DestroyRef, EnvironmentInjector, createEnvironmentInjector } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { UnsavedInput } from './unsaved-input';

describe('UnsavedInput', () => {
  function child(): EnvironmentInjector {
    return createEnvironmentInjector([], TestBed.inject(EnvironmentInjector));
  }

  it('has nothing without registrations', () => {
    expect(TestBed.inject(UnsavedInput).has()).toBe(false);
  });

  it('asks every registered function', () => {
    const unsaved = TestBed.inject(UnsavedInput);
    let dirty = false;
    TestBed.runInInjectionContext(() => unsaved.track(() => false));
    TestBed.runInInjectionContext(() => unsaved.track(() => dirty));
    expect(unsaved.has()).toBe(false);
    dirty = true;
    expect(unsaved.has()).toBe(true);
  });

  it('ends the registration with the caller DestroyRef', () => {
    const unsaved = TestBed.inject(UnsavedInput);
    const injector = child();
    injector.runInContext(() => unsaved.track(() => true));
    expect(unsaved.has()).toBe(true);
    injector.destroy();
    expect(unsaved.has()).toBe(false);
  });

  it('takes an explicit destroyRef and ends early through the returned function', () => {
    const unsaved = TestBed.inject(UnsavedInput);
    const injector = child();
    const off = unsaved.track(() => true, { destroyRef: injector.get(DestroyRef) });
    expect(unsaved.has()).toBe(true);
    off();
    expect(unsaved.has()).toBe(false);
    injector.destroy();
  });

  it('treats a throwing check as no unsaved input', () => {
    const unsaved = TestBed.inject(UnsavedInput);
    TestBed.runInInjectionContext(() =>
      unsaved.track(() => {
        throw new Error('bug');
      }),
    );
    expect(unsaved.has()).toBe(false);
  });
});
