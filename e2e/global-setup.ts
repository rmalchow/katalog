// The suite must not depend on AI (owner instruction 2026-11-28, change kata-checks). The dev stack may have a
// real provider key, and with kata checks on and `uncheckedPublish: hold` every tagged version would wait for a
// model call (kata-checks design.md Decision 11), or cost money. So for the run:
//
//   1. read the effective AI settings as the e2e admin (GET /api/v1/admin/ai);
//   2. switch kata checks off (`kataChecks: false`): versions are then published at once without a check
//      (Decision 11, item 1). If `kataChecks` is set by environment, fall back to `uncheckedPublish: allow`;
//      fields in `locked` (KATALOG_AI_*) cannot be patched and are skipped;
//   3. move platform reviews from `on_submit` to `on_request` (review-on-submit design.md Decision 9): on
//      `on_submit` every submission of the suite would queue a review that reaches the real model;
//   4. write the exact previous values of what was changed to `.runs/<run>.ai-settings.json`.
//
// global-teardown.ts PATCHes those values back, whatever the run's result, so the owner's dev settings are never
// left changed. Specs that exercise checks themselves fabricate api answers with page.route instead.
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { adminApi, runFile } from './lib/katalog';

/** Where the previous AI settings of this run are kept until teardown restores them. */
export function aiSettingsFile(): string {
  return join(dirname(runFile()), `${process.env.KATALOG_E2E_RUN ?? 'unknown'}.ai-settings.json`);
}

interface AdminAi {
  settings: { kataChecks: boolean; uncheckedPublish?: 'hold' | 'allow'; reviewMode?: 'off' | 'on_request' | 'on_submit' };
  locked: string[];
}

export default async function globalSetup(): Promise<void> {
  const api = await adminApi();
  try {
    const r = await api.get('/api/v1/admin/ai');
    if (!r.ok()) throw new Error(`GET /api/v1/admin/ai: ${r.status()} ${await r.text()}`);
    const ai = (await r.json()) as AdminAi;
    const locked = new Set(ai.locked);
    const previous: Record<string, unknown> = {};
    const patch: Record<string, unknown> = {};
    if (!locked.has('kataChecks')) {
      if (ai.settings.kataChecks) {
        previous['kataChecks'] = ai.settings.kataChecks;
        patch['kataChecks'] = false;
      }
    } else if (!locked.has('uncheckedPublish') && ai.settings.uncheckedPublish && ai.settings.uncheckedPublish !== 'allow') {
      previous['uncheckedPublish'] = ai.settings.uncheckedPublish;
      patch['uncheckedPublish'] = 'allow';
    } else if (ai.settings.kataChecks) {
      console.warn('e2e: kata checks are on and set by environment; versions may wait for a check during this run');
    }
    if (ai.settings.reviewMode === 'on_submit') {
      if (!locked.has('reviewMode')) {
        previous['reviewMode'] = ai.settings.reviewMode;
        patch['reviewMode'] = 'on_request';
      } else {
        console.warn('e2e: platform reviews run on submit and are set by environment; submissions of this run queue model calls');
      }
    }
    if (!Object.keys(patch).length) return;
    // Written before the PATCH: a crash in between restores values that were never changed, which is harmless.
    mkdirSync(dirname(aiSettingsFile()), { recursive: true });
    writeFileSync(aiSettingsFile(), JSON.stringify(previous));
    const p = await api.patch('/api/v1/admin/ai', { data: patch });
    if (!p.ok()) throw new Error(`PATCH /api/v1/admin/ai ${JSON.stringify(patch)}: ${p.status()} ${await p.text()}`);
    console.log(`e2e: AI settings for this run ${JSON.stringify(patch)}; restored at teardown`);
  } finally {
    await api.dispose();
  }
}
