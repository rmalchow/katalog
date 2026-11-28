import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo, type Instance, type InstanceAi } from '@katalog/shared';
import { LegalAiPage } from './legal-ai';

const off: InstanceAi = { reviews: 'off', kataChecks: 'off', provider: null, models: null, dataPolicy: null, local: false };

async function render(ai: InstanceAi | undefined, privacy = '') {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(InstanceInfo).instance.set({ name: 'K', legal: { imprint: '', privacy }, ai } as Instance);
  const fixture = TestBed.createComponent(LegalAiPage);
  await fixture.whenStable();
  TestBed.inject(HttpTestingController).verify();
  return fixture.nativeElement as HTMLElement;
}

describe('LegalAiPage', () => {
  it('says nothing is sent when no provider is configured', async () => {
    const el = await render(off);
    expect(el.querySelector('h1')?.textContent).toContain('AI on this instance');
    expect(el.textContent).toContain('No AI provider is configured on this instance. Nothing is sent to a language model.');
    expect(el.querySelector('h2')).toBeNull();
  });

  it('treats an api without the block as off', async () => {
    const el = await render(undefined);
    expect(el.querySelector('[data-testid="ai-off"]')).not.toBeNull();
  });

  it('names OpenRouter and the review model, what is sent, and zero retention', async () => {
    const el = await render(
      {
        reviews: 'on_request',
        kataChecks: 'off',
        provider: 'OpenRouter',
        models: { review: 'anthropic/claude-sonnet-5.5', kataCheck: null },
        dataPolicy: 'zdr',
        local: false,
      },
      'https://example.org/privacy',
    );
    expect(el.textContent).toContain('OpenRouter');
    expect(el.textContent).toContain('anthropic/claude-sonnet-5.5');
    expect(el.querySelector('[data-testid="ai-reviews"]')?.textContent).toContain("submission's files");
    expect(el.querySelector('[data-testid="ai-checks"]')).toBeNull();
    expect(el.querySelector('[data-testid="ai-retention"]')?.textContent).toContain('keeps no copy after answering');
    expect(el.textContent).toContain('never run');
    expect(el.textContent).toContain('never stored');
    expect(el.querySelector('a[href="https://example.org/privacy"]')).not.toBeNull();
  });

  it("says a local model runs on the instance's own infrastructure", async () => {
    const el = await render({
      reviews: 'on_request',
      kataChecks: 'on',
      provider: 'ollama',
      models: { review: 'qwen3:4b', kataCheck: 'qwen3:4b' },
      dataPolicy: 'none',
      local: true,
    });
    expect(el.textContent).toContain("runs on this instance's own infrastructure");
    expect(el.querySelector('[data-testid="ai-checks"]')?.textContent).toContain('private katas included');
  });
});
