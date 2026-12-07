// Helpers for the browser workbench's e2e tests (workbench.spec.ts, workbench-katas.spec.ts): screenshots, and
// commands typed into the visible xterm.js terminal.
import { mkdirSync } from 'node:fs';
import type { Page } from '@playwright/test';
import { expect } from './fixtures';

/** A screenshot into $KATALOG_E2E_SHOTS (nothing without it). */
export async function shot(page: Page, name: string): Promise<void> {
  const shots = process.env.KATALOG_E2E_SHOTS;
  if (!shots) return;
  mkdirSync(shots, { recursive: true });
  await page.screenshot({ path: `${shots}/${name}.png` });
}

/** The visible terminal's buffer as text (xterm.js's buffer through its rows in the DOM). */
export async function terminalText(page: Page): Promise<string> {
  return page.locator('kt-terminal-view.shown .xterm-rows').innerText();
}

/**
 * Waits for the shell's prompt, unchanged for a second: keys typed before bash's line editor reads the terminal are
 * lost (a new shell can print its prompt before it is ready for input).
 */
export async function shellPrompt(page: Page): Promise<void> {
  let last = '';
  let since = 0;
  await expect
    .poll(
      async () => {
        const t = await terminalText(page);
        if (t !== last) {
          last = t;
          since = Date.now();
        }
        return /\$\s*$/.test(t) && Date.now() - since >= 1000;
      },
      { timeout: 30_000, intervals: [250] },
    )
    .toBe(true);
}

/** Types a command into the visible terminal and presses Enter, without waiting for it. */
export async function typeCommand(page: Page, command: string): Promise<void> {
  await shellPrompt(page);
  await page.locator('kt-terminal-view.shown .xterm-helper-textarea').focus();
  await page.keyboard.type(command);
  // The line must show what was typed before Enter; once more if the shell lost it.
  const head = command.slice(0, 24);
  const shown = async () => (await terminalText(page)).replace(/\s+/g, ' ').includes(head.replace(/\s+/g, ' '));
  if (!(await expect.poll(shown, { timeout: 5_000 }).toBe(true).then(() => true, () => false))) {
    await page.keyboard.press('Control+U');
    await page.keyboard.type(command);
    await expect.poll(shown, { timeout: 5_000 }).toBe(true);
  }
  await page.keyboard.press('Enter');
}

let marker = 0;
/**
 * Runs a command in the visible terminal: clears the screen, types it with an exit-status marker after it, and waits
 * for the marker. Returns the screen's text and the exit status.
 */
export async function run(page: Page, command: string, timeout = 60_000): Promise<{ out: string; code: number }> {
  const m = `@@${++marker}@@`;
  await typeCommand(page, `clear; ${command}; echo "${m} $?"`);
  return waitMarker(page, m, command, timeout);
}

/** Waits for `echo "<m> $?"` of a command typed earlier. */
export async function waitMarker(page: Page, m: string, what: string, timeout = 60_000): Promise<{ out: string; code: number }> {
  const done = new RegExp(`${m} (\\d+)`);
  let out = '';
  await expect
    .poll(
      async () => {
        out = await terminalText(page);
        return done.test(out);
      },
      { timeout, intervals: [500], message: `waiting for: ${what}` },
    )
    .toBe(true);
  return { out, code: Number(done.exec(out)![1]) };
}

/** A marker for waitMarker. */
export function nextMarker(): string {
  return `@@${++marker}@@`;
}
