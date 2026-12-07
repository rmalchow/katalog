import { Injectable, effect, inject, signal, untracked } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationCancel, NavigationEnd, NavigationError, Router } from '@angular/router';
import { Events, Session, Toasts, UnsavedInput, type NavigateEvent } from '@katalog/shared';
import { MachinePresence, workbenchQuestionnaireLink } from './machine-presence';

const STORAGE_KEY = 'katalog.follow';

const UUID = '[0-9a-f-]{36}';
/** The paths `POST /api/v1/navigate` builds (follow-agent design.md Decisions 3, 6); anything else is ignored. */
const SHAPES = [
  /^\/dashboard$/,
  /^\/katas(\?q=[^#]*)?$/,
  /^\/katas\/(mine|attempts)$/,
  /^\/katas\/[a-z0-9-]+\/[a-z0-9-]+(\/(files|reviews))?$/,
  new RegExp(`^/attempts/${UUID}$`),
  new RegExp(`^/q/${UUID}$`),
];
/** Paths below a handle: the profile, its workspaces and questionnaires, one workspace. */
const HANDLE_SHAPES = [/^\/([^/?#]+)$/, /^\/([^/?#]+)\/(workspaces|questionnaires)$/, new RegExp(`^/([^/?#]+)/workspaces/${UUID}$`)];
const HANDLE = /^[a-z0-9]+(-[a-z0-9]+)*$/;
/** Mirrors `reserved` in backend/internal/identity/handle.go: first segments that are never a handle. */
const RESERVED = new Set(
  `admin api mcp git auth oauth signin signup login logout register
   verify-email reset-password settings account me users user new explore search katas kata
   workspaces attempts dashboard docs help about legal imprint privacy terms status support
   security assets static www mail dex katalog root system livez readyz
   device install downloads`.split(/\s+/),
);

/** Whether `path` is one of the shapes the navigate endpoint builds (follow-agent design.md Decision 6). */
export function followablePath(path: string): boolean {
  if (SHAPES.some((re) => re.test(path))) return true;
  for (const re of HANDLE_SHAPES) {
    const m = re.exec(path);
    if (m) return m[1].length >= 2 && m[1].length <= 39 && HANDLE.test(m[1]) && !RESERVED.has(m[1]);
  }
  return false;
}

/** What the notice above the page says: the agent opened it. */
export interface FollowNotice {
  label: string;
  client: string | null;
}

/**
 * "Follow your agent" for this tab (follow-agent design.md Decisions 1, 6): remembered in
 * sessionStorage, off after sign-out; on `navigate` it checks the path again and navigates, or offers
 * a toast when the page holds unsaved input. Instantiated by `App`.
 */
@Injectable({ providedIn: 'root' })
export class FollowAgent {
  private readonly events = inject(Events);
  private readonly session = inject(Session);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly unsaved = inject(UnsavedInput);
  private readonly presence = inject(MachinePresence);
  private readonly notice$ = signal<FollowNotice | null>(null);
  /** Set while the router runs a navigation the agent asked for. */
  private agentNav = false;

  /** Whether this tab follows the agent. */
  readonly following = this.events.follow;
  /** "Opened by your agent": set after an agent navigation, gone on the next one of the user. */
  readonly notice = this.notice$.asReadonly();

  constructor() {
    this.events.setFollow(this.read());
    effect(() => {
      if (this.session.me() === null) untracked(() => this.set(false));
    });
    this.events.onNavigate((e) => this.navigate(e));
    this.router.events.pipe(takeUntilDestroyed()).subscribe((e) => {
      if (e instanceof NavigationEnd) {
        if (this.agentNav) this.agentNav = false;
        else this.notice$.set(null);
      } else if (e instanceof NavigationCancel || e instanceof NavigationError) {
        if (this.agentNav) this.notice$.set(null);
        this.agentNav = false;
      }
    });
  }

  set(on: boolean): void {
    this.write(on);
    this.events.setFollow(on);
    if (!on) this.notice$.set(null);
  }

  toggle(): void {
    this.set(!this.following());
  }

  dismissNotice(): void {
    this.notice$.set(null);
  }

  private navigate(e: NavigateEvent): void {
    if (!this.following() || !followablePath(e.path)) return;
    // workbench-katas-and-questions Decision 4: in a tab running a machine, a questionnaire opens as its workbench tab.
    const ws = this.presence.workspace();
    const qid = /^\/q\/([^/?#]+)/.exec(e.path)?.[1];
    if (ws && qid) {
      const w = workbenchQuestionnaireLink(ws, qid);
      void this.router.navigate(w.path, { queryParams: w.query });
      return;
    }
    const target = this.router.parseUrl(e.path);
    if (this.router.serializeUrl(target) === this.router.url) return;
    if (this.unsaved.has()) {
      this.toasts.info(`Your agent wants to show ${e.label}`, { action: { label: 'Open', link: target } });
      return;
    }
    this.notice$.set({ label: e.label, client: e.client });
    this.agentNav = true;
    void this.router.navigateByUrl(target);
  }

  private read(): boolean {
    try {
      return sessionStorage.getItem(STORAGE_KEY) === '1';
    } catch {
      return false;
    }
  }

  private write(on: boolean): void {
    try {
      if (on) sessionStorage.setItem(STORAGE_KEY, '1');
      else sessionStorage.removeItem(STORAGE_KEY);
    } catch {
      // no storage: following lasts until the next reload
    }
  }
}
