import { describe, expect, it } from 'vitest';
import { brandColour, contrastRatio, parseHex } from './contrast';

// The six background tokens per theme (design.md Decision 6; --color-surface-hover and
// --tone-neutral-bg share a value).
const LIGHT = ['#f6f7f9', '#ffffff', '#fbfcfd', '#eceef2', '#eceef2', '#d3e4f7'];
const DARK = ['#0e1116', '#161a20', '#1b2027', '#232932', '#232932', '#1d3556'];

describe('contrast', () => {
  it('parses #rgb and #rrggbb, nothing else', () => {
    expect(parseHex('#00ADD8')).toEqual([0, 173, 216]);
    expect(parseHex('#fff')).toEqual([255, 255, 255]);
    expect(parseHex('')).toBeNull();
    expect(parseHex('rgb(0 0 0)')).toBeNull();
  });

  it('gives 21 for black on white and 1 for equal colours', () => {
    expect(contrastRatio('#000000', '#ffffff')).toBeCloseTo(21, 5);
    expect(contrastRatio('#ffffff', '#000')).toBeCloseTo(21, 5);
    expect(contrastRatio('#3776ab', '#3776AB')).toBe(1);
  });

  it.each([
    ['Go', '00ADD8', null, '#00ADD8'],
    ['Python', '3776AB', '#3776AB', null],
    ['JavaScript', 'F7DF1E', null, '#F7DF1E'],
    ['Rust', '000000', '#000000', null],
    ['PHP', '777BB4', '#777BB4', '#777BB4'],
    ['Docker', '2496ED', null, '#2496ED'],
  ])('%s (%s): light %s, dark %s', (_, hex, light, dark) => {
    expect(brandColour(hex, LIGHT)).toBe(light);
    expect(brandColour(hex, DARK)).toBe(dark);
  });

  it('fails safe to currentColor when a background does not parse or none is known', () => {
    expect(brandColour('000000', ['#ffffff', ''])).toBeNull();
    expect(brandColour('000000', ['#ffffff', 'var(--x)'])).toBeNull();
    expect(brandColour('000000', [])).toBeNull();
  });
});
