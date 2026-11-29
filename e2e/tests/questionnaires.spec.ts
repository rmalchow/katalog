// Questionnaires (openspec change `questionnaires`): an agent's token creates one, the learner
// notices it (toast, inbox), answers it on /q/:id and the agent gets the answers, over the api and
// over MCP. Every test uses its own fresh learner, so counters and lists start empty.
import { request, type APIRequestContext, type Browser, type Page } from '@playwright/test';
import { expect, test } from '../lib/fixtures';
import { createUser, gitToken, sessionApi, storageStateFor, type TestUser } from '../lib/katalog';
import { baseURL } from '../playwright.config';

const shots = process.env.KATALOG_E2E_SHOTS ?? 'screenshots';

const QUESTIONS = [
  { id: 'goroutines', label: 'Goroutines', type: 'scale', prompt: 'How comfortable are you with **goroutines**?', min: 1, max: 5, minLabel: 'never used them', maxLabel: 'use them daily' },
  {
    id: 'focus', label: 'Practise', type: 'multiple', max: 2, prompt: 'What do you want to practise?',
    options: [{ id: 'channels', label: 'Channels' }, { id: 'sync', label: 'sync.WaitGroup and Mutex' }, { id: 'ctx', label: 'Cancellation with context' }],
  },
  {
    id: 'closed', label: 'What prints?', type: 'single', required: true,
    prompt: 'What does this print?\n\n```go\nch := make(chan int)\nclose(ch)\nv, ok := <-ch\nfmt.Println(v, ok)\n```',
    options: [{ id: 'a', label: '0 false' }, { id: 'b', label: 'it panics' }, { id: 'c', label: 'it blocks forever' }],
  },
  { id: 'notes', label: 'Anything else', type: 'text', multiline: true, prompt: 'Anything else I should know?' },
];
const ANSWERS = { goroutines: 2, focus: ['channels', 'ctx'], closed: 'a', notes: 'I mostly write Python.' };

interface Learner {
  user: TestUser;
  token: string;
  page: Page;
  /** The api with the learner's personal access token as bearer, as an agent would call it. */
  agent: APIRequestContext;
  close(): Promise<void>;
}

async function learner(browser: Browser, viewport = { width: 1440, height: 900 }): Promise<Learner> {
  const user = await createUser();
  const s = await sessionApi(user);
  const token = await gitToken(s);
  await s.dispose();
  const ctx = await browser.newContext({ storageState: await storageStateFor(user), viewport });
  const agent = await request.newContext({ baseURL, ignoreHTTPSErrors: true, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  return { user, token, page: await ctx.newPage(), agent, close: async () => { await agent.dispose(); await ctx.close(); } };
}

async function create(agent: APIRequestContext, title = 'Before we pick a kata: Go concurrency'): Promise<{ id: string; url: string; client: string }> {
  const r = await agent.post('/api/v1/questionnaires', { data: { title, intro: 'Four quick questions so I can pick the right kata.', questions: QUESTIONS } });
  expect(r.status(), await r.text()).toBe(201);
  return r.json();
}

const bar = (page: Page) => page.locator('header.top');
const heading = (page: Page) => page.locator('#step-heading');
const step = (page: Page) => page.locator('section.step');
const saved = (page: Page) => expect(page.getByTestId('save-state')).toContainText('Saved');

/** Answers every question on its step and submits from the review step. */
async function answerAll(page: Page): Promise<void> {
  await page.getByRole('radio', { name: '2', exact: true }).click();
  await saved(page);
  await step(page).getByRole('button', { name: 'Next' }).click();
  await page.getByLabel('Channels').check();
  await page.getByLabel('Cancellation with context').check();
  await saved(page);
  await step(page).getByRole('button', { name: 'Next' }).click();
  await page.getByLabel('0 false').check();
  await saved(page);
  await step(page).getByRole('button', { name: 'Next' }).click();
  await page.getByRole('textbox').fill(ANSWERS.notes);
  await saved(page);
  await step(page).getByRole('button', { name: 'Review' }).click();
  await page.getByRole('button', { name: 'Submit' }).click();
  await expect(page.getByTestId('final-notice')).toContainText('Sent to your agent');
}

/** One JSON-RPC call to the MCP server through Traefik with the token as bearer. */
async function mcp(token: string, method: string, params: object, timeout = 30_000): Promise<any> {
  const ctx = await request.newContext({ baseURL, ignoreHTTPSErrors: true, timeout });
  try {
    const r = await ctx.post('/mcp', {
      headers: { Authorization: `Bearer ${token}`, Accept: 'application/json, text/event-stream', 'Content-Type': 'application/json' },
      data: { jsonrpc: '2.0', id: 1, method, params },
    });
    const text = await r.text();
    expect(r.status(), text).toBe(200);
    const body = JSON.parse(text);
    expect(body.error, text).toBeUndefined();
    return body.result;
  } finally {
    await ctx.dispose();
  }
}

test.describe('questionnaires', () => {
  test('toast and inbox, answering every type with drafts, review, submit, decline, profile tab, delete', async ({ browser }) => {
    test.setTimeout(120_000);
    const l = await learner(browser);
    const { page, agent, user } = l;
    try {
      await page.goto('/katas');
      await expect(bar(page).getByRole('link', { name: 'Inbox, no unread' })).toBeVisible();
      const q = await create(agent);
      expect(q.client).toMatch(/^token "e2e /);

      // The toast and the inbox counter, live.
      const toast = page.locator('kt-toast-region .toast');
      await expect(toast).toContainText(`${q.client} has 4 questions for you`, { timeout: 15_000 });
      await expect(bar(page).getByRole('link', { name: 'Inbox, 1 unread' })).toBeVisible({ timeout: 15_000 });
      await toast.getByRole('link', { name: 'Answer' }).click();
      await expect(page).toHaveURL(new RegExp(`/q/${q.id}`));
      await expect(page.getByRole('heading', { level: 1, name: 'Before we pick a kata: Go concurrency' })).toBeVisible();
      await expect(page.getByTestId('header-line')).toContainText(`From ${q.client}`);
      await expect(page.getByTestId('header-line')).toContainText('0 of 4 answered');
      await expect(page.getByTestId('secrets')).toContainText('Never enter passwords');

      // Scale, multiple; the single (required) one is skipped; the code block renders.
      await expect(heading(page)).toHaveText('Question 1 of 4');
      await page.getByRole('radio', { name: '2', exact: true }).click();
      await saved(page);
      await step(page).getByRole('button', { name: 'Next' }).click();
      await expect(heading(page)).toHaveText('Question 2 of 4');
      await page.getByLabel('Channels').check();
      await page.getByLabel('Cancellation with context').check();
      await expect(page.getByLabel('sync.WaitGroup and Mutex')).toBeDisabled();
      await saved(page);
      await step(page).getByRole('button', { name: 'Next' }).click();
      await expect(heading(page)).toContainText('Question 3 of 4');
      await expect(page.locator('#step-prompt pre')).toContainText('close(ch)');
      await step(page).getByRole('button', { name: 'Next' }).click();
      await expect(heading(page)).toHaveText('Question 4 of 4');
      await page.getByRole('textbox').fill(ANSWERS.notes);
      await saved(page);

      // Drafts survive a reload; Back returns to the previous step.
      await page.reload();
      await expect(heading(page)).toHaveText('Question 4 of 4');
      await expect(page.getByRole('textbox')).toHaveValue(ANSWERS.notes);
      await expect(page.getByTestId('header-line')).toContainText('3 of 4 answered');
      await page.goBack();
      await expect(heading(page)).toContainText('Question 3 of 4');
      await page.goForward();
      await expect(heading(page)).toHaveText('Question 4 of 4');

      // Review blocks submit until the required one is answered.
      await step(page).getByRole('button', { name: 'Review' }).click();
      await expect(heading(page)).toHaveText('Review');
      const review = page.getByTestId('review');
      await expect(review.locator('li.missing')).toHaveCount(1);
      await expect(review.locator('li.missing')).toContainText('What prints?');
      await expect(page.getByTestId('submit-blocked')).toBeVisible();
      await expect(page.getByRole('button', { name: 'Submit' })).toHaveCount(0);
      await review.getByRole('button', { name: 'Change question 3' }).click();
      await expect(heading(page)).toContainText('Question 3 of 4');
      await page.getByLabel('0 false').check();
      await saved(page);
      await step(page).getByRole('button', { name: 'Next' }).click();
      await step(page).getByRole('button', { name: 'Review' }).click();
      await expect(review.locator('li.missing')).toHaveCount(0);
      await page.getByRole('button', { name: 'Submit' }).click();
      await expect(page.getByTestId('final-notice')).toContainText('Sent to your agent');

      // The agent's view.
      const res = await agent.get(`/api/v1/questionnaires/${q.id}/result`);
      expect(res.status()).toBe(200);
      const body = await res.json();
      expect(body.status).toBe('submitted');
      expect(body.answers).toEqual(ANSWERS);

      // The inbox entry is read and says answered.
      await expect(bar(page).getByRole('link', { name: 'Inbox, no unread' })).toBeVisible({ timeout: 15_000 });
      await page.goto(`/${user.handle}/inbox`);
      const entry = page.getByRole('region', { name: 'Inbox', exact: true }).locator('li', { hasText: '4 questions for you' });
      await expect(entry).toContainText('Answered.');
      await expect(entry).not.toHaveClass(/unread/);

      // A second one, declined with "Not now": the agent learns `declined` and nothing else.
      const q2 = await create(agent, 'A second round');
      await page.goto(`/q/${q2.id}`);
      await page.getByRole('radio', { name: '4', exact: true }).click();
      await saved(page);
      await page.getByRole('button', { name: 'Not now' }).click();
      await page.waitForTimeout(600); // kt-confirm ignores a confirm within 400 ms of arming
      await page.getByRole('button', { name: 'Decline' }).click();
      await expect(page.getByTestId('final-notice')).toBeVisible();
      const r2 = await (await agent.get(`/api/v1/questionnaires/${q2.id}/result`)).json();
      expect(r2.status).toBe('declined');
      expect(r2.answers).toBeUndefined();

      // Neither is linked to an attempt or a workspace: the own Overview lists both (profile-crumbs).
      await page.goto(`/${user.handle}`);
      const rows = page.getByRole('region', { name: 'Questionnaires' }).locator('li[ktRow]');
      await expect(rows).toHaveCount(2);
      await expect(rows.filter({ hasText: 'Before we pick a kata' })).toContainText('Submitted');

      // Its crumb hangs below the Overview; deleting it from its page leads back there.
      await rows.filter({ hasText: 'Before we pick a kata' }).getByRole('link').first().click();
      await expect(page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('listitem')).toHaveText([`@${user.handle}`, 'Overview', /Before we pick a kata/]);
      await expect(page).toHaveURL(new RegExp(`/q/${q.id}`));
      await page.getByRole('button', { name: 'Delete', exact: true }).click();
      await page.waitForTimeout(600);
      await page.getByRole('button', { name: 'Delete questionnaire' }).click();
      await expect(page).toHaveURL(new RegExp(`/${user.handle}$`));
      await expect(rows).toHaveCount(1);
      await expect(rows.first()).toContainText('A second round');
      expect((await agent.get(`/api/v1/questionnaires/${q.id}`)).status()).toBe(404);
    } finally {
      await l.close();
    }
  });

  test('phone: the stepper is a "Question 1 of n" menu and nothing scrolls sideways', async ({ browser }) => {
    const l = await learner(browser, { width: 390, height: 844 });
    try {
      const q = await create(l.agent);
      const { page } = l;
      await page.goto(`/q/${q.id}`);
      await expect(heading(page)).toHaveText('Question 1 of 4');
      await expect(page.locator('kt-stepper nav.list')).toBeHidden();
      const menu = page.locator('kt-stepper nav.compact').getByRole('button', { name: 'Question 1 of 4' });
      await expect(menu).toBeVisible();
      for (const step of ['1', '3', 'review']) {
        await page.goto(`/q/${q.id}?step=${step}`);
        await expect(heading(page)).toBeVisible();
        const { sw, w } = await page.evaluate(() => ({ sw: document.documentElement.scrollWidth, w: innerWidth }));
        expect(sw, `step ${step}: no horizontal page scroll`).toBeLessThanOrEqual(w);
      }
      await page.goto(`/q/${q.id}`);
      await menu.click();
      await page.getByRole('menuitemradio', { name: /^3 What prints\?/ }).click();
      await expect(heading(page)).toContainText('Question 3 of 4');
      await expect(page.locator('kt-stepper nav.compact').getByRole('button', { name: 'Question 3 of 4' })).toBeVisible();
    } finally {
      await l.close();
    }
  });

  test('agent path over MCP: create_questionnaire, wait_for_questionnaire resolves when the browser submits', async ({ browser }) => {
    test.setTimeout(120_000);
    const l = await learner(browser);
    try {
      const created = await mcp(l.token, 'tools/call', { name: 'create_questionnaire', arguments: { title: 'Asked over MCP', questions: QUESTIONS, expiresIn: '1h' } });
      expect(created.isError ?? false, JSON.stringify(created)).toBe(false);
      const id = created.structuredContent.id as string;
      expect(created.structuredContent.status).toBe('open');
      expect(created.structuredContent.url).toContain(`/q/${id}`);

      const started = Date.now();
      const waiting = mcp(l.token, 'tools/call', { name: 'wait_for_questionnaire', arguments: { id, wait: 50 } }, 70_000);
      await l.page.goto(`/q/${id}`);
      await answerAll(l.page);
      const done = await waiting;
      expect(done.isError ?? false, JSON.stringify(done)).toBe(false);
      expect(done.structuredContent.status).toBe('submitted');
      expect(done.structuredContent.answers).toEqual(ANSWERS);
      expect(Date.now() - started, 'resolved on submit, not at the end of the wait').toBeLessThan(45_000);
      console.log(`mcp wait_for_questionnaire resolved after ${Date.now() - started} ms: ${JSON.stringify(done.structuredContent)}`);
    } finally {
      await l.close();
    }
  });
});

test.describe('screenshots', () => {
  for (const scheme of ['light', 'dark'] as const) {
    for (const w of [1440, 390]) {
      test(`questionnaire page, tab, toast and inbox, ${scheme}, ${w}px`, async ({ browser }) => {
        test.setTimeout(120_000);
        const l = await learner(browser, { width: w, height: w === 390 ? 844 : 900 });
        const { page, agent, user } = l;
        const shot = (name: string) => page.screenshot({ path: `${shots}/q-${name}-${scheme}-${w}.png`, fullPage: true });
        try {
          await page.emulateMedia({ colorScheme: scheme });
          await page.goto('/katas');
          await expect(bar(page).getByRole('link', { name: 'Inbox, no unread' })).toBeVisible();
          const q = await create(agent);
          const toast = page.locator('kt-toast-region .toast');
          await expect(toast).toBeVisible({ timeout: 15_000 });
          await toast.hover();
          await page.screenshot({ path: `${shots}/q-toast-${scheme}-${w}.png` });

          await page.goto(`/q/${q.id}`);
          await page.getByRole('radio', { name: '2', exact: true }).click();
          await saved(page);
          await shot('scale');
          await page.goto(`/q/${q.id}?step=2`);
          await page.getByLabel('Channels').check();
          await saved(page);
          await shot('multiple');
          await page.goto(`/q/${q.id}?step=3`);
          await expect(page.locator('#step-prompt pre')).toBeVisible();
          await shot('single');
          await page.goto(`/q/${q.id}?step=4`);
          await page.getByRole('textbox').fill(ANSWERS.notes);
          await saved(page);
          await shot('text');
          if (w === 390) {
            await page.locator('kt-stepper nav.compact').getByRole('button').click();
            await expect(page.getByRole('menuitemradio').first()).toBeVisible();
            await page.screenshot({ path: `${shots}/q-stepper-menu-${scheme}-${w}.png` });
            await page.keyboard.press('Escape');
          }
          await page.goto(`/q/${q.id}?step=review`);
          await expect(page.getByTestId('submit-blocked')).toBeVisible();
          await shot('review-blocked');
          await page.goto(`/q/${q.id}?step=3`);
          await page.getByLabel('0 false').check();
          await saved(page);
          await page.goto(`/q/${q.id}?step=review`);
          await page.getByRole('button', { name: 'Submit' }).click();
          await expect(page.getByTestId('final-notice')).toBeVisible();
          await shot('submitted');

          await create(agent, 'A second round');
          await page.goto(`/${user.handle}`);
          await expect(page.getByRole('region', { name: 'Questionnaires' }).locator('li[ktRow]')).toHaveCount(2);
          await shot('profile-overview');
          await page.goto(`/${user.handle}/inbox`);
          await expect(page.getByRole('region', { name: 'Inbox', exact: true }).locator('li')).toHaveCount(2);
          await shot('inbox');
          await page.getByRole('region', { name: 'Inbox', exact: true }).locator('li a').first().click();
          await expect(page.getByRole('region', { name: 'Message' }).getByRole('link', { name: 'Answer' })).toBeVisible();
          await shot('inbox-entry');
        } finally {
          await l.close();
        }
      });
    }
  }
});
