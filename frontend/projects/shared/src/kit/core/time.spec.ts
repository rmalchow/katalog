import { TestBed } from '@angular/core/testing';
import { Time } from './time';

describe('kt-time month mode', () => {
  it('renders abbreviated month and year, keeping datetime and a tooltip', async () => {
    const f = TestBed.createComponent(Time);
    f.componentRef.setInput('value', '2019-12-15T12:00:00Z');
    f.componentRef.setInput('mode', 'month');
    await f.whenStable();
    const t = (f.nativeElement as HTMLElement).querySelector('time')!;
    expect(t.textContent).toBe('Dec 2019');
    expect(t.getAttribute('datetime')).toBe('2019-12-15T12:00:00Z');
  });
});
