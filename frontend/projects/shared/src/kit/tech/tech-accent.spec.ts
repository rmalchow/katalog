import { describe, expect, it } from 'vitest';
import { contrastRatio } from './contrast';
import { TECH, techFor } from './registry';
import { ACCENT_TEXT_RATIO, deriveAccent, mix, techHue } from './tech-accent';

// --color-surface, --color-text, --color-text-muted per theme (_tokens.scss).
const BASE = {
  light: { surface: '#ffffff', text: '#161a20', muted: '#525b68' },
  dark: { surface: '#161a20', text: '#e6e9ee', muted: '#9aa3b0' },
} as const;

describe('tech accents', () => {
  it('mixes in sRGB', () => {
    expect(mix('#000000', '#ffffff', 0.5)).toBe('#808080');
    expect(mix('#00add8', '#ffffff', 0)).toBe('#ffffff');
    expect(mix('nope', '#ffffff', 0.5)).toBeNull();
  });

  it('takes the hue from the logo, or from vendored art, and none for glyphs', () => {
    expect(techHue(techFor('typescript').entry)).toBe('#3178c6');
    expect(techHue(techFor('golang').entry)).toBe('#00add8');
    expect(techHue(techFor('java').entry)).toBe('#e76f00');
    expect(techHue(techFor('csharp').entry)).toBeNull();
    expect(techHue(techFor('cargo').entry)).toBeNull();
  });

  // The contrast probe: every recognised technology, both themes.
  for (const mode of ['light', 'dark'] as const) {
    it(`keeps text readable on every tint and every ink readable (${mode})`, () => {
      const b = BASE[mode];
      for (const e of TECH) {
        const hue = techHue(e);
        if (!hue) continue;
        const a = deriveAccent(hue, b, mode)!;
        const at = `${e.key} ${mode} ${JSON.stringify(a)}`;
        expect(contrastRatio(a.ink, a.tint), at).toBeGreaterThanOrEqual(ACCENT_TEXT_RATIO);
        expect(contrastRatio(a.ink, b.surface), at).toBeGreaterThanOrEqual(ACCENT_TEXT_RATIO);
        expect(contrastRatio(b.text, a.tint), at).toBeGreaterThanOrEqual(ACCENT_TEXT_RATIO);
        expect(contrastRatio(b.muted, a.tint), at).toBeGreaterThanOrEqual(ACCENT_TEXT_RATIO);
        expect(contrastRatio(a.hue, b.surface), at).toBeGreaterThanOrEqual(1.3);
      }
    });
  }

  it('derives Go like the mockup: a pale cyan tint with a dark teal ink (light), a deep tint (dark)', () => {
    expect(deriveAccent('#00add8', BASE.light, 'light')).toEqual({ hue: '#00add8', tint: '#e0f5fa', ink: '#087592' });
    expect(deriveAccent('#00add8', BASE.dark, 'dark')).toEqual({ hue: '#00add8', tint: '#12323d', ink: '#00add8' });
  });

  it('replaces a hue that vanishes on the surface with the ink (Rust is black)', () => {
    const a = deriveAccent('#000000', BASE.dark, 'dark')!;
    expect(a.hue).toBe(a.ink);
  });

  it('fails safe without readable tokens', () => {
    expect(deriveAccent('#00add8', { surface: '', text: '', muted: '' }, 'light')).toBeNull();
  });
});
