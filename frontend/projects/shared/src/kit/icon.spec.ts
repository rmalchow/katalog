import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { Icon } from './icon';
import { ICON_NAMES } from './icons';

@Component({
  imports: [Icon],
  template: `<kt-icon [name]="name()" [label]="label()" />`,
})
class Host {
  readonly name = signal('delete');
  readonly label = signal<string | undefined>(undefined);
}

function render() {
  const fixture = TestBed.createComponent(Host);
  fixture.detectChanges();
  const el = (): HTMLElement => fixture.nativeElement.querySelector('kt-icon');
  return { fixture, el };
}

describe('Icon', () => {
  it('renders an svg, decorative by default', () => {
    const { el } = render();
    expect(el().querySelector('svg')).not.toBeNull();
    expect(el().getAttribute('aria-hidden')).toBe('true');
    expect(el().getAttribute('role')).toBeNull();
    expect(el().getAttribute('data-icon')).toBe('delete');
  });

  it('is an image with a label when labelled', () => {
    const { fixture, el } = render();
    fixture.componentInstance.label.set('Delete');
    fixture.detectChanges();
    expect(el().getAttribute('role')).toBe('img');
    expect(el().getAttribute('aria-label')).toBe('Delete');
    expect(el().hasAttribute('aria-hidden')).toBe(false);
  });

  it('falls back to info for an unknown name and swaps on change', () => {
    const { fixture, el } = render();
    const del = el().innerHTML;
    fixture.componentInstance.name.set('no-such-icon');
    fixture.detectChanges();
    expect(el().querySelectorAll('svg').length).toBe(1);
    const info = el().innerHTML;
    expect(info).not.toBe(del);
    fixture.componentInstance.name.set('info');
    fixture.detectChanges();
    expect(el().innerHTML).toBe(info);
  });

  it('registers every name with an icon', () => {
    expect(ICON_NAMES.length).toBeGreaterThan(50);
    expect(ICON_NAMES).toContain('kata');
  });
});
