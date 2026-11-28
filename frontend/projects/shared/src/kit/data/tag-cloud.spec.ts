import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { beforeEach, describe, expect, it } from 'vitest';
import { type Tag, type TagCategory, TagCloud } from './tag-cloud';

const CATS: TagCategory[] = [
  { key: 'language', label: 'Languages and tools', kind: 'language' },
  { key: 'topic', label: 'Topics', kind: 'topic' },
  { key: 'difficulty', label: 'Difficulty', kind: 'difficulty' },
];

@Component({
  imports: [TagCloud],
  template: `<kt-tag-cloud [categories]="cats" [tags]="tags()" />`,
})
class Host {
  readonly cats = CATS;
  readonly tags = signal<Tag[]>([
    { category: 'language', label: 'TypeScript', tech: 'typescript', count: 1, link: '/katas', query: { language: 'typescript' } },
    { category: 'language', label: 'Docker', tech: 'docker', kind: 'tool', count: 1, link: '/katas', query: { tool: 'docker' } },
    { category: 'difficulty', label: 'Intermediate', count: 20, link: '/katas', query: { difficulty: 'intermediate' } },
    { category: 'topic', label: 'concurrency', prefix: '#', count: 3, link: '/katas', query: { topic: 'concurrency' } },
    { category: 'language', label: 'Go', tech: 'go', count: 20, link: '/katas', query: { language: 'go' } },
    { category: 'topic', label: 'channels', prefix: '#', count: 2 },
  ]);
}

async function cloud() {
  const f = TestBed.createComponent(Host);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const items = () => [...el.querySelectorAll<HTMLElement>('.cloud > li')];
  const names = () => items().map((li) => li.querySelector('.visually-hidden')!.textContent!.trim());
  const tag = (name: string) => items().find((li) => li.querySelector('.visually-hidden')!.textContent!.trim() === name)!;
  return { f, el, items, names, tag };
}

describe('TagCloud', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideRouter([])] }));

  it('orders by count descending, ties by category order, then input order', async () => {
    const { names } = await cloud();
    expect(names()).toEqual([
      'Go, language, 20 katas',
      'Intermediate, difficulty, 20 katas',
      'concurrency, topic, 3 katas',
      'channels, topic, 2 katas',
      'TypeScript, language, 1 kata',
      'Docker, tool, 1 kata',
    ]);
  });

  it('draws every tag the same size, whatever its count', async () => {
    const { tag } = await cloud();
    expect(getComputedStyle(tag('Go, language, 20 katas')).fontSize).toBe(getComputedStyle(tag('TypeScript, language, 1 kata')).fontSize);
    expect(tag('Go, language, 20 katas').dataset['step']).toBeUndefined();
  });

  it('colours by category with --chart-1…3 and shows a legend of the categories in use', async () => {
    const { f, el, tag } = await cloud();
    expect(tag('Go, language, 20 katas').style.getPropertyValue('--tag-color')).toBe('var(--chart-1)');
    expect(tag('Docker, tool, 1 kata').style.getPropertyValue('--tag-color')).toBe('var(--chart-1)');
    expect(tag('channels, topic, 2 katas').style.getPropertyValue('--tag-color')).toBe('var(--chart-2)');
    expect(tag('Intermediate, difficulty, 20 katas').style.getPropertyValue('--tag-color')).toBe('var(--chart-3)');
    const legend = () => [...el.querySelectorAll('.legend li')].map((li) => li.textContent!.trim());
    expect(legend()).toEqual(['Languages and tools', 'Topics', 'Difficulty']);
    f.componentInstance.tags.update((t) => t.filter((x) => x.category !== 'difficulty'));
    await f.whenStable();
    expect(legend()).toEqual(['Languages and tools', 'Topics']);
  });

  it('links to the filtered catalogue, names the link and hides the visible face; no link means plain text', async () => {
    const { tag } = await cloud();
    const go = tag('Go, language, 20 katas').querySelector('a')!;
    expect(go.getAttribute('href')).toBe('/katas?language=go');
    expect(tag('Docker, tool, 1 kata').querySelector('a')!.getAttribute('href')).toBe('/katas?tool=docker');
    expect(go.querySelector('.face')!.getAttribute('aria-hidden')).toBe('true');
    expect(go.querySelector('kt-tech-icon[data-tech="go"]')).toBeTruthy();
    expect(go.querySelector('.face')!.textContent!.replace(/\s+/g, ' ').trim()).toBe('Go20');
    const channels = tag('channels, topic, 2 katas');
    expect(channels.querySelector('a')).toBeNull();
    expect(channels.querySelector('.face')!.textContent!.trim()).toBe('#channels2');
  });
});
