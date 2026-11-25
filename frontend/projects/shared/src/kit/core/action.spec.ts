import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { Action } from './action';

@Component({
  imports: [Action],
  template: `<button ktAction type="button" [busy]="busy()" [disabledReason]="reason()" (click)="clicked()">Save</button>`,
})
class Host {
  readonly busy = signal(false);
  readonly reason = signal<string | undefined>(undefined);
  readonly clicked = vi.fn();
}

function render() {
  const fixture = TestBed.createComponent(Host);
  fixture.detectChanges();
  const button: HTMLButtonElement = fixture.nativeElement.querySelector('button');
  return { fixture, host: fixture.componentInstance, button };
}

describe('Action', () => {
  it('passes clicks through normally', () => {
    const { host, button } = render();
    button.click();
    expect(host.clicked).toHaveBeenCalledTimes(1);
    expect(button.hasAttribute('aria-disabled')).toBe(false);
  });

  it('disabledReason sets aria-disabled, describes itself and swallows clicks', async () => {
    const { fixture, host, button } = render();
    host.reason.set('Only the author can edit');
    await fixture.whenStable();
    button.click();
    expect(host.clicked).not.toHaveBeenCalled();
    expect(button.getAttribute('aria-disabled')).toBe('true');
    expect(button.disabled).toBe(false);
    const id = button.getAttribute('aria-describedby');
    expect(document.getElementById(id!)?.textContent).toBe('Only the author can edit');
  });

  it('busy sets aria-busy, shows a spinner and swallows clicks', async () => {
    const { fixture, host, button } = render();
    host.busy.set(true);
    await fixture.whenStable();
    button.click();
    expect(host.clicked).not.toHaveBeenCalled();
    expect(button.getAttribute('aria-busy')).toBe('true');
    expect(button.querySelector('kt-icon[data-icon="loader"]')).not.toBeNull();
  });
});
