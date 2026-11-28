import { ChangeDetectionStrategy, Component, type OnInit, inject, input, signal } from '@angular/core';
import { ApiClient, ErrorAlert, Section, State, Time, type SettingsHistoryEntry } from '@katalog/shared';

/** One change rendered as text: strings as they are, everything else as JSON; null as "—". */
export function historyValue(v: unknown): string {
  if (v === null || v === undefined || v === '') return '—';
  return typeof v === 'string' ? v : JSON.stringify(v);
}

/**
 * <kt-settings-history area="ai" />: the last 20 entries of GET /api/v1/admin/instance/history for one
 * area (ai-provider design.md Decisions 8, 20), one row per changed field: time, admin, field, old → new.
 * The page calls `load()` again after each save.
 */
@Component({
  selector: 'kt-settings-history',
  imports: [ErrorAlert, Section, State, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-section heading="History" icon="clock">
      @if (loadError()) {
        <kt-error-alert [error]="loadError()" />
      } @else if (!entries()) {
        <kt-state kind="loading" />
      } @else if (!entries()!.length) {
        <p class="muted">No changes recorded yet.</p>
      } @else {
        <div class="table-scroll" tabindex="0" role="group" aria-label="History">
          <table>
            <thead><tr><th scope="col">When</th><th scope="col">Admin</th><th scope="col">Field</th><th scope="col">Change</th></tr></thead>
            <tbody>
              @for (e of entries(); track e.id) {
                @for (c of e.changes; track c.field) {
                  <tr>
                    <td><kt-time [value]="e.at" mode="datetime" /></td>
                    <td>{{ e.by ? (e.by.id ? e.by.handle : e.by.handle + ' (deleted account)') : 'deleted account' }}</td>
                    <td><code>{{ c.field }}</code></td>
                    <td class="change">{{ value(c.old) }} → {{ value(c.new) }}</td>
                  </tr>
                }
              }
            </tbody>
          </table>
        </div>
      }
    </kt-section>
  `,
  styles: `
    :host { display: contents; }
    p { margin: 0; }
    .table-scroll { max-width: 100%; overflow-x: auto; }
    table { width: 100%; border-collapse: collapse; }
    th, td { padding: var(--space-2); text-align: start; vertical-align: top; border-top: 1px solid var(--color-border); }
    thead th { border-top: 0; color: var(--color-text-muted); font-size: var(--font-size-s); font-weight: 600; }
    .change { overflow-wrap: anywhere; }
  `,
})
export class SettingsHistory implements OnInit {
  private readonly api = inject(ApiClient);
  readonly area = input.required<'ai' | 'instance'>();
  protected readonly entries = signal<SettingsHistoryEntry[] | null>(null);
  protected readonly loadError = signal<unknown>(null);
  protected readonly value = historyValue;

  ngOnInit(): void {
    void this.load();
  }

  async load(): Promise<void> {
    try {
      const r = await this.api.get<{ entries: SettingsHistoryEntry[] }>('/api/v1/admin/instance/history', { area: this.area(), limit: 20 });
      this.loadError.set(null);
      this.entries.set(r.entries);
    } catch (e) {
      this.loadError.set(e);
    }
  }
}
