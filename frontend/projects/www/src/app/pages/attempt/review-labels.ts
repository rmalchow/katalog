import type { BadgeTone, ReviewerKind, Trust, Verdict } from '@katalog/shared';

/** Badge labels of a review, shared by the attempt page's rows and the platform review card. */
export const trust: Record<Trust, { label: string; tone: BadgeTone }> = {
  self_reported: { label: 'Self-reported', tone: 'neutral' },
  reviewer: { label: 'Reviewer', tone: 'info' },
  trusted: { label: 'Trusted', tone: 'ok' },
};
export const kindLabels: Record<ReviewerKind, string> = { ai: 'AI review', human: 'Human review', server_ai: 'Platform AI review' };
export const verdict: Record<Verdict, { label: string; tone: BadgeTone }> = {
  passed: { label: 'Passed', tone: 'ok' },
  needs_work: { label: 'Needs work', tone: 'bad' },
};
