import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { FollowPill } from './follow-pill';

describe('FollowPill', () => {
  it('is a status naming the follow mode, with a stop button', async () => {
    const fixture = TestBed.createComponent(FollowPill);
    await fixture.whenStable();
    const host: HTMLElement = fixture.nativeElement;
    expect(host.getAttribute('role')).toBe('status');
    expect(host.textContent).toContain('Following your agent');
    const button = host.querySelector('button')!;
    expect(button.getAttribute('aria-label')).toBe('Stop following your agent');
    expect(button.querySelector('kt-icon')?.getAttribute('data-icon')).toBe('close');
  });

  it('emits stop on the ✕', async () => {
    const fixture = TestBed.createComponent(FollowPill);
    let stops = 0;
    fixture.componentInstance.stop.subscribe(() => stops++);
    await fixture.whenStable();
    fixture.nativeElement.querySelector('button').click();
    expect(stops).toBe(1);
  });
});
