import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  Action,
  Prose,
  ApiClient,
  ApiError,
  ATTEMPT_STATUS,
  Badge,
  CopyCommand,
  type Crumb,
  ErrorAlert,
  Icon,
  List,
  NotFound,
  Page,
  type Prop,
  Props,
  Row,
  Section,
  Session,
  State,
  Status,
  TechPill,
  Time,
  type Attempt,
  type AttemptDetail,
  type Kata,
  type KataAttempts,
  type KataVersion,
  type KataVersionItem,
  type PersonaDetail,
} from '@katalog/shared';
import { renderMarkdown } from '@katalog/shared/markdown';
import { PageTitle } from '../../title-strategy';

/** The suggested persona: `ref` as written in the manifest, `title` once the lookup found it. */
interface PersonaHint {
  ref: string;
  owner: string;
  name: string;
  title?: string;
}

/** `/katas/:owner/:name[?version=]`, design.md Decision 8. */
@Component({
  selector: 'kt-kata-page',
  imports: [RouterLink, Action, Prose, Badge, CopyCommand, ErrorAlert, Icon, List, NotFound, Page, Props, Row, Section, State, Status, TechPill, Time],
  templateUrl: './kata.html',
  styles: `
    .meta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .wrap { white-space: normal; }
    .check { display: flex; align-items: baseline; gap: var(--space-1); }
    p { margin: 0; }
    .prereqs { margin-top: var(--space-3); }
    .prereqs-label { font-size: var(--font-size-s); color: var(--color-text-muted); }
    .prereqs ul { margin: var(--space-1) 0 0; padding-left: var(--space-5); overflow-wrap: anywhere; }
  `,
})
export class KataPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly pageTitle = inject(PageTitle);
  private readonly session = inject(Session);

  readonly owner = input.required<string>();
  readonly name = input.required<string>();
  readonly version = input<string>();

  protected readonly kata = signal<Kata | null>(null);
  protected readonly versions = signal<KataVersionItem[]>([]);
  protected readonly notFound = signal(false);
  protected readonly error = signal<unknown>(null);

  protected readonly content = signal<KataVersion | null>(null);
  protected readonly contentError = signal<unknown>(null);
  protected readonly counts = signal<KataAttempts | null>(null);
  protected readonly mine = signal<Attempt[]>([]);
  protected readonly persona = signal<PersonaHint | null>(null);

  protected readonly starting = signal(false);
  protected readonly startError = signal<unknown>(null);
  protected readonly ATTEMPT_STATUS = ATTEMPT_STATUS;

  protected readonly signedIn = computed(() => !!this.session.me());
  protected readonly latest = computed(() => this.kata()?.latestVersion?.version ?? null);
  /** The version shown: `?version=` or the latest. */
  protected readonly selected = computed(() => this.version() || this.latest());
  protected readonly selectedItem = computed(() => this.versions().find((v) => v.version === this.selected()));
  /** Version content when loaded (version-specific), else the public metadata. */
  protected readonly meta = computed(() => this.content() ?? this.kata());
  /** A computed, so the lookup does not repeat when the content replaces the metadata. */
  private readonly personaRef = computed(() => this.meta()?.suggestedPersona);
  protected readonly objectives = computed(() => this.meta()?.objectives ?? []);
  /** Top headings become h3 under the section h2; a leading copy of the title is dropped (UAT-7). */
  protected readonly learnerHtml = computed(() =>
    renderMarkdown(this.content()?.instructions.learner ?? '', { headingLevel: 3, dropTitle: this.meta()?.title }),
  );
  protected readonly teacherHtml = computed(() => {
    const t = this.content()?.instructions.teacher;
    return t ? renderMarkdown(t, { headingLevel: 3 }) : null;
  });
  protected readonly prerequisites = computed(() => this.meta()?.prerequisites ?? []);
  protected readonly crumbs = computed<Crumb[]>(() => [
    { label: 'Katas', link: '/katas' },
    { label: this.owner(), link: ['/', this.owner()] },
    { label: this.name() },
  ]);
  protected readonly about = computed<Prop[]>(() => {
    const v = this.selectedItem();
    return [
      { label: 'Published', value: v?.publishedAt.slice(0, 10) },
      { label: 'Commit', value: v?.commit.slice(0, 7), mono: true },
    ];
  });
  protected readonly clone = computed(() => {
    const k = this.kata();
    return k ? `git clone ${k.cloneUrl || `${location.origin}/git/${k.owner}/${k.name}.git`}` : '';
  });
  protected readonly returnTo = computed(() => this.router.serializeUrl(this.router.createUrlTree(this.path(), {
    queryParams: { version: this.version() || null },
  })));

  private kataSeq = 0;
  private contentSeq = 0;

  constructor() {
    effect(() => {
      const [owner, name] = [this.owner(), this.name()];
      untracked(() => void this.loadKata(owner, name));
    });
    // Content only for signed-in users and only for a kata with a published version.
    effect(() => {
      const [owner, name, version, signedIn, hasVersion] = [this.owner(), this.name(), this.selected(), this.signedIn(), !!this.latest()];
      untracked(() => {
        this.content.set(null);
        this.contentError.set(null);
        if (signedIn && hasVersion && version) void this.loadContent(owner, name, this.version() ? version : 'latest');
      });
    });
    effect(() => {
      const ref = this.personaRef();
      const signedIn = this.signedIn();
      untracked(() => void this.loadPersona(ref, signedIn));
    });
  }

  protected reload(): void {
    void this.loadKata(this.owner(), this.name());
  }

  private path(): string[] {
    return ['/katas', this.owner(), this.name()];
  }

  private async loadKata(owner: string, name: string): Promise<void> {
    const n = ++this.kataSeq;
    this.kata.set(null);
    this.versions.set([]);
    this.notFound.set(false);
    this.error.set(null);
    const base = `/api/v1/katas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`;
    try {
      const [kata, versions] = await Promise.all([
        this.api.get<Kata>(base),
        this.api.get<{ versions: KataVersionItem[] }>(`${base}/versions`),
      ]);
      if (n !== this.kataSeq) return;
      this.versions.set(versions.versions);
      this.kata.set(kata);
      this.pageTitle.set(kata.title || `${owner}/${name}`);
    } catch (e) {
      if (n !== this.kataSeq) return;
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }

  private async loadContent(owner: string, name: string, version: string): Promise<void> {
    const n = ++this.contentSeq;
    const base = `/api/v1/katas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`;
    const ref = `${owner}/${name}`;
    const [content, counts, mine] = await Promise.allSettled([
      this.api.get<KataVersion>(`${base}/versions/${encodeURIComponent(version)}`),
      this.api.get<KataAttempts>(`${base}/attempts`),
      // ponytail: own attempts filtered in the browser; the list has no kata filter and a learner
      // has dozens of attempts. Add ?kata= to GET /api/v1/attempts when that grows.
      this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts'),
    ]);
    if (n !== this.contentSeq) return;
    if (content.status === 'fulfilled') this.content.set(content.value);
    else this.contentError.set(content.reason);
    this.counts.set(counts.status === 'fulfilled' ? counts.value : null);
    this.mine.set(
      mine.status === 'fulfilled'
        ? mine.value.attempts.filter((a) => `${a.kata.owner}/${a.kata.name}`.toLowerCase() === ref.toLowerCase())
        : [],
    );
  }

  /** A bare persona name means owner `katalog`, as in workspaces. The lookup needs a session. */
  private async loadPersona(ref: string | undefined, signedIn: boolean): Promise<void> {
    if (!ref) {
      this.persona.set(null);
      return;
    }
    const [owner, name] = ref.includes('/') ? ref.split('/', 2) : ['katalog', ref];
    const hint: PersonaHint = { ref, owner, name };
    this.persona.set(hint);
    if (!signedIn) return;
    try {
      const p = await this.api.get<PersonaDetail>(`/api/v1/personas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`);
      if (this.persona() === hint) this.persona.set({ ...hint, title: p.title });
    } catch {
      // 404 (e.g. community personas, not offered yet) or unreachable: the raw reference stays.
    }
  }

  /** `socratic-questioner` → `Socratic questioner`. */
  protected humanise(slug: string): string {
    const s = slug.replace(/[-_]+/g, ' ').trim();
    return s.charAt(0).toUpperCase() + s.slice(1);
  }

  protected selectVersion(v: string): void {
    void this.router.navigate(this.path(), { queryParams: { version: v === this.latest() ? null : v } });
  }

  protected async start(): Promise<void> {
    const k = this.kata();
    if (!k || this.starting()) return;
    this.starting.set(true);
    this.startError.set(null);
    try {
      const v = this.selected();
      const body: { kata: string; version?: string } = { kata: `${k.owner}/${k.name}` };
      if (v && v !== this.latest()) body.version = v;
      const a = await this.api.post<AttemptDetail>('/api/v1/attempts', body);
      await this.router.navigate(['/attempts', a.id]);
    } catch (e) {
      this.startError.set(e);
    } finally {
      this.starting.set(false);
    }
  }
}
