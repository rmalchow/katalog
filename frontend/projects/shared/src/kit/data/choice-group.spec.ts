import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { ChoiceGroup, type ChoiceValue } from './choice-group';

const OPTIONS = [{ value: 'chan', label: 'Channels' }, { value: 'ctx', label: 'Context' }, { value: 'wg', label: 'WaitGroup' }];

@Component({
  imports: [ChoiceGroup],
  template: `
    <kt-choice-group id="single" legend="Pick one" [options]="options" other [(value)]="one" />
    <kt-choice-group id="multi" legend="Pick some" [options]="options" multiple [max]="2" [(value)]="some" />
    <kt-choice-group id="all" legend="Any" [options]="options" multiple [max]="3" />
  `,
})
class Host {
  readonly options = OPTIONS;
  readonly one = signal<ChoiceValue>(null);
  readonly some = signal<ChoiceValue>([]);
}

async function setup() {
  const f = TestBed.createComponent(Host);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const inputs = (id: string) => [...el.querySelectorAll<HTMLInputElement>(`#${id} label input`)];
  return { f, el, inputs };
}

describe('ChoiceGroup', () => {
  it('is a fieldset with a legend and native radios', async () => {
    const { el, inputs } = await setup();
    expect(el.querySelector('#single fieldset legend')?.textContent).toBe('Pick one');
    expect(inputs('single').map((i) => i.type)).toEqual(['radio', 'radio', 'radio', 'radio']);
    expect(new Set(inputs('single').map((i) => i.name)).size).toBe(1);
    expect(inputs('multi').every((i) => i.type === 'checkbox')).toBe(true);
  });

  it('sets one value, and "Other" with its text', async () => {
    const { f, el, inputs } = await setup();
    inputs('single')[1].click();
    await f.whenStable();
    expect(f.componentInstance.one()).toBe('ctx');
    expect(el.querySelector('#single input.other')).toBeNull();
    inputs('single')[3].click();
    await f.whenStable();
    expect(f.componentInstance.one()).toEqual({ other: '' });
    const other = el.querySelector<HTMLInputElement>('#single input.other')!;
    expect(other.getAttribute('aria-label')).toBe('Other: your answer');
    expect(other.maxLength).toBe(500);
    expect(document.activeElement).toBe(other);
    other.value = 'mutexes';
    other.dispatchEvent(new Event('input'));
    await f.whenStable();
    expect(f.componentInstance.one()).toEqual({ other: 'mutexes' });
    expect(inputs('single')[1].checked).toBe(false);
  });

  it('disables further boxes once max are ticked, with a hint describing the group', async () => {
    const { f, el, inputs } = await setup();
    const fs = el.querySelector('#multi fieldset')!;
    const hint = el.querySelector(`#${fs.getAttribute('aria-describedby')}`);
    expect(hint?.textContent).toBe('Choose up to 2');
    inputs('multi')[2].click();
    inputs('multi')[0].click();
    await f.whenStable();
    expect(f.componentInstance.some()).toEqual(['chan', 'wg']);
    expect(inputs('multi').map((i) => i.disabled)).toEqual([false, true, false]);
    inputs('multi')[0].click();
    await f.whenStable();
    expect(f.componentInstance.some()).toEqual(['wg']);
    expect(inputs('multi').map((i) => i.disabled)).toEqual([false, false, false]);
  });

  it('shows no hint when max does not limit', async () => {
    const { el } = await setup();
    expect(el.querySelector('#all fieldset')?.hasAttribute('aria-describedby')).toBe(false);
    expect(el.querySelector('#all .hint')).toBeNull();
  });
});
