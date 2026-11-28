import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { ILLUSTRATION_NAMES, Illustration } from './illustration';

async function render(name: string): Promise<HTMLElement> {
  const fixture = TestBed.createComponent(Illustration);
  fixture.componentRef.setInput('name', name);
  await fixture.whenStable();
  return fixture.nativeElement;
}

describe('Illustration', () => {
  it.each(ILLUSTRATION_NAMES)('%s is a decorative inline SVG that follows the style rule', async (name) => {
    const el = await render(name);
    expect(el.getAttribute('aria-hidden')).toBe('true');
    expect(el.getAttribute('data-name')).toBe(name);
    const svg = el.querySelector('svg')!;
    expect(svg.getAttribute('aria-hidden')).toBe('true');
    expect(svg.getAttribute('viewBox')).toMatch(/^0 0 \d+ \d+$/);
    // Colours come from classes bound to tokens, never from literal values in the drawing.
    expect(svg.outerHTML).not.toMatch(/#[0-9a-f]{3,6}\b|rgb\(|\b(fill|stroke)="(?!none)/i);
    // Every shape is a line shape; at most one accent colour per drawing.
    const shapes = [...svg.querySelectorAll('path, rect, circle')];
    expect(shapes.length).toBeGreaterThan(3);
    for (const s of shapes) expect(s.classList.contains('ln') || s.classList.contains('dot')).toBe(true);
    const accents = new Set(shapes.flatMap((s) => [...s.classList].filter((c) => c.startsWith('a-'))));
    expect(accents.size).toBeLessThanOrEqual(1);
  });
});
