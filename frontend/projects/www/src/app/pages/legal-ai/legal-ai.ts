import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Card, Illustration, InstanceInfo, Page, Props, Section, type AiDataPolicy, type Prop } from '@katalog/shared';

const RETENTION: Record<AiDataPolicy, string> = {
  none: "The provider's standard terms apply to what is sent.",
  no_training: 'The provider does not train on what is sent.',
  zdr: 'The provider keeps no copy after answering.',
};

/**
 * `/legal/ai`, "AI on this instance" (ai-provider design.md Decision 18): what the instance sends to a
 * language model, built from the `ai` block of GET /api/v1/instance. No api call of its own. Laid out as a band with
 * a lede and the `read` drawing, then one card per topic (ai-page-cards design.md Decisions 1–4).
 */
@Component({
  imports: [Card, Illustration, Page, Props, Section],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="AI on this instance" [lede]="lede()">
      <kt-illustration art name="read" />
      @if (!on()) {
        <kt-section heading="No AI on this instance" icon="shield" empty data-testid="ai-off">
          <p>No AI provider is configured on this instance. Nothing is sent to a language model.</p>
        </kt-section>
      } @else {
        @let a = ai()!;
        <div class="kit-cards cards">
          @if (a.local) {
            <kt-card heading="Runs on this instance" icon="database" data-testid="ai-who">
              <p>The language model runs on this instance's own infrastructure; nothing is sent to an outside AI provider.</p>
              @if (models().length) { <kt-props [items]="models()" [columns]="1" /> }
            </kt-card>
          } @else {
            <kt-card heading="Provider and models" icon="agent" data-testid="ai-who">
              <p>Requests go to <strong>{{ a.provider }}</strong>.</p>
              @if (models().length) { <kt-props [items]="models()" [columns]="1" /> }
            </kt-card>
          }
          @if (a.reviews !== 'off') {
            <kt-card heading="Platform reviews" icon="eye" data-testid="ai-reviews">
              <kt-props [items]="reviews()" [columns]="1" />
            </kt-card>
          }
          @if (a.kataChecks === 'on') {
            <kt-card heading="Kata checks" icon="kata" data-testid="ai-checks">
              <kt-props [items]="checks()" [columns]="1" />
            </kt-card>
          }
          <kt-card heading="What this instance stores" icon="database" data-testid="ai-stored">
            <p>The parsed result, the token usage and a fingerprint of the input.</p>
            <p>The prompt itself is never stored.</p>
            <p>When a model's answer cannot be used, the raw answer is kept for at most 7 days for debugging.</p>
          </kt-card>
        </div>
      }
      @if (privacy(); as url) {
        <p class="privacy" data-testid="ai-privacy">More in the instance's <a [href]="url">privacy policy</a>.</p>
      }
    </kt-page>
  `,
  styles: `
    /* At most two cards per row in the content column: they hold prose (design.md Decision 3). */
    .cards { grid-template-columns: repeat(auto-fit, minmax(min(30rem, 100%), 1fr)); }
    kt-section > p, .privacy { margin: 0; }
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
  private readonly retention = computed(() => RETENTION[this.ai()?.dataPolicy ?? 'none']);
  protected readonly privacy = computed(() => this.info.instance()?.legal.privacy || null);

  /** One sentence on what AI does here (design.md Decision 4). */
  protected readonly lede = computed(() => {
    const a = this.ai();
    if (!this.on() || !a) return 'This instance does not use a language model.';
    const parts = [
      ...(a.reviews !== 'off' ? ['submissions to review them'] : []),
      ...(a.kataChecks === 'on' ? ['katas to check them'] : []),
    ];
    return `A language model reads ${parts.join(' and ')}. It only reads: nothing is ever run.`;
  });

  /** The model per enabled task; a task without a model is left out. */
  protected readonly models = computed<Prop[]>(() => {
    const a = this.ai();
    if (!a) return [];
    return [
      ...(a.reviews !== 'off' && a.models?.review ? [{ label: 'Platform reviews', value: a.models.review, mono: true }] : []),
      ...(a.kataChecks === 'on' && a.models?.kataCheck ? [{ label: 'Kata checks', value: a.models.kataCheck, mono: true }] : []),
    ];
  });

  protected readonly reviews = computed<Prop[]>(() => [
    { label: 'When', value: this.ai()?.reviews === 'on_submit' ? 'On every submission' : 'When a learner asks for one' },
    {
      label: 'What is sent',
      value: "The submission's files, the kata's objectives, README and TEACHER, and the previous review's summary.",
    },
    { label: 'Executed', value: 'Nothing that is sent is executed: submitted code is only read, never run.' },
    { label: 'Retention', value: this.retention() },
  ]);

  protected readonly checks = computed<Prop[]>(() => [
    { label: 'What is sent', value: "The kata's text and files, private katas included." },
    { label: 'Executed', value: "Nothing that is sent is executed: the kata's files are only read, never run." },
    { label: 'Retention', value: this.retention() },
  ]);
}
