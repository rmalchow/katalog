import { describe, expect, it } from 'vitest';
import { ICONS } from '../icons';
import { TECH, leadTech, techFor } from './registry';

/** Logo licences that allow use with attribution in any context (design.md Decision 3). */
const ALLOWED = ['CC0-1.0', 'MIT', 'BSD-3-Clause', 'Apache-2.0', 'Unlicense', 'CC-BY-3.0', 'CC-BY-4.0', 'CC-BY-SA-2.5', 'CC-BY-SA-3.0', 'CC-BY-SA-4.0'];

describe('tech registry', () => {
  it('has 103 entries: 95 Simple Icons logos, 2 vendored artworks and 6 glyphs', () => {
    expect(TECH.length).toBe(103);
    expect(TECH.filter((e) => e.brand).length).toBe(95);
    expect(TECH.filter((e) => e.art).map((e) => e.key)).toEqual(['go', 'java']);
    expect(TECH.filter((e) => e.glyph).length).toBe(6);
  });

  it('gives every entry exactly one of brand, art and glyph, glyphs from the kit', () => {
    for (const e of TECH) {
      expect([e.brand, e.art, e.glyph].filter(Boolean).length, e.key).toBe(1);
      if (e.glyph) expect(ICONS[e.glyph], e.key).toBeDefined();
    }
  });

  it('keeps keys and aliases lowercase and unique, no alias equal to another key', () => {
    const seen = new Set<string>();
    for (const e of TECH) {
      for (const n of [e.key, ...(e.aliases ?? [])]) {
        expect(n, n).toBe(n.toLowerCase());
        expect(seen.has(n), `${n} appears twice`).toBe(false);
        seen.add(n);
      }
    }
  });

  it('ships only logos whose licence is absent or allowed', () => {
    for (const e of TECH) {
      const type = e.brand?.license?.type;
      if (type !== undefined) expect(ALLOWED, `${e.key}: ${type}`).toContain(type);
      for (const l of e.art?.licenses ?? []) expect(ALLOWED, `${e.key}: ${l.type}`).toContain(l.type);
      if (e.art) expect(e.art.licenses.length, e.key).toBeGreaterThan(0);
    }
  });

  it.each([
    ['go', 'go', 'Go', true],
    ['golang', 'go', 'Go', true],
    ['Go', 'go', 'Go', true],
    [' postgres ', 'postgresql', 'PostgreSQL', true],
    ['k8s', 'kubernetes', 'Kubernetes', true],
    ['c++', 'cpp', 'C++', true],
    ['yml', 'yaml', 'YAML', true],
    ['HCL', 'hcl', 'HCL', true],
    ['tf', 'terraform', 'Terraform', true],
    ['cargo', 'cargo', 'cargo', false],
    ['Elm-UI', 'elm-ui', 'Elm-UI', false],
  ])('techFor(%j) is %s "%s"', (value, key, label, known) => {
    const t = techFor(value);
    expect([t.key, t.label, t.known]).toEqual([key, label, known]);
    expect(!!t.entry).toBe(known);
  });

  it('leads with the first language, else the first tool, else null', () => {
    expect(leadTech({ languages: ['rust', 'go'], tools: ['cargo'] })).toBe('rust');
    expect(leadTech({ languages: [], tools: ['docker', 'postgres'] })).toBe('docker');
    expect(leadTech({ tools: ['docker'] })).toBe('docker');
    expect(leadTech({ languages: [], tools: [] })).toBeNull();
    expect(leadTech({})).toBeNull();
    expect(leadTech(undefined)).toBeNull();
  });
});
