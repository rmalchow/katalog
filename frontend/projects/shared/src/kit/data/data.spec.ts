import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DangerOp, DangerZone } from './danger-zone';
import { Dialog } from './dialog';
import { Field } from './field';
import { SearchInput } from './filter-bar';
import { More } from './more';
import { List, type ListState, Row } from './list';

const settle = async (f: { whenStable(): Promise<unknown> }) => {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
};

@Component({
  imports: [List, Row],
  template: `
    <kt-list label="Users" [state]="state()" [count]="rows().length" [filtered]="filtered()" (clear)="cleared()">
      <div head>Handle</div>
      @for (r of rows(); track r) {
        <li ktRow [link]="['/users', r]">{{ r }}<span secondary>sub</span></li>
      }
    </kt-list>
  `,
})
class ListHost {
  readonly state = signal<ListState>('loading');
  readonly rows = signal<string[]>([]);
  readonly filtered = signal(false);
  readonly cleared = vi.fn();
}

describe('List', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('shows loading, error, empty and filtered-empty states and projects rows into its ul', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([])] });
    const f = TestBed.createComponent(ListHost);
    const el: HTMLElement = f.nativeElement;
    await settle(f);
    expect(el.querySelector('kt-state [aria-label="Loading"]')).not.toBeNull();

    f.componentInstance.state.set('error');
    await settle(f);
    expect(el.querySelector('[role="alert"]')).not.toBeNull();

    f.componentInstance.state.set('ready');
    await settle(f);
    expect(el.querySelector('.kt-list-empty')?.textContent).toContain('Nothing here yet.');

    f.componentInstance.filtered.set(true);
    await settle(f);
    expect(el.querySelector('.kt-list-empty')?.textContent).toContain('No matches');
    el.querySelector<HTMLButtonElement>('.kt-list-empty button')!.click();
    expect(f.componentInstance.cleared).toHaveBeenCalledTimes(1);

    f.componentInstance.rows.set(['bob', 'carol']);
    await settle(f);
    const ul = el.querySelector<HTMLElement>('ul[aria-label="Users"]')!;
    expect(ul.hidden).toBe(false);
    expect(ul.querySelectorAll(':scope > li').length).toBe(2);
    expect(el.querySelector('.kt-list-empty')).toBeNull();
    expect(el.querySelector('.kt-list-head [head]')).not.toBeNull();
    // A row with a link is one anchor around its whole content.
    const anchors = ul.querySelectorAll('li')[0].querySelectorAll('a');
    expect(anchors.length).toBe(1);
    expect(anchors[0].getAttribute('href')).toBe('/users/bob');
    expect(anchors[0].textContent).toContain('sub');
  });
});

@Component({
  imports: [SearchInput],
  template: `<kt-search-input label="Search" [(value)]="q" (committed)="commits.push($event)" />`,
})
class SearchHost {
  q = '';
  readonly commits: string[] = [];
}

describe('SearchInput', () => {
  afterEach(() => vi.useRealTimers());

  it('commits on Enter immediately and otherwise after the debounce', async () => {
    const f = TestBed.createComponent(SearchHost);
    await f.whenStable();
    const input: HTMLInputElement = f.nativeElement.querySelector('input');
    vi.useFakeTimers();
    input.value = 'go';
    input.dispatchEvent(new Event('input'));
    expect(f.componentInstance.commits).toEqual([]);
    vi.advanceTimersByTime(300);
    expect(f.componentInstance.commits).toEqual(['go']);
    expect(f.componentInstance.q).toBe('go');

    input.value = 'gop';
    input.dispatchEvent(new Event('input'));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    expect(f.componentInstance.commits).toEqual(['go', 'gop']);
    vi.advanceTimersByTime(300);
    expect(f.componentInstance.commits).toEqual(['go', 'gop']);
  });
});

@Component({
  imports: [Field],
  template: `<kt-field label="Handle" hint="Lowercase" [error]="error()" required><input /></kt-field>`,
})
class FieldHost {
  readonly error = signal<string | null>(null);
}

describe('Field', () => {
  it('wires the label, aria-describedby and aria-invalid to the projected control', async () => {
    const f = TestBed.createComponent(FieldHost);
    await f.whenStable();
    const el: HTMLElement = f.nativeElement;
    const input = el.querySelector('input')!;
    expect(input.id).not.toBe('');
    expect(el.querySelector('label')!.htmlFor).toBe(input.id);
    const hintId = el.querySelector('.hint')!.id;
    expect(input.getAttribute('aria-describedby')).toBe(hintId);
    expect(input.hasAttribute('aria-invalid')).toBe(false);

    f.componentInstance.error.set('Taken');
    await f.whenStable();
    const errId = el.querySelector('.error')!.id;
    expect(input.getAttribute('aria-describedby')).toBe(`${hintId} ${errId}`);
    expect(input.getAttribute('aria-invalid')).toBe('true');
  });
});

@Component({
  imports: [DangerZone, DangerOp],
  template: `<kt-danger-zone name="Carol" entity="user"><kt-danger-op heading="Disable account"><button>Disable</button></kt-danger-op></kt-danger-zone>`,
})
class DangerHost {}

describe('DangerZone', () => {
  it('starts locked, unlocks only on the typed name (any case), and locks again', async () => {
    const f = TestBed.createComponent(DangerHost);
    await f.whenStable();
    const el: HTMLElement = f.nativeElement;
    const type = async (v: string) => {
      const input = el.querySelector<HTMLInputElement>('kt-danger-zone input')!;
      input.value = v;
      input.dispatchEvent(new Event('input'));
      await f.whenStable();
    };
    expect(el.querySelector('kt-danger-op')).toBeNull();
    await type('caro');
    expect(el.querySelector('kt-danger-op')).toBeNull();
    await type('  cAROL ');
    expect(el.querySelector('kt-danger-op')).not.toBeNull();
    [...el.querySelectorAll('button')].find((b) => b.textContent?.includes('Lock'))!.click();
    await f.whenStable();
    expect(el.querySelector('kt-danger-op')).toBeNull();
    expect(el.querySelector<HTMLInputElement>('kt-danger-zone input')!.value).toBe('');
  });
});

@Component({
  imports: [Dialog],
  template: `
    <kt-dialog [(open)]="open" heading="New token">
      <label>Name <input id="dlg-name" /></label>
      <div actions><button>Create</button></div>
    </kt-dialog>
  `,
})
class DialogHost {
  readonly open = signal(false);
}

@Component({
  imports: [Dialog],
  template: `<kt-dialog [(open)]="open" heading="Big" size="full">body</kt-dialog>`,
})
class FullDialogHost {
  readonly open = signal(false);
}

describe('Dialog', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('opens, focuses the first field, and closes on Escape setting open false', async () => {
    const f = TestBed.createComponent(DialogHost);
    await f.whenStable();
    expect(document.querySelector('#dlg-name')).toBeNull();
    f.componentInstance.open.set(true);
    await settle(f);
    const input = document.querySelector<HTMLInputElement>('#dlg-name')!;
    expect(input).not.toBeNull();
    expect(document.querySelector('[role="dialog"] h2')?.textContent).toContain('New token');
    expect(document.activeElement).toBe(input);

    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27, bubbles: true })); // CDK reads keyCode
    await settle(f);
    expect(f.componentInstance.open()).toBe(false);
    expect(document.querySelector('#dlg-name')).toBeNull();
  });
});

describe('Dialog size', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('size="full" marks the panel data-size="full"; the default is "m"', async () => {
    const f = TestBed.createComponent(FullDialogHost);
    await f.whenStable();
    f.componentInstance.open.set(true);
    await settle(f);
    expect(document.querySelector('.panel')?.getAttribute('data-size')).toBe('full');
    f.componentInstance.open.set(false);
    await settle(f);
    const g = TestBed.createComponent(DialogHost);
    await g.whenStable();
    g.componentInstance.open.set(true);
    await settle(g);
    expect(document.querySelector('.panel')?.getAttribute('data-size')).toBe('m');
  });
});

describe('More', () => {
  const text = (total: number | null) => {
    const f = TestBed.createComponent(More);
    f.componentRef.setInput('shown', 20);
    if (total !== null) f.componentRef.setInput('total', total);
    f.detectChanges();
    return (f.nativeElement.querySelector('span') as HTMLElement).textContent?.replace(/\s+/g, ' ').trim();
  };
  it('shows the count alone without a total', () => expect(text(null)).toBe('Showing 20'));
  it('shows the count of the total', () => expect(text(134)).toBe('Showing 20 of 134'));
});
