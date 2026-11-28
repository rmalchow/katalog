import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';
import {
  ApiClient,
  ApiError,
  Badge,
  Confirm,
  HOLD_REASON,
  Notice,
  Props,
  Section,
  State,
  Time,
  categoryLabel,
  messageFor,
  type AdminAiItemDetail,
  type AdminRecheckResult,
  type AiEscalation,
  type KataCheckFinding,
  type KataCheckSeverity,
} from '@katalog/shared';
import { renderReviewMarkdown } from '@katalog/shared/markdown';
import { AiCrumbs } from './crumbs';
import { AiAcknowledge } from './ack';
import { ITEM_STATUS, KIND_LABEL, WAIT_REASON, acknowledgeable, acknowledgedText, crumbLabel, itemCounts, itemSubject, listQuery, releasable, usedFor } from './items';
import { onAiActivity } from './live';
import { AiRelease } from './release';

const SEVERITY: Record<KataCheckSeverity, { label: string; tone: 'bad' | 'warn' | 'neutral' }> = {
  flag: { label: 'Flag', tone: 'bad' },
  advice: { label: 'Advice', tone: 'warn' },
  info: { label: 'Info', tone: 'neutral' },
};
const ORDER: KataCheckSeverity[] = ['flag', 'advice', 'info'];
const texts: Record<string, string> = {
  ai_off: 'Kata checks are not enabled on this instance.',
  no_version: 'The kata has no published version to re-check.',
};

/** The notice after Re-check (drop-bulk-recheck Decision 2). */
export function recheckText(r: AdminRecheckResult): string {
  return r.queued ? 'Re-check queued.' : 'The latest version already has a check queued or running.';
}

/** The "Escalation" row of the detail (review-escalation Decision 9); model ids are shown as plain text. */
export function escalationText(e: AiEscalation | null | undefined): string {
  return e ? `First answer ${e.fromModel}, confidence ${e.fromConfidence} \u2192 ${e.model}` : 'Not escalated';
}

/**
 * `/ai/submissions/:kind/:id`: one AI submission (kata-checks design.md Decisions 7, 20, 22). A kata check shows its
 * target, the version's state, findings with recommendations, Release and Re-check; a review its per-check results
 * and flags. Model text through renderReviewMarkdown. The area's crumbs row reads "AI / Submissions / <subject>",
 * Submissions returning to the filtered list page the admin came from (`back`).
 */
@Component({
  selector: 'kt-ai-submission',
  host: { class: 'kit-stack' },
  imports: [AiAcknowledge, AiRelease, Badge, Confirm, Notice, Props, Section, State, Time],
  template: `
    @if (notFound()) {
      <kt-state kind="empty" message="This submission does not exist." />
    } @else if (error() && !item()) {
      <kt-state kind="error" [error]="error()" (retry)="load()" />
    } @else if (!item()) {
      <kt-state kind="loading" />
    } @else {
      @let i = item()!;
      <kt-section [heading]="subject(i)" icon="shield">
        <div actions class="actions">
          @if (acknowledgeable(i)) { <kt-ai-acknowledge [item]="i" (changed)="load()" /> }
          @if (releasable(i)) { <kt-ai-release [item]="i" (released)="load()" /> }
          @if (i.kind === 'kata_check' && i.subject.kata) {
            <kt-confirm label="Re-check" [confirmLabel]="'Re-check ' + i.subject.kata.owner + '/' + i.subject.kata.name" tone="primary" icon="refresh" [busy]="rechecking()" (confirmed)="recheck()" />
          }
        </div>
        <p class="meta">
          <span>{{ kindLabel[i.kind] }}</span>
          <kt-badge [tone]="status[i.status].tone" data-testid="item-status">{{ status[i.status].label }}</kt-badge>
          @if (i.flagged) { <kt-badge tone="bad" icon="warn">flagged</kt-badge> }
          @if (i.waitReason) { <span class="muted">{{ waitReason[i.waitReason] }}</span> }
          @if (i.holdReason) { <span class="muted" data-testid="hold-reason">{{ holdReason[i.holdReason] }}</span> }
          <kt-time [value]="i.createdAt" mode="datetime" />
        </p>
        @if (recheckResult(); as r) { <kt-notice tone="ok" icon="ok" data-testid="recheck-result">{{ recheckText(r) }}</kt-notice> }
        @if (actionError(); as m) { <kt-notice tone="bad" icon="alert">{{ m }}</kt-notice> }

        @if (i.check; as c) {
          <kt-props [items]="checkProps()" />
          @if (usedFor(i); as u) { <p class="muted" data-testid="used-for">{{ u }}: one check, no model call of its own for the version.</p> }
          @if (acknowledgedText(i); as a) {
            <p data-testid="acknowledged">{{ a }} <kt-time [value]="i.acknowledged!.at" />. The version stays held.</p>
          }
          @if (i.versionState?.released ?? c.versionState?.released; as rel) {
            <p data-testid="released">Released by {{ rel.by?.handle ?? 'a deleted account' }} <kt-time [value]="rel.at" />@if (rel.note) {: {{ rel.note }}}</p>
          }
          @if (c.error; as e) { <kt-notice tone="bad" icon="alert">{{ e.message }}</kt-notice> }
          @if (c.summary) { <div class="md" data-testid="summary" [innerHTML]="md(c.summary)"></div> }
          @if (c.findings.length) {
            <div class="table-scroll" tabindex="0" role="group" aria-label="Findings">
              <table data-testid="findings">
                <thead><tr><th scope="col">Severity</th><th scope="col">Category</th><th scope="col">Source</th><th scope="col">Where</th><th scope="col">Finding and recommendation</th></tr></thead>
                <tbody>
                  @for (f of findings(); track $index) {
                    <tr [attr.data-severity]="f.severity">
                      <td><kt-badge [tone]="severity[f.severity].tone">{{ severity[f.severity].label }}</kt-badge></td>
                      <td>{{ category(f.category) }}</td>
                      <td>{{ f.source === 'precheck' ? 'pre-check' : 'model' }}</td>
                      <td>@if (f.path) { <code>{{ f.path }}@if (f.line) {:{{ f.line }}}</code> } @if (f.ref) { <code>{{ f.ref }}</code> }</td>
                      <td>
                        <div class="md" [innerHTML]="md(f.message)"></div>
                        @if (f.recommendation) { <div class="md rec" data-testid="recommendation" [innerHTML]="md(f.recommendation)"></div> }
                      </td>
                    </tr>
                  }
                </tbody>
              </table>
            </div>
          } @else if (c.state === 'done') {
            <p class="muted">No findings.</p>
          }
        }

        @if (i.review; as r) {
          <p>Verdict <strong>{{ r.verdict }}</strong> · {{ r.met }} of {{ r.total }} objectives met
            @if (r.details?.modelLabel) { · {{ r.details!.modelLabel }} }</p>
          <kt-props [items]="reviewProps()" />
          @if (i.subject.attempt) { <p><a [href]="'/attempts/' + i.subject.attempt.id">Open the attempt</a></p> }
          @for (f of r.details?.flags ?? []; track $index) {
            <kt-notice [tone]="f.kind === 'possible_prompt_injection' ? 'bad' : 'warn'" icon="warn"><code>{{ f.kind }}</code> <span [innerHTML]="md(f.note)"></span></kt-notice>
          }
          @if (r.summary) { <div class="md" [innerHTML]="md(r.summary)"></div> }
          @for (o of r.details?.objectives ?? []; track o.id) {
            <h3>{{ o.id }} <kt-badge [tone]="o.met ? 'ok' : 'warn'">{{ o.met ? 'met' : 'not met' }}</kt-badge></h3>
            <ul class="checks">
              @for (ch of o.checks; track ch.index) {
                <li><kt-badge [tone]="ch.satisfied ? 'ok' : 'neutral'">{{ ch.satisfied ? 'satisfied' : 'not satisfied' }}</kt-badge> {{ ch.text }}
                  @if (ch.reasoning) { <div class="md rec" [innerHTML]="md(ch.reasoning)"></div> }</li>
              }
            </ul>
          }
        }
      </kt-section>
    }
  `,
  styles: `
    p, h3 { margin: 0; }
    h3 { font-size: var(--font-size-m); display: flex; align-items: center; gap: var(--space-2); }
    .muted { color: var(--color-text-muted); }
    .meta, .actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .md :first-child { margin-top: 0; }
    .md :last-child { margin-bottom: 0; }
    .rec { margin-top: var(--space-1); color: var(--color-text-muted); }
    .checks { margin: 0; padding-inline-start: var(--space-4); display: flex; flex-direction: column; gap: var(--space-2); }
    .table-scroll { max-width: 100%; overflow-x: auto; }
    table { width: 100%; border-collapse: collapse; }
    th, td { padding: var(--space-2); text-align: start; vertical-align: top; border-top: 1px solid var(--color-border); }
    thead th { border-top: 0; color: var(--color-text-muted); font-size: var(--font-size-s); font-weight: 600; }
    /* Short columns size to their content and never break inside a word; the finding text takes the rest. */
    th:not(:last-child), td:not(:last-child) { width: 1%; white-space: nowrap; }
    td:nth-child(4) code { display: block; }
    td:last-child { overflow-wrap: anywhere; }
  `,
})
export class AiSubmission {
  readonly kind = input.required<string>();
  readonly id = input.required<string>();
  /** The list's query string when opened from a filtered list (`backParam`). */
  readonly back = input<string>();
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly crumbs = inject(AiCrumbs, { optional: true });

  protected readonly item = signal<AdminAiItemDetail | null>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly notFound = signal(false);
  protected readonly rechecking = signal(false);
  protected readonly recheckResult = signal<AdminRecheckResult | null>(null);
  protected readonly actionError = signal<string | null>(null);

  protected readonly status = ITEM_STATUS;
  protected readonly kindLabel = KIND_LABEL;
  protected readonly waitReason = WAIT_REASON;
  protected readonly holdReason = HOLD_REASON;
  protected readonly severity = SEVERITY;
  protected readonly subject = itemSubject;
  protected readonly counts = itemCounts;
  protected readonly releasable = releasable;
  protected readonly acknowledgeable = acknowledgeable;
  protected readonly acknowledgedText = acknowledgedText;
  protected readonly usedFor = usedFor;
  protected readonly category = categoryLabel;
  protected readonly recheckText = recheckText;
  protected readonly md = renderReviewMarkdown;

  protected readonly findings = computed<KataCheckFinding[]>(() =>
    [...(this.item()?.check?.findings ?? [])].sort((a, b) => ORDER.indexOf(a.severity) - ORDER.indexOf(b.severity)),
  );
  protected readonly checkProps = computed(() => {
    const c = this.item()?.check;
    if (!c) return [];
    const vs = this.item()?.versionState ?? c.versionState;
    return [
      { label: 'Target', value: c.target.type === 'version' ? `${c.target.version} (${c.target.commit.slice(0, 7)})` : `main (${c.target.commit.slice(0, 7)})` },
      { label: 'Version state', value: vs ? vs.state + (vs.unchecked ? ', unchecked' : '') : '—' },
      { label: 'Trigger', value: c.trigger },
      { label: 'Outcome', value: c.outcome ?? c.state },
      { label: 'Findings', value: itemCounts(this.item()!) || '—' },
      { label: 'Model', value: c.modelLabel ?? '—' },
      { label: 'Confidence', value: c.confidence ?? '—' },
      { label: 'Escalation', value: escalationText(c.escalation) },
    ];
  });
  protected readonly reviewProps = computed(() => {
    const d = this.item()?.review?.details;
    if (!d) return [];
    return [
      { label: 'Confidence', value: d.confidence },
      { label: 'Escalation', value: escalationText(d.escalation) },
    ];
  });

  /** AI / Submissions (with the list's filters and page) / the subject, once loaded. */
  readonly trail = computed(() => {
    const i = this.item();
    const list = this.router.createUrlTree(['/ai/submissions'], { queryParams: listQuery(this.back()) });
    return [
      { label: 'AI', link: '/ai' },
      { label: 'Submissions', link: list },
      { label: i ? crumbLabel(i) : 'Submission' },
    ];
  });

  constructor() {
    effect(() => {
      void [this.kind(), this.id()];
      untracked(() => void this.load());
    });
    effect(() => this.crumbs?.crumbs.set(this.trail()));
    inject(DestroyRef).onDestroy(() => this.crumbs?.crumbs.set([]));
    onAiActivity(() => this.load());
  }

  protected async load(): Promise<void> {
    try {
      this.item.set(await this.api.get<AdminAiItemDetail>(`/api/v1/admin/ai/submissions/${encodeURIComponent(this.kind())}/${encodeURIComponent(this.id())}`));
      this.error.set(null);
      this.notFound.set(false);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }

  /** Re-check queues a check of this kata's latest version (drop-bulk-recheck Decision 2). */
  protected async recheck(): Promise<void> {
    const k = this.item()?.subject.kata;
    if (!k || this.rechecking()) return;
    this.rechecking.set(true);
    this.actionError.set(null);
    this.recheckResult.set(null);
    try {
      this.recheckResult.set(await this.api.post<AdminRecheckResult>(`/api/v1/admin/katas/${encodeURIComponent(k.owner)}/${encodeURIComponent(k.name)}/recheck`, {}));
      void this.load();
    } catch (e) {
      this.actionError.set((e instanceof ApiError && texts[e.code]) || messageFor(e));
    } finally {
      this.rechecking.set(false);
    }
  }
}
