// Kata quizzes on the attempt page (openspec change `questionnaires-in-git`): a format version 2 kata with
// two quizzes, an attempt whose clone carries an answered `answers/prediction.yaml` and an unanswered
// `answers/reflection.yaml` (written and committed as the CLI does), shown to another signed-in user and
// to the learner.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test } from '../lib/fixtures';
import { commitFiles, createDraft, createUser, gitToken, kataName, pushKata, repoRoot, sessionApi, storageStateFor } from '../lib/katalog';

const PREDICTION = {
  title: 'Before you change anything',
  questions: [
    {
      id: 'panics',
      label: 'Which line panics?',
      type: 'single',
      required: true,
      prompt: '`go test ./...` fails. Which statement panics?\n\n```go\nvar m map[string]int\nm[k]++\n```',
      options: [
        { id: 'a', label: 'm[k]++ on a nil map' },
        { id: 'b', label: 'len(m) on a nil map' },
      ],
    },
    { id: 'why', label: 'Why?', type: 'text', required: true, multiline: true, prompt: 'Explain it to a Java colleague.' },
    { id: 'confidence', type: 'scale', min: 1, max: 5, minLabel: 'guessing', maxLabel: 'certain', prompt: 'How sure are you?' },
  ],
};
const REFLECTION = {
  title: 'Looking back',
  questions: [{ id: 'learned', type: 'text', required: true, prompt: 'What did you learn?' }],
};

/** The example kata's manifest in format version 2 with the two quizzes. */
function manifest(title: string): string {
  const m = readFileSync(join(repoRoot, 'examples', 'katas', 'go-worker-pool', 'katalog.yaml'), 'utf8')
    .replace('/kata-manifest/v1.json', '/kata-manifest/v2.json')
    .replace(/^formatVersion: 1$/m, 'formatVersion: 2')
    .replace(/^title: .*$/m, `title: ${title}`);
  return `${m.trimEnd()}\nquizzes:\n  - {id: prediction, file: quizzes/prediction.json, when: before_work}\n  - {id: reflection, file: quizzes/reflection.json, when: after_pass}\n`;
}

/**
 * An answer file as the CLI writes it: the quiz's questions, each with its `answer` (null: none). JSON is
 * YAML, so the file is written as JSON; the api reads it with the same strict decoder.
 */
function answerFile(quiz: string, when: string, body: { title: string; questions: { id: string }[] }, kata: string, answers: Record<string, unknown>): string {
  return JSON.stringify(
    {
      formatVersion: 1,
      quiz,
      kata,
      version: 'v1.0.0',
      when,
      questionnaire: null,
      submittedAt: null,
      title: body.title,
      questions: body.questions.map((q) => ({ ...q, answer: answers[q.id] ?? null })),
    },
    null,
    2,
  );
}

test.describe('kata quizzes on the attempt page', () => {
  test('an attempt with an answered and an unanswered quiz shown to another user, and to the learner', async ({ browser, page, api, author }) => {
    test.setTimeout(120_000);

    // The author publishes a format version 2 kata with two quizzes.
    const k = await createDraft(api, kataName('e2e-quiz'));
    const title = `E2E quizzes ${k.name.slice(-6)}`;
    pushKata(await gitToken(api), author.handle, k.name, {
      tag: true,
      files: {
        'katalog.yaml': manifest(title),
        'quizzes/prediction.json': JSON.stringify(PREDICTION, null, 2),
        'quizzes/reflection.json': JSON.stringify(REFLECTION, null, 2),
      },
    });
    await expect
      .poll(async () => (await (await api.get(`/api/v1/katas/${author.handle}/${k.name}`)).json()).draft, { timeout: 30_000 })
      .toBe(false);
    const kata = `${author.handle}/${k.name}`;
    const version = await (await api.get(`/api/v1/katas/${author.handle}/${k.name}/versions/v1.0.0`)).json();
    expect(version.quizzes.map((q: { id: string }) => q.id)).toEqual(['prediction', 'reflection']);

    // A learner starts it; the clone gets both answer files, prediction answered, reflection not.
    const learner = await createUser();
    const lapi = await sessionApi(learner);
    try {
      const r = await lapi.post('/api/v1/attempts', { data: { kata, version: 'v1.0.0' } });
      expect(r.status(), await r.text()).toBe(201);
      const attempt = (await r.json()) as { id: string; name: string };
      commitFiles(
        await gitToken(lapi),
        learner.handle,
        attempt.name,
        {
          'answers/prediction.yaml': answerFile('prediction', 'before_work', PREDICTION, kata, {
            panics: 'a',
            why: 'Writing to a nil map panics; reading from it does not.',
            confidence: 4,
          }),
          'answers/reflection.yaml': answerFile('reflection', 'after_pass', REFLECTION, kata, {}),
        },
        'Add quiz answer files',
      );
      await expect
        .poll(async () => {
          const a = await (await lapi.get(`/api/v1/attempts/${attempt.id}`)).json();
          return (a.quizzes ?? []).map((q: { id: string; state: string }) => `${q.id}:${q.state}`);
        }, { timeout: 30_000 })
        .toEqual(['prediction:answered', 'reflection:unanswered']);

      // Another signed-in user (the author) reads the answers under their prompts.
      await page.goto(`/attempts/${attempt.id}`);
      const section = page.getByRole('region', { name: 'Quizzes' });
      await expect(section).toBeVisible();
      const prediction = section.locator('[data-testid="quiz"][data-quiz="prediction"]');
      await expect(prediction.getByRole('heading', { name: 'Before you change anything' })).toBeVisible();
      await expect(prediction.locator('kt-status')).toHaveText('Answered');
      await expect(prediction).toContainText('Asked before the work starts');
      const panics = prediction.locator('[data-question="panics"]');
      await expect(panics.locator('.prompt')).toContainText('Which statement panics?');
      await expect(panics.locator('.prompt pre')).toContainText('m[k]++');
      await expect(panics.getByTestId('answer')).toHaveText('m[k]++ on a nil map');
      await expect(prediction.locator('[data-question="confidence"]').getByTestId('answer')).toHaveText('4');
      const reflection = section.locator('[data-testid="quiz"][data-quiz="reflection"]');
      await expect(reflection.locator('kt-status')).toHaveText('Unanswered');
      await expect(reflection).toContainText('Asked after passing');
      // Only the learner is told how to answer.
      await expect(section.getByTestId('quiz-how')).toHaveCount(0);

      // The learner sees the command that sends the unanswered quiz.
      const ctx = await browser.newContext({ storageState: await storageStateFor(learner) });
      try {
        const own = await ctx.newPage();
        await own.goto(`/attempts/${attempt.id}`);
        const mine = own.getByRole('region', { name: 'Quizzes' }).locator('[data-testid="quiz"][data-quiz="reflection"]');
        await expect(mine.getByTestId('quiz-how')).toBeVisible();
        await expect(mine.locator('pre')).toContainText('katalog questionnaire create --from answers/reflection.yaml');
        await expect(own.getByRole('region', { name: 'Quizzes' }).locator('[data-quiz="prediction"]').getByTestId('quiz-how')).toHaveCount(0);
      } finally {
        await ctx.close();
      }
    } finally {
      await lapi.dispose();
    }
  });
});
