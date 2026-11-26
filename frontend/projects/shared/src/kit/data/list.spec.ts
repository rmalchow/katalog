import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it } from 'vitest';
import { Section } from '../core/section';
import { List, Row } from './list';

@Component({
  imports: [List, Row, Section],
  template: `
    <kt-section heading="Tokens">
      <kt-list label="Tokens" [count]="rows().length">
        @for (r of rows(); track r) {
          <li ktRow>{{ r }}<span end><button type="button" (click)="remove(r)">Delete {{ r }}</button></span></li>
        }
        <span foot>Showing {{ rows().length }}</span>
      </kt-list>
    </kt-section>
  `,
})
class Host {
  readonly rows = signal(['a', 'b', 'c']);
  remove(r: string): void {
    this.rows.update((l) => l.filter((x) => x !== r));
  }
}

const settle = async (f: { whenStable(): Promise<unknown> }) => {
  await f.whenStable();
  await new Promise((r) => setTimeout(r));
};

describe('List focus and foot', () => {
  afterEach(() => TestBed.resetTestingModule());

  async function setup() {
    const f = TestBed.createComponent(Host);
    document.body.appendChild(f.nativeElement);
    await settle(f);
    const el = f.nativeElement as HTMLElement;
    const button = (r: string) => [...el.querySelectorAll('button')].find((b) => b.textContent === 'Delete ' + r)!;
    const remove = async (r: string) => {
      button(r).focus();
      button(r).click();
      await settle(f);
    };
    return { f, el, remove };
  }

  it('hands focus to the next row, the previous row, then the section heading', async () => {
    const { el, remove } = await setup();
    await remove('b');
    expect(document.activeElement?.textContent).toBe('Delete c');
    await remove('c');
    expect(document.activeElement?.textContent).toBe('Delete a');
    await remove('a');
    expect(document.activeElement).toBe(el.querySelector('kt-section h2'));
  });

  it('hides the foot (pager) while there are no rows', async () => {
    const { f, el } = await setup();
    const foot = el.querySelector<HTMLElement>('.kt-list-foot')!;
    expect(foot.hidden).toBe(false);
    f.componentInstance.rows.set([]);
    await settle(f);
    expect(foot.hidden).toBe(true);
  });
});
