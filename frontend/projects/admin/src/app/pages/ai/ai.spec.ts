import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CONFIRM_GUARD_MS, type AdminAi } from '@katalog/shared';
import { AiPage, aiPatch } from './ai';

const tick = async (f: { whenStable(): Promise<unknown> }) => {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
};

function adminAi(over: Partial<AdminAi> = {}): AdminAi {
  return {
    settings: {
      provider: 'openai',
      providerName: '',
      baseUrl: 'https://openrouter.ai/api/v1',
      models: { review: ['anthropic/claude-sonnet-5.5', 'anthropic/claude-opus-5.5'], kataCheck: ['anthropic/claude-haiku-5.5'] },
      prices: {},
      dataPolicy: 'zdr',
      timeoutSeconds: 120,
      maxInputTokens: 60000,
      reviewMode: 'on_request',
      kataChecks: true,
      limits: { reviewsPerUserPerDay: 5, reviewsPerSubmission: 1, checksPerAuthorPerDay: 10, callsPerMinute: 20, callsPerJob: 12 },
      budget: { monthlyUsd: 50, dailyUsd: null, warnPercent: 80 },
      batch: { kataCheck: 'auto' },
      uncheckedPublish: 'hold',
      escalation: { review: '', kataCheck: '' },
    },
    derivedProviderName: 'OpenRouter',
    locked: [],
    apiKey: { set: true, source: 'stored', last4: '4f2a', updatedAt: '2026-11-28T14:03:00Z', updatedBy: 'alice', readable: true },
    secretsKey: true,
    version: 7,
    status: {
      state: 'ready',
      problems: [],
      spend: { month: '2026-11', usd: 12.34, capUsd: 50, percent: 24.7 },
      daySpend: { day: '2026-11-28', usd: 1.4, capUsd: null, percent: null },
      jobs24h: { queued: 0, running: 1, done: 30, failed: 2 },
      breaker: { state: 'closed', openUntil: null },
      lastError: null,
    },
    ...over,
  };
}

describe('AiPage', () => {
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => vi.restoreAllMocks());

  async function render(a: AdminAi = adminAi()) {
    const fixture = TestBed.createComponent(AiPage);
    await fixture.whenStable();
    http.expectOne('/api/v1/admin/ai').flush(a);
    http.match((r) => r.url === '/api/v1/admin/ai/jobs').forEach((r) => r.flush({ jobs: [], total: 0, nextOffset: null }));
    await tick(fixture);
    http.match((r) => r.url === '/api/v1/admin/instance/history').forEach((r) => r.flush({ entries: [], total: 0, nextOffset: null }));
    await tick(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const input = (name: string) => el.querySelector<HTMLInputElement>(`[formControlName=${name}]`)!;
    const button = (text: string) => [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === text);
    const type = (i: HTMLInputElement, v: string) => {
      i.value = v;
      i.dispatchEvent(new Event('input'));
    };
    return { fixture, el, input, button, type };
  }

  it('shows a stored key write-only: last four, who and when, Replace and Remove, no input holding it', async () => {
    const { el, button } = await render();
    const state = el.querySelector('[data-testid="key-state"]')!;
    expect(state.textContent).toContain('ends in …4f2a');
    expect(state.textContent).toContain('alice');
    expect(state.querySelector('time')?.getAttribute('datetime')).toBe('2026-11-28T14:03:00Z');
    expect(button('Replace')).toBeTruthy();
    expect(button('Remove')).toBeTruthy();
    expect(el.querySelector('input[type=password]')).toBeNull();
    for (const i of el.querySelectorAll('input')) expect(i.value).not.toContain('4f2a');

    button('Replace')!.click();
    await new Promise((r) => setTimeout(r));
    const pw = el.querySelector<HTMLInputElement>('input[type=password]')!;
    expect(pw.value).toBe('');
    expect(pw.getAttribute('autocomplete')).toBe('new-password');
  });

  it('disables a field set by environment and labels it', async () => {
    const { el, input } = await render(adminAi({ locked: ['baseUrl'] }));
    const base = input('baseUrl');
    expect(base.disabled).toBe(true);
    const hint = el.querySelector(`#${base.getAttribute('aria-describedby')}`);
    expect(hint?.textContent).toContain('Set by environment');
  });

  it('shows a key from the environment without actions', async () => {
    const { el, button } = await render(
      adminAi({ locked: ['apiKey'], apiKey: { set: true, source: 'environment', last4: null, updatedAt: null, updatedBy: null, readable: true } }),
    );
    expect(el.textContent).toContain('Set by environment');
    expect(button('Replace')).toBeUndefined();
    // The model lists have their own "Remove" buttons; the key's actions are in .key-actions.
    expect(el.querySelector('.key-actions')).toBeNull();
    expect(el.querySelector('input[type=password]')).toBeNull();
  });

  it('disables the key field without the server key and names KATALOG_SECRETS_KEY', async () => {
    const { el } = await render(
      adminAi({ secretsKey: false, apiKey: { set: false, source: null, last4: null, updatedAt: null, updatedBy: null, readable: true } }),
    );
    const pw = el.querySelector<HTMLInputElement>('input[type=password]')!;
    expect(pw.disabled).toBe(true);
    expect(el.textContent).toContain('Set KATALOG_SECRETS_KEY to store a key here.');
  });

  it('asks to re-enter an unreadable key and opens the field', async () => {
    const { el } = await render(adminAi({ apiKey: { set: true, source: 'stored', last4: '4f2a', updatedAt: null, updatedBy: 'alice', readable: false } }));
    expect(el.textContent).toContain('Stored key unreadable, enter it again.');
    expect(el.querySelector('input[type=password]')).not.toBeNull();
  });

  it('removes the key only after confirmation', async () => {
    const { fixture, el, button } = await render();
    const now = vi.spyOn(Date, 'now').mockReturnValue(1000);
    button('Remove')!.click();
    await fixture.whenStable();
    http.expectNone((r) => r.method === 'DELETE');
    now.mockReturnValue(1000 + CONFIRM_GUARD_MS);
    button('Remove the API key')!.click();
    await tick(fixture);
    const req = http.expectOne('/api/v1/admin/ai/key');
    expect(req.request.method).toBe('DELETE');
    req.flush(adminAi({ apiKey: { set: false, source: null, last4: null, updatedAt: null, updatedBy: null, readable: true } }));
    await tick(fixture);
    http.match((r) => r.url === '/api/v1/admin/instance/history').forEach((r) => r.flush({ entries: [], total: 0, nextOffset: null }));
    expect(el.querySelector('[data-testid="key-state"]')).toBeNull();
  });

  it('tests the unsaved base URL and lists the result per model', async () => {
    const { fixture, el, input, button, type } = await render();
    type(input('baseUrl'), 'http://ollama:11434/v1');
    button('Test connection')!.click();
    await tick(fixture);
    const req = http.expectOne('/api/v1/admin/ai/test');
    expect(req.request.method).toBe('POST');
    expect(req.request.body).toEqual({ baseUrl: 'http://ollama:11434/v1' });
    req.flush({
      results: [
        { task: 'review', model: 'qwen3:4b', ok: true, usedModel: 'qwen3:4b', latencyMs: 812, error: null },
        { task: 'kataCheck', model: 'qwen3:1b', ok: false, usedModel: null, latencyMs: 230, error: { code: 'provider_auth', message: 'status 401 [redacted]' } },
      ],
    });
    await tick(fixture);
    const rows = el.querySelectorAll('[data-testid="test-results"] tbody tr');
    expect(rows.length).toBe(2);
    expect(rows[0].textContent).toContain('812 ms');
    expect(rows[1].textContent).toContain('provider_auth');
  });

  it('saves only the changed fields and clears the typed key', async () => {
    const { fixture, el, input, button, type } = await render(
      adminAi({ apiKey: { set: false, source: null, last4: null, updatedAt: null, updatedBy: null, readable: true } }),
    );
    type(input('maxInputTokens'), '30000');
    type(el.querySelector<HTMLInputElement>('input[type=password]')!, 'test-key-not-real');
    button('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await tick(fixture);
    const req = http.expectOne('/api/v1/admin/ai');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual({ maxInputTokens: 30000, apiKey: 'test-key-not-real' });
    req.flush(adminAi());
    await tick(fixture);
    http.match(() => true).forEach((r) => r.flush({ jobs: [], entries: [] }));
    for (const i of el.querySelectorAll('input')) expect(i.value).not.toBe('test-key-not-real');
  });

  it('marks the fields an invalid_settings answer names', async () => {
    const { fixture, input, button, type } = await render();
    type(input('baseUrl'), 'not a url');
    button('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await tick(fixture);
    http
      .expectOne('/api/v1/admin/ai')
      .flush({ error: { code: 'invalid_settings', message: 'baseUrl must be an absolute http(s) URL', fields: ['baseUrl'] } }, { status: 400, statusText: 'Bad Request' });
    await tick(fixture);
    expect(input('baseUrl').getAttribute('aria-invalid')).toBe('true');
    expect(input('timeoutSeconds').getAttribute('aria-invalid')).toBeNull();
  });

  // ai-usage-limits design.md Decisions 9, 11, 12 (written, not run in the no-testing run).
  describe('budget caps and call limits', () => {
    it('sends only the daily cap when 9 is entered', async () => {
      const { fixture, input, button, type } = await render();
      type(input('dailyUsd'), '9');
      button('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await tick(fixture);
      const req = http.expectOne((r) => r.url === '/api/v1/admin/ai' && r.method === 'PATCH');
      expect(req.request.body).toEqual({ budget: { dailyUsd: 9 } });
    });

    it('sends null to remove a daily cap and the two limits per key', async () => {
      const { fixture, input, button, type } = await render(
        adminAi({ settings: { ...adminAi().settings, budget: { monthlyUsd: 50, dailyUsd: 9, warnPercent: 80 } } }),
      );
      expect(input('dailyUsd').value).toBe('9');
      type(input('dailyUsd'), '');
      type(input('callsPerMinute'), '30');
      type(input('callsPerJob'), '6');
      button('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await tick(fixture);
      const req = http.expectOne((r) => r.url === '/api/v1/admin/ai' && r.method === 'PATCH');
      expect(req.request.body).toEqual({ limits: { callsPerMinute: 30, callsPerJob: 6 }, budget: { dailyUsd: null } });
    });

    it('locks the fields set by environment', async () => {
      const { el, input } = await render(adminAi({ locked: ['budget.dailyUsd', 'limits.callsPerMinute', 'limits.callsPerJob'] }));
      for (const name of ['dailyUsd', 'callsPerMinute', 'callsPerJob']) {
        const i = input(name);
        expect(i.disabled).toBe(true);
        expect(el.querySelector(`#${i.getAttribute('aria-describedby')}`)?.textContent).toContain('Set by environment');
      }
    });

    it('shows the hints and marks a field an invalid_settings answer names', async () => {
      const { fixture, el, input, button, type } = await render();
      expect(el.textContent).toContain('Empty: no cap. Resets at 00:00 UTC.');
      expect(el.textContent).toContain('Applies to both caps.');
      type(input('callsPerJob'), '500');
      button('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await tick(fixture);
      http
        .expectOne((r) => r.url === '/api/v1/admin/ai' && r.method === 'PATCH')
        .flush({ error: { code: 'invalid_settings', message: 'limits.callsPerJob must be 1–100', fields: ['limits.callsPerJob'] } }, { status: 400, statusText: 'Bad Request' });
      await tick(fixture);
      expect(input('callsPerJob').getAttribute('aria-invalid')).toBe('true');
      expect(input('callsPerMinute').getAttribute('aria-invalid')).toBeNull();
    });

    it("shows today's spend and names an exhausted daily cap", async () => {
      const base = adminAi();
      const { el } = await render(
        adminAi({ status: { ...base.status, problems: ['daily_budget_exhausted'], daySpend: { day: '2026-11-28', usd: 9.01, capUsd: 9, percent: 100.1 } } }),
      );
      expect(el.querySelector('[data-testid=day-spend]')?.textContent).toContain('$9.01 of $9.00 (100.1 %)');
      expect(el.textContent).toContain("Today's AI budget is used up");
    });
  });

  // kata-checks design.md Decisions 12, 20 (written, not run).
  describe('batch settings', () => {
    it('sends batch.kataCheck when the radio changes', async () => {
      const { fixture, el, button } = await render();
      const off = el.querySelector<HTMLInputElement>('[data-testid=batch-mode] input[value=off]')!;
      off.click();
      button('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await tick(fixture);
      const req = http.expectOne((r) => r.url === '/api/v1/admin/ai' && r.method === 'PATCH');
      expect(req.request.body).toEqual({ batch: { kataCheck: 'off' } });
      req.flush(adminAi());
      await tick(fixture);
      http.match(() => true).forEach((r) => r.flush({ jobs: [], entries: [], checks: [] }));
    });

    it('locks the batch mode set by environment', async () => {
      const { el } = await render(adminAi({ locked: ['batch.kataCheck'] }));
      const radios = [...el.querySelectorAll<HTMLInputElement>('[data-testid=batch-mode] input')];
      expect(radios.every((r) => r.disabled)).toBe(true);
      expect(el.querySelector('[data-testid=batch-mode] legend')?.textContent).toContain('Set by environment');
    });

    it('sends uncheckedPublish when the policy changes, and locks it when set by environment', async () => {
      const { fixture, el, button } = await render();
      el.querySelector<HTMLInputElement>('[data-testid=unchecked-publish] input[value=allow]')!.click();
      button('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await tick(fixture);
      const req = http.expectOne((r) => r.url === '/api/v1/admin/ai' && r.method === 'PATCH');
      expect(req.request.body).toEqual({ uncheckedPublish: 'allow' });
      req.flush(adminAi());
      await tick(fixture);
      http.match(() => true).forEach((r) => r.flush({ jobs: [], entries: [] }));
      TestBed.resetTestingModule();
      TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
      http = TestBed.inject(HttpTestingController);
      const locked = await render(adminAi({ locked: ['uncheckedPublish'] }));
      expect([...locked.el.querySelectorAll<HTMLInputElement>('[data-testid=unchecked-publish] input')].every((r) => r.disabled)).toBe(true);
    });

    it('History is the last section of the Settings tab', async () => {
      const { el } = await render();
      expect(el.lastElementChild?.tagName.toLowerCase()).toBe('kt-settings-history');
    });

    // review-escalation design.md Decision 9 (written, not run in the no-testing run).
    it('sends only escalation.review when the review escalation model is entered', async () => {
      const { fixture, el, button, type } = await render();
      const field = el.querySelector<HTMLInputElement>('#escalation-review')!;
      expect(field.placeholder).toBe('Off');
      expect(el.querySelector(`#${field.getAttribute('aria-describedby')}`)?.textContent).toContain('the review is made once more by this model');
      type(field, 'anthropic/claude-sonnet-5.5');
      button('Save')!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
      await tick(fixture);
      const req = http.expectOne((r) => r.url === '/api/v1/admin/ai' && r.method === 'PATCH');
      expect(req.request.body).toEqual({ escalation: { review: 'anthropic/claude-sonnet-5.5' } });
    });

    it('the kata check hint names publish checks and dry runs; locked escalation fields are disabled', async () => {
      const { el } = await render(adminAi({ locked: ['escalation.review', 'escalation.kataCheck'] }));
      const check = el.querySelector<HTMLInputElement>('#escalation-kataCheck')!;
      const review = el.querySelector<HTMLInputElement>('#escalation-review')!;
      expect(check.disabled).toBe(true);
      expect(review.disabled).toBe(true);
      expect(el.querySelector(`#${check.getAttribute('aria-describedby')}`)?.textContent).toContain('Set by environment');
      // A locked field shows the lock hint in place of its own; unlocked, the kata check hint names its scope.
      TestBed.resetTestingModule();
      TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] });
      http = TestBed.inject(HttpTestingController);
      const open = await render();
      const hint = open.el.querySelector('#escalation-kataCheck')!.getAttribute('aria-describedby');
      expect(open.el.querySelector(`#${hint}`)?.textContent).toContain('Publish checks and dry runs only; re-checks are never escalated.');
    });

    it('lists price rows for an escalation model that is in neither model list', async () => {
      const base = adminAi();
      const { fixture, el, type } = await render(
        adminAi({ settings: { ...base.settings, escalation: { review: 'anthropic/claude-sonnet-5.5', kataCheck: 'anthropic/claude-opus-6' } } }),
      );
      const block = el.querySelector('[data-testid=escalation-prices]')!;
      // sonnet is already a review model: its row stays in that list; opus-6 gets its own.
      expect(block.querySelector('[data-model="anthropic/claude-sonnet-5.5"]')).toBeNull();
      expect(block.querySelector('[aria-label="anthropic/claude-opus-6 input price, USD per million tokens"]')).toBeTruthy();
      type(el.querySelector<HTMLInputElement>('#escalation-kataCheck')!, '');
      await tick(fixture);
      expect(el.querySelector('[data-testid=escalation-prices]')).toBeNull();
    });

    it('shows batch price inputs and the regular-price note for a kata check model without them', async () => {
      const { el } = await render();
      const row = el.querySelector('[data-model="anthropic/claude-haiku-5.5"]')!;
      expect(row.querySelector('[aria-label="anthropic/claude-haiku-5.5 batchInput price, USD per million tokens"]')).toBeTruthy();
      expect(row.querySelector('[aria-label="anthropic/claude-haiku-5.5 batchOutput price, USD per million tokens"]')).toBeTruthy();
      expect(row.querySelector('[data-testid=no-batch-price]')?.textContent).toContain('costed at the regular price');
    });
  });
});

describe('aiPatch', () => {
  const cur = adminAi().settings;
  const value = () => ({
    provider: cur.provider,
    providerName: cur.providerName,
    baseUrl: cur.baseUrl,
    dataPolicy: cur.dataPolicy,
    timeoutSeconds: cur.timeoutSeconds,
    maxInputTokens: cur.maxInputTokens,
    reviewMode: cur.reviewMode,
    kataChecks: cur.kataChecks,
    batchKataCheck: cur.batch!.kataCheck,
    uncheckedPublish: cur.uncheckedPublish!,
    ...cur.limits,
    ...cur.budget,
    models: { review: [...cur.models.review], kataCheck: [...cur.models.kataCheck] },
    prices: {},
  });

  it('is empty for an untouched form', () => {
    expect(aiPatch(cur, value(), new Set())).toEqual({});
  });

  it('replaces a reordered list wholesale and merges budget per key', () => {
    const v = { ...value(), monthlyUsd: null, models: { review: [...cur.models.review].reverse(), kataCheck: [...cur.models.kataCheck] } };
    expect(aiPatch(cur, v, new Set())).toEqual({ models: { review: [...cur.models.review].reverse() }, budget: { monthlyUsd: null } });
  });

  it('never sends a locked path', () => {
    expect(aiPatch(cur, { ...value(), dataPolicy: 'none' }, new Set(['dataPolicy']))).toEqual({});
  });

  it('sends prices with empty inputs as 0', () => {
    const v = { ...value(), prices: { 'anthropic/claude-haiku-5.5': { input: '0.1', cachedInput: '', output: '0.5' } } };
    expect(aiPatch(cur, v, new Set())).toEqual({ prices: { 'anthropic/claude-haiku-5.5': { input: 0.1, cachedInput: 0, output: 0.5 } } });
  });

  it('sends batch prices only when typed, both kept', () => {
    const v = { ...value(), prices: { 'anthropic/claude-haiku-5.5': { input: '0.1', cachedInput: '0.01', output: '0.5', batchInput: '0.05', batchOutput: '0.25' } } };
    expect(aiPatch(cur, v, new Set())).toEqual({
      prices: { 'anthropic/claude-haiku-5.5': { input: 0.1, cachedInput: 0.01, output: 0.5, batchInput: 0.05, batchOutput: 0.25 } },
    });
  });

  it('sends batch.kataCheck only when it changed', () => {
    expect(aiPatch(cur, { ...value(), batchKataCheck: 'off' }, new Set())).toEqual({ batch: { kataCheck: 'off' } });
    expect(aiPatch(cur, { ...value(), batchKataCheck: 'off' }, new Set(['batch.kataCheck']))).toEqual({});
  });

  it('sends uncheckedPublish only when it changed', () => {
    expect(aiPatch(cur, { ...value(), uncheckedPublish: 'allow' }, new Set())).toEqual({ uncheckedPublish: 'allow' });
  });

  it('sends the daily cap and the call limits only when changed and not locked (ai-usage-limits)', () => {
    expect(aiPatch(cur, { ...value(), dailyUsd: 9 }, new Set())).toEqual({ budget: { dailyUsd: 9 } });
    expect(aiPatch(cur, { ...value(), dailyUsd: 9 }, new Set(['budget.dailyUsd']))).toEqual({});
    expect(aiPatch(cur, { ...value(), callsPerMinute: 40, callsPerJob: 12 }, new Set())).toEqual({ limits: { callsPerMinute: 40 } });
    expect(aiPatch(cur, { ...value(), callsPerJob: null }, new Set())).toEqual({});
  });

  it('sends escalation per key, "" to switch off, nothing when locked or to an older api (review-escalation)', () => {
    expect(aiPatch(cur, { ...value(), escalationReview: ' anthropic/claude-sonnet-5.5 ', escalationKataCheck: '' }, new Set())).toEqual({
      escalation: { review: 'anthropic/claude-sonnet-5.5' },
    });
    const on = { ...cur, escalation: { review: 'anthropic/claude-sonnet-5.5', kataCheck: 'anthropic/claude-sonnet-5.5' } };
    expect(aiPatch(on, { ...value(), escalationReview: 'anthropic/claude-sonnet-5.5', escalationKataCheck: '' }, new Set())).toEqual({
      escalation: { kataCheck: '' },
    });
    expect(aiPatch(cur, { ...value(), escalationReview: 'x' }, new Set(['escalation.review']))).toEqual({});
    const { escalation: _, ...old } = cur;
    expect(aiPatch(old, { ...value(), escalationReview: 'x' }, new Set())).toEqual({});
  });

  it('sends none of them to an older api without the fields', () => {
    const old = { ...cur, limits: { reviewsPerUserPerDay: 5, reviewsPerSubmission: 1, checksPerAuthorPerDay: 10 }, budget: { monthlyUsd: 50, warnPercent: 80 } };
    expect(aiPatch(old, { ...value(), dailyUsd: 9, callsPerMinute: 40 }, new Set())).toEqual({});
  });
});
