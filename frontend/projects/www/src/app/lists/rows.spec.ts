import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import type { Attempt, KataSummary } from '@katalog/shared';
import { AttemptRow } from './attempt-row';
import { KataRow } from './kata-row';

const ago = (ms: number) => new Date(Date.now() - ms).toISOString();

const kata = (over: Partial<KataSummary> = {}): KataSummary => ({
  id: 'k1', owner: 'alice', name: 'go-worker-pool', draft: false,
  title: 'Worker pool with channels',
  summary: 'Fan work out to N goroutines and collect results without leaking them.',
  languages: ['go'], tools: ['docker'], topics: ['concurrency', 'channels'],
  difficulty: 'intermediate', estimatedMinutes: 45, stars: 12,
  latestVersion: { version: 'v1.2.0', commit: 'c', publishedAt: ago(3 * 86400_000) },
  stats: { attemptsStarted: 47, attemptsPassed: 19 },
  ...over,
});

@Component({
  imports: [KataRow, AttemptRow],
  template: `
    @if (attempt) { <ul><li ktAttemptRow [attempt]="attempt"></li></ul> }
    @else { <ul><li ktKataRow [kata]="kata" [owner]="owner" [mine]="mine"></li></ul> }
  `,
})
class Host {
  kata: KataSummary = kata();
  attempt: Attempt | null = null;
  owner = true;
  mine = false;
}

function render(set: Partial<Host>, width?: string) {
  TestBed.configureTestingModule({ providers: [provideRouter([])] });
  const f = TestBed.createComponent(Host);
  Object.assign(f.componentInstance, set);
  f.detectChanges();
  const el = f.nativeElement as HTMLElement;
  if (width) el.style.width = width;
  return el;
}
const text = (el: HTMLElement) => el.textContent!.replace(/\s+/g, ' ');

describe('kt-kata-row', () => {
  it('full catalogue row', () => {
    const el = render({});
    const t = text(el);
    expect(el.querySelector('a.title')?.getAttribute('href')).toBe('/katas/alice/go-worker-pool');
    expect(el.querySelector('a.title')?.textContent).toBe('Worker pool with channels');
    expect(el.querySelector('.owner a')?.getAttribute('href')).toBe('/alice');
    expect(t).toContain('@alice');
    expect(t).toContain('v1.2.0 · published 3 days ago');
    expect(t).toContain('Fan work out');
    expect(t).toContain('Go'); // tech name beside the icon
    expect(t).toContain('Docker');
    expect(t).toContain('#concurrency');
    expect(t).toContain('Intermediate');
    expect(el.querySelector('kt-difficulty')?.getAttribute('data-level')).toBe('intermediate');
    expect(t).toContain('45 min');
    expect(t).toContain('47 started');
    expect(t).toContain('19 passed');
  });

  it('leads with a tile of the first language, else the first tool, else the kata glyph', () => {
    expect(render({}).querySelector('.media kt-tech-tile')?.getAttribute('data-tech')).toBe('go');
    TestBed.resetTestingModule();
    expect(render({ kata: kata({ languages: [], tools: ['docker'] }) }).querySelector('.media kt-tech-tile')?.getAttribute('data-tech')).toBe('docker');
    TestBed.resetTestingModule();
    const none = render({ kata: kata({ languages: [], tools: [] }) }).querySelector('.media kt-tech-tile')!;
    expect(none.getAttribute('data-tech')).toBeNull();
    expect(none.querySelector('kt-icon[data-icon="kata"]')).toBeTruthy();
  });

  it('untitled kata shows its name', () => {
    expect(render({ kata: kata({ title: '' }) }).querySelector('a.title')?.textContent).toBe('go-worker-pool');
  });

  it('draft: no counts, "Draft · not published"', () => {
    const t = text(render({ kata: kata({ draft: true, latestVersion: null, stats: undefined, stars: undefined }), mine: true }));
    expect(t).toContain('Draft · not published');
    expect(t).not.toContain('started');
    expect(t).not.toContain('star');
    expect(t).toContain('Draft'); // the badge
  });

  it('platform owner is not linked', () => {
    const el = render({ kata: kata({ owner: 'katalog' }) });
    expect(el.querySelector('.owner a')).toBeNull();
    expect(text(el)).toContain('@katalog');
  });

  it('owner can be hidden', () => {
    const el = render({ owner: false });
    expect(el.querySelector('.owner')).toBeNull();
    expect(text(el)).not.toContain('@alice');
  });

  it('stars and +N have text alternatives', () => {
    const el = render({ kata: kata({ stars: 1, languages: ['go', 'python'], tools: ['docker'], topics: ['a', 'b'] }) });
    expect(el.querySelector('.visually-hidden')?.textContent).toBe('1 star');
    const more = el.querySelector('[aria-label^="and "]')!;
    expect(more.textContent).toBe('+1');
    expect(more.getAttribute('aria-label')).toBe('and 1 more: #b');
  });

  it('plural stars', () => {
    expect(text(render({ kata: kata({ stars: 12 }) }))).toContain('12 stars');
  });

  it('shows the review requests link on My katas', () => {
    const el = render({ kata: kata({ stats: { attemptsStarted: 1, attemptsPassed: 0, openReviewRequests: 1 } }), mine: true });
    const a = [...el.querySelectorAll('a')].find((x) => x.textContent === '1 review request')!;
    expect(a.getAttribute('href')).toBe('/katas/alice/go-worker-pool/reviews');
  });

  it('owner link follows the title link in tab order', () => {
    const links = [...render({}).querySelectorAll('a')];
    expect(links[0].classList.contains('title')).toBe(true);
    expect(links[1].getAttribute('href')).toBe('/alice');
    expect(links.every((a) => a.tabIndex >= 0)).toBe(true);
  });

  it('long title and six tags stay inside a phone-wide row', () => {
    const el = render(
      { kata: kata({ title: 'x'.repeat(60), languages: ['go', 'python', 'rust'], tools: ['docker', 'git'], topics: ['one', 'two'] }) },
      '358px',
    );
    document.body.append(el);
    try {
      const li = el.querySelector('li')!;
      expect(li.scrollWidth).toBeLessThanOrEqual(li.clientWidth);
    } finally {
      el.remove();
    }
  });
});

describe('kt-attempt-row', () => {
  const attempt: Attempt = {
    id: 'a1', learner: 'bob', version: 'v1.1.0', name: 'n', branch: 'b', cloneUrl: '', status: 'in_progress',
    progress: { met: 2, total: 5 }, startedAt: ago(5 * 3600_000), lastActivityAt: ago(2 * 3600_000), passedAt: null, submissionCount: 1,
    kata: { owner: 'alice', name: 'go-worker-pool', title: 'Worker pool with channels', summary: 'Fan work out.', languages: ['go'], topics: ['concurrency'], difficulty: 'intermediate', estimatedMinutes: 45 },
  } as Attempt;

  it('links the attempt and shows status, progress, version, activity; no version line or counts', () => {
    const el = render({ attempt });
    const t = text(el);
    expect(el.querySelector('a.title')?.getAttribute('href')).toBe('/attempts/a1');
    expect(el.querySelector('[role=progressbar]')?.getAttribute('aria-valuetext')).toBe('2 of 5');
    expect(t).toContain('2 of 5 met');
    expect(t).toContain('v1.1.0');
    expect(t).toContain('2 hours ago');
    expect(t).toContain('@alice');
    expect(t).not.toContain('published');
    expect(t).not.toContain('started');
    expect(t).toContain('45 min');
  });

  it('labels nothing met with a hint instead of an empty bar (review-on-submit Decision 10)', () => {
    const fresh = render({ attempt: { ...attempt, progress: { met: 0, total: 3 }, submissionCount: 0 } });
    expect(text(fresh)).toContain('0 of 3 met');
    expect(fresh.querySelector('[data-testid="objectives-progress-hint"]')?.textContent).toContain('submit to get a review');
    expect(fresh.querySelector('[role=progressbar]')).toBeNull();
    TestBed.resetTestingModule();
    const waiting = render({ attempt: { ...attempt, progress: { met: 0, total: 3 }, status: 'submitted' } });
    expect(waiting.querySelector('[data-testid="objectives-progress-hint"]')?.textContent).toContain('not reviewed yet');
    TestBed.resetTestingModule();
    const corrections = render({ attempt: { ...attempt, progress: { met: 0, total: 3 }, status: 'needs_corrections' } });
    expect(corrections.querySelector('[role=progressbar]')?.getAttribute('aria-valuetext')).toBe('0 of 3');
  });

  it('marks an open attempt in ember, a passed one not (colour-accents)', () => {
    const open = render({ attempt }).querySelector('li')!;
    expect(open.classList.contains('open')).toBe(true);
    expect(open.querySelector('kt-progress')?.getAttribute('data-tone')).toBe('ember');
    TestBed.resetTestingModule();
    const passed = render({ attempt: { ...attempt, status: 'passed' } }).querySelector('li')!;
    expect(passed.classList.contains('open')).toBe(false);
    expect(passed.querySelector('kt-progress')?.getAttribute('data-tone')).toBe('primary');
  });

  it('leads with the tile of the kata\'s first language', () => {
    expect(render({ attempt }).querySelector('.media kt-tech-tile')?.getAttribute('data-tech')).toBe('go');
  });
});
