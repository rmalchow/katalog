import { type ComponentFixture, TestBed } from '@angular/core/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CodeBlock } from './code-block';

/** Lets the lazy highlighter chunk and grammar imports resolve. */
const settle = async (f: ComponentFixture<unknown>, rounds = 5) => {
  for (let i = 0; i < rounds; i++) {
    await new Promise((r) => setTimeout(r));
    await f.whenStable();
  }
};

async function block(code: string, language: string | null) {
  const f = TestBed.createComponent(CodeBlock);
  f.componentRef.setInput('code', code);
  f.componentRef.setInput('language', language);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const button = (label: string) => el.querySelector<HTMLButtonElement>(`.head button[aria-label="${label}"]`)!;
  const dialogButton = (text: string) =>
    [...document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find((b) => b.textContent?.includes(text))!;
  return { f, el, button, dialogButton };
}

const clipboard = (writeText: () => Promise<void>) =>
  Object.defineProperty(navigator, 'clipboard', { value: { writeText: vi.fn(writeText) }, configurable: true }).clipboard;

describe('CodeBlock', () => {
  afterEach(() => {
    getSelection()?.removeAllRanges();
    TestBed.resetTestingModule();
  });

  it('labels a known language and shows its logo', async () => {
    const { el } = await block('package main\n', 'golang');
    expect(el.querySelector('.label')?.textContent).toBe('Go');
    expect(el.querySelector('kt-tech-icon[data-tech="go"]')).not.toBeNull();
    expect(el.querySelector('pre')?.getAttribute('aria-label')).toBe('Go code');
    expect(el.querySelector('pre')?.getAttribute('tabindex')).toBe('0');
  });

  it('shows an unknown word as written, without a logo, and stays plain', async () => {
    const { f, el } = await block('+++.', 'brainfuck');
    await settle(f);
    expect(el.querySelector('.label')?.textContent).toBe('brainfuck');
    expect(el.querySelector('kt-tech-icon')).toBeNull();
    expect(el.querySelector('[class^="hljs-"]')).toBeNull();
  });

  it('is "Code" without a label for an unlabelled fence', async () => {
    const { el } = await block('x', null);
    expect(el.querySelector('.label')?.textContent).toBe('');
    expect(el.querySelector('pre')?.getAttribute('aria-label')).toBe('Code');
  });

  it('renders one line element with one text child per line and sets the digit count', async () => {
    const code = Array.from({ length: 12 }, (_, i) => `line ${i + 1}`).join('\n') + '\n';
    const { el } = await block(code, 'text');
    const lines = el.querySelectorAll('pre > code.kt-code > .kt-code-line');
    expect(lines).toHaveLength(12);
    expect([...lines].every((l) => l.children.length === 1 && l.firstElementChild!.matches('.kt-code-text'))).toBe(true);
    expect(lines[11].textContent).toBe('line 12');
    expect(el.querySelector<HTMLElement>('code.kt-code')!.style.getPropertyValue('--kt-code-digits')).toBe('2');
    expect(el.querySelector('code.kt-code')!.textContent).toBe(code.replace(/\n$/, '').replaceAll('\n', ''));
  });

  it('highlights after the lazy import resolves', async () => {
    const { f, el } = await block('func main() {\n\treturn\n}\n', 'go');
    expect(el.querySelector('.kt-code-line')?.textContent).toBe('func main() {'); // plain first
    await settle(f);
    expect(el.querySelector('.kt-code-line .hljs-keyword')?.textContent).toBe('func');
    expect(el.querySelectorAll('.kt-code-line')).toHaveLength(3);
  });

  it('drops a highlight result for code that has changed since', async () => {
    const { f, el } = await block('func a() {}', 'go');
    f.componentRef.setInput('language', 'brainfuck');
    await settle(f);
    expect(el.querySelector('.hljs-keyword')).toBeNull();
  });

  it('copies the code without its trailing newline and says "Copied"', async () => {
    const cb = clipboard(() => Promise.resolve());
    const { f, button } = await block('a\nb\n', 'text');
    button('Copy code').click();
    await settle(f, 1);
    expect(cb.writeText).toHaveBeenCalledWith('a\nb');
    expect(button('Copied').textContent).toContain('Copied');
  });

  it('copies a selection across lines one line per line, keeping empty lines and no numbers', async () => {
    const { el } = await block('a\n\nb\n', null);
    const code = el.querySelector<HTMLElement>('pre > code')!;
    const texts = code.querySelectorAll('.kt-code-text');
    const range = document.createRange();
    range.setStart(texts[0].firstChild!, 0);
    range.setEnd(texts[2].firstChild!, 1);
    getSelection()!.removeAllRanges();
    getSelection()!.addRange(range);
    const setData = vi.fn();
    const e = new Event('copy', { bubbles: true, cancelable: true });
    Object.defineProperty(e, 'clipboardData', { value: { setData } });
    code.dispatchEvent(e);
    expect(setData).toHaveBeenCalledWith('text/plain', 'a\n\nb');
    expect(e.defaultPrevented).toBe(true);
  });

  it('selects the code when the clipboard fails', async () => {
    clipboard(() => Promise.reject(new Error('denied')));
    const { f, el, button } = await block('a\nb', 'text');
    button('Copy code').click();
    await settle(f, 1);
    const range = getSelection()!.getRangeAt(0);
    expect(range.startContainer).toBe(el.querySelector('pre > code'));
    expect(range.toString()).toBe('ab');
  });

  it('opens a full-size lightbox titled "<label> code"; Escape closes it with focus on expand', async () => {
    const { f, el, button } = await block('package main', 'go');
    button('Expand code').click();
    await settle(f);
    const dialog = document.querySelector('[role="dialog"]')!;
    expect(dialog.querySelector('h2')?.textContent).toBe('Go code');
    expect(dialog.querySelector('.panel')?.getAttribute('data-size')).toBe('full');
    expect(dialog.querySelectorAll('.kt-code-line')).toHaveLength(1);

    dialog.querySelector('pre')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27, bubbles: true }));
    await settle(f);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    expect(document.activeElement).toBe(button('Expand code'));
    expect(el.querySelector('kt-dialog')).not.toBeNull();
  });

  it('opens on a header click, not on one that ends a selection', async () => {
    const { f, el } = await block('x', 'go');
    const head = el.querySelector<HTMLElement>('.head')!;
    const range = document.createRange();
    range.selectNodeContents(el.querySelector('.label')!);
    getSelection()!.addRange(range);
    head.click();
    await settle(f, 1);
    expect(document.querySelector('[role="dialog"]')).toBeNull();

    getSelection()!.removeAllRanges();
    head.click();
    await settle(f, 1);
    expect(document.querySelector('[role="dialog"]')).not.toBeNull();
  });

  it('opens on Enter in the code', async () => {
    const { f, el, button } = await block('x', null);
    el.querySelector('pre')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await settle(f, 1);
    expect(document.querySelector('[role="dialog"] h2')?.textContent).toBe('Code');
    expect(document.activeElement).not.toBe(button('Expand code')); // moved into the dialog
  });

  it('caps a block over 30 lines with "Show all N lines" opening the uncapped lightbox; 30 lines stay as they are', async () => {
    const lines = (n: number) => Array.from({ length: n }, (_, i) => `line ${i + 1}`).join('\n');
    const short = await block(lines(30), null);
    expect(short.el.querySelector('.scroll.capped')).toBeNull();
    expect(short.el.querySelector('.more')).toBeNull();
    TestBed.resetTestingModule();

    const { f, el, button } = await block(lines(200), null);
    expect(el.querySelector('.scroll.capped > pre[tabindex="0"]')).not.toBeNull(); // still focusable for keyboard scroll
    const more = el.querySelector<HTMLButtonElement>('.more button')!;
    expect(more.textContent?.trim()).toBe('Show all 200 lines');
    more.click();
    await settle(f, 1);
    expect(document.querySelectorAll('[role="dialog"] .box .kt-code-line')).toHaveLength(200);
    expect(document.querySelector('[role="dialog"] .capped')).toBeNull();
    expect(document.activeElement).not.toBe(button('Expand code')); // moved into the dialog
  });

  it('wrap toggles data-wrap on the lightbox code and aria-pressed', async () => {
    const { f, button, dialogButton } = await block('x', null);
    button('Expand code').click();
    await settle(f, 1);
    const wrap = dialogButton('Wrap lines');
    const code = () => document.querySelector('[role="dialog"] code.kt-code')!;
    expect(wrap.getAttribute('aria-pressed')).toBe('false');
    expect(code().hasAttribute('data-wrap')).toBe(false);
    wrap.click();
    await settle(f, 1);
    expect(wrap.getAttribute('aria-pressed')).toBe('true');
    expect(code().hasAttribute('data-wrap')).toBe(true);
    dialogButton('Close').click();
    await settle(f, 1);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
  });
});
