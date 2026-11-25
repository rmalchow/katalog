import { DatePipe } from '@angular/common';
import { Component, effect, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';
import { ApiClient, CopyCommand, ErrorAlert, type Repository } from '@katalog/shared';

const PAGE = 50;

/** Read-only repository list; filters live in the URL query (?kind=&owner=&q=). */
@Component({
  selector: 'kt-repositories-page',
  imports: [DatePipe, CopyCommand, ErrorAlert],
  template: `
    <h1>Repositories</h1>
    <form (submit)="apply($event, k.value, o.value, n.value)" class="stack">
      <label>Kind
        <select #k [value]="kind() ?? ''">
          <option value="">all</option>
          @for (x of kinds; track x) {
            <option [value]="x" [selected]="x === kind()">{{ x }}</option>
          }
        </select>
      </label>
      <label>Owner <input #o [value]="owner() ?? ''" /></label>
      <label>Name <input #n [value]="q() ?? ''" /></label>
      <button>Filter</button>
    </form>
    <p class="muted">Workspaces are private and not listed.</p>
    <kt-error-alert [error]="error()" />
    @if (items().length) {
      <table class="dense">
        <thead><tr><th>Owner</th><th>Name</th><th>Kind</th><th>Visibility</th><th>Created</th><th>Clone URL</th></tr></thead>
        <tbody>
          @for (r of items(); track r.id) {
            <tr>
              <td>{{ r.owner }}</td>
              <td>{{ r.name }}</td>
              <td>{{ r.kind }}</td>
              <td>{{ r.visibility }}</td>
              <td>{{ r.createdAt | date: 'yyyy-MM-dd' }}</td>
              <td><kt-copy-command [command]="r.cloneUrl" /></td>
            </tr>
          }
        </tbody>
      </table>
      @if (more()) {
        <p><button type="button" class="secondary" (click)="loadMore()">Load more</button></p>
      }
    } @else if (loaded()) {
      <p class="muted">No repositories match.</p>
    }
  `,
})
export class RepositoriesPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  readonly kind = input<string>();
  readonly owner = input<string>();
  readonly q = input<string>();
  protected readonly kinds = ['kata', 'attempt', 'persona', 'agent'];
  protected readonly items = signal<Repository[]>([]);
  protected readonly more = signal(false);
  protected readonly loaded = signal(false);
  protected readonly error = signal<unknown>(null);

  constructor() {
    effect(() => void this.fetch(this.kind(), this.owner(), this.q(), null));
  }

  private async fetch(kind?: string, owner?: string, q?: string, after: string | null = null): Promise<void> {
    const params: Record<string, string | number> = { limit: PAGE };
    if (kind) params['kind'] = kind;
    if (owner) params['owner'] = owner;
    if (q) params['q'] = q;
    if (after) params['after'] = after;
    this.error.set(null);
    try {
      const { repositories } = await this.api.get<{ repositories: Repository[] }>('/api/v1/admin/repositories', params);
      this.items.update((cur) => (after ? [...cur, ...repositories] : repositories));
      this.more.set(repositories.length === PAGE);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(e);
    }
  }

  protected loadMore(): Promise<void> {
    return this.fetch(this.kind(), this.owner(), this.q(), this.items().at(-1)?.id ?? null);
  }

  protected apply(ev: Event, kind: string, owner: string, q: string): void {
    ev.preventDefault();
    void this.router.navigate([], {
      queryParams: { kind: kind || null, owner: owner.trim() || null, q: q.trim() || null },
    });
  }
}
