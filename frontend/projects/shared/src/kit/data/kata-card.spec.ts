import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { describe, expect, it } from 'vitest';
import { Theme, type ThemeMode } from '../../theme';
import type { TechEntry } from '../tech/registry';
import { TechColours } from '../tech/tech-colours';
import { KataCard, type KataCardData } from './kata-card';

const POOL: KataCardData = {
  owner: 'katalog',
  name: 'go-worker-pool',
  title: 'Worker pool with channels',
  summary: 'Process a batch of jobs with a fixed number of goroutines.',
  languages: ['go'],
  topics: ['concurrency', 'channels'],
  difficulty: 'intermediate',
  estimatedMinutes: 60,
  latestVersion: { version: '1.0.0' },
};

@Component({ imports: [KataCard], template: `<kt-kata-card [kata]="kata()" />` })
class Host {
  readonly kata = signal<KataCardData>(POOL);
}

function render(kata: KataCardData = POOL) {
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]),
      { provide: Theme, useValue: { mode: signal<ThemeMode>('light') } },
      {
        provide: TechColours,
        useValue: {
          colour: () => null,
          accent: (e: TechEntry | undefined) => (e?.key === 'go' ? { hue: '#00add8', tint: '#e0f5fa', ink: '#087592' } : null),
        },
      },
    ],
  });
  const f = TestBed.createComponent(Host);
  f.componentInstance.kata.set(kata);
  f.detectChanges();
  return f.nativeElement.querySelector('kt-kata-card') as HTMLElement;
}

describe('kt-kata-card', () => {
  it('shows the kata with its lead technology written out and links the title to the kata page', () => {
    const card = render();
    const a = card.querySelector('h3 a')!;
    expect(a.textContent?.trim()).toBe('Worker pool with channels');
    expect(a.getAttribute('href')).toBe('/katas/katalog/go-worker-pool');
    expect(card.querySelector('.by')?.textContent).toContain('@katalog · 1.0.0');
    expect(card.querySelector('.lang')?.textContent).toBe('Go');
    expect(card.querySelector('kt-difficulty')?.textContent).toContain('Intermediate');
    expect(card.textContent).toContain('#concurrency');
    expect(card.textContent).not.toContain('#channels');
    expect(card.textContent).toContain('60 min');
    expect(card.querySelectorAll('a').length).toBe(1);
  });

  it('colours the top edge in the lead technology and stays neutral without one', () => {
    expect(render().style.getPropertyValue('--tech-hue')).toBe('#00add8');
    TestBed.resetTestingModule();
    const plain = render({ owner: 'alice', name: 'notes', title: 'Notes' });
    expect(plain.style.getPropertyValue('--tech-hue')).toBe('');
    expect(plain.querySelector('.lang')).toBeNull();
    expect(plain.querySelector('kt-tech-tile kt-icon')).not.toBeNull();
  });
});
