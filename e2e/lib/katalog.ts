// Helpers shared by the specs: test users, Mailpit, the api and git. Users are created per run with
// random handles and passwords; passwords stay in memory and are never logged.
import { execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { appendFileSync, cpSync, mkdtempSync, rmSync, writeFileSync, readFileSync, mkdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, request, type APIRequestContext } from '@playwright/test';
import { baseURL } from '../playwright.config';

const here = dirname(fileURLToPath(import.meta.url));
export const repoRoot = join(here, '..', '..');
export const mailpitURL = process.env.KATALOG_E2E_MAILPIT ?? 'http://127.0.0.1:8290';

export interface TestUser {
  handle: string;
  email: string;
  password: string;
}

/** e2e/.runs/<run>.emails: every address this run used, for global-teardown.ts. */
export function runFile(): string {
  return join(here, '..', '.runs', `${process.env.KATALOG_E2E_RUN ?? 'unknown'}.emails`);
}

/**
 * A fresh identity: handle `e2e-<8 hex>`, an address nobody owns, a random password. The address is
 * recorded in runFile() so the run's teardown can delete the user and everything it owns.
 */
export function newIdentity(): TestUser {
  const handle = `e2e-${randomBytes(4).toString('hex')}`;
  const email = `${handle}@e2e.katalog.test`;
  mkdirSync(dirname(runFile()), { recursive: true });
  appendFileSync(runFile(), `${email}\n`);
  return { handle, email, password: randomBytes(18).toString('base64url') };
}

/** A unique kata name, e.g. `e2e-draft-1a2b3c`. */
export function kataName(prefix = 'e2e'): string {
  return `${prefix}-${randomBytes(3).toString('hex')}`;
}

function adminSession(): string {
  const t = process.env.KATALOG_E2E_ADMIN_SESSION;
  if (!t) throw new Error('KATALOG_E2E_ADMIN_SESSION is not set: run the suite through development/dev e2e');
  return t;
}

/** The api as the e2e admin (`katalog-e2e`, given a session by `dev e2e`). */
export function adminApi(): Promise<APIRequestContext> {
  return request.newContext({ baseURL, ignoreHTTPSErrors: true, extraHTTPHeaders: { Cookie: `katalog_session=${adminSession()}` } });
}

interface MailSummary {
  ID: string;
  Subject: string;
}

/** Waits for the newest mail to `to`, returns its text and deletes it from Mailpit. */
export async function takeMail(to: string, subject?: RegExp): Promise<string> {
  const ctx = await request.newContext({ baseURL: mailpitURL });
  try {
    let found: MailSummary | undefined;
    await expect
      .poll(
        async () => {
          const r = await ctx.get('/api/v1/search', { params: { query: `to:"${to}"` } });
          const list = ((await r.json()).messages ?? []) as MailSummary[];
          found = list.find((m) => !subject || subject.test(m.Subject));
          return !!found;
        },
        { message: `mail to ${to}`, timeout: 20_000 },
      )
      .toBe(true);
    const msg = await (await ctx.get(`/api/v1/message/${found!.ID}`)).json();
    await ctx.delete('/api/v1/messages', { data: { IDs: [found!.ID] } });
    return msg.Text as string;
  } finally {
    await ctx.dispose();
  }
}

/**
 * The link to `path` in a mail, as a path and query only: mails carry the canonical public URL
 * (KATALOG_PUBLIC_URL); the suite follows them on its own *.localhost origin.
 */
export function linkIn(text: string, path: string): string {
  const m = text.match(new RegExp(`https?://[^\\s"<>]+${path.replace(/[/]/g, '\\/')}\\?token=[^\\s"<>]+`));
  if (!m) throw new Error(`no ${path} link in mail`);
  const u = new URL(m[0]);
  return u.pathname + u.search;
}

/**
 * Creates an active user with a password: the e2e admin invites them, the invite mail carries a
 * set-password link, its token sets the password. Needs no instance setting.
 */
export async function createUser(role?: 'admin'): Promise<TestUser> {
  const user = newIdentity();
  const admin = await adminApi();
  try {
    const r = await admin.post('/api/v1/admin/users', { data: { handle: user.handle, email: user.email, ...(role ? { role } : {}) } });
    expect(r.status(), await r.text()).toBe(201);
  } finally {
    await admin.dispose();
  }
  const token = new URL(linkIn(await takeMail(user.email), '/reset-password'), baseURL).searchParams.get('token');
  const anon = await request.newContext({ baseURL, ignoreHTTPSErrors: true });
  try {
    const r = await anon.post('/api/v1/auth/password-reset/confirm', { data: { token, password: user.password } });
    expect(r.ok(), `password-reset/confirm: ${r.status()}`).toBe(true);
  } finally {
    await anon.dispose();
  }
  return user;
}

/** An api context signed in as user through the session cookie (as the browser would be). */
export async function sessionApi(user: TestUser): Promise<APIRequestContext> {
  const ctx = await request.newContext({ baseURL, ignoreHTTPSErrors: true });
  const r = await ctx.post('/api/v1/auth/login', { data: { email: user.email, password: user.password } });
  expect(r.ok(), `login: ${r.status()}`).toBe(true);
  return ctx;
}

/** Signs user in and writes the browser state (cookies only) to e2e/.auth/<handle>.json. */
export async function storageStateFor(user: TestUser): Promise<string> {
  const file = join(here, '..', '.auth', `${user.handle}.json`);
  mkdirSync(dirname(file), { recursive: true });
  const ctx = await sessionApi(user);
  await ctx.storageState({ path: file });
  await ctx.dispose();
  return file;
}

export interface KataRef {
  id: string;
  owner: string;
  name: string;
  shortId?: string;
  shortUrl?: string;
  draft: boolean;
  cloneUrl?: string;
}

/** POST /api/v1/katas as the user: a new draft. */
export async function createDraft(api: APIRequestContext, name = kataName('e2e-draft')): Promise<KataRef> {
  const r = await api.post('/api/v1/katas', { data: { name } });
  expect(r.status(), await r.text()).toBe(201);
  return (await r.json()) as KataRef;
}

/** A personal access token for git pushes (scopes katalog and git:write, one day). */
export async function gitToken(api: APIRequestContext): Promise<string> {
  const r = await api.post('/api/v1/me/tokens', { data: { name: `e2e ${randomBytes(3).toString('hex')}`, scopes: ['katalog', 'git:write'], expiresInDays: 1 } });
  expect(r.status(), await r.text()).toBe(201);
  return (await r.json()).token as string;
}

/** Runs git with the token as Basic auth via the environment (never argv), on the *.localhost host. */
function git(cwd: string, token: string, ...args: string[]): string {
  const auth = Buffer.from(`x:${token}`).toString('base64');
  return execFileSync('git', args, {
    cwd,
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
    env: {
      ...process.env,
      GIT_TERMINAL_PROMPT: '0',
      GIT_CONFIG_NOSYSTEM: '1',
      GIT_CONFIG_GLOBAL: '/dev/null',
      GIT_CONFIG_COUNT: '2',
      GIT_CONFIG_KEY_0: 'http.extraHeader',
      GIT_CONFIG_VALUE_0: `Authorization: Basic ${auth}`,
      GIT_CONFIG_KEY_1: 'http.sslVerify',
      GIT_CONFIG_VALUE_1: 'false',
    },
  });
}

export interface PushOptions {
  title?: string;
  /** Replaces the manifest's `languages` flow list, e.g. `rust`. */
  languages?: string;
  /** Replaces the manifest's `estimatedMinutes`. */
  minutes?: number;
  /** Replaces the manifest's `difficulty`. */
  difficulty?: 'beginner' | 'intermediate' | 'advanced';
  /** Push tag v1.0.0 too, which publishes the first version. */
  tag?: boolean;
  /** Extra files, path → content. */
  files?: Record<string, string>;
}

/**
 * Pushes examples/katas/go-worker-pool (title replaced) plus extra files to the kata's main, and
 * with tag v1.0.0 when asked. The push goes through https://www.katalog.localhost/git/.
 */
export function pushKata(token: string, owner: string, name: string, opts: PushOptions = {}): void {
  const work = mkdtempSync(join(tmpdir(), 'katalog-e2e-'));
  try {
    cpSync(join(repoRoot, 'examples', 'katas', 'go-worker-pool'), work, { recursive: true });
    if (opts.title) {
      const manifest = join(work, 'katalog.yaml');
      writeFileSync(manifest, readFileSync(manifest, 'utf8').replace(/^title: .*$/m, `title: ${opts.title}`));
    }
    if (opts.languages) {
      const manifest = join(work, 'katalog.yaml');
      writeFileSync(manifest, readFileSync(manifest, 'utf8').replace(/^languages: .*$/m, `languages: [${opts.languages}]`));
    }
    if (opts.minutes !== undefined || opts.difficulty) {
      const manifest = join(work, 'katalog.yaml');
      let m = readFileSync(manifest, 'utf8');
      if (opts.minutes !== undefined) m = m.replace(/^estimatedMinutes: .*$/m, `estimatedMinutes: ${opts.minutes}`);
      if (opts.difficulty) m = m.replace(/^difficulty: .*$/m, `difficulty: ${opts.difficulty}`);
      writeFileSync(manifest, m);
    }
    for (const [path, content] of Object.entries(opts.files ?? {})) {
      mkdirSync(dirname(join(work, path)), { recursive: true });
      writeFileSync(join(work, path), content);
    }
    git(work, token, 'init', '-q', '-b', 'main');
    git(work, token, 'add', '-A');
    git(work, token, '-c', 'user.name=Katalog e2e', '-c', 'user.email=e2e@e2e.katalog.test', 'commit', '-q', '-m', 'e2e content');
    const url = `${baseURL}/git/${owner}/${name}.git`;
    if (opts.tag) git(work, token, 'tag', 'v1.0.0');
    git(work, token, 'push', '-q', url, 'main', ...(opts.tag ? ['v1.0.0'] : []));
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

/**
 * Clones owner/name, writes the files (path → content), commits them on main and pushes, as the CLI does
 * in an attempt clone (for example the quiz answer files under answers/).
 */
export function commitFiles(token: string, owner: string, name: string, files: Record<string, string>, message = 'e2e files'): void {
  const work = mkdtempSync(join(tmpdir(), 'katalog-e2e-'));
  try {
    const url = `${baseURL}/git/${owner}/${name}.git`;
    git(work, token, 'clone', '-q', url, 'repo');
    const repo = join(work, 'repo');
    for (const [path, content] of Object.entries(files)) {
      mkdirSync(dirname(join(repo, path)), { recursive: true });
      writeFileSync(join(repo, path), content);
    }
    git(repo, token, 'add', '-A');
    git(repo, token, '-c', 'user.name=Katalog e2e', '-c', 'user.email=e2e@e2e.katalog.test', 'commit', '-q', '-m', message);
    git(repo, token, 'push', '-q', 'origin', 'HEAD:main');
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

/** Extra files that make the Files tab scroll: a long Go file and many small ones in a folder. */
export function scrollFixtures(): Record<string, string> {
  const files: Record<string, string> = {};
  files['internal/long/long.go'] =
    'package long\n\n' + Array.from({ length: 300 }, (_, i) => `// line ${i + 3}: filler so the code view scrolls\n`).join('');
  for (let i = 1; i <= 40; i++) files[`fixtures/case-${String(i).padStart(2, '0')}.txt`] = `case ${i}\n`;
  return files;
}

/** The commit at HEAD of owner/name's repository on the *.localhost host. */
export function remoteHead(token: string, owner: string, name: string): string {
  return git(tmpdir(), token, 'ls-remote', `${baseURL}/git/${owner}/${name}.git`, 'HEAD').split(/\s/)[0];
}

/**
 * Starts an attempt at owner/name v1.0.0 as a fresh learner, submits the repository's HEAD and
 * returns the learner and the ids. Everything through the api, as the CLI would.
 */
export async function attemptWithSubmission(owner: string, name: string) {
  const learner = await createUser();
  const api = await sessionApi(learner);
  try {
    const r = await api.post('/api/v1/attempts', { data: { kata: `${owner}/${name}`, version: 'v1.0.0' } });
    expect(r.status(), await r.text()).toBe(201);
    const attempt = (await r.json()) as { id: string; name: string };
    const commit = remoteHead(await gitToken(api), learner.handle, attempt.name);
    const s = await api.post(`/api/v1/attempts/${attempt.id}/submissions`, { data: { commit } });
    expect(s.status(), await s.text()).toBe(201);
    return { learner, attempt, submission: (await s.json()) as { id: string; number: number } };
  } finally {
    await api.dispose();
  }
}
