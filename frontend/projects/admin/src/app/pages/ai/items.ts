import { HOLD_REASON, usedForText, type BadgeTone, type AdminAiItem, type AdminAiItemStatus, type KataCheckWaitReason } from '@katalog/shared';

/** Labels and tones of an AI submission's status (kata-checks design.md Decisions 7, 22). */
export const ITEM_STATUS: Record<AdminAiItemStatus, { label: string; tone: BadgeTone }> = {
  pending: { label: 'Pending', tone: 'info' },
  held: { label: 'Held', tone: 'bad' },
  acknowledged: { label: 'Held · acknowledged', tone: 'neutral' },
  ok: { label: 'OK', tone: 'ok' },
  advice: { label: 'Advice', tone: 'warn' },
  flagged: { label: 'Flagged', tone: 'bad' },
  failed: { label: 'Failed', tone: 'bad' },
  needs_work: { label: 'Needs work', tone: 'warn' },
  passed: { label: 'Passed', tone: 'ok' },
};

/** Short admin wording of why a version waits (Decision 11). */
export const WAIT_REASON: Record<KataCheckWaitReason, string> = {
  checking: 'being checked',
  budget_exhausted: 'waiting: AI budget used up',
  provider_unavailable: 'waiting: checking service unavailable',
  check_failed: 'waiting: last check failed, retried automatically',
  checks_off: 'waiting: kata checks switched off',
};

export const KIND_LABEL: Record<AdminAiItem['kind'], string> = { kata_check: 'Kata check', review: 'Platform review' };

/** `alice/go-worker-pool v1.2.0`, `main · 3f9ab27`, or `@bob · go-worker-pool-x · submission 2`. */
export function itemSubject(i: AdminAiItem): string {
  const s = i.subject;
  if (i.kind === 'review') {
    const parts = [s.learner ? `@${s.learner}` : null, s.attempt?.name ?? null, s.submission ? `submission ${s.submission.number}` : null];
    return parts.filter(Boolean).join(' · ') || 'Platform review';
  }
  const kata = s.kata ? `${s.kata.owner}/${s.kata.name}` : 'deleted kata';
  return s.version ? `${kata} ${s.version}` : `${kata} main · ${(s.commit ?? '').slice(0, 7)}`;
}

/** Counts as text: "1 flag, 2 advice" or "1 of 3 met"; a flagged kata check starts with its hold reason
 * ("Does not meet our quality criteria · 2 flags"). */
export function itemCounts(i: AdminAiItem): string {
  const c = i.counts;
  const hold = i.kind === 'kata_check' && i.holdReason ? HOLD_REASON[i.holdReason] : '';
  if (!c) return hold;
  if (i.kind === 'review') return c.total !== undefined ? `${c.met ?? 0} of ${c.total} met` : '';
  const parts: string[] = [];
  if (c.flag) parts.push(`${c.flag} ${c.flag === 1 ? 'flag' : 'flags'}`);
  if (c.advice) parts.push(`${c.advice} advice`);
  if (c.info) parts.push(`${c.info} info`);
  return [hold, parts.join(', ')].filter(Boolean).join(' · ');
}

/** A kata check of a version that waits or is held (acknowledged or not): the one an admin can release. */
export function releasable(i: AdminAiItem): boolean {
  return i.kind === 'kata_check' && !!i.subject.kata && !!i.subject.version && (i.status === 'pending' || i.status === 'held' || i.status === 'acknowledged');
}

/** A held version's check: it can be acknowledged (kept held, out of the lists) or, once acknowledged, un-acknowledged. */
export function acknowledgeable(i: AdminAiItem): boolean {
  return i.kind === 'kata_check' && !!i.subject.kata && !!i.subject.version && (i.status === 'held' || i.status === 'acknowledged');
}

export function acknowledgeUrl(i: AdminAiItem): string {
  return releaseUrl(i).replace(/\/release$/, '/acknowledge');
}

/** "Acknowledged by @carol: author knows" (time shown apart); '' when not acknowledged. */
export function acknowledgedText(i: AdminAiItem): string {
  const a = i.acknowledged;
  if (!a) return '';
  return `Acknowledged by ${a.by?.handle ? '@' + a.by.handle : 'a deleted account'}${a.note ? ': ' + a.note : ''}`;
}

/** A kata check whose result versions reused: "Dry run · also used for publishing v1.0.0"; '' otherwise. */
export function usedFor(i: AdminAiItem): string {
  const u = i.kind === 'kata_check' ? usedForText(i.usedFor) : '';
  if (!u) return '';
  const t = i.trigger === 'dry_run' ? 'Dry run' : i.trigger === 'publish' ? 'Publish check' : i.trigger === 'recheck' ? 'Re-check' : 'Check';
  return `${t} · ${u}`;
}

export function releaseUrl(i: AdminAiItem): string {
  const k = i.subject.kata!;
  return `/api/v1/admin/katas/${encodeURIComponent(k.owner)}/${encodeURIComponent(k.name)}/versions/${encodeURIComponent(i.subject.version!)}/release`;
}

export function detailLink(i: AdminAiItem): string[] {
  return ['/ai/submissions', i.kind, i.id];
}

/** The Submissions list's query parameters a detail page may carry back (`back`) to its breadcrumb. */
export const LIST_PARAMS = ['q', 'kind', 'status', 'flagged', 'acknowledged', 'from', 'to', 'page', 'size'] as const;

/** `back` for a detail link from the list: its filters and page as a query string, or null for the plain list. */
export function backParam(params: Partial<Record<(typeof LIST_PARAMS)[number], string | null | undefined>>): string | null {
  const q = new URLSearchParams();
  for (const k of LIST_PARAMS) {
    const v = params[k];
    if (v) q.set(k, v);
  }
  const s = q.toString();
  return s || null;
}

/** `back` read again: only the list's own parameters survive. */
export function listQuery(back: string | null | undefined): Record<string, string> {
  const out: Record<string, string> = {};
  if (!back) return out;
  const q = new URLSearchParams(back);
  for (const k of LIST_PARAMS) {
    const v = q.get(k);
    if (v) out[k] = v;
  }
  return out;
}

/** The last breadcrumb: `smoke/python-lemonade-stand v1.0.0`, or for a review kata, version, learner and submission. */
export function crumbLabel(i: AdminAiItem): string {
  if (i.kind !== 'review') return itemSubject(i);
  const s = i.subject;
  const kata = s.kata ? `${s.kata.owner}/${s.kata.name}${s.version ? ' ' + s.version : ''}` : null;
  const parts = [kata, s.learner ? `@${s.learner}` : null, s.submission ? `submission ${s.submission.number}` : null];
  return parts.filter(Boolean).join(' · ') || itemSubject(i);
}
