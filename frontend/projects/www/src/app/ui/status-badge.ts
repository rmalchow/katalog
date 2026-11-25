import { Component, computed, input } from '@angular/core';
import type { AttemptStatus } from '@katalog/shared';

/** Attempt status labels, design.md Decision 8. */
export const statusLabels: Record<AttemptStatus, string> = {
  in_progress: 'in progress',
  submitted: 'submitted, waiting for review',
  needs_corrections: 'needs corrections',
  passed: 'passed',
};

@Component({
  selector: 'kt-status-badge',
  template: `<span class="badge" [class.ok]="status() === 'passed'" [class.danger]="status() === 'needs_corrections'">{{ label() }}</span>`,
})
export class StatusBadge {
  readonly status = input.required<AttemptStatus>();
  protected readonly label = computed(() => statusLabels[this.status()] ?? this.status());
}
