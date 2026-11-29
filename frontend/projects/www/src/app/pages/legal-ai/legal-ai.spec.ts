import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo, type Instance, type InstanceAi } from '@katalog/shared';
import { LegalAiPage } from './legal-ai';

const off: InstanceAi = { reviews: 'off', kataChecks: 'off', provider: null, models: null, dataPolicy: null, local: false };
const openRouter: InstanceAi = {
  reviews: 'on_request',
  kataChecks: 'on',
  provider: 'OpenRouter',
  models: { review: 'anthropic/claude-sonnet-5.5', kataCheck: 'anthropic/claude-haiku-5' },
  dataPolicy: 'zdr',
  local: false,
};
const local: InstanceAi = {
  reviews: 'on_submit',
  kataChecks: 'off',
  provider: 'ollama',
  models: { review: 'qwen3:4b', kataCheck: null },
  dataPolicy: 'none',
  local: true,
};

async function render(ai: InstanceAi | undefined, privacy = '') {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(InstanceInfo).instance.set({ name: 'K', legal: { imprint: '', privacy }, ai } as Instance);
  const fixture = TestBed.createComponent(LegalAiPage);
  await fixture.whenStable();
  TestBed.inject(HttpTestingController).verify();
  return fixture.nativeElement as HTMLElement;
}

/** The second-level headings in document order: one per card. */
const cards = (el: HTMLElement) => [...el.querySelectorAll('h2')].map((h) => h.textContent?.trim());
const text = (el: Element | null) => el?.textContent?.replace(/\s+/g, ' ') ?? '';

describe('LegalAiPage', () => {
  it('has the band with a lede and the decorative read drawing', async () => {
    const el = await render(openRouter);
    expect(el.querySelector('h1')?.textContent).toContain('AI on this instance');
    expect(el.querySelector('.lede')?.textContent).toBe(
      'A language model reads submissions to review them and katas to check them. It only reads: nothing is ever run.',
    );
    const art = el.querySelector('.head .art kt-illustration');
    expect(art?.getAttribute('data-name')).toBe('read');
    expect(art?.getAttribute('aria-hidden')).toBe('true');
  });

  it('off: one empty-style card saying nothing is sent', async () => {
    const el = await render(off);
    expect(cards(el)).toEqual(['No AI on this instance']);
    const card = el.querySelector('[data-testid="ai-off"]')!;
    expect(card.classList.contains('empty')).toBe(true);
    expect(text(card)).toContain('No AI provider is configured on this instance. Nothing is sent to a language model.');
    expect(el.querySelector('.lede')?.textContent).toBe('This instance does not use a language model.');
    expect(el.querySelector('kt-card')).toBeNull();
  });

  it('treats an api without the block as off', async () => {
    const el = await render(undefined);
    expect(el.querySelector('[data-testid="ai-off"]')).not.toBeNull();
  });

  it('remote provider with both features: provider, one card per feature, storage', async () => {
    const el = await render(openRouter, 'https://example.org/privacy');
    expect(cards(el)).toEqual(['Provider and models', 'Platform reviews', 'Kata checks', 'What this instance stores']);
    // h1 in the band, then only h2 (one per card), nothing deeper.
    expect(el.querySelectorAll('h1').length).toBe(1);
    expect(el.querySelector('h3, h4')).toBeNull();

    const who = text(el.querySelector('[data-testid="ai-who"]'));
    expect(who).toContain('Requests go to OpenRouter.');
    expect(who).toContain('anthropic/claude-sonnet-5.5');
    expect(who).toContain('anthropic/claude-haiku-5');

    const reviews = text(el.querySelector('[data-testid="ai-reviews"]'));
    expect(reviews).toContain('When a learner asks for one');
    expect(reviews).toContain("The submission's files, the kata's objectives, README and TEACHER");
    expect(reviews).toContain('never run');
    expect(reviews).toContain('The provider keeps no copy after answering.');

    const checks = text(el.querySelector('[data-testid="ai-checks"]'));
    expect(checks).toContain("The kata's text and files, private katas included.");
    expect(checks).toContain('never run');
    expect(checks).toContain('The provider keeps no copy after answering.');

    const stored = text(el.querySelector('[data-testid="ai-stored"]'));
    expect(stored).toContain('The prompt itself is never stored.');
    expect(stored).toContain('at most 7 days');

    expect(el.querySelector('[data-testid="ai-privacy"] a[href="https://example.org/privacy"]')).not.toBeNull();
  });

  it("local model: runs on the instance's own infrastructure, only the enabled feature's card", async () => {
    const el = await render(local);
    expect(cards(el)).toEqual(['Runs on this instance', 'Platform reviews', 'What this instance stores']);
    const who = text(el.querySelector('[data-testid="ai-who"]'));
    expect(who).toContain("The language model runs on this instance's own infrastructure");
    expect(who).toContain('qwen3:4b');
    expect(who).not.toContain('Requests go to');
    expect(text(el.querySelector('[data-testid="ai-reviews"]'))).toContain('On every submission');
    expect(text(el.querySelector('[data-testid="ai-reviews"]'))).toContain("The provider's standard terms apply");
    expect(el.querySelector('[data-testid="ai-checks"]')).toBeNull();
    expect(el.querySelector('.lede')?.textContent).toBe('A language model reads submissions to review them. It only reads: nothing is ever run.');
  });

  it('kata checks only: no review card, no review model', async () => {
    const el = await render({ ...openRouter, reviews: 'off', dataPolicy: 'no_training' });
    expect(cards(el)).toEqual(['Provider and models', 'Kata checks', 'What this instance stores']);
    expect(text(el.querySelector('[data-testid="ai-who"]'))).not.toContain('claude-sonnet');
    expect(text(el.querySelector('[data-testid="ai-checks"]'))).toContain('does not train on what is sent');
    expect(el.querySelector('.lede')?.textContent).toBe('A language model reads katas to check them. It only reads: nothing is ever run.');
  });

  it('privacy link only when the instance has a privacy page, also when off', async () => {
    expect((await render(openRouter)).querySelector('[data-testid="ai-privacy"]')).toBeNull();
    TestBed.resetTestingModule();
    expect((await render(off, '/privacy')).querySelector('[data-testid="ai-privacy"] a[href="/privacy"]')).not.toBeNull();
  });
});
