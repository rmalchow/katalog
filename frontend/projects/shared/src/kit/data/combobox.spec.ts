import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Combobox, type ComboOption, type ComboSource } from './combobox';

const LANGS: ComboOption[] = [
  { value: 'go', count: 3 },
  { value: 'goroutines', count: 2 },
  { value: 'rust', count: 1 },
];

@Component({
  imports: [Combobox, ReactiveFormsModule],
  template: `
    <div (keydown)="outer.push($event.key)">
      <kt-combobox label="Language" [tech]="tech" [source]="source" [normalize]="normalize" [display]="display" [prefix]="prefix" [formControl]="ctl" (committed)="commits.push($event)" (submitted)="submits.push($event)" />
    </div>
  `,
})
class Host {
  readonly ctl = new FormControl<string | null>('');
  tech = false;
  display: ((v: string) => string) | null = null;
  prefix = '';
  source: ComboSource = vi.fn((t: string) => LANGS.filter((o) => o.value.includes(t)));
  readonly normalize = (t: string) => (t === 'bad' ? null : t.toLowerCase());
  readonly commits: string[] = [];
  readonly submits: string[] = [];
  readonly changes: (string | null)[] = [];
  readonly outer: string[] = [];
  constructor() {
    this.ctl.valueChanges.subscribe((v) => this.changes.push(v));
  }
}

async function setup(init?: (h: Host) => void) {
  const f = TestBed.createComponent(Host);
  init?.(f.componentInstance);
  await f.whenStable();
  vi.useFakeTimers();
  const h = f.componentInstance;
  const el = f.nativeElement as HTMLElement;
  const input = el.querySelector('input')!;
  input.focus();
  const settle = async (ms = 0) => {
    await vi.advanceTimersByTimeAsync(ms);
    f.detectChanges();
  };
  const type = async (t: string, ms = 200) => {
    input.value = t;
    input.dispatchEvent(new Event('input'));
    await settle(ms);
  };
  const key = async (k: string, init: KeyboardEventInit = {}) => {
    const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...init });
    input.dispatchEvent(e);
    await settle();
    return e;
  };
  const options = () => [...document.querySelectorAll<HTMLElement>('[role=option]')];
  const state = () => document.querySelector('.state')?.textContent?.trim() ?? null;
  const expanded = () => input.getAttribute('aria-expanded');
  const activeId = () => input.getAttribute('aria-activedescendant');
  const selected = () => options().findIndex((o) => o.getAttribute('aria-selected') === 'true');
  return { f, h, el, input, settle, type, key, options, state, expanded, activeId, selected };
}

describe('Combobox', () => {
  afterEach(() => vi.useRealTimers());

  it('renders the ARIA combobox wiring and does not open on focus', async () => {
    const { el, input, expanded, activeId, settle } = await setup();
    await settle(500);
    const label = el.querySelector('label')!;
    expect(label.textContent).toBe('Language');
    expect(label.getAttribute('for')).toBe(input.id);
    expect(input.getAttribute('role')).toBe('combobox');
    expect(input.getAttribute('aria-autocomplete')).toBe('list');
    expect(input.getAttribute('aria-controls')).toMatch(/-list$/);
    expect(input.placeholder).toBe('Any');
    expect(expanded()).toBe('false');
    expect(activeId()).toBeNull();
    expect(el.querySelector('button')!.getAttribute('tabindex')).toBe('-1'); // chevron
  });

  describe('tech', () => {
    it('shows logos in the options and the filled box only with tech', async () => {
      const on = await setup((h) => { h.tech = true; h.ctl.setValue('go'); });
      await on.key('ArrowDown');
      expect(on.options().every((o) => o.querySelector('kt-tech-icon[aria-hidden="true"]'))).toBe(true);
      expect(on.el.querySelector('.box > kt-tech-icon[data-tech="go"]')).toBeTruthy();
    });

    it('shows none by default', async () => {
      const off = await setup((h) => h.ctl.setValue('go'));
      await off.key('ArrowDown');
      expect(off.el.querySelector('kt-tech-icon')).toBeNull();
      expect(document.querySelector('kt-tech-icon')).toBeNull();
    });
  });

  describe('keyboard, list closed', () => {
    it('ArrowDown opens with the first option active', async () => {
      const { h, key, options, expanded, activeId, selected, input } = await setup();
      const e = await key('ArrowDown');
      expect(e.defaultPrevented).toBe(true);
      expect(h.source).toHaveBeenCalledWith('');
      expect(expanded()).toBe('true');
      expect(options().map((o) => [...o.children].map((c) => c.textContent).join(' '))).toEqual(['go 3', 'goroutines 2', 'rust 1']);
      expect(selected()).toBe(0);
      expect(activeId()).toBe(options()[0].id);
      expect(options()[0].id).toBe(`${input.getAttribute('aria-controls')}-0`);
      expect(document.activeElement).toBe(input);
    });

    it('ArrowUp opens with the last option active', async () => {
      const { key, options, activeId } = await setup();
      await key('ArrowUp');
      expect(activeId()).toBe(options()[2].id);
    });

    it('Alt+ArrowDown opens with no option active', async () => {
      const { key, options, expanded, activeId } = await setup();
      await key('ArrowDown', { altKey: true });
      expect(expanded()).toBe('true');
      expect(options().length).toBe(3);
      expect(activeId()).toBeNull();
    });

    it('Enter commits the typed text', async () => {
      const { h, type, key } = await setup();
      await type('Zig', 0);
      const e = await key('Enter');
      expect(e.defaultPrevented).toBe(true);
      expect(h.commits).toEqual(['zig']);
      expect(h.ctl.value).toBe('zig');
    });

    it('Escape with text clears it and commits empty, without bubbling', async () => {
      const { h, input, key } = await setup((x) => x.ctl.setValue('go'));
      const e = await key('Escape');
      expect(e.defaultPrevented).toBe(true);
      expect(input.value).toBe('');
      expect(h.commits).toEqual(['']);
      expect(h.outer).toEqual([]);
      await key('Escape'); // nothing left to clear: the key goes on to a surrounding dialog
      expect(h.outer).toEqual(['Escape']);
    });

    it('Tab commits edited text and is not prevented', async () => {
      const { h, type, key } = await setup();
      await type('rust', 0);
      const e = await key('Tab');
      expect(e.defaultPrevented).toBe(false);
      expect(h.commits).toEqual(['rust']);
    });

    it('Home, End, ArrowLeft and ArrowRight stay native', async () => {
      const { key, expanded } = await setup();
      for (const k of ['Home', 'End', 'ArrowLeft', 'ArrowRight']) expect((await key(k)).defaultPrevented).toBe(false);
      expect(expanded()).toBe('false');
    });
  });

  describe('keyboard, list open', () => {
    it('ArrowDown and ArrowUp move the active option and wrap', async () => {
      const { key, selected, activeId, options } = await setup();
      await key('ArrowDown');
      await key('ArrowDown');
      expect(selected()).toBe(1);
      await key('ArrowDown');
      await key('ArrowDown');
      expect(selected()).toBe(0); // last → first
      await key('ArrowUp');
      expect(selected()).toBe(2); // first → last
      expect(activeId()).toBe(options()[2].id);
      await key('ArrowUp');
      expect(selected()).toBe(1);
    });

    it('Alt+ArrowDown does nothing', async () => {
      const { key, selected, expanded } = await setup();
      await key('ArrowDown');
      await key('ArrowDown', { altKey: true });
      expect(expanded()).toBe('true');
      expect(selected()).toBe(0);
    });

    it('Enter commits the active option and closes', async () => {
      const { h, input, key, type, expanded } = await setup();
      await type('go');
      await key('ArrowDown');
      await key('ArrowDown');
      await key('Enter');
      expect(h.commits).toEqual(['goroutines']);
      expect(input.value).toBe('goroutines');
      expect(expanded()).toBe('false');
    });

    it('Enter without an active option commits the typed text and closes', async () => {
      const { h, key, type, expanded } = await setup();
      await type('go');
      expect(expanded()).toBe('true');
      await key('Enter');
      expect(h.commits).toEqual(['go']);
      expect(expanded()).toBe('false');
    });

    it('Escape closes, keeps the text, and does not bubble; a second Escape clears', async () => {
      const { h, input, key, type, expanded } = await setup();
      await type('go');
      const e = await key('Escape');
      expect(e.defaultPrevented).toBe(true);
      expect(h.outer).toEqual([]);
      expect(expanded()).toBe('false');
      expect(input.value).toBe('go');
      expect(h.commits).toEqual([]);
      await key('Escape');
      expect(input.value).toBe('');
      expect(h.ctl.value).toBe('');
      expect(h.outer).toEqual([]);
    });

    it('Tab commits the active option, closes, and is not prevented', async () => {
      const { h, key, expanded } = await setup();
      await key('ArrowUp');
      const e = await key('Tab');
      expect(e.defaultPrevented).toBe(false);
      expect(h.commits).toEqual(['rust']);
      expect(expanded()).toBe('false');
    });

    it('Tab without an active option closes and commits edited text', async () => {
      const { h, key, type, expanded } = await setup();
      await type('go');
      const e = await key('Tab');
      expect(e.defaultPrevented).toBe(false);
      expect(h.commits).toEqual(['go']);
      expect(expanded()).toBe('false');
    });

    it('Home, End, ArrowLeft and ArrowRight clear the active option', async () => {
      const { key, activeId, expanded } = await setup();
      for (const k of ['Home', 'End', 'ArrowLeft', 'ArrowRight']) {
        await key('ArrowDown');
        expect(activeId()).not.toBeNull();
        expect((await key(k)).defaultPrevented).toBe(false);
        expect(activeId()).toBeNull();
      }
      expect(expanded()).toBe('true');
    });

    it('typing clears the active option; new suggestions after the debounce', async () => {
      const { h, key, type, settle, activeId, options } = await setup();
      await key('ArrowDown');
      await type('ru', 0);
      expect(activeId()).toBeNull();
      expect(options().length).toBe(3);
      await settle(199);
      expect(h.source).not.toHaveBeenCalledWith('ru');
      await settle(1);
      expect(h.source).toHaveBeenCalledWith('ru');
      expect(options().map((o) => [...o.children].map((c) => c.textContent).join(' '))).toEqual(['rust 1']);
    });
  });

  it('calls the source once for three quick keystrokes', async () => {
    const { h, type } = await setup();
    await type('g', 50);
    await type('go', 50);
    await type('gor', 200);
    expect(h.source).toHaveBeenCalledTimes(1);
    expect(h.source).toHaveBeenCalledWith('gor');
  });

  it('drops an answer for superseded text', async () => {
    const pending = new Map<string, (o: ComboOption[]) => void>();
    const { type, options, settle } = await setup((x) => {
      x.source = (t) => new Promise((resolve) => pending.set(t, resolve));
    });
    await type('g');
    await type('go');
    pending.get('go')!([{ value: 'go' }]);
    await settle();
    pending.get('g')!([{ value: 'gleam' }]);
    await settle();
    expect(options().map((o) => o.textContent?.trim())).toEqual(['go']);
  });

  it('says Loading after 150 ms, No suggestions, and Suggestions unavailable', async () => {
    let next: (o: ComboOption[]) => void = () => {};
    let fail = false;
    const { type, state, settle, el } = await setup((x) => {
      x.source = (t) => (fail ? Promise.reject(new Error('down')) : new Promise((resolve) => (next = resolve)));
    });
    await type('zz', 200 + 149);
    expect(state()).toBeNull();
    await settle(1);
    expect(state()).toBe('Loading…');
    next([]);
    await settle();
    expect(state()).toBe('No suggestions');
    expect(el.querySelector('[aria-live=polite]')!.textContent).toBe('No suggestions');
    fail = true;
    await type('zzz');
    expect(state()).toBe('Suggestions unavailable');
    expect(el.querySelector('[aria-live=polite]')!.textContent).toBe('Suggestions unavailable');
  });

  it('announces the number of suggestions', async () => {
    const { el, type } = await setup();
    await type('go');
    expect(el.querySelector('[aria-live=polite]')!.textContent).toBe('2 suggestions');
  });

  it('marks the first case-insensitive match', async () => {
    const { type, options } = await setup((x) => (x.source = () => [{ value: 'goroutines', label: 'GoRoutines' }]));
    await type('rou');
    expect(options()[0].querySelector('mark')!.textContent).toBe('Rou');
    expect(options()[0].textContent?.trim()).toBe('GoRoutines');
  });

  it('opens on click into the input and on the chevron, and commits an option on click', async () => {
    const { h, input, el, settle, expanded, options } = await setup();
    input.click();
    await settle();
    expect(expanded()).toBe('true');
    const chevron = el.querySelector('button')!;
    chevron.click();
    await settle();
    expect(expanded()).toBe('false');
    chevron.click();
    await settle();
    expect(expanded()).toBe('true');
    const down = new MouseEvent('mousedown', { bubbles: true, cancelable: true });
    options()[2].dispatchEvent(down);
    expect(down.defaultPrevented).toBe(true);
    options()[2].click();
    await settle();
    expect(h.commits).toEqual(['rust']);
    expect(expanded()).toBe('false');
  });

  it('commits edited text on blur', async () => {
    const { h, input, type, settle } = await setup();
    await type('Go', 0);
    input.dispatchEvent(new Event('blur'));
    await settle(300);
    expect(h.commits).toEqual(['go']);
    expect(h.source).not.toHaveBeenCalled();
  });

  it('is a form control: writeValue is silent, a commit calls onChange once', async () => {
    const { h, input, type, key, settle } = await setup();
    h.ctl.setValue('rust');
    await settle();
    expect(input.value).toBe('rust');
    expect(h.commits).toEqual([]);
    h.changes.length = 0;
    await type('go', 0);
    expect(h.changes).toEqual([]); // typing is not a value
    await key('Enter');
    expect(h.changes).toEqual(['go']);
    await key('Enter'); // same value again: no change
    expect(h.changes).toEqual(['go']);
    expect(h.commits).toEqual(['go']);
    h.ctl.disable();
    await settle();
    expect(input.disabled).toBe(true);
  });

  it('reverts to the previous value when normalize returns null', async () => {
    const { h, input, type, key } = await setup((x) => x.ctl.setValue('go'));
    await type('bad', 0);
    await key('Enter');
    expect(input.value).toBe('go');
    expect(h.ctl.value).toBe('go');
    expect(h.commits).toEqual([]);
  });

  it('reverts rejected text typed and entered before change detection ran', async () => {
    const { h, input, key } = await setup();
    input.value = 'bad';
    input.dispatchEvent(new Event('input'));
    await key('Enter');
    expect(input.value).toBe('');
    expect(h.ctl.value).toBe('');
    expect(h.commits).toEqual([]);
  });

  it('shows the chip look with × while set; × clears and commits', async () => {
    const { h, el, input, settle } = await setup((x) => x.ctl.setValue('go'));
    expect(el.querySelector('.box')!.classList).toContain('filled');
    const remove = el.querySelector<HTMLButtonElement>('button[aria-label="Remove Language filter"]')!;
    remove.click();
    await settle();
    expect(h.commits).toEqual(['']);
    expect(h.ctl.value).toBe('');
    expect(input.value).toBe('');
    expect(el.querySelector('.box')!.classList).not.toContain('filled');
    expect(el.querySelector('button[aria-label="Remove Language filter"]')).toBeNull();
  });

  describe('chip', () => {
    async function chip(init: (h: Host) => void) {
      const o = await setup(init);
      o.input.dispatchEvent(new Event('blur'));
      await o.settle();
      return { ...o, label: o.el.querySelector('label')!, box: o.el.querySelector<HTMLElement>('.box')! };
    }

    it('hides the label but keeps it as the accessible name and the title', async () => {
      const { label, box, input, el } = await chip((h) => h.ctl.setValue('go'));
      expect(label.classList).toContain('visually-hidden');
      expect(label.getAttribute('for')).toBe(input.id);
      expect(box.title).toBe('Language: go');
      expect(el.querySelector('kt-combobox')!.classList).toContain('filled');
    });

    it('shows the label and no title while empty', async () => {
      const { label, box } = await chip(() => {});
      expect(label.classList).not.toContain('visually-hidden');
      expect(box.hasAttribute('title')).toBe(false);
    });

    it('formats with display and a muted prefix, focused or not; the form value stays raw', async () => {
      const { input, box, el, h, settle } = await chip((x) => {
        x.display = (v) => v.toUpperCase();
        x.prefix = '#';
        x.ctl.setValue('go');
      });
      expect(input.value).toBe('GO');
      expect(el.querySelector('.prefix')!.textContent).toBe('#');
      expect(box.title).toBe('Language: GO');
      input.dispatchEvent(new Event('focus'));
      await settle();
      expect(input.value).toBe('GO');
      expect(el.querySelector('.prefix')!.textContent).toBe('#');
      input.dispatchEvent(new Event('blur'));
      await settle();
      expect(input.value).toBe('GO');
      expect(h.ctl.value).toBe('go');
      expect(h.commits).toEqual([]);
    });

    it('keeps the display form after a commit, and drops the prefix only while edited', async () => {
      const { input, el, h, type, key } = await chip((x) => {
        x.display = (v) => `≤ ${v} min`;
        x.prefix = '#';
      });
      await type('30', 0);
      expect(el.querySelector('.prefix')).toBeNull();
      await key('Enter');
      expect(h.commits).toEqual(['30']);
      expect(input.value).toBe('≤ 30 min');
      expect(el.querySelector('.prefix')).not.toBeNull();
    });

    it('blur, Tab and Enter on the unedited display form commit nothing', async () => {
      const { input, h, key, settle, type } = await chip((x) => {
        x.display = (v) => v.charAt(0).toUpperCase() + v.slice(1);
        x.ctl.setValue('advanced');
      });
      await key('Enter');
      await key('Tab');
      await type('Advanced', 0); // typed back to the shown text: not an edit
      input.dispatchEvent(new Event('blur'));
      await settle();
      expect(h.commits).toEqual([]);
      expect(h.submits).toEqual(['advanced']);
      expect(input.value).toBe('Advanced');
      expect(h.ctl.value).toBe('advanced');
    });

    it('opening an unedited chip asks for every option, not for the value', async () => {
      const { h, input, settle, options } = await chip((x) => {
        x.display = (v) => v.toUpperCase();
        x.ctl.setValue('go');
      });
      input.click();
      await settle();
      expect(h.source).toHaveBeenLastCalledWith('');
      expect(options()).toHaveLength(3);
      expect(document.querySelector('[role=option] mark')).toBeNull();
    });

    it('shows the tech registry name with tech', async () => {
      const { input } = await chip((x) => { x.tech = true; x.ctl.setValue('typescript'); });
      expect(input.value).toBe('TypeScript');
    });

    it('falls back to the raw value for an unknown tech', async () => {
      const { input } = await chip((x) => { x.tech = true; x.ctl.setValue('zzlang'); });
      expect(input.value).toBe('zzlang');
    });
  });

  describe('groups', () => {
    const GROUPED: ComboOption[] = [
      { value: '/all', label: 'Search all' },
      { value: '/katas/alice/pool', label: 'Worker pool', group: 'Katas', meta: '@alice', icon: { tech: 'go' } },
      { value: '/chandra', label: '@chandra', group: 'People', meta: 'Chandra Rao', icon: { avatar: 'chandra' } },
      { value: '/katas/carol/rust', label: 'Rust channels', group: 'Katas' },
    ];
    const grouped = () => setup((h) => (h.source = () => GROUPED));

    it('renders groups named by their heading, in order of first appearance, ungrouped last', async () => {
      const { key, options } = await grouped();
      await key('ArrowDown');
      const groups = [...document.querySelectorAll<HTMLElement>('[role=group]')];
      const names = groups.map((g) => document.getElementById(g.getAttribute('aria-labelledby')!)!.textContent!.trim());
      expect(names).toEqual(['Katas', 'People']);
      expect(groups.map((g) => g.querySelectorAll('[role=option]').length)).toEqual([2, 1]);
      expect(options().map((o) => o.querySelector('.txt')!.textContent)).toEqual(['Worker pool', 'Rust channels', '@chandra', 'Search all']);
      expect(options()[0].querySelector('kt-tech-icon[data-tech="go"]')).toBeTruthy();
      expect(options()[0].querySelector('.meta')!.textContent!.trim()).toBe('@alice');
      expect(options()[2].querySelector('kt-avatar')!.textContent).toBe('C');
    });

    it('ArrowDown moves from the last option of one group to the first of the next; headings are never active', async () => {
      const { h, key, options, activeId } = await grouped();
      await key('ArrowDown');
      await key('ArrowDown');
      expect(activeId()).toBe(options()[1].id); // last of Katas
      await key('ArrowDown');
      expect(options()[2].textContent).toContain('@chandra'); // first of People
      expect(activeId()).toBe(options()[2].id);
      for (let i = 0; i < 4; i++) {
        await key('ArrowDown');
        expect(document.getElementById(activeId()!)!.getAttribute('role')).toBe('option');
      }
      await key('Enter');
      expect(h.commits).toEqual(['/chandra']);
      expect(h.submits).toEqual([]);
    });
  });

  it('submitted reports Enter without an active option, also on an empty box', async () => {
    const { h, type, key } = await setup();
    await key('Enter');
    await type('Zig', 0);
    await key('Enter');
    expect(h.submits).toEqual(['', 'Zig']);
    expect(h.commits).toEqual(['zig']);
  });
});
