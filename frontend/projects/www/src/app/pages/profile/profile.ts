import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { ActivatedRoute, NavigationEnd, Router, RouterOutlet, UrlSegment } from '@angular/router';
import { ApiClient, ApiError, Avatar, ErrorAlert, Page, Session, Subnav, Time, type Crumb, type Profile, type SubnavLink } from '@katalog/shared';
import { NotificationsService } from '../../shell/notifications';
import { PageTitle } from '../../title-strategy';
import { NotFoundPage } from '../not-found/not-found';
import { profileCrumb } from '../crumbs';
import { ProfileCrumbs } from './profile-crumbs';

/** Handle syntax (identity spec "Users and handles"); compared after lowercasing. */
const HANDLE = /^(?=.{2,39}$)[a-z0-9]+(-[a-z0-9]+)*$/;

/** The tab a child route's path belongs to (its first segment), as the tab row names it. */
const TAB_LABELS: Record<string, string> = {
  '': 'Overview', katas: 'Katas', inbox: 'Inbox', attempts: 'Attempts', workspaces: 'Workspaces', settings: 'Settings',
};
const capitalize = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/**
 * `/:handle` and its tabs (profile-hub design.md Decisions 2, 3, 5, 10): the header and the tab row stay
 * while the outlet changes. The api answers 404 for unknown and for not-visible handles alike; the `**`
 * child (an unknown tab, or another user's own-only tab, see `ownTab`) shows the not-found page without
 * requesting the profile.
 */
@Component({
  selector: 'kt-profile-layout',
  imports: [Avatar, ErrorAlert, NotFoundPage, Page, RouterOutlet, Subnav, Time],
  providers: [ProfileCrumbs],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (notFound()) {
      <kt-not-found-page />
    } @else {
      <kt-page [heading]="profile()?.displayName || '@' + handle()" [crumbs]="crumbs()">
        <kt-avatar media size="l" [handle]="lower()" />
        <!-- The handle beside the name, one line below (page-header-band design.md Decision 7): the head keeps the
             height of every other page's. -->
        @if (profile()?.displayName) { <span badges class="handle">&#64;{{ profile()!.handle }}</span> }
        @if (profile(); as p) {
          <span meta class="meta line">@if (p.tagline) {{{ p.tagline }} | }Joined <kt-time [value]="p.createdAt" mode="month" /></span>
        }
        <kt-error-alert [error]="error()" />
        <!-- One element per block: only then is it projected into kt-page's [tabs] (page-header-band design.md Decision 5). -->
        @if (profile()) { <kt-subnav tabs label="Profile" [links]="tabs()" /> }
        @if (profile()) { <router-outlet /> }
      </kt-page>
    }
  `,
  styles: `
    /* The outlet element is an empty flex item of the page body: without this it adds a second gap above the tab content. */
    router-outlet { display: none; }
    .meta { color: var(--color-text-muted); }
    .handle { color: var(--color-text-muted); font-size: var(--font-size-l); }
  `,
})
export class ProfileLayout {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly title = inject(PageTitle);
  private readonly session = inject(Session);
  private readonly unread = inject(NotificationsService).unread;
  readonly handle = input.required<string>();
  protected readonly lower = computed(() => this.handle().toLowerCase());
  readonly profile = signal<Profile | null>(null);
  /** The signed-in user's own profile: the own-only tabs, drafts and private katas. */
  readonly mine = computed(() => this.lower() === this.session.me()?.handle);
  protected readonly error = signal<unknown>(null);
  /** The active child is the `**` marker. */
  private readonly missing = signal(this.childMissing());
  /** The active child's and grandchild's route paths, e.g. `['settings', 'tokens']`. */
  private readonly section = signal(this.childSection());
  private readonly profileMissing = signal(false);
  protected readonly notFound = computed(() => this.missing() || this.profileMissing() || !HANDLE.test(this.lower()));

  private readonly below = inject(ProfileCrumbs).crumbs;
  /**
   * `@alice / <Tab>` on every tab, Overview included (profile-crumbs design.md Decision 1); a settings section
   * adds its name (Decision 2). A page below a tab gives its own trail after `@alice` (page-breadcrumbs design.md).
   */
  protected readonly crumbs = computed<Crumb[]>(() => {
    const h = this.profile()?.handle ?? this.lower();
    const below = this.below();
    if (below) return [profileCrumb(h), ...below];
    const [tab, sub] = this.section();
    if (tab === 'settings' && sub) return [profileCrumb(h), { label: 'Settings', link: ['/', h, 'settings'] }, { label: capitalize(sub) }];
    const label = TAB_LABELS[tab.split('/')[0]];
    return label ? [profileCrumb(h), { label }] : [profileCrumb(h)];
  });
  protected readonly tabs = computed<SubnavLink[]>(() => {
    const h = this.profile()?.handle ?? this.lower();
    const tabs: SubnavLink[] = [
      { label: 'Overview', link: ['/', h], exact: true },
      { label: 'Katas', link: ['/', h, 'katas'] },
    ];
    if (!this.mine()) return tabs;
    const n = this.unread();
    return [
      ...tabs,
      { label: n ? `Inbox (${n})` : 'Inbox', link: ['/', h, 'inbox'] },
      { label: 'Attempts', link: ['/', h, 'attempts'] },
      { label: 'Workspaces', link: ['/', h, 'workspaces'] },
      { label: 'Settings', link: ['/', h, 'settings'] },
    ];
  });

  constructor() {
    const sub = this.router.events.subscribe((e) => {
      if (!(e instanceof NavigationEnd)) return;
      this.missing.set(this.childMissing());
      this.section.set(this.childSection());
    });
    inject(DestroyRef).onDestroy(() => sub.unsubscribe());
    effect(() => {
      const handle = this.lower();
      const skip = this.missing() || !HANDLE.test(handle);
      untracked(() => void this.load(handle, skip));
    });
    // A save in the Settings tab updates the session, not the loaded profile: show the new name and tagline in the header.
    effect(() => {
      const m = this.session.me();
      untracked(() => {
        const p = this.profile();
        if (m && p?.handle === m.handle) this.profile.set({ ...p, displayName: m.displayName, tagline: m.tagline });
      });
    });
  }

  private childSection(): [string, string] {
    const child = this.route.firstChild;
    return [child?.routeConfig?.path ?? '', child?.firstChild?.routeConfig?.path ?? ''];
  }

  private childMissing(): boolean {
    return !!this.route.firstChild?.routeConfig?.data?.['notFound']; // set before activation, unlike snapshot
  }

  private async load(handle: string, skip: boolean): Promise<void> {
    if (!skip && handle === this.profile()?.handle) return; // tab switch on the same profile
    this.profile.set(null);
    this.error.set(null);
    this.profileMissing.set(false);
    if (skip) return this.title.set('Not found');
    try {
      const p = await this.api.get<Profile>(`/api/v1/users/${encodeURIComponent(handle)}`);
      if (handle !== this.lower()) return;
      this.profile.set(p);
      this.title.set(p.displayName ? `${p.displayName} (@${p.handle})` : `@${p.handle}`);
      if (p.handle !== this.handle()) this.canonical(p.handle);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) {
        this.profileMissing.set(true);
        this.title.set('Not found');
      } else this.error.set(e);
    }
  }

  /** `/Alice/katas?n=20` → `/alice/katas?n=20` without a history entry (Decision 10). */
  private canonical(handle: string): void {
    const tree = this.router.parseUrl(this.router.url);
    const segments = tree.root.children['primary']?.segments;
    if (!segments?.length) return;
    segments[0] = new UrlSegment(handle, {});
    void this.router.navigateByUrl(tree, { replaceUrl: true, state: { keepFocus: true } });
  }
}
