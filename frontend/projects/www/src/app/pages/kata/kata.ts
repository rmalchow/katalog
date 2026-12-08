import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink, RouterOutlet } from '@angular/router';
import {
  Action,
  ApiClient,
  ApiError,
  ATTEMPT_STATUS,
  Badge,
  type Crumb,
  ErrorAlert,
  Events,
  NotFound,
  Page,
  Session,
  State,
  Subnav,
  type SubnavLink,
  type Attempt,
  type AttemptDetail,
  type Kata,
  type KataVersion,
  type KataVersionItem,
  type KataCheckWaitReason,
  Notice,
  type NoticeTone,
  type PersonaDetail,
  type RepoFile,
  TechTile,
  leadTech,
  techAccent,
} from '@katalog/shared';
import { OpenInBrowser } from '../../workbench/open-in-browser';
import { renderMarkdown } from '@katalog/shared/markdown';
import { maySeeKataChecks, mayWriteKata } from './kata-writer';
import { KataSidebar } from './sidebar';
import { PageTitle } from '../../title-strategy';

/** The suggested persona: `ref` as written in the manifest, `title` once the lookup found it. */
interface PersonaHint {
  ref: string;
  owner: string;
  name: string;
  title?: string;
}

/** The version control's suffix for a version that is not plainly published (kata-checks Decision 20). */
export function versionSuffix(v: KataVersionItem): string {
  if (v.state === 'held') return ' · held';
  if (v.state === 'pending_check') return v.check?.waitReason === 'checking' ? ' · being checked' : ' · waiting for the check';
  return '';
}

const WAIT_TEXT: Record<Exclude<KataCheckWaitReason, 'checking'>, string> = {
  budget_exhausted: 'the checking service is unavailable (AI budget used up); an admin can release it.',
  provider_unavailable: 'the checking service is unavailable; an admin can release it.',
  check_failed: 'the last attempt failed and is retried automatically; an admin can release it.',
  checks_off: 'kata checks were switched off; an admin can release it.',
};

export interface VersionNotice {
  version: string;
  tone: NoticeTone;
  text: string;
  /** Held: link to the Settings tab's Checks section. */
  checks: boolean;
}

/**
 * The header notice (kata-checks Decision 20) for the highest version that is pending or held: the api lists
 * versions newest first. Wording per Decision 11's waitReason table.
 */
export function versionNotice(versions: readonly KataVersionItem[]): VersionNotice | null {
  const v = versions.find((x) => x.state === 'pending_check' || x.state === 'held');
  if (!v) return null;
  if (v.state === 'held') {
    if (v.check?.holdReason === 'quality') {
      return { version: v.version, tone: 'bad', text: `Version ${v.version} is held: does not meet our quality criteria.`, checks: true };
    }
    const n = v.check?.counts?.flag ?? 0;
    const issues = n ? `: ${n} safety ${n === 1 ? 'issue' : 'issues'}` : '';
    return { version: v.version, tone: 'bad', text: `Version ${v.version} is held${issues}.`, checks: true };
  }
  const reason = v.check?.waitReason ?? 'checking';
  if (reason === 'checking') return { version: v.version, tone: 'info', text: `Version ${v.version} is being checked.`, checks: false };
  return { version: v.version, tone: 'warn', text: `Version ${v.version} is waiting for the check: ${WAIT_TEXT[reason]}`, checks: false };
}

/** A tab of the kata page. `versioned`: its content follows the version control; otherwise the control is
 * disabled and described by `note` (kata-page-layout design.md Decision 1). */
interface KataTab extends SubnavLink {
  key: 'overview' | 'files' | 'reviews' | 'settings';
  versioned: boolean;
  note?: string;
}

/** A tab's name in the breadcrumb: without the open request count the Reviews tab shows. */
const TAB_NAMES: Record<KataTab['key'], string> = { overview: 'Overview', files: 'Files', reviews: 'Reviews', settings: 'Settings' };

/**
 * Parent of `/katas/:owner/:name[/files[/<path…>]][?version=]` (kata-files design.md Decision 5): loads the
 * kata once and renders heading, version control, the tab row and the sidebar; the tabs read its state.
 */
@Component({
  selector: 'kt-kata-page',
  imports: [KataSidebar, RouterLink, RouterOutlet, Action, Badge, ErrorAlert, NotFound, Notice, OpenInBrowser, Page, State, Subnav, TechTile],
  templateUrl: './kata.html',
  styles: `
    p { margin: 0; }
    /* The tab row and the sidebar go to kt-page's [tabs] and [aside] (kata-settings-tab design.md Decision 5): the
       tab's content keeps the full content column, the sidebar stands beside it only where there is room. The
       content column is a named container so the Files tab can collapse its tree when the column is narrow. */
    .content { display: flex; flex-direction: column; gap: var(--space-5); min-width: 0; container: kata-content / inline-size; }
    /* The outlet element itself is an empty flex item: without this it adds a gap above the tab. */
    router-outlet { display: none; }
    aside { display: block; min-width: 0; }
    .lock { font-size: var(--font-size-s); color: var(--color-text-muted); }
    .version-meta { margin: 0; font-size: var(--font-size-s); color: var(--color-text-muted); }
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

  /** The active tab; each child route sets it as it starts. `main` exists only on Files. */
  readonly tab = signal<KataTab['key'] | null>(null);

  readonly kata = signal<Kata | null>(null);
  readonly versions = signal<KataVersionItem[]>([]);
  protected readonly notFound = signal(false);
  protected readonly error = signal<unknown>(null);

  readonly content = signal<KataVersion | null>(null);
  readonly contentError = signal<unknown>(null);
  readonly mine = signal<Attempt[]>([]);
  readonly persona = signal<PersonaHint | null>(null);
  /** The Overview's README (kata-settings-tab design.md Decision 4): `README.md` at the selected version, `main` for a draft. */
  readonly readme = signal<RepoFile | null>(null);
  readonly readmeMissing = signal(false);
  readonly readmeError = signal<unknown>(null);

  protected readonly starting = signal(false);
  protected readonly startError = signal<unknown>(null);
  readonly ATTEMPT_STATUS = ATTEMPT_STATUS;
  protected readonly versionSuffix = versionSuffix;

  readonly signedIn = computed(() => !!this.session.me());
  /** A boolean, so a live refresh of the kata does not reload what depends only on its presence. */
  private readonly kataLoaded = computed(() => !!this.kata());
  readonly latest = computed(() => this.kata()?.latestVersion?.version ?? null);
  /** The lead technology (first language, else first tool) tints the header and underlines the current tab (colour-accents design.md Decision 6). */
  protected readonly lead = computed(() => leadTech(this.kata()));
  protected readonly accent = techAccent(() => this.lead());
  /** The version shown: `?version=` or the latest; `main` only on Files (a draft's Files default to it). */
  readonly selected = computed(() => {
    const v = this.version();
    const files = this.tab() === 'files';
    return (v && (v !== 'main' || files) ? v : null) ?? this.latest() ?? (files ? 'main' : null);
  });
  /** The selected version's list item (published date, commit), for the Overview. */
  readonly selectedItem = computed(() => this.versions().find((v) => v.version === this.selected()));
  /** Version content when loaded (version-specific), else the public metadata. */
  readonly meta = computed(() => this.content() ?? this.kata());
  /** A computed, so the lookup does not repeat when the content replaces the metadata. */
  private readonly personaRef = computed(() => this.meta()?.suggestedPersona);
  readonly objectives = computed(() => this.meta()?.objectives ?? []);
  /** Top headings become h3 under the section h2; a leading copy of the title is dropped (UAT-7). */
  readonly learnerHtml = computed(() =>
    renderMarkdown(this.content()?.instructions.learner ?? '', { headingLevel: 3, dropTitle: this.meta()?.title }),
  );
  readonly readmeHtml = computed(() =>
    renderMarkdown(this.readme()?.content ?? '', { headingLevel: 3, dropTitle: this.meta()?.title }),
  );
  /** Instructions get a section of their own only when they are not the README itself (the usual `file: README.md`). */
  readonly instructionsDiffer = computed(() => {
    const learner = this.content()?.instructions.learner?.trim();
    if (!learner) return false;
    if (this.readmeMissing()) return true;
    const r = this.readme();
    return !!r && r.content?.trim() !== learner;
  });
  readonly teacherHtml = computed(() => {
    const t = this.content()?.instructions.teacher;
    return t ? renderMarkdown(t, { headingLevel: 3 }) : null;
  });
  readonly prerequisites = computed(() => this.meta()?.prerequisites ?? []);
  /**
   * `Katas / <name> / <Tab>` (profile-crumbs design.md Decision 3), the name linking to the Overview as its tab
   * does; the author is in the line under the title (page-header-band design.md Decision 4).
   */
  protected readonly crumbs = computed<Crumb[]>(() => {
    const tabs = this.tabs();
    const tab = tabs.find((x) => x.key === this.tab());
    return [
      { label: 'Katas', link: '/katas' },
      { label: this.name(), link: tabs[0].link },
      ...(tab ? [{ label: TAB_NAMES[tab.key] }] : []),
    ];
  });
  protected readonly tabs = computed<KataTab[]>(() => {
    const v = this.version() || null;
    const open = this.kata()?.stats?.openReviewRequests ?? 0;
    return [
      { key: 'overview', versioned: true, label: 'Overview', exact: true, link: this.router.createUrlTree(this.path(), { queryParams: { version: v === 'main' ? null : v } }) },
      { key: 'files', versioned: true, label: 'Files', link: this.router.createUrlTree([...this.path(), 'files'], { queryParams: { version: v } }) },
      {
        key: 'reviews', versioned: false, note: 'Reviews cover every version',
        label: open ? `Reviews (${open})` : 'Reviews', link: this.router.createUrlTree([...this.path(), 'reviews']),
      },
      // kata-settings-tab design.md Decision 1: only for users who may write the kata.
      ...(this.mayWrite() ? [{
        key: 'settings' as const, versioned: false, note: 'Settings cover every version',
        label: 'Settings', link: this.router.createUrlTree([...this.path(), 'settings']),
      }] : []),
    ];
  });
  /** The current tab covers every version: the version control stays in place, disabled, with this text. */
  protected readonly versionLock = computed(() => {
    const t = this.tabs().find((x) => x.key === this.tab());
    return t && !t.versioned ? (t.note ?? 'This tab covers every version') : null;
  });
  readonly clone = computed(() => {
    const k = this.kata();
    return k ? `git clone ${k.cloneUrl || `${location.origin}/git/${k.owner}/${k.name}.git`}` : '';
  });
  /** A guess at "may write the kata" (repos.CanWrite); the api decides and answers `forbidden`. */
  readonly mayWrite = computed(() => {
    const k = this.kata();
    return !!k && mayWriteKata(k, this.session.me());
  });
  /** Writers and admins see pending and held versions (kata-checks Decision 20); the api decides what it lists. */
  readonly maySeeChecks = computed(() => {
    const k = this.kata();
    return !!k && maySeeKataChecks(k, this.session.me());
  });
  /** The header notice for the highest version that is not published, for writers and admins only. */
  readonly versionNotice = computed(() => (this.maySeeChecks() ? versionNotice(this.versions()) : null));
  readonly returnTo = computed(() => this.router.serializeUrl(this.router.createUrlTree(this.path(), {
    queryParams: { version: this.version() || null },
  })));

  private landed = false;
  private kataSeq = 0;
  private contentSeq = 0;

  constructor() {
    effect(() => {
      const [owner, name] = [this.owner(), this.name()];
      untracked(() => {
        this.landed = false;
        void this.loadKata(owner, name);
      });
    });
    // Content only on Overview, for signed-in users and only for a kata with a published version.
    effect(() => {
      const [owner, name, version, signedIn, hasVersion, overview] =
        [this.owner(), this.name(), this.selected(), this.signedIn(), !!this.latest(), this.tab() === 'overview'];
      untracked(() => {
        this.content.set(null);
        this.contentError.set(null);
        if (overview && signedIn && hasVersion && version) void this.loadContent(owner, name, this.version() && this.version() !== 'main' ? version : 'latest');
      });
    });
    // The README: on Overview, for signed-in users (the files api answers anonymous requests 401). Without
    // `?version=` the api's default ref: the latest version, `main` for a draft.
    effect(() => {
      const [owner, name, signedIn, overview, loaded] = [this.owner(), this.name(), this.signedIn(), this.tab() === 'overview', this.kataLoaded()];
      const v = this.version();
      untracked(() => {
        this.readme.set(null);
        this.readmeMissing.set(false);
        this.readmeError.set(null);
        if (overview && signedIn && loaded) void this.loadReadme(owner, name, v && v !== 'main' ? v : null);
      });
    });
    effect(() => {
      const ref = this.tab() === 'overview' ? this.personaRef() : undefined;
      const signedIn = this.signedIn();
      untracked(() => void this.loadPersona(ref, signedIn));
    });
    // A draft opens on Files (Decision 12); once there, its Overview tab stays reachable. The redirect keeps focus:
    // the reader may already be typing.
    effect(() => {
      const tab = this.tab();
      if (!this.kata()?.draft || !tab || this.landed) return;
      this.landed = true;
      if (tab === 'overview') untracked(() => void this.router.navigate([...this.path(), 'files'], { replaceUrl: true, queryParamsHandling: 'preserve', state: { keepFocus: true } }));
    });
    // A new version appears in the version control (and a draft turns published) without a reload.
    // A push changes the README a draft (or `main`) shows; a published version the default ref.
    inject(Events).on(['kata.updated', 'kata.version.published'], (e) => this.tab() === 'overview' && this.signedIn() && this.isThis(e.kata),
      () => { const v = this.version(); return this.loadReadme(this.owner(), this.name(), v && v !== 'main' ? v : null, true); });
    inject(Events).on(['kata.version.published', 'review.requested', 'review.request.withdrawn', 'review.posted'], (e) => this.isThis(e.kata), () => this.loadKata(this.owner(), this.name(), true));
    // A version's state changed (kata-checks Decision 20): the notice, the version control, the latest version and
    // the checked mark follow without a reload.
    inject(Events).on(['kata.version.updated'], (e) => this.isThis(e.kata), () => this.loadKata(this.owner(), this.name(), true));
  }

  protected reload(): void {
    void this.loadKata(this.owner(), this.name());
  }

  isThis(kata: string | undefined): boolean {
    return kata?.toLowerCase() === `${this.owner()}/${this.name()}`.toLowerCase();
  }

  private path(): string[] {
    return ['/katas', this.owner(), this.name()];
  }

  /** `quiet`: a live refresh keeps what is shown and ignores failures. */
  private async loadKata(owner: string, name: string, quiet = false): Promise<void> {
    const n = ++this.kataSeq;
    if (!quiet) {
      this.kata.set(null);
      this.versions.set([]);
      this.notFound.set(false);
      this.error.set(null);
    }
    const base = `/api/v1/katas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`;
    try {
      const [kata, versions] = await Promise.all([
        this.api.get<Kata>(base),
        this.api.get<{ versions: KataVersionItem[] }>(`${base}/versions`),
      ]);
      if (n !== this.kataSeq) return;
      this.versions.set(versions.versions);
      this.kata.set(kata);
      this.followRename(kata);
      this.pageTitle.set(kata.title || `${owner}/${name}`);
    } catch (e) {
      if (n !== this.kataSeq || quiet) return;
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }

  /** The api followed a redirect of an old name: show the current address, same tab, path and query, no history entry. */
  private followRename(k: Kata): void {
    if (k.owner === this.owner() && k.name === this.name()) return;
    const url = this.router.parseUrl(this.router.url);
    const seg = url.root.children['primary']?.segments.map((s) => s.path) ?? [];
    // seg: katas, owner, name, ...rest
    url.root.children['primary'].segments = this.router.parseUrl(
      '/' + ['katas', k.owner, k.name, ...seg.slice(3)].map(encodeURIComponent).join('/'),
    ).root.children['primary'].segments;
    void this.router.navigateByUrl(url, { replaceUrl: true, state: { keepFocus: true } });
  }

  private async loadContent(owner: string, name: string, version: string): Promise<void> {
    const n = ++this.contentSeq;
    const base = `/api/v1/katas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`;
    const ref = `${owner}/${name}`;
    const [content, mine] = await Promise.allSettled([
      this.api.get<KataVersion>(`${base}/versions/${encodeURIComponent(version)}`),
      // ponytail: own attempts filtered in the browser; the list has no kata filter and a learner
      // has dozens of attempts. Add ?kata= to GET /api/v1/attempts when that grows.
      this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts'),
    ]);
    if (n !== this.contentSeq) return;
    if (content.status === 'fulfilled') this.content.set(content.value);
    else this.contentError.set(content.reason);
    this.mine.set(
      mine.status === 'fulfilled'
        ? mine.value.attempts.filter((a) => `${a.kata.owner}/${a.kata.name}`.toLowerCase() === ref.toLowerCase())
        : [],
    );
  }

  private readmeSeq = 0;

  /** `quiet`: a live refresh keeps what is shown and ignores failures. */
  async loadReadme(owner: string, name: string, ref: string | null, quiet = false): Promise<void> {
    const n = ++this.readmeSeq;
    const base = `/api/v1/katas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`;
    try {
      const f = await this.api.get<RepoFile>(`${base}/files/README.md`, ref ? { ref } : {});
      if (n !== this.readmeSeq) return;
      this.readmeMissing.set(false);
      this.readme.set(f);
    } catch (e) {
      if (n !== this.readmeSeq) return;
      if (e instanceof ApiError && e.status === 404) {
        this.readme.set(null);
        this.readmeMissing.set(true);
      } else if (!quiet) this.readmeError.set(e);
    }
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
  humanise(slug: string): string {
    const s = slug.replace(/[-_]+/g, ' ').trim();
    return s.charAt(0).toUpperCase() + s.slice(1);
  }

  protected selectVersion(v: string): void {
    // [] keeps the current tab and file.
    void this.router.navigate([], { queryParams: { version: v === this.latest() ? null : v }, queryParamsHandling: 'merge' });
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
