import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, type Params, Router, RouterOutlet } from '@angular/router';
import { Page, Session, Subnav, TechTile, type SubnavLink } from '@katalog/shared';

const TABS = [
  { label: 'All', path: '/katas', exact: true },
  { label: 'My katas', path: '/katas/mine' },
  { label: 'My attempts', path: '/katas/attempts' },
];

/**
 * Parent of /katas, /katas/mine and /katas/attempts (kata-lists design.md Decision 2): the one heading
 * and the tabs stay while only the outlet changes. Signed out, the other two tabs would only lead to
 * sign-in, so the row is hidden. Each tab link carries the query its tab last had, without `page`
 * (numbered-paging design.md Decision 4) or the old `n`; in memory only, so a reload starts bare. The tab row
 * goes to kt-page's [tabs] and the head carries the neutral kata tile, so heading and tabs stand where the kata
 * page and the profile have theirs (page-header-band design.md Decision 6).
 */
@Component({
  selector: 'kt-katas-layout',
  imports: [RouterOutlet, Page, Subnav, TechTile],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="Katas">
      <kt-tech-tile media size="lg" />
      @if (session.me()) { <kt-subnav tabs label="Katas" [links]="tabs()" /> }
      <router-outlet />
    </kt-page>
  `,
  styles: `
    /* The outlet element is an empty flex item of the page body: without this it adds a gap above the tab. */
    router-outlet { display: none; }
  `,
})
export class KatasLayout {
  protected readonly session = inject(Session);
  private readonly router = inject(Router);
  /** Tab path → its last query parameters. */
  private readonly queries = signal<Record<string, Params>>({});
  protected readonly tabs = computed<SubnavLink[]>(() =>
    TABS.map((t) => ({ label: t.label, exact: t.exact, link: this.router.createUrlTree([t.path], { queryParams: this.queries()[t.path] }) })),
  );

  constructor() {
    this.remember();
    this.router.events.pipe(takeUntilDestroyed()).subscribe((e) => {
      if (e instanceof NavigationEnd) this.remember();
    });
  }

  private remember(): void {
    const tree = this.router.parseUrl(this.router.url);
    const path = '/' + (tree.root.children['primary']?.segments.map((s) => s.path).join('/') ?? '');
    if (!TABS.some((t) => t.path === path)) return;
    const { page: _page, n: _n, ...query } = tree.queryParams;
    this.queries.update((q) => ({ ...q, [path]: query }));
  }
}
