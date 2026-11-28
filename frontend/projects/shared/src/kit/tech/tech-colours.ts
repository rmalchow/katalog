import { Injectable, InjectionToken, inject } from '@angular/core';
import type { ThemeMode } from '../../theme';
import { brandColour } from './contrast';
import type { TechEntry } from './registry';
import { deriveAccent, techHue, type TechAccent } from './tech-accent';

/** Every background a logo can sit on (design.md Decision 6). */
export const TECH_BACKGROUND_TOKENS = [
  '--color-bg', '--color-surface', '--color-surface-sunken', '--color-surface-hover', '--tone-neutral-bg', '--color-primary-selected',
] as const;

/** What a technology's accent derives from and is checked against (colour-accents design.md Decision 3). */
export const TECH_ACCENT_TOKENS = ['--color-surface', '--color-text', '--color-text-muted'] as const;

/** Reads token values of one theme, by default the background tokens. */
export type TechTokenReader = (mode: ThemeMode, tokens?: readonly string[]) => readonly string[];

/** Reads the tokens from a hidden `data-theme-scope` probe, so either theme is readable whatever the page shows. */
export function readThemeTokens(mode: ThemeMode, tokens: readonly string[] = TECH_BACKGROUND_TOKENS): readonly string[] {
  const probe = document.createElement('div');
  probe.setAttribute('data-theme-scope', mode);
  probe.hidden = true;
  document.body.appendChild(probe);
  try {
    const style = getComputedStyle(probe);
    return tokens.map((t) => style.getPropertyValue(t).trim());
  } finally {
    probe.remove();
  }
}

export const TECH_TOKEN_READER = new InjectionToken<TechTokenReader>('TECH_TOKEN_READER', {
  providedIn: 'root',
  factory: () => readThemeTokens,
});

interface ThemeCache {
  backgrounds: readonly string[];
  colours: Map<string, string | null>;
  base?: readonly string[];
  accents: Map<string, TechAccent | null>;
}

/**
 * The colour a logo is drawn in per theme: its brand hex where that reaches 3:1 on every background,
 * else null (currentColor). Tokens are read once per theme, colours once per entry and theme. Also each
 * technology's accent (hue, tint, ink) per theme, derived from the brand colour and the theme's tokens.
 */
@Injectable({ providedIn: 'root' })
export class TechColours {
  private readonly read = inject(TECH_TOKEN_READER);
  private readonly themes: Partial<Record<ThemeMode, ThemeCache>> = {};

  private theme(mode: ThemeMode): ThemeCache {
    return (this.themes[mode] ??= { backgrounds: this.read(mode), colours: new Map(), accents: new Map() });
  }

  /**
   * Brand colour or null for currentColor; null for glyph entries and unknown values. `backdrop`, a further
   * background the logo sits on (a tile's tint), must also give 3:1.
   */
  colour(entry: TechEntry | undefined, mode: ThemeMode, backdrop?: string | null): string | null {
    if (!entry?.brand) return null;
    const t = this.theme(mode);
    let c = t.colours.get(entry.key);
    if (c === undefined) {
      c = brandColour(entry.brand.hex, t.backgrounds);
      t.colours.set(entry.key, c);
    }
    return c && backdrop ? brandColour(c, [backdrop]) : c;
  }

  /** The entry's accent in a theme; null without a brand colour or readable tokens (callers use the neutral tokens). */
  accent(entry: TechEntry | undefined, mode: ThemeMode): TechAccent | null {
    const hue = techHue(entry);
    if (!entry || !hue) return null;
    const t = this.theme(mode);
    let a = t.accents.get(entry.key);
    if (a === undefined) {
      const [surface, text, muted] = (t.base ??= this.read(mode, TECH_ACCENT_TOKENS));
      a = deriveAccent(hue, { surface, text, muted }, mode);
      t.accents.set(entry.key, a);
    }
    return a;
  }
}
