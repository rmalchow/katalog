import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ToastRegion, Toasts } from './toasts';

describe('Toasts', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('shows one toast at a time and queues the rest', async () => {
    const fixture = TestBed.createComponent(ToastRegion);
    const toasts = TestBed.inject(Toasts);
    toasts.success('Saved');
    toasts.error('Failed');
    fixture.detectChanges();
    const region: HTMLElement = fixture.nativeElement.querySelector('[aria-live="polite"]');
    expect(region.querySelectorAll('.toast').length).toBe(1);
    expect(region.textContent).toContain('Saved');
    vi.advanceTimersByTime(4000);
    fixture.detectChanges();
    expect(region.textContent).toContain('Failed');
    toasts.hold();
    vi.advanceTimersByTime(20000);
    expect(toasts.current()?.message).toBe('Failed');
    toasts.release();
    region.querySelector<HTMLButtonElement>('button[aria-label="Dismiss"]')!.click();
    fixture.detectChanges();
    expect(region.querySelector('.toast')).toBeNull();
  });
});
