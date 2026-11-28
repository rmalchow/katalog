// `test` signs the browser in as a fresh author per worker (created through the admin invite, see
// lib/katalog.ts). Specs that need an anonymous browser use `test.use({ storageState: anonymous })`.
import { expect, test as base, type APIRequestContext } from '@playwright/test';
import { createDraft, createUser, gitToken, kataName, pushKata, scrollFixtures, sessionApi, storageStateFor, type KataRef, type TestUser } from './katalog';

export const anonymous = { cookies: [], origins: [] };

interface WorkerFixtures {
  author: TestUser;
  authorState: string;
  /** A kata of the author's with v1.0.0 published, a README, a long file and many small ones. */
  published: KataRef & { title: string };
}
interface TestFixtures {
  /** The api signed in as the author through a session cookie. */
  api: APIRequestContext;
}

export const test = base.extend<TestFixtures, WorkerFixtures>({
  author: [async ({}, use) => use(await createUser()), { scope: 'worker' }],
  authorState: [async ({ author }, use) => use(await storageStateFor(author)), { scope: 'worker' }],
  published: [
    async ({ author }, use) => {
      const api = await sessionApi(author);
      const k = await createDraft(api, kataName('e2e-pub'));
      const title = `E2E worker pool ${k.name.slice(-6)}`;
      pushKata(await gitToken(api), author.handle, k.name, { title, tag: true, files: scrollFixtures() });
      await expect
        .poll(async () => (await (await api.get(`/api/v1/katas/${author.handle}/${k.name}`)).json()).draft, { timeout: 30_000 })
        .toBe(false);
      await api.dispose();
      await use({ ...k, owner: author.handle, title });
    },
    { scope: 'worker' },
  ],
  storageState: async ({ authorState }, use) => use(authorState),
  api: async ({ author }, use) => {
    const ctx = await sessionApi(author);
    await use(ctx);
    await ctx.dispose();
  },
});

export { expect } from '@playwright/test';
