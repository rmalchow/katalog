import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { siGo } from 'simple-icons';
import { describe, expect, it } from 'vitest';
import { Theme, type ThemeMode } from '../../theme';
import { TechColours } from './tech-colours';
import { TechIcon, TechPill } from './tech-icon';

@Component({
  imports: [TechIcon, TechPill],
  template: `<kt-tech-icon [value]="value()" [decorative]="decorative()" /><kt-tech [value]="value()" />`,
})
class Host {
  readonly value = signal('golang');
  readonly decorative = signal(false);
}

function render(colour: (mode: ThemeMode) => string | null = () => null) {
  const mode = signal<ThemeMode>('light');
  TestBed.configureTestingModule({
    providers: [
      { provide: Theme, useValue: { mode } },
      { provide: TechColours, useValue: { colour: (_: unknown, m: ThemeMode) => colour(m) } },
    ],
  });
  const fixture = TestBed.createComponent(Host);
  fixture.detectChanges();
  const icon = (): HTMLElement => fixture.nativeElement.querySelector('kt-tech-icon');
  const pill = (): HTMLElement => fixture.nativeElement.querySelector('kt-tech');
  return { fixture, icon, pill, mode };
}

describe('kt-tech-icon', () => {
  it('draws the logo of an alias as one path, named as an image', () => {
    const { icon } = render();
    expect(icon().querySelectorAll('svg').length).toBe(1);
    const paths = icon().querySelectorAll('svg path');
    expect(paths.length).toBe(1);
    expect(paths[0].getAttribute('d')).toBe(siGo.path);
    expect(icon().getAttribute('data-tech')).toBe('go');
    expect(icon().hasAttribute('data-known')).toBe(false);
    expect(icon().getAttribute('role')).toBe('img');
    expect(icon().getAttribute('aria-label')).toBe('Go');
    expect(icon().hasAttribute('aria-hidden')).toBe(false);
  });

  it('is hidden from assistive technology when decorative', () => {
    const { fixture, icon } = render();
    fixture.componentInstance.decorative.set(true);
    fixture.detectChanges();
    expect(icon().getAttribute('aria-hidden')).toBe('true');
    expect(icon().getAttribute('role')).toBeNull();
    expect(icon().getAttribute('aria-label')).toBeNull();
  });

  it('shows the code glyph and the value as written for an unknown value', () => {
    const { fixture, icon } = render();
    fixture.componentInstance.value.set('cargo');
    fixture.detectChanges();
    expect(icon().querySelector(':scope > svg')).toBeNull();
    expect(icon().querySelector('kt-icon')?.getAttribute('data-icon')).toBe('code');
    expect(icon().getAttribute('aria-label')).toBe('cargo');
    expect(icon().getAttribute('data-known')).toBe('false');
  });

  it('fills with the colour of the current theme, else currentColor', () => {
    const { fixture, icon, mode } = render((m) => (m === 'dark' ? '#00ADD8' : null));
    const fill = () => icon().querySelector('path')?.getAttribute('fill');
    expect(fill()).toBe('currentColor');
    mode.set('dark');
    fixture.detectChanges();
    expect(fill()).toBe('#00ADD8');
    expect(icon().querySelectorAll('svg').length).toBe(1);
  });
});

describe('kt-tech', () => {
  it('is a pill with a decorative logo and the display name', () => {
    const { pill } = render();
    expect(pill().textContent?.trim()).toBe('Go');
    expect(pill().querySelector('kt-tech-icon')?.getAttribute('aria-hidden')).toBe('true');
    expect(pill().getAttribute('data-tech')).toBe('go');
  });
});
