import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { TECH, techFor } from './registry';
import { TECH_TOKEN_READER, TechColours } from './tech-colours';

const TOKENS = {
  light: ['#f6f7f9', '#ffffff', '#fbfcfd', '#eceef2', '#eceef2', '#d3e4f7'],
  dark: ['#0e1116', '#161a20', '#1b2027', '#232932', '#232932', '#1d3556'],
};

function setup(read = vi.fn((mode: 'light' | 'dark') => TOKENS[mode])) {
  TestBed.configureTestingModule({ providers: [{ provide: TECH_TOKEN_READER, useValue: read }] });
  return { colours: TestBed.inject(TechColours), read };
}

describe('TechColours', () => {
  it('picks the brand colour per theme and reads each theme once', () => {
    const { colours, read } = setup();
    const go = techFor('go').entry;
    expect(colours.colour(go, 'light')).toBeNull();
    expect(colours.colour(go, 'dark')).toBe('#00ADD8');
    for (const e of TECH) {
      colours.colour(e, 'light');
      colours.colour(e, 'dark');
    }
    expect(colours.colour(techFor('rust').entry, 'light')).toBe('#000000');
    expect(read).toHaveBeenCalledTimes(2);
  });

  it('is null for glyph entries and unknown values', () => {
    const { colours } = setup();
    expect(colours.colour(techFor('java').entry, 'dark')).toBeNull();
    expect(colours.colour(techFor('cargo').entry, 'dark')).toBeNull();
  });

  it('falls back to currentColor without a stylesheet (jsdom probes read empty)', () => {
    TestBed.configureTestingModule({});
    expect(TestBed.inject(TechColours).colour(techFor('go').entry, 'dark')).toBeNull();
  });
});
