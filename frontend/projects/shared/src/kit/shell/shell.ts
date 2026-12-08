import { ChangeDetectionStrategy, Component, ElementRef, Injector, type Signal, afterNextRender, computed, inject, input, signal, viewChild } from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import { NavigationCancel, NavigationEnd, NavigationError, NavigationStart, Router, RouterLink } from '@angular/router';
import { filter, map } from 'rxjs';
import { Events } from '../../events';
import { InstanceInfo } from '../../instance';
import { Session } from '../../session';
import { Icon } from '../icon';
import { ConnectionHint } from './connection-hint';
import type { MenuItem, NavSection } from './nav';
import { SideNav } from './side-nav';
import { ThemeButton } from './theme-button';
import { ToastRegion } from './toasts';
import { UserMenu } from './user-menu';

/** `aside`: as `app`, and `main` is wide enough for a kt-page [aside] beside the full content column.
 *  `aside-public`: the same for signed-out visitors, around the narrower public column.
 *  `workbench`: full-bleed, `main` fills the viewport below the top bar, no footer (workbench-machine). */
export type ShellLayout = 'app' | 'aside' | 'aside-public' | 'public' | 'auth' | 'workbench';

/** `data.layout` of the deepest activated route that sets one, read after each navigation; for the apps' roots. */
export function routeLayout(): Signal<ShellLayout | undefined> {
  const router = inject(Router);
  return toSignal(
    router.events.pipe(
      filter((e) => e instanceof NavigationEnd),
      map(() => {
        let r = router.routerState.snapshot.root;
        let layout = r.data['layout'] as ShellLayout | undefined;
        while (r.firstChild) {
          r = r.firstChild;
          layout = (r.data['layout'] as ShellLayout | undefined) ?? layout;
        }
        return layout;
      }),
    ),
  );
}

/**
 * <kt-shell>: everything around a page, shared by both apps (design.md Decision 4): skip link, top
 * bar (brand, connection hint, `[topbar]` slot, user menu or, signed out, the theme button), side nav only when
 * `nav` has entries (drawer below 52rem), route progress,
 * main content (default slot), footer with the instance's legal links, toast region.
 */
@Component({
  selector: 'kt-shell',
  imports: [RouterLink, Icon, ConnectionHint, SideNav, ThemeButton, ToastRegion, UserMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shell.html',
  styleUrl: './shell.scss',
  host: {
    '[class]': '"layout-" + layout()',
    '[class.has-nav]': 'hasNav()',
    '[class.open]': 'open()',
    '(document:keydown.escape)': 'escape()',
  },
})
export class Shell {
  readonly brand = input('Katalog');
  /** Muted text after the brand (admin: the instance name); left out when the brand already says it. */
  readonly brandSub = input<string | null | undefined>(null);
  readonly brandLink = input('/');
  readonly nav = input<NavSection[]>([]);
  readonly userMenu = input<MenuItem[]>([]);
  readonly layout = input<ShellLayout>('app');
  /** Links shown in the footer before the instance's legal links: router links, or with `external` plain hrefs
   *  (a path of this host outside the app, such as /docs/). */
  readonly footerLinks = input<{ label: string; link: string; external?: boolean }[]>([]);

  protected readonly session = inject(Session);
  /** Instantiated here, at app start, so a signed-in tab opens its live stream at once. */
  protected readonly events = inject(Events);
  private readonly info = inject(InstanceInfo);
  private readonly injector = inject(Injector);
  private readonly toggle = viewChild<ElementRef<HTMLButtonElement>>('toggle');

  protected readonly sub = computed(() => {
    const s = this.brandSub()?.trim();
    return s && !this.brand().toLowerCase().includes(s.toLowerCase()) ? s : null;
  });
  protected readonly hasNav = computed(() => (this.layout() === 'app' || this.layout() === 'aside' || this.layout() === 'aside-public') && this.nav().some((s) => s.entries.length > 0));
  /** The drawer (below 52rem). */
  protected readonly open = signal(false);
  /** A navigation is running (the progress bar shows after the delayed reveal). */
  protected readonly loading = signal(false);
  protected readonly legal = computed(() => {
    const l = this.info.instance()?.legal;
    return l && (l.imprint || l.privacy) ? l : null;
  });
  protected readonly hasFooter = computed(() => this.layout() !== 'workbench' && (!!this.legal() || this.footerLinks().length > 0));

  constructor() {
    let path: string | null = null;
    let keep = false;
    const router = inject(Router);
    router
      .events.pipe(takeUntilDestroyed())
      .subscribe((e) => {
        if (e instanceof NavigationStart) {
          this.loading.set(true);
          // In-page selection (e.g. a row of a split panel) navigates with state `{ keepFocus: true }`.
          keep = !!router.getCurrentNavigation()?.extras.state?.['keepFocus'];
        }
        if (e instanceof NavigationEnd || e instanceof NavigationCancel || e instanceof NavigationError) {
          this.loading.set(false);
          this.open.set(false);
        }
        // After each navigation to another path (not the first page load, not a query-only change
        // such as a filter) move focus to the new page's <h1>, so screen readers announce it; the
        // main area when it has none yet.
        if (e instanceof NavigationEnd) {
          const next = e.urlAfterRedirects.split(/[?#]/)[0];
          if (path !== null && next !== path && !keep) afterNextRender(() => focusHeading(), { injector: this.injector });
          path = next;
        }
      });
  }

  protected escape(): void {
    if (!this.open()) return;
    this.open.set(false);
    this.toggle()?.nativeElement.focus();
  }

  // The base href turns a plain "#main" link into a navigation to "/#main"; focus instead.
  protected skip(event: Event): void {
    event.preventDefault();
    focusHeading();
  }
}

function focusHeading(): void {
  const target = document.querySelector<HTMLElement>('main h1') ?? document.querySelector<HTMLElement>('main');
  if (!target) return;
  if (!target.hasAttribute('tabindex')) target.setAttribute('tabindex', '-1');
  target.focus({ preventScroll: true });
}
