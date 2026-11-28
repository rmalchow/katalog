import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { Theme, type ThemeMode } from '../../theme';
import type { TechEntry } from './registry';
import { TechColours } from './tech-colours';
import { TechTile } from './tech-tile';

@Component({ imports: [TechTile], template: `<kt-tech-tile [value]="value()" [labelled]="labelled()" />` })
class Host {
  readonly value = signal<string | null>('golang');
  readonly labelled = signal(false);
}

const ACCENTS: Record<ThemeMode, { hue: string; tint: string; ink: string }> = {
  light: { hue: '#00add8', tint: '#e0f5fa', ink: '#087592' },
  dark: { hue: '#00add8', tint: '#12323d', ink: '#00add8' },
};

function render() {
  const mode = signal<ThemeMode>('light');
  TestBed.configureTestingModule({
    providers: [
      { provide: Theme, useValue: { mode } },
      {
        provide: TechColours,
        useValue: { colour: () => null, accent: (e: TechEntry | undefined, m: ThemeMode) => (e?.key === 'go' ? ACCENTS[m] : null) },
      },
    ],
  });
  const f = TestBed.createComponent(Host);
  f.detectChanges();
  const tile = (): HTMLElement => f.nativeElement.querySelector('kt-tech-tile');
  return { f, tile, mode };
}

describe('kt-tech-tile', () => {
  it('sets the accent of the current theme as custom properties and follows a theme switch', () => {
    const { f, tile, mode } = render();
    expect(tile().style.getPropertyValue('--tech-tint')).toBe('#e0f5fa');
    expect(tile().style.getPropertyValue('--tech-ink')).toBe('#087592');
    mode.set('dark');
    f.detectChanges();
    expect(tile().style.getPropertyValue('--tech-tint')).toBe('#12323d');
  });

  it('is decorative by default, an image named by the display name when labelled', () => {
    const { f, tile } = render();
    expect(tile().getAttribute('aria-hidden')).toBe('true');
    expect(tile().querySelector('kt-tech-icon')).toBeTruthy();
    f.componentInstance.labelled.set(true);
    f.detectChanges();
    expect(tile().getAttribute('role')).toBe('img');
    expect(tile().getAttribute('aria-label')).toBe('Go');
  });

  it('shows a monogram for an unknown value and the kata glyph without one, both neutral', () => {
    const { f, tile } = render();
    f.componentInstance.value.set('cargo');
    f.detectChanges();
    expect(tile().querySelector('.mono')?.textContent).toBe('Ca');
    expect(tile().style.getPropertyValue('--tech-tint')).toBe('');
    f.componentInstance.value.set(null);
    f.detectChanges();
    expect(tile().querySelector('kt-icon[data-icon="kata"]')).toBeTruthy();
  });
});
