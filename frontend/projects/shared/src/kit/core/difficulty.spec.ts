import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { Difficulty } from './difficulty';

@Component({ imports: [Difficulty], template: `<kt-difficulty [value]="value()" />` })
class Host {
  readonly value = signal('intermediate');
}

function render(value: string) {
  const f = TestBed.createComponent(Host);
  f.componentInstance.value.set(value);
  f.detectChanges();
  return f.nativeElement.querySelector('kt-difficulty') as HTMLElement;
}

describe('kt-difficulty', () => {
  it.each([
    ['beginner', 'Beginner', 1],
    ['Intermediate', 'Intermediate', 2],
    ['advanced', 'Advanced', 3],
  ])('%s: tone, label and %s dots filled', (value, label, filled) => {
    const el = render(value);
    expect(el.getAttribute('data-level')).toBe(label.toLowerCase());
    expect(el.textContent!.trim()).toBe(label);
    expect(el.querySelectorAll('i').length).toBe(3);
    expect(el.querySelectorAll('i.on').length).toBe(filled);
    expect(el.querySelector('.dots')?.getAttribute('aria-hidden')).toBe('true');
  });

  it('shows an unknown value as written, neutral, without dots', () => {
    const el = render('expert');
    expect(el.getAttribute('data-level')).toBeNull();
    expect(el.textContent!.trim()).toBe('expert');
    expect(el.querySelector('.dots')).toBeNull();
  });
});
