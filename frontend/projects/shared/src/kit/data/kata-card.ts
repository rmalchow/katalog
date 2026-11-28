import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Difficulty } from '../core/difficulty';
import { leadTech, techFor } from '../tech/registry';
import { TECH_ACCENT_HOST, TechTile, techAccent } from '../tech/tech-tile';

/** What the card reads: a `KataSummary` fits. */
export interface KataCardData {
  owner: string;
  name: string;
  title?: string;
  summary?: string;
  languages?: string[];
  tools?: string[];
  topics?: string[];
  difficulty?: string;
  estimatedMinutes?: number;
  latestVersion?: { version: string } | null;
}

/**
 * <kt-kata-card [kata]="k" />: a kata as a card (landing-story design.md Decision 5), for grids such as the
 * home page's newest katas or a profile's katas. A 4px top edge in the lead technology's hue (neutral without
 * one), the tile, the title as an h3 whose link covers the card, owner and version, a two-line summary, then the
 * lead technology written out (the tile is decorative), the difficulty, the first topic and the minutes.
 */
@Component({
  selector: 'kt-kata-card',
  imports: [Difficulty, RouterLink, TechTile],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: TECH_ACCENT_HOST,
  template: `
    <div class="top">
      <kt-tech-tile [value]="lead()" />
      <div class="head">
        <h3><a [routerLink]="['/katas', kata().owner, kata().name]">{{ kata().title || kata().name }}</a></h3>
        <div class="by">&#64;{{ kata().owner }}@if (kata().latestVersion; as v) { · {{ v.version }} }</div>
      </div>
    </div>
    @if (kata().summary) { <p class="summary">{{ kata().summary }}</p> }
    <div class="meta">
      @if (kata().difficulty; as d) { <kt-difficulty [value]="d" /> }
      @if (leadLabel(); as l) { <span class="lang">{{ l }}</span> }
      @if (kata().topics?.[0]; as t) { <span>#{{ t }}</span> }
      @if (kata().estimatedMinutes; as m) { <span class="time kit-num">~{{ m }} min</span> }
    </div>
  `,
  styles: `
    :host {
      position: relative;
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      min-width: 0;
      padding: var(--space-4) var(--space-4) var(--space-3);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-top: 4px solid var(--tech-hue, var(--color-border-strong));
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-1);
      transition: transform 0.15s, box-shadow 0.15s;
    }
    :host(:hover) { transform: translateY(-2px); box-shadow: var(--shadow-2); }
    .top { display: flex; align-items: center; gap: var(--space-3); min-width: 0; }
    .head { min-width: 0; }
    h3 { margin: 0; font-size: var(--font-size-l); line-height: 1.25; overflow-wrap: anywhere; }
    a { color: var(--color-text); text-decoration: none; }
    a::after { content: ''; position: absolute; inset: 0; border-radius: inherit; }
    a:hover { text-decoration: underline; }
    a:focus-visible { outline: none; }
    a:focus-visible::after { outline: 2px solid var(--color-primary); outline-offset: 2px; }
    .by { font-size: var(--font-size-xs); color: var(--color-text-muted); }
    .summary {
      margin: 0;
      font-size: var(--font-size-s);
      color: var(--color-text-muted);
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 2;
      line-clamp: 2;
      overflow: hidden;
      overflow-wrap: anywhere;
    }
    .meta {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-1) var(--space-2);
      margin-top: auto;
      font-size: var(--font-size-xs);
      color: var(--color-text-muted);
    }
    .lang { color: var(--tech-ink, var(--color-text-muted)); font-weight: 500; }
    .time { margin-left: auto; }
  `,
})
export class KataCard {
  readonly kata = input.required<KataCardData>();
  protected readonly lead = computed(() => leadTech(this.kata()));
  protected readonly leadLabel = computed(() => {
    const l = this.lead();
    return l ? techFor(l).label : null;
  });
  protected readonly accent = techAccent(() => this.lead());
}
