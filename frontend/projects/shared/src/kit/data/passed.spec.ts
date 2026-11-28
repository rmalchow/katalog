import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { Theme, type ThemeMode } from '../../theme';
import { TechColours } from '../tech/tech-colours';
import { Passed, passedSentence, type PassedStreak } from './passed';

@Component({
  imports: [Passed],
  template: `
    <kt-passed heading="Worker pool with channels" [met]="4" [total]="4" [submissions]="2" [minutes]="minutes()" [streak]="streak()"
      [topics]="topics()" tech="go" [(expanded)]="open" [announce]="announce()">
      <a actions href="/katas">Browse katas</a>
    </kt-passed>
  `,
})
class Host {
  readonly minutes = signal<number | null>(52);
  readonly streak = signal<PassedStreak | null>({ days: 7, today: true });
  readonly topics = signal<string[]>(['concurrency', 'channels']);
  readonly open = signal(true);
  readonly announce = signal(true);
}

function render(set: (h: Host) => void = () => {}) {
  TestBed.configureTestingModule({
    providers: [
      { provide: Theme, useValue: { mode: signal<ThemeMode>('light') } },
      { provide: TechColours, useValue: { colour: () => null, accent: () => ({ hue: '#00add8', tint: '#e0f5fa', ink: '#087592' }) } },
    ],
  });
  const f = TestBed.createComponent(Host);
  set(f.componentInstance);
  f.detectChanges();
  return { f, el: f.nativeElement.querySelector('kt-passed') as HTMLElement };
}

describe('passedSentence', () => {
  it('names the objectives and the submission', () => {
    expect(passedSentence(4, 4, 2)).toBe('All four objectives met on your second submission.');
    expect(passedSentence(1, 1, 1)).toBe('The objective met on your first submission.');
    expect(passedSentence(14, 14, 12)).toBe('All 14 objectives met after 12 submissions.');
    expect(passedSentence(3, 3, 0)).toBe('All three objectives met.');
  });
});

describe('kt-passed', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('shows the rosette, title, facts, streak in ember, topics and actions when expanded', () => {
    const { el } = render();
    expect(el.querySelector('kt-illustration[data-name="pass"]')).not.toBeNull();
    expect(el.querySelector('h2')?.textContent).toContain('Passed. Worker pool with channels');
    expect(el.querySelector('.sub')?.textContent).toBe('All four objectives met on your second submission.');
    const facts = [...el.querySelectorAll('.fact')].map((f) => f.textContent?.replace(/\s+/g, ' ').trim());
    expect(facts).toEqual(['4/4 objectives', '~52 min practice (estimated)', '7 days streak, +1 today']);
    expect(el.querySelector('[data-testid="passed-streak"]')?.classList).toContain('ember');
    expect([...el.querySelectorAll('.covered li')].map((t) => t.textContent)).toEqual(['#concurrency', '#channels']);
    expect(el.querySelector('.acts a')?.textContent).toBe('Browse katas');
    expect(el.querySelectorAll('.spark').length).toBe(6);
    expect([...el.querySelectorAll('.spark')].every((s) => s.getAttribute('aria-hidden') === 'true')).toBe(true);
    expect(el.style.getPropertyValue('--tech-tint')).toBe('#e0f5fa');
  });

  it('leaves out the parts without data', () => {
    const { el } = render((h) => {
      h.minutes.set(null);
      h.streak.set(null);
      h.topics.set([]);
    });
    expect(el.querySelectorAll('.fact').length).toBe(1);
    expect(el.querySelector('[data-testid="passed-streak"]')).toBeNull();
    expect(el.querySelector('.covered')).toBeNull();
  });

  it('collapses to one line and expands again through the toggle', () => {
    const { f, el } = render();
    const toggle = el.querySelector<HTMLButtonElement>('.toggle')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    toggle.click();
    f.detectChanges();
    expect(f.componentInstance.open()).toBe(false);
    expect(el.querySelector('h2')).toBeNull();
    expect(el.querySelector('.spark')).toBeNull();
    expect(el.querySelector('.line')?.textContent).toContain('Passed. Worker pool with channels');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(toggle.textContent?.trim()).toBe('Show details');
    toggle.click();
    f.detectChanges();
    expect(el.querySelector('h2')).not.toBeNull();
  });

  it('announces once through a polite live region, without moving focus', () => {
    const before = document.activeElement;
    const { f, el } = render();
    const region = el.querySelector('[role="status"]')!;
    expect(region.textContent).toBe('');
    vi.advanceTimersByTime(150);
    f.detectChanges();
    expect(region.textContent).toBe('Kata passed: Worker pool with channels. All four objectives met on your second submission.');
    expect(document.activeElement).toBe(before);
  });

  it('says nothing when created collapsed or without announce', () => {
    const { f, el } = render((h) => h.open.set(false));
    vi.advanceTimersByTime(150);
    f.detectChanges();
    expect(el.querySelector('[role="status"]')?.textContent).toBe('');
    TestBed.resetTestingModule();
    const quiet = render((h) => h.announce.set(false));
    vi.advanceTimersByTime(150);
    quiet.f.detectChanges();
    expect(quiet.el.querySelector('[role="status"]')?.textContent).toBe('');
  });
});
