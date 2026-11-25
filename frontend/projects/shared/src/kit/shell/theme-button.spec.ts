import { TestBed } from '@angular/core/testing';
import { beforeEach, describe, expect, it } from 'vitest';
import { Theme } from '../../theme';
import { ThemeButton } from './theme-button';

describe('ThemeButton', () => {
  beforeEach(() => TestBed.inject(Theme).set('system'));

  it('cycles the theme and labels the next choice', async () => {
    const fixture = TestBed.createComponent(ThemeButton);
    await fixture.whenStable();
    const button: HTMLButtonElement = fixture.nativeElement.querySelector('button');
    expect(button.getAttribute('aria-label')).toBe('Theme: System. Switch to Light.');
    expect(button.querySelector('kt-icon')?.getAttribute('data-icon')).toBe('system');
    button.click();
    await fixture.whenStable();
    expect(TestBed.inject(Theme).choice()).toBe('light');
    expect(button.getAttribute('aria-label')).toBe('Theme: Light. Switch to Dark.');
    expect(button.querySelector('kt-icon')?.getAttribute('data-icon')).toBe('sun');
    TestBed.inject(Theme).set('system');
  });
});
