import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { NonNullableFormBuilder, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import {
  ApiClient,
  Badge,
  FilterBar,
  Icon,
  List,
  type ListState,
  Notice,
  Page,
  Row,
  SearchInput,
  Session,
  Toggle,
  type KataSummary,
  type QueryParams,
  type SearchResponse,
} from '@katalog/shared';

/** Search parameters kept in the URL (design.md Decision 8), in form order. */
const textKeys = ['q', 'language', 'tool', 'topic', 'difficulty', 'maxMinutes', 'owner'] as const;

/** `/katas`: the URL query is the search state; the form only navigates. */
@Component({
  selector: 'kt-katas-page',
  imports: [ReactiveFormsModule, Badge, FilterBar, Icon, List, Notice, Page, Row, SearchInput, Toggle],
  templateUrl: './katas.html',
  styles: `
    input.compact { width: 8rem; }
    .semantic-off { margin-top: var(--space-2); }
  `,
})
export class KatasPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  protected readonly session = inject(Session);

  readonly q = input<string>();
  readonly language = input<string>();
  readonly tool = input<string>();
  readonly topic = input<string>();
  readonly difficulty = input<string>();
  readonly maxMinutes = input<string>();
  readonly owner = input<string>();
  readonly forMe = input<string>();

  protected readonly form = inject(NonNullableFormBuilder).group({
    q: '',
    language: '',
    tool: '',
    topic: '',
    difficulty: '',
    maxMinutes: '',
    owner: '',
    forMe: false,
  });

  protected readonly response = signal<SearchResponse | null>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly loading = signal(true);

  /** The api parameters for the current URL; `forMe` only when signed in. */
  private readonly params = computed(() => {
    const p: QueryParams = {};
    for (const k of textKeys) {
      const v = this[k]()?.trim();
      if (v) p[k] = v;
    }
    if (this.forMe() === 'true' && this.session.me()) p['forMe'] = 'true';
    return p;
  });

  protected readonly state = computed<ListState>(() =>
    this.response() ? 'ready' : this.error() ? 'error' : 'loading');
  /** Any search parameter in the URL: the filter bar offers "Clear". */
  protected readonly active = computed(() => Object.keys(this.params()).length > 0);
  /** The fixed choices, plus the URL's value when it is another one. */
  protected readonly minuteOptions = computed(() => {
    const m = this.params()['maxMinutes'];
    const opts = ['15', '30', '60', '120'];
    return m && !opts.includes(String(m)) ? [...opts, String(m)].sort((a, b) => +a - +b) : opts;
  });

  private seq = 0;

  constructor() {
    effect(() => {
      const p = this.params();
      this.form.reset({
        q: '', language: '', tool: '', topic: '', difficulty: '', maxMinutes: '', owner: '',
        ...(p as Record<string, string>),
        forMe: p['forMe'] === 'true',
      });
      void this.search(p);
    });
  }

  private async search(p: QueryParams): Promise<void> {
    const n = ++this.seq;
    this.loading.set(true);
    try {
      // ponytail: one endpoint for browsing and searching, ceiling the first 50 results and no
      // paging (the search api has none). Upgrade path: with no query or filter, page through
      // GET /api/v1/katas?after= instead.
      const res = await this.api.get<SearchResponse>('/api/v1/search/katas', { ...p, limit: 50 });
      if (n !== this.seq) return;
      this.response.set(res);
      this.error.set(null);
    } catch (e) {
      if (n !== this.seq) return;
      this.response.set(null);
      this.error.set(e);
    } finally {
      if (n === this.seq) this.loading.set(false);
    }
  }

  /** "go · concurrency · beginner · MIT" (minutes stand at the row's end); none without a version. */
  protected facts(k: KataSummary): string {
    const parts = [...(k.languages ?? []), ...(k.topics ?? []), k.difficulty, k.license];
    return parts.filter(Boolean).join(' · ');
  }

  protected retry(): void {
    void this.search(this.params());
  }

  protected clear(): void {
    void this.router.navigate(['/katas']);
  }

  protected submit(): void {
    const v = this.form.getRawValue();
    const queryParams: Record<string, string> = {};
    for (const k of textKeys) {
      const s = String(v[k] ?? '').trim(); // type=number inputs yield numbers or null
      if (s) queryParams[k] = s;
    }
    if (v.forMe && this.session.me()) queryParams['forMe'] = 'true';
    void this.router.navigate(['/katas'], { queryParams });
  }
}
