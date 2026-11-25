import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import { Tooltip } from './tooltip';

@Component({
  imports: [Tooltip],
  template: `
    <button type="button" ktTooltip="Delete token laptop">Delete</button>
    <button type="button" aria-label="Copy" ktTooltip="Copy">x</button>
  `,
})
class Host {}

const panel = () => document.querySelector('.kt-tooltip');

describe('Tooltip', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('shows on focus and hides on Escape', () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const button: HTMLButtonElement = fixture.nativeElement.querySelector('button');
    button.focus();
    button.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    expect(panel()?.textContent).toBe('Delete token laptop');
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    expect(panel()).toBeNull();
  });

  it('describes the host only when its name differs from the text', () => {
    const fixture = TestBed.createComponent(Host);
    fixture.detectChanges();
    const [del, copy]: HTMLButtonElement[] = Array.from(fixture.nativeElement.querySelectorAll('button'));
    const id = del.getAttribute('aria-describedby');
    expect(id).toBeTruthy();
    expect(document.getElementById(id!)?.textContent).toBe('Delete token laptop');
    expect(copy.hasAttribute('aria-describedby')).toBe(false);
  });
});
