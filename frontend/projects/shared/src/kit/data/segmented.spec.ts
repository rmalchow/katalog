import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { Segmented } from './segmented';

@Component({
  imports: [Segmented],
  template: `<kt-segmented label="Show" [options]="options" [(value)]="value" />`,
})
class Host {
  readonly options = [{ value: null, label: 'All' }, { value: 'open', label: 'Open' }, { value: 'done', label: 'Done' }];
  readonly value = signal<string | null>('open');
}

async function setup() {
  const f = TestBed.createComponent(Host);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const radios = () => [...el.querySelectorAll<HTMLButtonElement>('[role=radio]')];
  const key = async (k: string) => {
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
    await f.whenStable();
  };
  return { f, el, radios, key };
}

describe('Segmented', () => {
  it('is a labelled radio group with one tabbable, checked segment', async () => {
    const { el, radios } = await setup();
    expect(el.querySelector('[role=radiogroup]')?.getAttribute('aria-label')).toBe('Show');
    expect(radios().map((r) => r.getAttribute('aria-checked'))).toEqual(['false', 'true', 'false']);
    expect(radios().map((r) => r.tabIndex)).toEqual([-1, 0, -1]);
  });

  it('moves selection and focus with arrows (wrapping), Home and End', async () => {
    const { f, radios, key } = await setup();
    radios()[1].focus();
    await key('ArrowRight');
    expect(f.componentInstance.value()).toBe('done');
    expect(document.activeElement).toBe(radios()[2]);
    await key('ArrowDown');
    expect(f.componentInstance.value()).toBeNull();
    expect(document.activeElement).toBe(radios()[0]);
    await key('ArrowLeft');
    expect(f.componentInstance.value()).toBe('done');
    await key('Home');
    expect(f.componentInstance.value()).toBeNull();
    await key('End');
    expect(f.componentInstance.value()).toBe('done');
    expect(radios().map((r) => r.tabIndex)).toEqual([-1, -1, 0]);
  });

  it('sets the value on click', async () => {
    const { f, radios } = await setup();
    radios()[0].click();
    await f.whenStable();
    expect(f.componentInstance.value()).toBeNull();
    expect(radios()[0].getAttribute('aria-checked')).toBe('true');
  });
});
