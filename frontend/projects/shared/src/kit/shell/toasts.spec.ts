import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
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

  it('renders an action as a router link and keeps that toast 15 s', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(ToastRegion);
    const toasts = TestBed.inject(Toasts);
    toasts.info('Claude Code has 4 questions for you', { action: { label: 'Answer', link: ['/q', '9a3f'] } });
    toasts.info('Heads up');
    fixture.detectChanges();
    const region: HTMLElement = fixture.nativeElement.querySelector('[aria-live="polite"]');
    const link = region.querySelector<HTMLAnchorElement>('a.action')!;
    expect(link.textContent).toBe('Answer');
    expect(link.getAttribute('href')).toBe('/q/9a3f');
    vi.advanceTimersByTime(14000);
    expect(toasts.current()?.message).toBe('Claude Code has 4 questions for you');
    vi.advanceTimersByTime(1000);
    fixture.detectChanges();
    expect(toasts.current()?.message).toBe('Heads up');
    expect(region.querySelector('a.action')).toBeNull();
    vi.advanceTimersByTime(6000);
    expect(toasts.current()).toBeNull();
  });

  it('dismisses the toast when its action is followed', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const fixture = TestBed.createComponent(ToastRegion);
    const toasts = TestBed.inject(Toasts);
    toasts.success('Saved', { action: { label: 'View', link: '/' } });
    fixture.detectChanges();
    fixture.nativeElement.querySelector('a.action').click();
    expect(toasts.current()).toBeNull();
  });
});
