import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Menu } from './menu';
import type { MenuItem } from './nav';

@Component({ imports: [Menu], template: '<kt-menu label="Actions" [items]="items" />' })
class Host {
  readonly run = vi.fn();
  readonly items: MenuItem[] = [
    { label: 'Profile', icon: 'user', link: '/bob' },
    { label: 'Sign out', icon: 'logout', run: this.run },
    { label: 'Delete', tone: 'danger', run: this.run, disabledReason: 'Last admin' },
  ];
}

describe('Menu', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('opens and runs an item', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    const trigger: HTMLButtonElement = fixture.nativeElement.querySelector('button[aria-label="Actions"]');
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    trigger.click();
    await fixture.whenStable();
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    const items = Array.from(document.querySelectorAll<HTMLElement>('[role="menuitem"]'));
    expect(items.map((i) => i.textContent?.trim())).toEqual(['Profile', 'Sign out', 'Delete']);
    expect(items[0].getAttribute('href')).toBe('/bob');
    items[2].click();
    expect(fixture.componentInstance.run).not.toHaveBeenCalled();
    items[1].click();
    await fixture.whenStable();
    expect(fixture.componentInstance.run).toHaveBeenCalledTimes(1);
    expect(document.querySelector('[role="menuitem"]')).toBeNull();
  });
});
