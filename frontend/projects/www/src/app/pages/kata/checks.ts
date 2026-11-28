import { Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { RouterLink } from '@angular/router';
import {
  Action,
  ApiClient,
  ApiError,
  Badge,
  type BadgeTone,
  ErrorAlert,
  Events,
  HOLD_REASON,
  Notice,
  Section,
  Time,
  categoryLabel,
  messageFor,
  reuseNote,
  usedForText,
  type KataCheck,
  type KataCheckFinding,
  type KataCheckList,
  type KataCheckOutcome,
  type KataCheckQuota,
  type KataCheckRef,
  type KataCheckSeverity,
  type KataCheckState,
  type KataVersionItem,
} from '@katalog/shared';
import { renderReviewMarkdown } from '@katalog/shared/markdown';
import { KataPage } from './kata';

export const OUTCOME: Record<KataCheckOutcome, { label: string; tone: BadgeTone }> = {
  ok: { label: 'OK', tone: 'ok' },
  advice: { label: 'Advice', tone: 'warn' },
  flagged: { label: 'Flagged', tone: 'bad' },
};
export const SEVERITY: Record<KataCheckSeverity, { label: string; tone: BadgeTone }> = {
  flag: { label: 'Flag', tone: 'bad' },
  advice: { label: 'Advice', tone: 'warn' },
  info: { label: 'Info', tone: 'neutral' },
};
const STATE: Record<KataCheck['state'], string> = { queued: 'Queued', running: 'Running', done: 'Done', failed: 'Failed' };
const ORDER: KataCheckSeverity[] = ['flag', 'advice', 'info'];

/** Refusals of POST …/checks by code (kata-checks design.md Decisions 9, 20); others show the api's message. */
export const REFUSAL: Record<string, string> = {
  ai_off: 'Kata checks are not enabled on this instance.',
  empty_repository: 'Nothing is pushed to main yet. Push it first: git push origin main.',
  forbidden: "Only the kata's authors can check it.",
};
/** Codes whose api message carries the specifics (the manifest errors, the token numbers, the next possible time). */
const OWN_MESSAGE = new Set(['manifest_invalid', 'kata_too_large', 'ai_quota_checks', 'git_unavailable']);

export function refusalText(e: unknown): string {
  if (e instanceof ApiError) {
    if (OWN_MESSAGE.has(e.code) && e.message) return e.message;
    if (REFUSAL[e.code]) return REFUSAL[e.code];
  }
  return messageFor(e);
}

/** Findings by severity, `flag` first, then as the api ordered them. */
export function bySeverity(fs: readonly KataCheckFinding[]): KataCheckFinding[] {
  return [...fs].sort((a, b) => ORDER.indexOf(a.severity) - ORDER.indexOf(b.severity));
}

/** A check as the reference a reuse note names. */
export function refOf(c: KataCheck): KataCheckRef {
  return { id: c.id, trigger: c.trigger, version: c.target.version, commit: c.target.commit, createdAt: c.createdAt };
}

/** The version's state badge (Decision 20). `newest` supplies who released it. */
export function versionBadge(v: KataVersionItem, newest: KataCheck | undefined): { label: string; tone: BadgeTone } {
  if (v.state === 'held') return { label: 'Held', tone: 'bad' };
  if (v.state === 'pending_check') {
    return v.check?.waitReason === 'checking' || !v.check?.waitReason
      ? { label: 'Being checked', tone: 'info' }
      : { label: 'Waiting for the check', tone: 'warn' };
  }
  const released = newest?.versionState?.released;
  if (released) return { label: `Released by ${released.by?.handle ?? 'a deleted account'}`, tone: 'neutral' };
  if (v.unchecked) return { label: 'Published without a check', tone: 'warn' };
  return { label: 'Published', tone: 'ok' };
}

/**
 * The Settings tab's "Checks" section (kata-checks design.md Decision 20): Check main with the disclosure and the
 * quota, then per version its state and newest check with findings and recommendations, then the dry runs. Every
 * model-written text goes through renderReviewMarkdown: no images, no raw HTML, no followable links.
 */
@Component({
  selector: 'kt-kata-checks',
  imports: [NgTemplateOutlet, RouterLink, Action, Badge, ErrorAlert, Notice, Section, Time],
  templateUrl: './checks.html',
  styles: `
    :host { display: contents; }
    p { margin: 0; }
    h3 { margin: 0; font-size: var(--font-size-m); }
    .meta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .muted { color: var(--color-text-muted); }
    .md :first-child { margin-top: 0; }
    .md :last-child { margin-bottom: 0; }
    .rec { margin-top: var(--space-1); color: var(--color-text-muted); }
    details > summary { cursor: pointer; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    details[open] > summary { margin-bottom: var(--space-3); }
    .check { display: flex; flex-direction: column; gap: var(--space-3); }
    .table-scroll { max-width: 100%; overflow-x: auto; }
    table { width: 100%; border-collapse: collapse; }
    th, td { padding: var(--space-2); text-align: start; vertical-align: top; border-top: 1px solid var(--color-border); }
    thead th { border-top: 0; color: var(--color-text-muted); font-size: var(--font-size-s); font-weight: 600; }
    /* The short columns (severity, category, source, where) size to their content and never break inside a
       word; only the finding text takes the remaining width and wraps. */
    th:not(:last-child), td:not(:last-child) { width: 1%; white-space: nowrap; }
    td:nth-child(4) .kit-mono { display: block; }
    td:last-child { overflow-wrap: anywhere; }
  `,
})
export class KataChecks {
  protected readonly page = inject(KataPage);
  private readonly api = inject(ApiClient);

  protected readonly checks = signal<KataCheck[]>([]);
  protected readonly total = signal(0);
  protected readonly nextOffset = signal<number | null>(null);
  protected readonly kataChecks = signal<'on' | 'off' | null>(null);
  protected readonly disclosure = signal<string | null>(null);
  protected readonly quota = signal<KataCheckQuota | null>(null);
  protected readonly loaded = signal(false);
  protected readonly error = signal<unknown>(null);
  protected readonly refusal = signal<string | null>(null);
  protected readonly checking = signal(false);
  protected readonly loadingMore = signal(false);
  /** Set when POST answered 200 for a listed check: the commit was already checked. */
  protected readonly already = signal<KataCheck | null>(null);

  protected readonly OUTCOME = OUTCOME;
  protected readonly HOLD_REASON = HOLD_REASON;
  protected readonly SEVERITY = SEVERITY;
  protected readonly STATE = STATE;
  protected readonly md = renderReviewMarkdown;
  protected readonly bySeverity = bySeverity;

  /** The disclosure sentence without its "Details: <url>" tail: the section links /legal/ai itself. */
  protected readonly disclosureText = computed(() => (this.disclosure() ?? '').replace(/\s*Details:\s*\S+\s*$/, ''));
  /**
   * Per version (newest first, as the api lists them): its newest loaded check, or the check whose result it reused
   * (held-acknowledge Decision 4: a reuse is no check of its own; `reuse` then carries the note).
   */
  protected readonly versions = computed(() => {
    const newest = new Map<string, { check: KataCheck; reuse: string | null }>();
    for (const c of this.checks()) {
      if (c.target.type === 'version' && c.target.version && !newest.has(c.target.version)) newest.set(c.target.version, { check: c, reuse: null });
      for (const r of c.usedFor ?? [])
        if (r.version && !newest.has(r.version)) newest.set(r.version, { check: c, reuse: reuseNote(r.version, r.commit, refOf(c), c.outcome) });
    }
    return this.page.versions().map((v) => {
      const n = newest.get(v.version);
      return { v, check: n?.check, reuse: n?.reuse ?? null, badge: versionBadge(v, n?.check) };
    });
  });
  protected readonly dryRuns = computed(() => this.checks().filter((c) => c.target.type === 'main'));

  private seq = 0;

  constructor() {
    effect(() => {
      const [owner, name] = [this.page.owner(), this.page.name()];
      untracked(() => void this.load(owner, name));
    });
    // A check of this kata changed or one of its versions changed state (Decision 20); `kataId` survives a rename.
    const events = inject(Events);
    events.on(['ai.job.updated'], (e) => !!e.kataId && e.kataId === this.page.kata()?.id, () => this.load(this.page.owner(), this.page.name(), true));
    events.on(['kata.version.updated'], (e) => this.page.isThis(e.kata), () => this.load(this.page.owner(), this.page.name(), true));
  }

  private base(owner: string, name: string): string {
    return `/api/v1/katas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}/checks`;
  }

  /** `quiet`: a live refresh keeps what is shown and ignores failures; it reloads as many as are shown. */
  private async load(owner: string, name: string, quiet = false): Promise<void> {
    const n = ++this.seq;
    const limit = Math.min(100, Math.max(20, quiet ? this.checks().length : 20));
    try {
      const l = await this.api.get<KataCheckList>(this.base(owner, name), { offset: 0, limit });
      if (n !== this.seq) return;
      this.apply(l);
      this.total.set(l.total);
      this.checks.set(l.checks);
      this.nextOffset.set(l.nextOffset);
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      if (n === this.seq && !quiet) this.error.set(e);
    }
  }

  private apply(s: Pick<KataCheckList, 'kataChecks' | 'disclosure' | 'quota'>): void {
    this.kataChecks.set(s.kataChecks);
    this.disclosure.set(s.disclosure);
    this.quota.set(s.quota);
  }

  protected async more(): Promise<void> {
    const off = this.nextOffset();
    if (off === null) return;
    this.loadingMore.set(true);
    try {
      const l = await this.api.get<KataCheckList>(this.base(this.page.owner(), this.page.name()), { offset: off, limit: 20 });
      const seen = new Set(this.checks().map((c) => c.id));
      this.checks.update((cs) => [...cs, ...l.checks.filter((c) => !seen.has(c.id))]);
      this.nextOffset.set(l.nextOffset);
    } catch (e) {
      this.error.set(e);
    } finally {
      this.loadingMore.set(false);
    }
  }

  /** "Check main": a dry run (Decision 9). 202 queued, 200 already checked; refusals shown by code. */
  protected async checkMain(): Promise<void> {
    if (this.checking()) return;
    this.checking.set(true);
    this.refusal.set(null);
    this.already.set(null);
    try {
      const s = await this.api.post<KataCheckState>(this.base(this.page.owner(), this.page.name()), {});
      this.apply(s);
      const exists = this.checks().some((c) => c.id === s.check.id);
      if (exists) this.already.set(s.check);
      this.checks.update((cs) => [s.check, ...cs.filter((c) => c.id !== s.check.id)]);
      if (!exists) this.total.update((t) => t + 1);
    } catch (e) {
      this.refusal.set(refusalText(e));
      if (e instanceof ApiError && e.code === 'ai_off') this.kataChecks.set('off');
    } finally {
      this.checking.set(false);
    }
  }

  /** "Also used for publishing v1.0.0" on a check whose result versions reused; '' otherwise. */
  protected usedFor(c: KataCheck): string {
    const u = usedForText(c.usedFor);
    return u ? u[0].toUpperCase() + u.slice(1) : '';
  }

  /** The note on a check that reuses another's result (read by id; lists show the original instead). */
  protected originalNote(c: KataCheck): string {
    return c.original ? reuseNote(c.target.version, c.target.commit, c.original, c.outcome) : '';
  }

  protected readonly category = categoryLabel;

  protected counts(c: Pick<KataCheck, 'counts'>): string {
    const k = c.counts;
    if (!k) return '';
    const parts: string[] = [];
    if (k.flag) parts.push(`${k.flag} ${k.flag === 1 ? 'flag' : 'flags'}`);
    if (k.advice) parts.push(`${k.advice} advice`);
    if (k.info) parts.push(`${k.info} info`);
    return parts.join(', ');
  }

  protected where(f: KataCheckFinding): string {
    return f.path ? (f.line ? `${f.path}:${f.line}` : f.path) : '';
  }
}
