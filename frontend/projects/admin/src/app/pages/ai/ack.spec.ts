import { describe, expect, it } from 'vitest';
import { categoryLabel, reuseNote, type AdminAiItem } from '@katalog/shared';
import { ITEM_STATUS, acknowledgeUrl, acknowledgeable, acknowledgedText, releasable, usedFor } from './items';

// held-acknowledge Decisions 1, 2, 4 and 7 (written, not run in the no-testing run).

const item = (over: Partial<AdminAiItem> = {}): AdminAiItem => ({
  kind: 'kata_check', id: 'c1',
  subject: { kata: { id: 'k1', owner: 'smoke', name: 'python-baby' }, version: 'v1.0.0', commit: '02e5d46', attempt: null, submission: null, learner: null },
  status: 'held', flagged: true, trigger: 'dry_run', counts: { flag: 1 }, waitReason: null, holdReason: 'safety',
  createdAt: '2026-11-28T22:19:00Z', finishedAt: '2026-11-28T22:20:00Z', ...over,
});

describe('acknowledging held versions', () => {
  it('offers acknowledge for held and acknowledged versions, release for both', () => {
    expect(acknowledgeable(item())).toBe(true);
    expect(acknowledgeable(item({ status: 'acknowledged' }))).toBe(true);
    expect(acknowledgeable(item({ status: 'pending' }))).toBe(false);
    expect(releasable(item({ status: 'acknowledged' }))).toBe(true);
    expect(ITEM_STATUS.acknowledged.label).toBe('Held · acknowledged');
  });

  it('builds the url and the text', () => {
    expect(acknowledgeUrl(item())).toBe('/api/v1/admin/katas/smoke/python-baby/versions/v1.0.0/acknowledge');
    expect(acknowledgedText(item({ acknowledged: { at: '2026-11-28T23:00:00Z', by: { handle: 'carol' }, note: 'fix coming' } })))
      .toBe('Acknowledged by @carol: fix coming');
    expect(acknowledgedText(item())).toBe('');
  });
});

describe('reused results', () => {
  it('names the versions on the original', () => {
    const ref = { id: 'c2', trigger: 'publish' as const, version: 'v1.0.0', commit: '02e5d46', createdAt: '2026-11-28T22:25:00Z' };
    expect(usedFor(item({ usedFor: [ref] }))).toBe('Dry run · also used for publishing v1.0.0');
    expect(usedFor(item())).toBe('');
    const note = reuseNote('v1.0.0', '02e5d46aa', { ...ref, id: 'c1', trigger: 'dry_run', version: null }, 'flagged');
    expect(note).toMatch(/^v1\.0\.0 published from commit 02e5d46 — no changes since the dry run of \d\d:\d\d; result reused \(flagged\)$/);
  });

  it('labels finding categories', () => {
    expect(categoryLabel('coherence')).toBe('Coherence');
    expect(categoryLabel('checkability')).toBe('Checkability');
    expect(categoryLabel('new_one')).toBe('new_one');
  });
});
