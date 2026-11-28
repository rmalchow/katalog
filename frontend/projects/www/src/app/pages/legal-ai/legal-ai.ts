import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { InstanceInfo, Page, type AiDataPolicy } from '@katalog/shared';

const RETENTION: Record<AiDataPolicy, string> = {
  none: "The provider's standard terms apply to what is sent.",
  no_training: 'The provider does not train on what is sent.',
  zdr: 'The provider keeps no copy after answering.',
};

/**
 * `/legal/ai`, "AI on this instance" (ai-provider design.md Decision 18): what the instance sends to a
 * language model, built from the `ai` block of GET /api/v1/instance. No api call of its own.
 */
@Component({
  imports: [Page],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="AI on this instance">
      @if (!on()) {
        <p data-testid="ai-off">No AI provider is configured on this instance. Nothing is sent to a language model.</p>
      } @else {
        @let a = ai()!;
        <h2>Who</h2>
        @if (a.local) {
          <p>The language model runs on this instance's own infrastructure; nothing is sent to an outside AI provider.</p>
        } @else {
          <p>Requests go to <strong>{{ a.provider }}</strong>.</p>
        }
        <ul>
          @if (a.reviews !== 'off' && a.models?.review) { <li>Platform reviews: <code>{{ a.models!.review }}</code></li> }
          @if (a.kataChecks === 'on' && a.models?.kataCheck) { <li>Kata checks: <code>{{ a.models!.kataCheck }}</code></li> }
        </ul>

        <h2>What is sent</h2>
        <ul>
          @if (a.reviews !== 'off') {
            <li data-testid="ai-reviews">
              Platform reviews ({{ a.reviews === 'on_submit' ? 'on every submission' : 'when a learner asks for one' }}): the
              submission's files, the kata's objectives, README and TEACHER, and the previous review's summary.
            </li>
          }
          @if (a.kataChecks === 'on') {
            <li data-testid="ai-checks">Kata checks: the kata's text and files, private katas included.</li>
          }
        </ul>
        <p>Nothing that is sent is executed: submitted code is only read, never run.</p>

        <h2>Retention</h2>
        <p data-testid="ai-retention">{{ retention() }}</p>

        <h2>What this instance stores</h2>
        <p>
          The parsed result, the token usage and a fingerprint of the input. The prompt itself is never stored. When a
          model's answer cannot be used, the raw answer is kept for at most 7 days for debugging.
        </p>
      }
      @if (privacy(); as url) {
        <p>More in the instance's <a [href]="url">privacy policy</a>.</p>
      }
    </kt-page>
  `,
  styles: `
    h2 { margin: var(--space-4) 0 var(--space-2); font-size: var(--font-size-l); }
    p, ul { margin: 0 0 var(--space-3); max-width: 68ch; }
  `,
})
export class LegalAiPage {
  private readonly info = inject(InstanceInfo);
  protected readonly ai = computed(() => this.info.instance()?.ai ?? null);
  /** Off without a block (an older api) or when neither feature is on. */
  protected readonly on = computed(() => {
    const a = this.ai();
    return !!a && (a.reviews !== 'off' || a.kataChecks === 'on');
  });
  protected readonly retention = computed(() => RETENTION[this.ai()?.dataPolicy ?? 'none']);
  protected readonly privacy = computed(() => this.info.instance()?.legal.privacy || null);
}
