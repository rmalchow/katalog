// Restores the AI settings global-setup.ts switched off for the run, then deletes what this run created: its
// users (recorded by lib/katalog.ts newIdentity) and everything they own, through `development/dev e2e-clean --emails` (database, git directories, Qdrant points,
// Mailpit mails, .auth states). Users of other runs going on at the same time are not touched.
// KATALOG_E2E_KEEP=1 keeps them for debugging; a run that was killed leaves its users behind, and
// `development/dev e2e-clean` (users older than 3h) sweeps those.
import { execFileSync } from 'node:child_process';
import { existsSync, readFileSync, rmSync } from 'node:fs';
import { join } from 'node:path';
import { aiSettingsFile } from './global-setup';
import { adminApi, repoRoot, runFile } from './lib/katalog';

/** Puts back the AI settings global-setup.ts changed for the run (kata-checks: the suite must not depend on AI). */
async function restoreAiSettings(): Promise<void> {
  const file = aiSettingsFile();
  if (!existsSync(file)) return;
  const previous = JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>;
  const api = await adminApi();
  try {
    const r = await api.patch('/api/v1/admin/ai', { data: previous });
    if (!r.ok()) throw new Error(`${r.status()} ${await r.text()}`);
    rmSync(file);
    console.log(`e2e: restored the AI settings ${JSON.stringify(previous)}`);
  } catch (e) {
    console.error(`e2e: could not restore the AI settings ${JSON.stringify(previous)} (kept in ${file}); PATCH /api/v1/admin/ai by hand: ${e}`);
  } finally {
    await api.dispose();
  }
}

export default async function globalTeardown(): Promise<void> {
  await restoreAiSettings();
  const file = runFile();
  if (!existsSync(file)) return;
  if (process.env.KATALOG_E2E_KEEP) {
    console.log(`e2e: keeping this run's users (KATALOG_E2E_KEEP); addresses in ${file}`);
    return;
  }
  try {
    const out = execFileSync(join(repoRoot, 'development', 'e2e-clean'), ['--emails', file], {
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'inherit'],
    });
    const users = out.match(/^ +users +(\d+)/m)?.[1] ?? '0';
    console.log(`e2e: deleted this run's ${users} users and what they own`);
    rmSync(file);
  } catch (e) {
    // The run's result stands; the file stays for a later `dev e2e-clean --emails <file>`.
    console.error(`e2e: cleanup failed, addresses kept in ${file}: ${e}`);
  }
}
