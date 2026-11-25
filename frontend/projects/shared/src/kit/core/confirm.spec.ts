import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CONFIRM_GUARD_MS, Confirm } from './confirm';

@Component({
  imports: [Confirm],
  template: `<kt-confirm label="Delete" confirmLabel="Delete token laptop" (confirmed)="confirmed()" />`,
})
class Host {
  readonly confirmed = vi.fn();
}

async function render() {
  const fixture = TestBed.createComponent(Host);
  await fixture.whenStable();
  const el: HTMLElement = fixture.nativeElement;
  const buttons = () => Array.from(el.querySelectorAll('button'));
  const now = vi.spyOn(Date, 'now').mockReturnValue(1000);
  return { fixture, host: fixture.componentInstance, buttons, now };
}

describe('Confirm', () => {
  afterEach(() => vi.restoreAllMocks());

  it('emits only on the second click, not within the double-click guard', async () => {
    const { fixture, host, buttons, now } = await render();
    buttons()[0].click();
    await fixture.whenStable();
    expect(host.confirmed).not.toHaveBeenCalled();
    const [yes, cancel] = buttons();
    expect(yes.textContent).toContain('Delete token laptop');
    expect(cancel.textContent).toContain('Cancel');
    expect(document.activeElement).toBe(yes);

    now.mockReturnValue(1000 + CONFIRM_GUARD_MS - 1);
    yes.click();
    expect(host.confirmed).not.toHaveBeenCalled();

    now.mockReturnValue(1000 + CONFIRM_GUARD_MS);
    yes.click();
    await fixture.whenStable();
    expect(host.confirmed).toHaveBeenCalledTimes(1);
    expect(buttons().map((b) => b.textContent?.trim())).toEqual(['Delete']);
  });

  it('reverts on Escape with focus back on the button', async () => {
    const { fixture, host, buttons } = await render();
    buttons()[0].click();
    await fixture.whenStable();
    buttons()[0].dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await fixture.whenStable();
    expect(buttons().map((b) => b.textContent?.trim())).toEqual(['Delete']);
    expect(document.activeElement).toBe(buttons()[0]);
    expect(host.confirmed).not.toHaveBeenCalled();
  });
});
