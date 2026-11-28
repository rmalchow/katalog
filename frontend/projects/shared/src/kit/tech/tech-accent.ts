import { contrastRatio, parseHex } from './contrast';
import type { TechEntry } from './registry';

/**
 * A technology's colours in one theme (colour-accents design.md Decision 3):
 * - `hue`: the brand colour, for decoration only (row strip, tile ring); the ink where the brand colour
 *   would vanish against the surface (black in the dark theme, white in the light one);
 * - `tint`: a pale (light) or deep (dark) wash of the hue over the surface, for tiles and the kata header;
 * - `ink`: the hue darkened (light) or lightened (dark) until it reads as text on the tint and the surface.
 */
export interface TechAccent {
  hue: string;
  tint: string;
  ink: string;
}

/** The theme colours an accent is derived from and checked against. */
export interface AccentBase {
  surface: string;
  text: string;
  muted: string;
}

/** Text ratio every ink and the page's text and muted text reach on a tint (WCAG AA is 4.5; kept with a margin). */
export const ACCENT_TEXT_RATIO = 4.6;
/** Below this against the surface the brand colour is invisible as a strip and the ink takes its place. */
const VISIBLE = 1.3;
/** How much of the hue a tint starts with, per theme; lowered until text and muted text keep their ratio. */
const TINT_SHARE = { light: 0.12, dark: 0.16 } as const;
const STEP = 0.02;

const hex2 = (n: number) => Math.round(Math.min(255, Math.max(0, n))).toString(16).padStart(2, '0');

/** `share` of `a` over `b` in sRGB, as `#rrggbb`; null when either does not parse. */
export function mix(a: string, b: string, share: number): string | null {
  const pa = parseHex(a);
  const pb = parseHex(b);
  if (!pa || !pb) return null;
  return '#' + pa.map((c, i) => hex2(c * share + pb[i] * (1 - share))).join('');
}

/** The brand colour a technology's accent derives from: the Simple Icons hex, or the vendored artwork's hue. */
export function techHue(entry: TechEntry | undefined): string | null {
  const h = entry?.brand?.hex ?? entry?.art?.hue;
  if (!h) return null;
  const colour = h.startsWith('#') ? h : `#${h}`;
  return parseHex(colour) ? colour.toLowerCase() : null;
}

/**
 * The accent of `hue` in a theme whose surface, text and muted text are `base`; null when any colour does not
 * parse (jsdom without a stylesheet), so callers fall back to the neutral tokens.
 */
export function deriveAccent(hue: string, base: AccentBase, mode: 'light' | 'dark'): TechAccent | null {
  if (![hue, base.surface, base.text, base.muted].every((c) => parseHex(c))) return null;
  let share: number = TINT_SHARE[mode];
  let tint = mix(hue, base.surface, share)!;
  while (share > 0 && Math.min(contrastRatio(base.text, tint), contrastRatio(base.muted, tint)) < ACCENT_TEXT_RATIO) {
    share = Math.max(0, share - STEP);
    tint = mix(hue, base.surface, share)!;
  }
  // Towards the theme's text colour, which reads on both by construction (the loop above).
  let ink = hue;
  for (let t = 0; t <= 1 && Math.min(contrastRatio(ink, tint), contrastRatio(ink, base.surface)) < ACCENT_TEXT_RATIO; t += STEP) {
    ink = mix(base.text, hue, t)!;
  }
  if (Math.min(contrastRatio(ink, tint), contrastRatio(ink, base.surface)) < ACCENT_TEXT_RATIO) ink = base.text;
  return { hue: contrastRatio(hue, base.surface) < VISIBLE ? ink : hue, tint, ink };
}
