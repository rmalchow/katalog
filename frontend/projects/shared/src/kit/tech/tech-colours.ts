import { Injectable, InjectionToken, inject } from '@angular/core';
import type { ThemeMode } from '../../theme';
import { brandColour } from './contrast';
import type { TechEntry } from './registry';

/** Every background a logo can sit on (design.md Decision 6). */
export const TECH_BACKGROUND_TOKENS = [
  '--color-bg', '--color-surface', '--color-surface-sunken', '--color-surface-hover', '--tone-neutral-bg', '--color-primary-selected',
] as const;

/** Reads the background token values of one theme. */
export type TechTokenReader = (mode: ThemeMode) => readonly string[];

/** Reads the tokens from a hidden `data-theme-scope` probe, so either theme is readable whatever the page shows. */
export function readThemeTokens(mode: ThemeMode): readonly string[] {
  const probe = document.createElement('div');
  probe.setAttribute('data-theme-scope', mode);
  probe.hidden = true;
  document.body.appendChild(probe);
  try {
    const style = getComputedStyle(probe);
    return TECH_BACKGROUND_TOKENS.map((t) => style.getPropertyValue(t).trim());
  } finally {
    probe.remove();
  }
}

export const TECH_TOKEN_READER = new InjectionToken<TechTokenReader>('TECH_TOKEN_READER', {
  providedIn: 'root',
  factory: () => readThemeTokens,
});

/**
 * The colour a logo is drawn in per theme: its brand hex where that reaches 3:1 on every background,
 * else null (currentColor). Tokens are read once per theme, colours once per entry and theme.
 */
@Injectable({ providedIn: 'root' })
export class TechColours {
  private readonly read = inject(TECH_TOKEN_READER);
  private readonly themes: Partial<Record<ThemeMode, { backgrounds: readonly string[]; colours: Map<string, string | null> }>> = {};

  /** Brand colour or null for currentColor; null for glyph entries and unknown values. */
  colour(entry: TechEntry | undefined, mode: ThemeMode): string | null {
    if (!entry?.brand) return null;
    const t = (this.themes[mode] ??= { backgrounds: this.read(mode), colours: new Map() });
    let c = t.colours.get(entry.key);
    if (c === undefined) {
      c = brandColour(entry.brand.hex, t.backgrounds);
      t.colours.set(entry.key, c);
    }
    return c;
  }
}
