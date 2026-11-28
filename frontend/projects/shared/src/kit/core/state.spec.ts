import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { ATTEMPT_STATUS } from '../../statuses';
import { Progress } from './progress';
import { State } from './state';
import { Status } from './status';
import { Time } from './time';

@Component({
  imports: [State],
  template: `
    <kt-state id="bound" kind="error" [error]="'not_found'" (retry)="retried()" />
    <kt-state id="unbound" kind="error" [retryable]="false" />
  `,
})
class Host {
  readonly retried = vi.fn();
}

describe('State', () => {
  it('error shows the message and a Retry button unless retryable is false', async () => {
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('#bound [role="alert"]')?.textContent).toContain('This does not exist');
    expect(el.querySelector('#unbound button')).toBeNull();
    el.querySelector<HTMLButtonElement>('#bound button')!.click();
    expect(fixture.componentInstance.retried).toHaveBeenCalledTimes(1);
  });
});

describe('Progress', () => {
  it('reads as "2 of 3"', async () => {
    const fixture = TestBed.createComponent(Progress);
    fixture.componentRef.setInput('value', 2);
    fixture.componentRef.setInput('max', 3);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.getAttribute('role')).toBe('progressbar');
    expect(el.getAttribute('aria-valuetext')).toBe('2 of 3');
  });
});

@Component({
  imports: [Status],
  template: `<kt-status [value]="value()" [map]="map" />`,
})
class StatusHost {
  readonly value = signal<string | null>('passed');
  readonly map = ATTEMPT_STATUS;
}

describe('Status', () => {
  it('maps known values, shows unknown ones neutral and null as a dash', async () => {
    const fixture = TestBed.createComponent(StatusHost);
    await fixture.whenStable();
    const badge = (): HTMLElement => fixture.nativeElement.querySelector('kt-badge');
    expect(badge().textContent).toContain('Passed');
    expect(badge().getAttribute('data-tone')).toBe('ok');
    fixture.componentInstance.value.set('archived');
    await fixture.whenStable();
    expect(badge().textContent?.trim()).toBe('archived');
    expect(badge().getAttribute('data-tone')).toBe('neutral');
    fixture.componentInstance.value.set(null);
    await fixture.whenStable();
    expect(badge().textContent?.trim()).toBe('—');
  });
});

describe('Time', () => {
  it('renders a <time datetime> in date mode, and a dash for null', async () => {
    const fixture = TestBed.createComponent(Time);
    fixture.componentRef.setInput('value', '2026-11-25T12:00:00Z');
    fixture.componentRef.setInput('mode', 'date');
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('time')?.getAttribute('datetime')).toBe('2026-11-25T12:00:00Z');
    expect(el.querySelector('time')?.textContent).toBe('2026-11-25');
    fixture.componentRef.setInput('value', null);
    await fixture.whenStable();
    expect(el.querySelector('time')).toBeNull();
    expect(el.textContent?.trim()).toBe('—');
  });
});

@Component({
  imports: [State],
  template: `
    <kt-state id="plain" kind="empty" message="Nothing here yet." />
    <kt-state id="drawn" kind="empty" illustration="empty">No open attempts.</kt-state>
  `,
})
class EmptyHost {}

describe('State empty', () => {
  it('shows the text, with a decorative drawing above it only when illustration is set', async () => {
    const fixture = TestBed.createComponent(EmptyHost);
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('#plain')?.textContent?.trim()).toBe('Nothing here yet.');
    expect(el.querySelector('#plain kt-illustration')).toBeNull();
    const drawing = el.querySelector('#drawn kt-illustration')!;
    expect(drawing.getAttribute('data-name')).toBe('empty');
    expect(drawing.getAttribute('aria-hidden')).toBe('true');
    expect(el.querySelector('#drawn')?.textContent?.trim()).toBe('No open attempts.');
  });
});
