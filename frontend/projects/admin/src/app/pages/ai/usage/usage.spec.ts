import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting, type TestRequest } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { describe, expect, it } from 'vitest';
import type { AdminAiCallList, AdminAiUsage, AiBudgetCap, AiUsageTotals } from '@katalog/shared';
import { AiUsage, bucketLabel, capView, chartGroups, modelChoices, parseRange, usageQuery, utcTime } from './usage';

// ai-usage-limits design.md Decisions 9, 12: the Usage tab (written, not run in the no-testing run).

const tick = async (f: { whenStable(): Promise<unknown> }) => {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
};

const totals = (over: Partial<AiUsageTotals> = {}): AiUsageTotals => ({
  calls: 41,
  failedCalls: 2,
  inputTokens: 402113,
  cachedInputTokens: 288001,
  outputTokens: 51230,
  reasoningTokens: 6400,
  costUsd: 1.4021,
  unknownCostCalls: 0,
  ...over,
});

const daily = (over: Partial<AiBudgetCap> = {}): AiBudgetCap => ({
  day: '2026-11-28', usd: 1.4, capUsd: 9, percent: 15.6, state: 'ok', resetsAt: '2026-11-29T00:00:00Z', ...over,
});
const monthly = (over: Partial<AiBudgetCap> = {}): AiBudgetCap => ({
  month: '2026-11', usd: 31.2, capUsd: 50, percent: 62.4, state: 'ok', resetsAt: '2026-12-01T00:00:00Z', ...over,
});

function hours(): AdminAiUsage['series'] {
  return Array.from({ length: 24 }, (_, h) => ({
    start: `2026-11-28T${String(h).padStart(2, '0')}:00:00Z`,
    byTask: h === 14 ? { review: { calls: 3, tokens: 60000, costUsd: 0.09 }, repair: { calls: 1, tokens: 9000, costUsd: 0.01 } } : {},
  }));
}

function days(n: number): AdminAiUsage['series'] {
  return Array.from({ length: n }, (_, i) => ({ start: new Date(Date.UTC(2026, 9, 30 + i)).toISOString(), byTask: {} }));
}

const usage = (over: Partial<AdminAiUsage> = {}): AdminAiUsage => ({
  range: '30d',
  bucket: 'day',
  totals: { today: totals(), last7Days: totals({ calls: 260, failedCalls: 9, costUsd: 7.9012 }), month: totals({ calls: 1012, failedCalls: 31, costUsd: 31.2003 }) },
  budget: { warnPercent: 80, daily: daily(), monthly: monthly(), exhausted: null },
  limits: { callsPerMinute: 20, callsLastMinute: 3, callsPerJob: 12 },
  tasks: ['review', 'kata_check', 'dry_run', 'test', 'repair', 'escalation'],
  series: days(30),
  breakdown: [
    {
      model: 'anthropic/claude-sonnet-5.5', task: 'review', calls: 812, failedCalls: 20, inputTokens: 7120333, cachedInputTokens: 5010220,
      outputTokens: 980112, reasoningTokens: 0, costUsd: 27.1203, unknownCostCalls: 0, avgLatencyMs: 14210,
    },
  ],
  invalidRates: [{ task: 'review', answers: 8, invalid: 1, rate: 0.125 }],
  ...over,
});

const callList = (over: Partial<AdminAiCallList> = {}): AdminAiCallList => ({
  calls: [
    {
      id: 'c1', jobId: 'j1', jobKind: 'review', task: 'repair', attempt: 2, provider: 'OpenRouter', protocol: 'openai',
      model: 'anthropic/claude-sonnet-5.5', providerModel: 'anthropic/claude-sonnet-5.5',
      startedAt: '2026-11-28T14:02:11Z', endedAt: '2026-11-28T14:02:24Z', latencyMs: 12890,
      inputTokens: 5952, cachedInputTokens: 12288, outputTokens: 1630, reasoningTokens: 512,
      costUsd: 0.0291, costSource: 'provider', outcome: 'ok', error: null, finishReason: 'stop',
    },
    {
      id: 'c2', jobId: 'j2', jobKind: 'kata_check', task: 'kata_check', attempt: 1, provider: 'OpenRouter', protocol: 'openai',
      model: 'anthropic/claude-haiku-5.5', providerModel: null,
      startedAt: '2026-11-28T14:05:00Z', endedAt: null, latencyMs: null,
      inputTokens: 0, cachedInputTokens: 0, outputTokens: 0, reasoningTokens: 0,
      costUsd: 0, costSource: 'none', outcome: null, error: null, finishReason: null,
    },
  ],
  total: 45,
  nextOffset: 20,
  ...over,
});

describe('usage helpers', () => {
  it('filters → query: range always, the rest only when chosen and valid', () => {
    expect(usageQuery({})).toEqual({ range: '30d' });
    expect(usageQuery({ range: 'today', task: 'repair', model: 'anthropic/claude-sonnet-5.5', outcome: 'invalid' })).toEqual({
      range: 'today', task: 'repair', model: 'anthropic/claude-sonnet-5.5', outcome: 'invalid',
    });
    expect(usageQuery({ range: 'year', task: 'nope', outcome: 'maybe' })).toEqual({ range: '30d' });
    expect(parseRange('month')).toBe('month');
  });

  it('range → buckets: hours for today, days otherwise, in UTC', () => {
    expect(bucketLabel('2026-11-28T14:00:00Z', 'hour')).toBe('14:00');
    expect(bucketLabel('2026-11-28T00:00:00Z', 'day')).toBe('28 Nov');
    const today = chartGroups(usage({ range: 'today', bucket: 'hour', series: hours() }), 'costUsd');
    expect(today.length).toBe(24);
    expect(today[14]).toEqual({ label: '14:00', values: { review: 0.09, repair: 0.01 } });
    expect(chartGroups(usage(), 'tokens').length).toBe(30);
    expect(utcTime('2026-11-28T14:02:11Z')).toBe('28 Nov 14:02:11 UTC');
  });

  it('cap states: ok, warning, exhausted with the reset, unset', () => {
    expect(capView(daily(), 'daily')).toMatchObject({ set: true, tone: 'primary', text: '$1.40 of $9.00 (15.6 %)', note: null });
    expect(capView(daily({ usd: 7.4, percent: 82.2, state: 'warning' }), 'daily')).toMatchObject({ tone: 'warn', note: null });
    expect(capView(daily({ usd: 9.01, percent: 100.1, state: 'exhausted' }), 'daily')).toMatchObject({
      tone: 'bad', note: 'Exhausted: new calls start again at 00:00 UTC.',
    });
    expect(capView(monthly({ state: 'exhausted' }), 'monthly').note).toBe('Exhausted: new calls start again on 1 December.');
    expect(capView(daily({ capUsd: null, percent: null }), 'daily')).toMatchObject({ set: false, text: '$1.40 today' });
  });

  it('model choices: configured, seen and chosen, once each', () => {
    expect(modelChoices(['b', 'a'], ['a', 'c'], 'd')).toEqual(['a', 'b', 'c', 'd']);
  });
});

describe('AiUsage', () => {
  async function open(url: string) {
    TestBed.configureTestingModule({
      providers: [provideRouter([{ path: 'ai/usage', component: AiUsage }], withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()],
    });
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl(url);
    const http = TestBed.inject(HttpTestingController);
    await tick(harness.fixture);
    return { harness, http, el: harness.fixture.nativeElement as HTMLElement, router: TestBed.inject(Router) };
  }

  const isUsage = (r: { url: string }) => r.url === '/api/v1/admin/ai/usage';
  const isCalls = (r: { url: string }) => r.url === '/api/v1/admin/ai/calls';
  const params = (req: TestRequest) => req.request.params.keys().map((k) => `${k}=${req.request.params.get(k)}`).join('&');

  async function flushAll(o: Awaited<ReturnType<typeof open>>, u: AdminAiUsage = usage(), c: AdminAiCallList = callList()) {
    o.http.match((r) => r.url === '/api/v1/admin/ai').forEach((r) => r.flush({ settings: { models: { review: ['anthropic/claude-sonnet-5.5'], kataCheck: ['anthropic/claude-haiku-5.5'] } } }));
    o.http.match(isUsage).forEach((r) => r.flush(u));
    o.http.match(isCalls).forEach((r) => r.flush(c));
    await tick(o.harness.fixture);
  }

  it('Today: range in the URL, both requests carry it, both charts show 24 hourly bars', async () => {
    const o = await open('/ai/usage?range=today');
    const u = o.http.expectOne(isUsage);
    expect(params(u)).toBe('range=today');
    const c = o.http.expectOne(isCalls);
    expect(params(c)).toBe('range=today&offset=0&limit=20');
    u.flush(usage({ range: 'today', bucket: 'hour', series: hours() }));
    c.flush(callList());
    await flushAll(o);
    for (const id of ['chart-cost', 'chart-tokens']) expect(o.el.querySelectorAll(`[data-testid=${id}] tbody tr`).length).toBe(24);
    expect(o.el.querySelector('[data-testid=chart-cost] figcaption')?.textContent).toContain('UTC');
  });

  it('choosing Today in the range filter puts range=today into the URL and drops the page', async () => {
    const o = await open('/ai/usage?page=2');
    await flushAll(o);
    const range = o.el.querySelector<HTMLSelectElement>('[data-testid=filter-range]')!;
    range.value = 'today';
    range.dispatchEvent(new Event('change'));
    await tick(o.harness.fixture);
    expect(o.router.url).toBe('/ai/usage?range=today');
  });

  it('a task filter goes to the charts, breakdown and calls; totals stay unfiltered', async () => {
    const o = await open('/ai/usage?task=repair');
    expect(params(o.http.expectOne(isUsage))).toBe('range=30d&task=repair');
    expect(params(o.http.expectOne(isCalls))).toBe('range=30d&task=repair&offset=0&limit=20');
    await flushAll(o);
  });

  it('totals, caps, rate limit, breakdown and calls', async () => {
    const o = await open('/ai/usage');
    await flushAll(o);
    expect(o.el.querySelector('[data-testid=total-today]')?.textContent).toContain('$1.40');
    expect(o.el.querySelector('[data-testid=total-today]')?.textContent).toContain('41 calls, 2 failed');
    expect(o.el.querySelector('[data-testid=total-today]')?.textContent).toContain('741 k tokens');
    expect(o.el.querySelector('[data-testid=total-month]')?.textContent).toContain('$31.20');
    expect(o.el.querySelector('[data-testid=cap-daily]')?.textContent).toContain('$1.40 of $9.00');
    expect(o.el.querySelector('[data-testid=cap-daily]')?.textContent).toContain('Warning at 80 %');
    expect(o.el.querySelector('[data-testid=rate]')?.textContent).toContain('3 of 20 calls in the last minute; at most 12 calls per job.');
    const rows = o.el.querySelectorAll('[data-testid=breakdown] tbody tr');
    expect(rows.length).toBe(1);
    expect(rows[0].textContent).toContain('anthropic/claude-sonnet-5.5');
    expect(rows[0].textContent).toContain('14.2 s');
    const calls = o.el.querySelectorAll('[data-testid=call]');
    expect(calls.length).toBe(2);
    expect(calls[0].textContent).toContain('28 Nov 14:02:11 UTC');
    expect(calls[0].textContent).toContain('Repairs');
    expect(calls[0].textContent).toContain('$0.0291');
    expect(calls[1].textContent).toContain('running');
    // Kind with the model below it; tokens with the duration below them.
    expect(calls[0].querySelector('[data-testid=call-model]')?.textContent).toContain('anthropic/claude-sonnet-5.5');
    expect(calls[0].querySelector('[data-testid=call-duration]')?.textContent).toContain('12.9 s');
    expect(calls[0].querySelector('[data-testid=call-cut-off]')).toBeNull();
    expect(o.el.querySelector('[data-testid=invalid-review]')?.textContent).toContain('12.5 %');
    expect(o.el.querySelector('[data-testid=invalid-review]')?.textContent).toContain('1 of 8 answers invalid');
    const models = [...o.el.querySelectorAll<HTMLOptionElement>('[data-testid=filter-model] option')].map((x) => x.value);
    expect(models).toEqual(['', 'anthropic/claude-haiku-5.5', 'anthropic/claude-sonnet-5.5']);
  });

  it('an exhausted daily cap is named; no cap at all says so', async () => {
    const o = await open('/ai/usage');
    await flushAll(o, usage({ budget: { warnPercent: 80, daily: daily({ usd: 9.01, percent: 100.1, state: 'exhausted' }), monthly: monthly(), exhausted: 'daily' } }));
    expect(o.el.querySelector('[data-testid=cap-daily]')?.getAttribute('data-state')).toBe('exhausted');
    expect(o.el.querySelector('[data-testid=cap-daily]')?.textContent).toContain('Exhausted: new calls start again at 00:00 UTC.');

    TestBed.resetTestingModule();
    const p = await open('/ai/usage');
    await flushAll(p, usage({ budget: { warnPercent: 80, daily: daily({ capUsd: null, percent: null }), monthly: monthly({ capUsd: null, percent: null }), exhausted: null } }));
    expect(p.el.querySelector('[data-testid=no-cap]')?.textContent).toContain('No cap is set: today $1.40, this month $31.20.');
  });

  it('page 2 of the calls asks for offset=20 with the current filters', async () => {
    const o = await open('/ai/usage?range=7d&outcome=error&page=2');
    o.http.match((r) => r.url === '/api/v1/admin/ai').forEach((r) => r.flush({ settings: { models: { review: [], kataCheck: [] } } }));
    o.http.expectOne(isUsage).flush(usage({ range: '7d', series: days(7) }));
    const c = o.http.expectOne(isCalls);
    expect(params(c)).toBe('range=7d&outcome=error&offset=20&limit=20');
    c.flush(callList());
    await tick(o.harness.fixture);
  });
});
