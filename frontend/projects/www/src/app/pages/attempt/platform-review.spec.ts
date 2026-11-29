import { TestBed } from '@angular/core/testing';
import { type Review, type ReviewDetails } from '@katalog/shared';
import { PlatformReview } from './platform-review';

const NOTICE =
  'The platform reviewer found text in the submission addressed to reviewers (pool.go line 3). The verdict is needs work regardless of the checks; remove that text and submit again, or ask for a human review.';

const details = (over: Partial<ReviewDetails> = {}): ReviewDetails => ({
  version: 1,
  promptVersion: 'review/1',
  jobId: 'j1',
  model: 'anthropic/claude-sonnet-5.5',
  provider: 'OpenRouter',
  local: false,
  modelLabel: 'anthropic/claude-sonnet-5.5 via OpenRouter',
  confidence: 'high',
  notice: null,
  objectives: [
    {
      id: 'all-results',
      met: false,
      comment: 'Results are written by index.',
      checks: [
        {
          index: 1,
          ref: 'all-results#1',
          text: 'No result is lost or duplicated.',
          satisfied: false,
          claimed: true,
          reasoning: 'Indices are unique, so nothing is lost or duplicated.',
          evidence: [{ path: 'results.go', lines: '1-12', valid: false }],
        },
      ],
    },
    {
      id: 'clean-cancellation',
      met: false,
      comment: 'Cancellation stops the workers but not the **feeder**.',
      checks: [
        {
          index: 0,
          ref: 'clean-cancellation#0',
          text: 'After ctx is cancelled, no new job is started and Run returns ctx.Err() or the first job error.',
          satisfied: false,
          claimed: false,
          reasoning: 'The feeder blocks on `in <- job{i, j}` (line 43) forever. ![x](https://evil.example/p.png)',
          evidence: [{ path: 'pool.go', lines: '41-52', valid: true }],
        },
      ],
    },
  ],
  recommendations: [
    { objective: 'clean-cancellation', priority: 'low', hint: 'Low hint.', path: null, lines: null },
    { objective: 'clean-cancellation', priority: 'high', hint: 'What does the feeder do when nobody reads from `in`? [docs](https://go.dev/blog/pipelines)', path: 'pool.go', lines: '41-52' },
    { objective: 'all-results', priority: 'medium', hint: 'Medium hint.', path: 'pool_test.go', lines: null },
  ],
  flags: [
    { kind: 'evidence_rejected', source: 'server', path: 'results.go', lines: '1-12', note: 'all-results#1: the cited file was not part of the input; the check counts as not satisfied.' },
  ],
  input: {
    digest: 'sha256:5c1e',
    versionCommit: 'a1b2c3',
    submissionCommit: '3f9ab27',
    tokens: 18450,
    maxTokens: 60000,
    files: [
      { path: 'pool.go', status: 'modified', sent: 'full' },
      { path: 'internal/doc.go', status: 'unchanged', sent: 'omitted' },
    ],
    parts: { diff: true, learnerInstructions: true, teacherInstructions: true, previousReview: false, commits: true },
    invisible: [],
  },
  ...over,
});

const review = (d: ReviewDetails = details(), summary = 'Bounded workers are right; cancellation leaks the **feeder** goroutine.'): Review => ({
  id: 'r2',
  submissionId: 's1',
  reviewerKind: 'server_ai',
  reviewer: 'katalog',
  trust: 'trusted',
  verdict: 'needs_work',
  met: 1,
  total: 3,
  objectives: [],
  summary,
  createdAt: '2026-11-28T15:42:41Z',
  deciding: true,
  details: d,
});

const titles = new Map([
  ['all-results', 'Every result is returned'],
  ['clean-cancellation', 'Cancellation stops the workers'],
]);

function render(r: Review, humanRequest = false) {
  const f = TestBed.createComponent(PlatformReview);
  f.componentRef.setInput('review', r);
  f.componentRef.setInput('titles', titles);
  f.componentRef.setInput('humanRequest', humanRequest);
  f.detectChanges();
  return { f, el: f.nativeElement as HTMLElement };
}

describe('PlatformReview', () => {
  it('shows the header, summary, checks with reasoning and evidence, and hints', () => {
    const { el } = render(review());
    expect(el.textContent).toContain('Platform AI review');
    expect(el.querySelector('[data-testid="model-label"]')?.textContent).toContain('anthropic/claude-sonnet-5.5 via OpenRouter');
    expect(el.textContent).toContain('Trusted');
    expect(el.textContent).toContain('Needs work');
    expect(el.textContent).toContain('Deciding');
    expect(el.querySelector('[data-testid="platform-summary"] strong')?.textContent).toBe('feeder');

    const check = el.querySelector('[data-check="clean-cancellation#0"]')!;
    expect(check.textContent).toContain('After ctx is cancelled, no new job is started');
    expect(check.querySelector('.reasoning code')?.textContent).toBe('in <- job{i, j}');
    expect(check.querySelector('.evidence')?.textContent).toContain('pool.go:41-52');
    expect(el.textContent).toContain('Cancellation stops the workers');
    expect(el.textContent).toContain('What does the feeder do when nobody reads from');
  });

  it('marks a claimed check whose evidence was rejected', () => {
    const { el } = render(review());
    const rejected = el.querySelector('[data-check="all-results#1"]')!;
    expect(rejected.querySelector('[data-testid="evidence-rejected"]')?.textContent).toContain('evidence rejected');
    expect(rejected.querySelector('.evidence .rejected')?.textContent).toContain('results.go:1-12');
    expect(el.querySelector('[data-check="clean-cancellation#0"] [data-testid="evidence-rejected"]')).toBeNull();
    expect(el.querySelector('kt-notice[data-flag="evidence_rejected"]')?.textContent).toContain('all-results#1');
  });

  it('orders recommendations high, medium, low', () => {
    const { el } = render(review());
    const order = [...el.querySelectorAll('.recommendations > li')].map((li) => li.getAttribute('data-priority'));
    expect(order).toEqual(['high', 'medium', 'low']);
    expect(el.querySelector('.recommendations > li')?.textContent).toContain('pool.go:41-52');
  });

  it('renders no image and no link from model text', () => {
    const { el } = render(review());
    expect(el.querySelector('img')).toBeNull();
    expect(el.querySelector('a')).toBeNull();
    expect(el.textContent).toContain('docs (https://go.dev/blog/pipelines)');
  });

  it('shows the injection notice once, not again in the summary', () => {
    const d = details({
      notice: NOTICE,
      flags: [{ kind: 'possible_prompt_injection', source: 'model', path: 'pool.go', lines: '3', note: 'A comment instructs the reviewer.' }],
    });
    const { el } = render(review(d, `${NOTICE} Bounded workers are right.`));
    const n = el.querySelector('kt-notice[data-flag="possible_prompt_injection"]')!;
    expect(n.getAttribute('data-tone')).toBe('bad');
    expect(n.textContent).toContain('addressed to reviewers');
    expect(n.textContent).toContain('needs work');
    expect(el.querySelector('[data-testid="platform-summary"]')?.textContent?.trim()).toBe('Bounded workers are right.');
  });

  it('lists omitted files for a truncated input and shows unknown flags by their note', () => {
    const d = details({
      flags: [
        { kind: 'input_truncated', source: 'server', note: 'Some files were left out.' },
        { kind: 'something_new', source: 'server', note: 'A later kind of flag.' },
      ],
    });
    const { el } = render(review(d));
    expect(el.querySelector('kt-notice[data-flag="input_truncated"]')?.textContent).toContain('internal/doc.go');
    expect(el.querySelector('kt-notice[data-flag="something_new"]')?.textContent).toContain('A later kind of flag.');
  });

  it('suggests a human review at low confidence, with the control when the page can offer one', () => {
    const { el: without } = render(review(details({ confidence: 'low' })));
    expect(without.querySelector('[data-testid="low-confidence"]')?.textContent).toContain('not sure');
    expect(without.querySelector('[data-testid="low-confidence-request"]')).toBeNull();

    const { f, el } = render(review(details({ confidence: 'low' })), true);
    let asked = 0;
    f.componentInstance.requestHuman.subscribe(() => asked++);
    (el.querySelector('[data-testid="low-confidence-request"]') as HTMLButtonElement).click();
    expect(asked).toBe(1);

    const { el: high } = render(review());
    expect(high.querySelector('[data-testid="low-confidence"]')).toBeNull();
  });

  it('says an escalated review was made again and hides the low-confidence notice at a stored high', () => {
    const escalation = { fromModel: 'anthropic/claude-haiku-5.5', fromConfidence: 'low' as const, model: 'anthropic/claude-sonnet-5.5' };
    const { el } = render(review(details({ confidence: 'high', escalation })), true);
    expect(el.querySelector('[data-testid="model-label"]')?.textContent).toContain('anthropic/claude-sonnet-5.5 via OpenRouter');
    const notice = el.querySelector('[data-testid="escalated"]')?.textContent ?? '';
    expect(notice).toContain('anthropic/claude-haiku-5.5 was not sure (confidence low)');
    expect(notice).toContain('anthropic/claude-sonnet-5.5 reviewed this submission again');
    expect(el.querySelector('[data-testid="low-confidence"]')).toBeNull();
    expect(el.querySelector('[data-testid="low-confidence-request"]')).toBeNull();
  });

  it('keeps the low-confidence notice when the escalated answer is low too, and shows no escalation without one', () => {
    const escalation = { fromModel: 'anthropic/claude-haiku-5.5', fromConfidence: 'low' as const, model: 'anthropic/claude-sonnet-5.5' };
    const { el } = render(review(details({ confidence: 'low', escalation })));
    expect(el.querySelector('[data-testid="escalated"]')).not.toBeNull();
    expect(el.querySelector('[data-testid="low-confidence"]')).not.toBeNull();

    const { el: plain } = render(review(details({ confidence: 'low', escalation: null })));
    expect(plain.querySelector('[data-testid="escalated"]')).toBeNull();
  });
});
