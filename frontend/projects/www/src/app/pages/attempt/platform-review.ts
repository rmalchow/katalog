import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { Action, Badge, Icon, Notice, Time, type BadgeTone, type NoticeTone, type Review, type ReviewFlag, type ReviewPriority } from '@katalog/shared';
import { renderReviewMarkdown } from '@katalog/shared/markdown';
import { trust, verdict } from './review-labels';

const priority: Record<ReviewPriority, { label: string; tone: BadgeTone }> = {
  high: { label: 'High', tone: 'bad' },
  medium: { label: 'Medium', tone: 'warn' },
  low: { label: 'Low', tone: 'neutral' },
};
const order: ReviewPriority[] = ['high', 'medium', 'low'];

const INJECTION =
  'The platform reviewer found text in the submission addressed to reviewers. The verdict is needs work regardless of the checks; remove that text and submit again, or ask for a human review.';

/** A notice per flag; `evidence_rejected` is also marked on its check, `input_truncated` lists the omitted files. */
interface FlagNotice {
  tone: NoticeTone;
  /** Markdown (model and server notes alike go through renderReviewMarkdown). */
  html: string;
  kind: string;
}

/**
 * `kt-platform-review`: a `server_ai` review on the attempt page (platform-reviews design.md Decision 18).
 * All model text is restricted Markdown (renderReviewMarkdown): no images, raw HTML or followable links.
 */
@Component({
  selector: 'kt-platform-review',
  imports: [Action, Badge, Icon, Notice, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './platform-review.html',
  styles: `
    :host { display: block; }
    .head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .head .label { margin-inline-end: auto; }
    .notices { display: grid; gap: var(--space-2); margin-block: var(--space-3); }
    .md :first-child { margin-top: 0; }
    .md :last-child { margin-bottom: 0; }
    .objectives, .checks, .evidence { margin: var(--space-3) 0 0; padding: 0; list-style: none; }
    .objectives > li + li { margin-top: var(--space-3); }
    .objective { display: flex; gap: var(--space-2); align-items: baseline; }
    .checks { padding-inline-start: var(--space-4); }
    .checks > li + li { margin-top: var(--space-2); }
    .check-head { display: flex; flex-wrap: wrap; gap: var(--space-2); align-items: baseline; }
    .evidence { display: flex; flex-wrap: wrap; gap: var(--space-2); margin-top: var(--space-1); }
    .evidence .rejected { text-decoration: line-through; }
    .recommendations { margin: var(--space-2) 0 0; padding-inline-start: var(--space-5, 1.5rem); }
    .recommendations > li + li { margin-top: var(--space-2); }
    .tone-ok { color: var(--tone-ok); }
    .tone-bad { color: var(--tone-bad); }
    h4 { margin: var(--space-4) 0 0; font-size: var(--font-size-s); }
    details > summary { cursor: pointer; }
  `,
})
export class PlatformReview {
  readonly review = input.required<Review>();
  /** Objective titles by id (the attempt's manifest objectives). */
  readonly titles = input<ReadonlyMap<string, string>>(new Map());
  /** Whether the page can offer a human review request now (shown with a low-confidence notice). */
  readonly humanRequest = input(false);
  readonly requestHuman = output<void>();

  protected readonly trust = trust;
  protected readonly verdict = verdict;
  protected readonly priority = priority;
  protected readonly md = renderReviewMarkdown;

  protected readonly details = computed(() => this.review().details ?? null);

  /** The summary without the injection notice it is prefixed with (the notice is shown on its own). */
  protected readonly summary = computed(() => {
    const s = this.review().summary ?? '';
    const n = this.details()?.notice;
    return n && s.startsWith(n) ? s.slice(n.length).trim() : s;
  });

  protected readonly notices = computed<FlagNotice[]>(() => {
    const d = this.details();
    if (!d) return [];
    return d.flags.map((f) => this.notice(f, d.notice, d.input?.files ?? []));
  });

  /** Only the stored answer's confidence counts: an escalated review that ended `high` shows no suggestion. */
  protected readonly lowConfidence = computed(() => this.details()?.confidence === 'low');

  /** review-escalation Decision 9: model ids are configuration, shown as plain text. */
  protected readonly escalation = computed(() => this.details()?.escalation ?? null);

  protected readonly recommendations = computed(() => {
    const rs = this.details()?.recommendations ?? [];
    // The api orders them already; a stable sort keeps "then as answered".
    return [...rs].sort((a, b) => order.indexOf(a.priority) - order.indexOf(b.priority));
  });

  protected title(id: string): string {
    return this.titles().get(id) ?? id;
  }

  protected where(path: string | null | undefined, lines: string | null | undefined): string {
    return path ? (lines ? `${path}:${lines}` : path) : '';
  }

  private notice(f: ReviewFlag, notice: string | null, files: { path: string; sent: string }[]): FlagNotice {
    switch (f.kind) {
      case 'possible_prompt_injection':
        return { kind: f.kind, tone: 'bad', html: renderReviewMarkdown(notice || INJECTION) };
      case 'input_truncated': {
        const omitted = files.filter((x) => x.sent === 'omitted').map((x) => '`' + x.path.replace(/`/g, '') + '`');
        const text = omitted.length
          ? `Not everything fit into the reviewer's input; left out: ${omitted.join(', ')}.`
          : f.note || "Not everything fit into the reviewer's input.";
        return { kind: f.kind, tone: 'info', html: renderReviewMarkdown(text) };
      }
      case 'evidence_rejected':
      case 'cannot_judge':
        return { kind: f.kind, tone: 'warn', html: renderReviewMarkdown(f.note) };
      default:
        return { kind: f.kind, tone: 'info', html: renderReviewMarkdown(f.note) };
    }
  }
}
