import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it } from 'vitest';
import { Stepper, type StepperStep } from './stepper';

@Component({
  imports: [Stepper],
  template: `<kt-stepper label="Questions" noun="Question" [steps]="steps" [current]="current()" (select)="current.set($event)" />`,
})
class Host {
  readonly steps: StepperStep[] = [
    { label: 'Goroutines', done: true, required: true },
    { label: 'Practise', done: true },
    { label: 'What prints?' },
    { label: 'Anything else' },
    { label: 'Review', unnumbered: true },
  ];
  readonly current = signal(2);
}

async function setup() {
  TestBed.configureTestingModule({ providers: [provideRouter([])] });
  const f = TestBed.createComponent(Host);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const list = () => [...el.querySelectorAll<HTMLButtonElement>('nav.list li button')];
  return { f, el, list };
}

describe('Stepper', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('lists the steps in a labelled nav with the current one marked', async () => {
    const { el, list } = await setup();
    expect(el.querySelector('nav.list')?.getAttribute('aria-label')).toBe('Questions');
    expect(el.querySelector('nav.list ol')).not.toBeNull();
    expect(list().map((b) => b.textContent!.replace(/\s+/g, ' ').trim())).toEqual([
      'Done: 1 Goroutines* (required)', 'Done: 2 Practise', '3 What prints?', '4 Anything else', 'Review',
    ]);
    expect(list().map((b) => b.getAttribute('aria-current'))).toEqual([null, null, 'step', null, null]);
  });

  it('emits select on click and moves the current step', async () => {
    const { f, list } = await setup();
    list()[4].click();
    await f.whenStable();
    expect(f.componentInstance.current()).toBe(4);
    expect(list()[4].getAttribute('aria-current')).toBe('step');
  });

  it('offers the steps as a menu behind a "Question 3 of 4" button at narrow width', async () => {
    const { f, el } = await setup();
    const trigger = el.querySelector<HTMLButtonElement>('nav.compact button')!;
    expect(trigger.textContent).toContain('Question 3 of 4');
    expect(trigger.getAttribute('aria-label')).toBe('Question 3 of 4');
    trigger.click();
    await f.whenStable();
    const items = [...document.querySelectorAll<HTMLElement>('[role=menuitemradio]')];
    expect(items.map((i) => i.textContent!.trim())).toEqual(['1 Goroutines *', '2 Practise', '3 What prints?', '4 Anything else', 'Review']);
    expect(items[2].getAttribute('aria-checked')).toBe('true');
    items[0].click();
    await f.whenStable();
    expect(f.componentInstance.current()).toBe(0);
    expect(el.querySelector('nav.compact button')!.textContent).toContain('Question 1 of 4');
    f.componentInstance.current.set(4);
    await f.whenStable();
    expect(el.querySelector('nav.compact button')!.textContent).toContain('Review');
  });
});
