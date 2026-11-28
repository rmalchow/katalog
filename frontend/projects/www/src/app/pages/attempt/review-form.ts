import { ChangeDetectionStrategy, Component, ElementRef, inject, input, output, signal, type OnInit } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NonNullableFormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { Action, ApiClient, ErrorAlert, Field, UnsavedInput, type Verdict } from '@katalog/shared';

/**
 * Human review of one submission (design.md Decision 8): one row per objective, a verdict and a
 * required summary. `passed` ticks and locks every objective ("Verdict consistency").
 */
@Component({
  selector: 'kt-review-form',
  imports: [ReactiveFormsModule, Action, ErrorAlert, Field],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './review-form.html',
  styles: `
    .objectives { display: flex; flex-direction: column; gap: var(--space-3); }
    .objective { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--space-2) var(--space-4); align-items: end; }
    /* The box sits on the title's first line; the slug gets its own line and breaks only where it must. */
    .check { display: flex; gap: var(--space-2); align-items: flex-start; }
    .check input { flex: none; margin: 0.2em 0 0; }
    .slug { display: block; color: var(--color-text-muted); font-size: var(--font-size-s); font-weight: 400; overflow-wrap: anywhere; }
    @media (max-width: 40rem) { .objective { grid-template-columns: minmax(0, 1fr); } }
  `,
})
export class ReviewForm implements OnInit {
  readonly submissionId = input.required<string>();
  readonly objectives = input.required<{ id: string; title: string }[]>();
  readonly posted = output<void>();

  private readonly api = inject(ApiClient);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly fb = inject(NonNullableFormBuilder);
  protected readonly busy = signal(false);
  protected readonly error = signal<unknown>(null);

  readonly form = this.fb.group({
    verdict: this.fb.control<Verdict>('needs_work'),
    // The api trims: a summary of only spaces is missing.
    summary: ['', [Validators.required, Validators.pattern(/\S/)]],
    objectives: this.fb.array<ReturnType<ReviewForm['row']>>([]),
  });

  constructor() {
    // A started review is unsaved input (follow-agent design.md Decision 6).
    inject(UnsavedInput).track(() => this.form.dirty && !this.busy());
    this.form.controls.verdict.valueChanges.pipe(takeUntilDestroyed()).subscribe((v) => {
      for (const row of this.form.controls.objectives.controls) {
        const met = row.controls.met;
        if (v === 'passed') {
          met.setValue(true);
          met.disable();
        } else {
          met.enable();
        }
      }
    });
  }

  ngOnInit(): void {
    this.objectives().forEach(() => this.form.controls.objectives.push(this.row()));
  }

  private row() {
    return this.fb.group({ met: false, comment: '' });
  }

  async submit(): Promise<void> {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      this.host.querySelector<HTMLElement>('.ng-invalid:is(input, textarea, select)')?.focus();
      return;
    }
    const v = this.form.getRawValue(); // raw: disabled (locked) checkboxes count too
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.api.post(`/api/v1/submissions/${this.submissionId()}/reviews`, {
        reviewerKind: 'human',
        verdict: v.verdict,
        objectives: this.objectives().map((o, i) => ({
          id: o.id,
          met: v.objectives[i].met,
          ...(v.objectives[i].comment.trim() ? { comment: v.objectives[i].comment.trim() } : {}),
        })),
        summary: v.summary,
      });
      this.form.reset();
      this.posted.emit();
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
