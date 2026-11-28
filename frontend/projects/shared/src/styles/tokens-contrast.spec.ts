import { describe, expect, it } from 'vitest';
import { contrastRatio } from '../kit/tech/contrast';

// The contrast probe for text tokens (colour-accents design.md Decision 9). Values copied from
// _tokens.scss; a change there must be mirrored here, and the pairs below must stay ≥ 4.5:1.
const T = {
  light: {
    surface: '#ffffff', bg: '#f6f7f9', hover: '#eceef2', text: '#161a20', muted: '#525b68',
    ember: '#b93d0b', emberHover: '#9a3412', emberSubtle: '#fff1e8', onEmber: '#ffffff',
    beginner: '#1e7d3a', beginnerBg: '#e6f4ea', intermediate: '#8a5200', intermediateBg: '#fdf3dc',
    advanced: '#6d3fc0', advancedBg: '#f1ebfc',
  },
  dark: {
    surface: '#161a20', bg: '#0e1116', hover: '#232932', text: '#e6e9ee', muted: '#9aa3b0',
    ember: '#ff9a5c', emberHover: '#ffb27f', emberSubtle: '#33200f', onEmber: '#1a0d03',
    beginner: '#6fd08c', beginnerBg: '#15301f', intermediate: '#f0b45a', intermediateBg: '#33270f',
    advanced: '#c3a3ff', advancedBg: '#271c3d',
  },
} as const;

type Key = keyof (typeof T)['light'];
const PAIRS: [Key, Key][] = [
  ['ember', 'surface'], ['ember', 'bg'], ['ember', 'hover'], ['ember', 'emberSubtle'],
  ['onEmber', 'ember'], ['onEmber', 'emberHover'], ['text', 'emberSubtle'], ['muted', 'emberSubtle'],
  ['beginner', 'beginnerBg'], ['intermediate', 'intermediateBg'], ['advanced', 'advancedBg'],
];

describe('text token contrast', () => {
  for (const mode of ['light', 'dark'] as const) {
    it.each(PAIRS)(`${mode}: %s on %s reaches 4.5:1`, (fg, bg) => {
      expect(contrastRatio(T[mode][fg], T[mode][bg])).toBeGreaterThanOrEqual(4.5);
    });
  }
});

// The line of kt-illustration (line-art-illustrations design.md Decision 2) is a graphical object: it
// keeps 3:1 (WCAG 1.4.11) on every surface a drawing sits on and every tint it fills with. The soft
// line is secondary detail and is not held to it.
const LINE = {
  light: {
    line: '#3b434e',
    on: { surface: '#ffffff', bg: '#f6f7f9', sunken: '#fbfcfd', band: '#eceef2', primarySubtle: '#eaf2fb', okBg: '#ecf7ef', emberSubtle: '#fff1e8', advancedBg: '#f1ebfc' },
  },
  dark: {
    line: '#c6ccd5',
    on: { surface: '#161a20', bg: '#0e1116', sunken: '#1b2027', band: '#232932', primarySubtle: '#16243a', okBg: '#15301f', emberSubtle: '#33200f', advancedBg: '#271c3d' },
  },
} as const;

describe('line art contrast', () => {
  for (const mode of ['light', 'dark'] as const) {
    it.each(Object.entries(LINE[mode].on))(`${mode}: line on %s reaches 3:1`, (_, bg) => {
      expect(contrastRatio(LINE[mode].line, bg)).toBeGreaterThanOrEqual(3);
    });
  }
});

// The landing bands (landing-story design.md Decision 8): text and muted text on the tinted "How it works"
// band, the line art on it, and the closing band's text on each stop of its gradient (the same in both themes).
const BAND = {
  light: { band: '#eef3fa', text: '#161a20', muted: '#525b68', line: '#3b434e' },
  dark: { band: '#121a26', text: '#e6e9ee', muted: '#9aa3b0', line: '#c6ccd5' },
} as const;
const PROMO = { stops: ['#0b5cad', '#0a3f7a', '#3b2a6e'], text: '#ffffff', muted: '#d6e4f5' } as const;

describe('landing band contrast', () => {
  for (const mode of ['light', 'dark'] as const) {
    it(`${mode}: text and muted reach 4.5:1 and the line 3:1 on the tinted band`, () => {
      const b = BAND[mode];
      expect(contrastRatio(b.text, b.band)).toBeGreaterThanOrEqual(4.5);
      expect(contrastRatio(b.muted, b.band)).toBeGreaterThanOrEqual(4.5);
      expect(contrastRatio(b.line, b.band)).toBeGreaterThanOrEqual(3);
    });
  }
  it.each(PROMO.stops)('promo text and muted text reach 4.5:1 on %s', (stop) => {
    expect(contrastRatio(PROMO.text, stop)).toBeGreaterThanOrEqual(4.5);
    expect(contrastRatio(PROMO.muted, stop)).toBeGreaterThanOrEqual(4.5);
  });
});
