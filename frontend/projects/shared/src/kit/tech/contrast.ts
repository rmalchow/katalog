/** `#rgb` or `#rrggbb` (any case, surrounding space allowed) → [r, g, b] in 0–255; null otherwise. */
export function parseHex(hex: string): [number, number, number] | null {
  const m = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(hex.trim());
  if (!m) return null;
  const h = m[1].length === 3 ? [...m[1]].map((c) => c + c).join('') : m[1];
  return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16)) as [number, number, number];
}

function luminance([r, g, b]: [number, number, number]): number {
  const lin = (c: number) => {
    const s = c / 255;
    return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

/** WCAG 2.x contrast ratio of two hex colours, 1 to 21; NaN when either does not parse. */
export function contrastRatio(a: string, b: string): number {
  const pa = parseHex(a);
  const pb = parseHex(b);
  if (!pa || !pb) return NaN;
  const [hi, lo] = [luminance(pa), luminance(pb)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

/**
 * The brand colour (`#` + hex as given) when it reaches 3:1 against every background, else null
 * (draw in currentColor). Also null when there is no background or any of them does not parse,
 * so an unexpected token value fails safe (tech-icons design.md Decision 6).
 */
export function brandColour(hex: string, backgrounds: readonly string[]): string | null {
  const colour = hex.startsWith('#') ? hex : `#${hex}`;
  if (!parseHex(colour) || backgrounds.length === 0) return null;
  return backgrounds.every((bg) => contrastRatio(colour, bg) >= 3) ? colour : null;
}
