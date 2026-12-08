// workbench-katas-and-questions task group 5: the owner's goal as one flow without a real agent. An e2e user opens a
// quiz kata "in the browser" without a workspace, creates one (then=browser), sets it up and launches; with the agent (a stub: bash, through
// the dev-only agent-command override) not signed in, the start prompt waits for the login; signed in, the page types
// prompts and never sends them. The Kata view picks katalog/go-worker-pool; a shell starts the quiz kata and sends its
// before_work quiz, which arrives as a tab; the test answers it there, the CLI commits the answers, Commit & push puts
// them on Katalog. The toast's Answer and the guest's xdg-open of /q/<id> open the tab; Resume in browser types the
// continue prompt; a reload keeps the files; the agent's home is in no pushed repository.
// Needs the VM images on the stack (/vm/index.json: development/dev vm-build) and a Chromium with WebAssembly JSPI.
import type { Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test as base } from '../lib/fixtures';
import { createDraft, createUser, gitToken, kataName, pushKata, repoRoot, type TestUser } from '../lib/katalog';
import { nextMarker, run, shot, terminalText, typeCommand, waitMarker } from '../lib/workbench';

// Its own fresh author (overriding the worker fixture gives this file its own worker): the "no workspace yet" path
// must not depend on whether the other workbench specs ran first with the shared worker's author.
const test = base.extend<object, { author: TestUser }>({
  author: [async ({}, use) => use(await createUser()), { scope: 'worker' }],
});

const PREDICTION = {
  title: 'Before you change anything',
  questions: [
    {
      id: 'panics',
      label: 'Which line panics?',
      type: 'single',
      required: true,
      prompt: '`go test ./...` fails. Which statement panics?',
      options: [
        { id: 'a', label: 'm[k]++ on a nil map' },
        { id: 'b', label: 'len(m) on a nil map' },
      ],
    },
    { id: 'why', label: 'Why?', type: 'text', required: true, multiline: true, prompt: 'Explain it to a Java colleague.' },
    { id: 'confidence', label: 'Confidence', type: 'scale', min: 1, max: 5, minLabel: 'guessing', maxLabel: 'certain', prompt: 'How sure are you?' },
  ],
};

/** The example kata's manifest in format version 2 with a before_work quiz. */
function manifest(title: string): string {
  const m = readFileSync(join(repoRoot, 'examples', 'katas', 'go-worker-pool', 'katalog.yaml'), 'utf8')
    .replace('/kata-manifest/v1.json', '/kata-manifest/v2.json')
    .replace(/^formatVersion: 1$/m, 'formatVersion: 2')
    .replace(/^title: .*$/m, `title: ${title}`);
  return `${m.trimEnd()}\nquizzes:\n  - {id: prediction, file: quizzes/prediction.json, when: before_work}\n`;
}

/**
 * A stub agent: bash in the agent terminal (the dev stack's `katalog-workbench:agent-command`). What the page types
 * sits on its prompt line; Enter would run it ("Start: command not found").
 */
const SENT = /command not found/;

const views = (page: Page) => page.locator('nav[aria-label="Workbench views"]');
const agentTab = (page: Page) => page.locator('[data-terminal="agent"]');
const qTab = (page: Page) => page.locator('kt-questionnaire-tab');

test.describe('browser workbench: katas and questions', () => {
  test.describe.configure({ timeout: 25 * 60_000 });

  test('Open in browser, typed prompts, Kata view, a quiz as a tab, push, Resume in browser, reload', async ({ page, api, author }) => {
    const jspi = await page.evaluate(() => typeof (WebAssembly as unknown as { Suspending?: unknown }).Suspending === 'function');
    test.skip(!jspi, 'this Chromium has no WebAssembly JSPI, which the in-browser machine needs');
    test.skip(!(await api.get('/vm/index.json')).ok(), 'no VM images on this stack (development/dev vm-build)');

    // A kata with a before_work quiz, published by the e2e user.
    const k = await createDraft(api, kataName('e2e-wbq'));
    const title = `E2E browser quiz ${k.name.slice(-6)}`;
    const token = await gitToken(api);
    pushKata(token, author.handle, k.name, {
      tag: true,
      files: { 'katalog.yaml': manifest(title), 'quizzes/prediction.json': JSON.stringify(PREDICTION, null, 2) },
    });
    await expect.poll(async () => (await (await api.get(`/api/v1/katas/${author.handle}/${k.name}`)).json()).draft, { timeout: 30_000 }).toBe(false);
    const quizKata = `${author.handle}/${k.name}`;

    // 4.1/4.3: no workspace yet, so Open in browser leads to a new workspace that goes straight into browser setup.
    await page.goto(`/katas/${quizKata}`);
    // The stub agent: the agent terminal runs bash (dev stack only), not signed in until a login file appears.
    await page.evaluate(() => localStorage.setItem('katalog-workbench:agent-command', 'bash'));
    await page.getByTestId('open-in-browser').getByRole('button', { name: /Open in browser/ }).click();
    await expect(page).toHaveURL(/\/workspaces\/new\?/);
    expect(new URL(page.url()).searchParams.get('then')).toBe('browser');
    expect(new URL(page.url()).searchParams.get('start')).toBe(quizKata);
    const name = `wbk-${Math.random().toString(16).slice(2, 8)}`;
    await page.getByLabel('Name').fill(name);
    await expect(page.getByRole('radio', { name: /Claude Code/ })).toBeChecked();
    await page.getByRole('button', { name: 'Create workspace' }).click();
    await expect(page.getByTestId('setup-checks')).toBeVisible({ timeout: 20_000 });
    await expect(page.getByRole('button', { name: 'Continue' })).toBeEnabled({ timeout: 20_000 });
    await page.getByRole('button', { name: 'Continue' }).click();
    await page.getByTestId('store-and-download').click();
    await page.getByTestId('launch-after-setup').click();
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}\\?start=`));
    await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 6 * 60_000 });

    // The agent is not signed in: the start prompt waits for its login instead of being typed into its
    // theme or sign-in screen (UAT), and says so.
    await expect(page.getByTestId('agent-first')).toContainText(`start ${quizKata}`, { timeout: 3 * 60_000 });
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}$`)); // a reload does not ask again
    await shot(page, 'katas-01-start-prompt');
    await page.getByTestId('agent-first').getByRole('button', { name: 'Cancel' }).click();
    await expect(page.getByTestId('agent-first')).toHaveCount(0);

    // Signed in now (a login file in the agent's home); the agent's home must never be pushed: a marker in it.
    const stubbed = true;
    await page.getByRole('button', { name: 'New terminal', exact: true }).click();
    const stub = await run(page, 'mkdir -p ~/.claude && echo kept > ~/.claude/e2e-home-marker && echo "{\\"e2e\\":1}" > ~/.claude/.credentials.json');
    expect(stub.code, stub.out).toBe(0);

    // 3.1/3.2: the Kata view's picker; katalog/go-worker-pool, started without the agent in a shell.
    await expect(page.getByTestId('kata-picker')).toBeVisible();
    await page.getByTestId('kata-search').fill('katalog/go-worker-pool');
    const pick = page.locator('[data-kata="katalog/go-worker-pool"]');
    await expect(pick).toBeVisible({ timeout: 15_000 });
    // Compact rows: no start buttons until the row expands (one at a time, a button with aria-expanded).
    await expect(pick.getByRole('button', { name: 'Start with Claude Code' })).toHaveCount(0);
    await shot(page, 'katas-02-picker');
    const toggle = pick.locator('button.toggle');
    await toggle.focus();
    await page.keyboard.press('Enter');
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    await expect(pick.getByTestId('kata-more')).toContainText('More on the kata page');
    await expect(pick.getByTestId('kata-objective-count')).toContainText('3 objectives');
    await shot(page, 'katas-02b-picker-expanded');
    // With the agent first: its prompt is typed into the stub, unsent.
    await pick.getByRole('button', { name: 'Start with Claude Code' }).click();
    await expect(page.getByTestId('prompt-strip')).toContainText('start katalog/go-worker-pool', { timeout: 60_000 });
    if (stubbed) {
      await expect(agentTab(page)).toHaveAttribute('aria-selected', 'true');
      await expect.poll(() => terminalText(page), { timeout: 10_000 }).toContain('Start the kata katalog/go-worker-pool.');
      expect(await terminalText(page)).not.toMatch(SENT);
    }
    await shot(page, 'katas-03-typed-not-sent');
    await page.getByTestId('prompt-strip').getByRole('button', { name: 'Clear' }).click();
    if (stubbed) await expect.poll(() => terminalText(page)).not.toContain('Start the kata katalog/go-worker-pool.');
    // Without the agent: a new shell runs katalog start, visibly.
    await page.getByTestId('kata-search').fill('katalog/go-worker-pool');
    const again = page.locator('[data-kata="katalog/go-worker-pool"]');
    if ((await again.locator('button.toggle').getAttribute('aria-expanded')) !== 'true') await again.locator('button.toggle').click();
    await again.getByRole('button', { name: 'Start without agent' }).click();
    await expect.poll(() => terminalText(page), { timeout: 15_000 }).toContain('katalog start katalog/go-worker-pool');
    const attempt = page.getByTestId('kata-attempt');
    await expect(attempt).toHaveAttribute('data-attempt', 'go-worker-pool-1', { timeout: 3 * 60_000 });
    await expect(page.getByTestId('kata-instructions')).toContainText('A worker pool is a fixed number of goroutines');
    await expect(page.getByTestId('kata-objectives')).toContainText('At most N jobs run at the same time');
    await expect(page.getByTestId('kata-objectives').locator('kt-objectives-progress')).toContainText('0 of 3');
    // UAT round 3: the started kata on top of the Files view, its README open in the editor.
    await expect(page.locator('kt-editor-area [role="tab"][aria-selected="true"]')).toHaveAttribute('data-path', /\/go-worker-pool-1\/README\.md$/);
    await page.getByTestId('show-files').click();
    await expect(page.getByTestId('files-attempt')).toHaveAttribute('data-attempt', 'go-worker-pool-1');
    await views(page).locator('[data-view="kata"]').click();
    await page.getByTestId('open-instructions').click();
    await expect(page.getByTestId('markdown-tab')).toContainText('What is a worker pool?');
    await shot(page, 'katas-04-kata-view');

    // The quiz kata, started in a shell; its before_work quiz sent with --wait arrives as a tab (Decision 4).
    await page.getByRole('button', { name: 'New terminal', exact: true }).click();
    // A new terminal starts in the current attempt (go-worker-pool-1; UAT round 3): katalog start from the workspace.
    const started = await run(page, `cd /work/*/*/workspaces/${name} && katalog start ${quizKata} --no-editor`, 3 * 60_000);
    expect(started.code, started.out).toBe(0);
    const quizAttempt = `${k.name}-1`;
    await expect(attempt).toHaveAttribute('data-attempt', quizAttempt, { timeout: 60_000 });
    await expect(page.getByTestId('kata-quizzes')).toContainText('Before you change anything');
    const m = nextMarker();
    await typeCommand(page, `clear; cd ../../attempts/${quizAttempt} && katalog questionnaire create --from answers/prediction.yaml --wait; echo "${m} $?"`);
    const tab = page.locator('kt-editor-area [data-kind="questionnaire"]');
    await expect(tab).toBeVisible({ timeout: 60_000 });
    await expect(tab).toHaveAttribute('aria-selected', 'true', { timeout: 15_000 }); // to the front once typing stopped
    await expect(views(page).getByTestId('questions-badge')).toHaveText('1');
    await expect(qTab(page).getByTestId('quiz-line')).toContainText('prediction');
    expect(new URL(page.url()).searchParams.get('q')).toMatch(/^[0-9a-f-]{36}$/);
    const qid = new URL(page.url()).searchParams.get('q')!;
    await shot(page, 'katas-05-quiz-tab');

    // Answer in the tab; the step lives in the workbench's address (Back stays on the workbench).
    await qTab(page).getByLabel('m[k]++ on a nil map').check();
    await qTab(page).getByRole('button', { name: 'Next' }).click();
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}\\?.*step=2`));
    await qTab(page).getByRole('textbox').fill('Writing to a nil map panics; reading from it does not.');
    await page.goBack();
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}\\?`));
    await expect(qTab(page).locator('#step-heading')).toContainText('Question 1 of 3');
    await qTab(page).getByRole('button', { name: 'Next' }).click();
    await expect(qTab(page).getByRole('textbox')).toHaveValue('Writing to a nil map panics; reading from it does not.');
    await qTab(page).getByRole('button', { name: 'Next' }).click();
    await qTab(page).getByRole('radio', { name: '4', exact: true }).click();
    await qTab(page).getByRole('region').getByRole('button', { name: 'Review' }).click();
    await qTab(page).getByRole('region').getByRole('button', { name: 'Submit' }).click();
    await expect(qTab(page).getByTestId('final-notice')).toContainText('answers/prediction.yaml');
    await expect(views(page).getByTestId('questions-badge')).toHaveCount(0);

    // The CLI got the answers and committed the answer file; Commit & push puts it on Katalog.
    await page.locator('[data-terminal="shell"]').last().click();
    const answered = await waitMarker(page, m, 'questionnaire create --wait', 2 * 60_000);
    expect(answered.code, answered.out).toBe(0);
    expect(answered.out).toMatch(/panics\s+a\b/); // the option's id
    const commit = await run(page, 'git log -1 --format=%s -- answers/prediction.yaml && git status --porcelain answers');
    expect(commit.out).toContain('Answer quiz prediction');
    await shot(page, 'katas-06-answered');
    await views(page).locator('[data-view="sync"]').click();
    const card = page.locator(`kt-sync-view [data-repo="${quizAttempt}"]`);
    await expect(card).toBeVisible({ timeout: 15_000 });
    // The CLI committed the answer and the tree is clean: only commits to push, so a plain Push (UAT round 2, 6).
    await card.getByTestId('push-only').click();
    await expect(card).toHaveClass(/\bkatalog\b/, { timeout: 60_000 });
    const pushed = await run(page, 'git fetch -q && test "$(git rev-parse HEAD)" = "$(git rev-parse @{u})" && git ls-remote origin refs/heads/main');
    expect(pushed.code, pushed.out).toBe(0);
    const attempts = (await (await api.get('/api/v1/attempts?limit=100')).json()).attempts as { id: string; name: string; workspace?: string }[];
    const qa = attempts.find((a) => a.name === quizAttempt)!;
    await expect.poll(async () => {
      const d = await (await api.get(`/api/v1/attempts/${qa.id}`)).json();
      return (d.quizzes ?? []).map((x: { id: string; state: string }) => `${x.id}:${x.state}`);
    }, { timeout: 30_000 }).toEqual(['prediction:answered']);
    // The agent's home is in no pushed repository.
    const clean = await run(page, `for r in . ../../workspaces/${name} ../go-worker-pool-1; do git -C $r ls-tree -r --name-only @{u} 2>/dev/null; done | grep -c e2e-home-marker`);
    expect(clean.out).toMatch(/(^|\n)0\s/);

    // 5.2: the guest's xdg-open of /q/<id> opens the tab (closed first).
    await page.locator(`kt-editor-area [data-path="q:${qid}"]`).getByRole('button', { name: /^Close/ }).click();
    await expect(tab).toHaveCount(0);
    expect((await run(page, `xdg-open ${new URL(page.url()).origin}/q/${qid}`)).code).toBe(0);
    await expect(tab).toBeVisible({ timeout: 10_000 });
    await expect(qTab(page).getByTestId('final-notice')).toBeVisible(); // final: read-only

    // 5.2: on another page of the app the toast's Answer opens the tab, and the machine keeps running.
    await appNavigate(page, '/katas');
    await expect(page.locator('kt-workbench-frame')).toHaveCount(0);
    const created = await api.post('/api/v1/questionnaires', {
      data: { title: 'One more thing', questions: [{ id: 'more', type: 'text', required: true, prompt: 'Anything else?' }] },
    });
    expect(created.status(), await created.text()).toBe(201);
    const q2 = (await created.json()).id as string;
    const toast = page.locator('kt-toast-region .toast');
    await expect(toast).toContainText('You have 1 question', { timeout: 15_000 });
    await shot(page, 'katas-07-toast');
    await toast.getByRole('link', { name: 'Answer' }).click();
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}\\?q=${q2}`));
    await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 5_000 }); // no boot: it kept running
    await expect(page.locator(`kt-editor-area [data-path="q:${q2}"]`)).toHaveAttribute('aria-selected', 'true');
    await expect(qTab(page)).toContainText('Anything else?');

    // 4.2: Resume in browser on the attempt page: the same machine, the continue prompt typed.
    const pool = attempts.find((a) => a.name === 'go-worker-pool-1')!;
    await appNavigate(page, `/attempts/${pool.id}`);
    const resume = page.getByTestId('open-in-browser').getByRole('button', { name: /Resume in browser/ });
    await expect(resume).toContainText(`in ${name}`);
    await resume.click();
    await expect(page).toHaveURL(new RegExp(`/workbench/${name}`));
    await expect(page).not.toHaveURL(/attempt=/); // ?attempt= handled once: a reload does not type it again
    await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 5_000 });
    await expect(page.getByTestId('kata-attempt')).toHaveAttribute('data-attempt', 'go-worker-pool-1');
    await expect(page.getByTestId('prompt-strip')).toContainText('continue go-worker-pool-1', { timeout: 60_000 });
    if (stubbed) {
      await expect.poll(() => terminalText(page), { timeout: 10_000 }).toContain('Continue my attempt go-worker-pool-1.');
      expect(await terminalText(page)).not.toMatch(SENT);
    }
    await shot(page, 'katas-08-resume');

    // Reload and launch again: both attempts are still there. The /work mirror writes behind (500 ms per batch);
    // a reload in the middle of a write loses part of it (reported to the machine side), so a pause first.
    await page.waitForTimeout(5_000);
    page.once('dialog', (d) => void d.accept());
    await page.reload();
    await expect(page.locator('kt-workbench-frame')).toBeVisible({ timeout: 3 * 60_000 });
    await page.getByRole('button', { name: 'New terminal', exact: true }).click();
    const kept = await run(page, `ls ../../attempts && grep -c 'panics' ../../attempts/${quizAttempt}/answers/prediction.yaml`);
    expect(kept.code, kept.out).toBe(0);
    expect(kept.out).toContain('go-worker-pool-1');
    expect(kept.out).toContain(quizAttempt);
  });
});

/** In-app navigation (the router follows popstate), so the machine of the tab keeps running. */
async function appNavigate(page: Page, path: string): Promise<void> {
  await page.evaluate((p) => {
    history.pushState(null, '', p);
    dispatchEvent(new PopStateEvent('popstate', { state: null }));
  }, path);
  await expect(page).toHaveURL(new RegExp(`${path.replace(/[?]/g, '\\?')}$`));
}
