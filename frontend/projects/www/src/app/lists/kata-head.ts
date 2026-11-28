import { ChangeDetectionStrategy, Component, booleanAttribute, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Avatar, Difficulty, TechIcon, Time, techFor } from '@katalog/shared';

/** What the head reads: a catalogue/own `KataSummary` and an `Attempt.kata` both fit. */
export interface KataLike {
  owner: string;
  name: string;
  title?: string;
  summary?: string;
  languages?: string[];
  tools?: string[];
  topics?: string[];
  difficulty?: string;
  estimatedMinutes?: number;
  draft?: boolean;
  latestVersion?: { version: string; publishedAt: string } | null;
}

/** The platform owner has no profile page to link to. */
export const PLATFORM_OWNER = 'katalog';
const MAX_TAGS = 4;

type Tag = { tech: string; label: string } | { topic: string; label: string };

/**
 * Row layout shared by `kt-kata-row` and `kt-attempt-row`: the kit row's look (it cannot be used, its
 * one anchor would swallow the owner link). Under 36rem of list width the end column moves below. A 4px strip
 * in the lead technology's hue (`--tech-hue`, set by the row) runs down the left edge (colour-accents design.md
 * Decision 4), neutral without one.
 */
export const ROW_STYLES = `
  :host {
    position: relative; display: flex; align-items: flex-start; gap: var(--space-3);
    padding: var(--space-3) var(--space-4) var(--space-3) calc(var(--space-4) - 4px);
    border-left: 4px solid var(--tech-hue, var(--color-border));
  }
  :host(:hover) { background: var(--color-surface-hover); }
  .media { flex: none; display: flex; justify-content: center; min-width: 2.5rem; }
  kt-kata-head { flex: 1 1 0; min-width: 0; }
  .end { flex: none; display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2); max-width: 45%; }
  .end:empty { display: none; }
  .end .col { display: flex; flex-direction: column; align-items: flex-end; gap: var(--space-1); }
  .end .line { display: inline-flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2); }
  .end .line:empty { display: none; } /* a kata with no stars or attempts yet: no empty line taking a gap */
  .end a { position: relative; z-index: 1; }
  @container (max-width: 36rem) {
    :host { flex-wrap: wrap; row-gap: var(--space-1); }
    .end { flex: 1 0 100%; max-width: none; justify-content: flex-start; }
    .end .col { align-items: flex-start; }
    .end .line { justify-content: flex-start; }
    .media ~ .end { flex-basis: calc(100% - 2.5rem - var(--space-3)); margin-left: calc(2.5rem + var(--space-3)); }
  }
`;

/**
 * <kt-kata-head [kata]="k" [link]="['/katas', k.owner, k.name]" />: title (a link stretched over the whole
 * row, so the host row must be `position: relative`), owner, version line, two-line summary, tags
 * (kata-lists design.md Decision 8).
 */
@Component({
  selector: 'kt-kata-head',
  imports: [Avatar, Difficulty, RouterLink, TechIcon, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <a class="title" [routerLink]="link()">{{ kata().title || kata().name }}</a>
    @if (owner() || version()) {
      <div class="by">
        @if (owner()) {
          <span class="owner">
            <kt-avatar [handle]="kata().owner" />
            @if (kata().owner === platform) {
              <span>&#64;{{ kata().owner }}</span>
            } @else {
              <a [routerLink]="['/', kata().owner]">&#64;{{ kata().owner }}</a>
            }
          </span>
        }
        @if (version()) {
          <span>
            @if (kata().latestVersion; as v) {
              {{ v.version }} · published <kt-time [value]="v.publishedAt" />
            } @else {
              Draft · not published
            }
          </span>
        }
      </div>
    }
    @if (kata().summary) { <p class="summary">{{ kata().summary }}</p> }
    @if (tags().length || kata().difficulty || kata().estimatedMinutes) {
      <div class="tags">
        @for (t of tags(); track t.label) {
          @if ('tech' in t) {
            <span class="tag"><kt-tech-icon decorative [value]="t.tech" /> {{ t.label }}</span>
          } @else {
            <span class="tag">{{ t.label }}</span>
          }
        }
        @if (more().length) {
          <span class="tag" role="img" [attr.aria-label]="'and ' + more().length + ' more: ' + more().join(', ')" [title]="more().join(', ')">+{{ more().length }}</span>
        }
        @if (kata().difficulty; as d) { <kt-difficulty [value]="d" /> }
        @if (kata().estimatedMinutes) { <span class="kit-num">{{ kata().estimatedMinutes }} min</span> }
      </div>
    }
  `,
  styles: `
    :host { display: block; }
    .title { font-weight: 500; color: inherit; text-decoration: none; overflow-wrap: anywhere; }
    .title::after { content: ''; position: absolute; inset: 0; }
    .title:hover { text-decoration: underline; }
    .title:focus-visible { outline: none; }
    .title:focus-visible::after { outline: 2px solid var(--color-primary); outline-offset: -2px; }
    .by, .tags { display: flex; flex-wrap: wrap; align-items: center; column-gap: var(--space-2); row-gap: 0; color: var(--color-text-muted); font-size: var(--font-size-s); }
    .owner { display: inline-flex; align-items: center; gap: var(--space-1); }
    .owner a { position: relative; z-index: 1; color: inherit; }
    kt-avatar { width: 1.25rem; height: 1.25rem; font-size: var(--font-size-xs); }
    .summary { margin: var(--space-1) 0; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; overflow-wrap: anywhere; }
    .tags { column-gap: var(--space-3); }
    .tag { display: inline-flex; align-items: center; gap: var(--space-1); }
  `,
})
export class KataHead {
  readonly kata = input.required<KataLike>();
  readonly link = input.required<string | readonly unknown[]>();
  /** Hide the owner (profile page: the heading names it). */
  readonly owner = input(true, { transform: booleanAttribute });
  /** The version line; an attempt row leaves it out. */
  readonly version = input(true, { transform: booleanAttribute });
  protected readonly platform = PLATFORM_OWNER;

  private readonly all = computed<Tag[]>(() => {
    const k = this.kata();
    return [
      ...[...(k.languages ?? []), ...(k.tools ?? [])].map((v): Tag => ({ tech: v, label: techFor(v).label })),
      ...(k.topics ?? []).map((t): Tag => ({ topic: t, label: '#' + t })),
    ];
  });
  protected readonly tags = computed(() => this.all().slice(0, MAX_TAGS));
  /** Labels of the tags cut off, for the "+N" name. */
  protected readonly more = computed(() => this.all().slice(MAX_TAGS).map((t) => t.label));
}
