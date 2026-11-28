import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { Scale } from './scale';

@Component({
  imports: [Scale],
  template: `
    <kt-scale id="a" label="Confidence" [min]="1" [max]="5" minLabel="Not at all" maxLabel="Very" [(value)]="value" />
    <kt-scale id="b" label="Plain" [min]="0" [max]="2" />
  `,
})
class Host {
  readonly value = signal<number | null>(null);
}

async function setup() {
  const f = TestBed.createComponent(Host);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const radios = () => [...el.querySelectorAll<HTMLButtonElement>('#a [role=radio]')];
  const key = async (k: string) => {
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
    await f.whenStable();
  };
  return { f, el, radios, key };
}

describe('Scale', () => {
  it('is a labelled radio group of min…max, the first tabbable while nothing is chosen', async () => {
    const { el, radios } = await setup();
    expect(el.querySelector('#a [role=radiogroup]')?.getAttribute('aria-label')).toBe('Confidence');
    expect(radios().map((r) => r.textContent!.trim())).toEqual(['1', '2', '3', '4', '5']);
    expect(radios().map((r) => r.getAttribute('aria-checked'))).toEqual(['false', 'false', 'false', 'false', 'false']);
    expect(radios().map((r) => r.tabIndex)).toEqual([0, -1, -1, -1, -1]);
  });

  it('describes the group with its end labels', async () => {
    const { el } = await setup();
    const ids = el.querySelector('#a [role=radiogroup]')!.getAttribute('aria-describedby')!.split(' ');
    expect(ids.map((id) => el.querySelector(`#${id}`)?.textContent?.trim())).toEqual(['1: Not at all', '5: Very']);
    expect(el.querySelector('#b [role=radiogroup]')?.hasAttribute('aria-describedby')).toBe(false);
  });

  it('selects on click and moves with arrows (wrapping), Home and End', async () => {
    const { f, radios, key } = await setup();
    radios()[1].click();
    await f.whenStable();
    expect(f.componentInstance.value()).toBe(2);
    expect(radios().map((r) => r.tabIndex)).toEqual([-1, 0, -1, -1, -1]);
    radios()[1].focus();
    await key('ArrowRight');
    expect(f.componentInstance.value()).toBe(3);
    expect(document.activeElement).toBe(radios()[2]);
    await key('End');
    expect(f.componentInstance.value()).toBe(5);
    await key('ArrowDown');
    expect(f.componentInstance.value()).toBe(1);
    await key('ArrowLeft');
    expect(f.componentInstance.value()).toBe(5);
    await key('Home');
    expect(f.componentInstance.value()).toBe(1);
    expect(radios()[0].getAttribute('aria-checked')).toBe('true');
  });
});
