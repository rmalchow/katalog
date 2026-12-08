import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';
import { Action, ApiClient, Menu, Session, type MenuItem, type Workspace, type WorkspaceListPage } from '@katalog/shared';
import { BROWSER_AGENTS } from './browser-agents';
import { hasConsent, launchedWorkspaces } from './launched';
import { unsupportedReason } from './machine/unkernel';

const MB = 1024 * 1024;

/** The workspaces in the order of the menu: launched in this browser (last first), then the most recently changed. */
export function orderWorkspaces(all: Workspace[], launched: { id: string }[]): Workspace[] {
  const rank = new Map(launched.map((l, i) => [l.id, i]));
  const at = (w: Workspace) => w.generatedAt ?? w.createdAt;
  return [...all].sort((a, b) => {
    const ra = rank.get(a.id) ?? Infinity;
    const rb = rank.get(b.id) ?? Infinity;
    if (ra !== rb) return ra - rb;
    return at(b).localeCompare(at(a));
  });
}

/**
 * "Open in browser" (kata page band) and "Resume in browser" (the learner's attempt page), ux.html § 5 and
 * workbench-katas-and-questions Decision 2: a button for the default workspace (the one last launched in this
 * browser, else the most recently changed), and a menu of the others ("set up first" with the download size for those
 * never launched here) and "New workspace…". Without a workspace it leads to creating one with `then=browser`.
 * On a device that cannot run the machine it is disabled and says why.
 */
@Component({
  selector: 'kt-open-in-browser',
  imports: [Action, Menu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (unsupported(); as why) {
      <span class="wrap" data-testid="open-in-browser">
        <button ktAction icon="play" type="button" disabled [title]="why">{{ label() }}</button>
        <span class="muted small" data-testid="open-in-browser-reason">{{ why }}</span>
      </span>
    } @else if (loaded()) {
      <span class="wrap split" data-testid="open-in-browser">
        <button ktAction icon="play" type="button" [tone]="tone()" (click)="go(choice())" [attr.data-workspace]="choice()?.name ?? null">
          {{ label() }}@if (choice(); as w) {<span class="in"> in {{ w.name }}</span>}
        </button>
        @if (items().length > 1) {
          <kt-menu class="more" [items]="items()" [label]="'Choose the workspace to ' + (attempt() ? 'resume' : 'open') + ' in'" data-testid="open-in-browser-menu" />
        }
      </span>
    }
  `,
  styles: `
    :host { display: inline-flex; }
    .wrap { display: inline-flex; align-items: center; gap: var(--space-2); flex-wrap: wrap; }
    .split { gap: 0; }
    .split > button { border-top-right-radius: 0; border-bottom-right-radius: 0; }
    .more { border: 1px solid var(--color-border); border-left: 0; border-radius: 0 var(--radius-m) var(--radius-m) 0; }
    .in { font-weight: 400; }
    .small { font-size: var(--font-size-s); }
  `,
})
export class OpenInBrowser {
  /** `<owner>/<kata>` to start (kata page). */
  readonly kata = input<string>();
  /** The attempt to resume (attempt page): its name and linked workspace (`<owner>/<name>`), if any. */
  readonly attempt = input<{ name: string; workspace?: string | null }>();
  readonly tone = input<'primary' | 'neutral' | 'ember'>('neutral');

  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  private readonly router = inject(Router);

  protected readonly unsupported = signal(unsupportedReason());
  protected readonly loaded = signal(false);
  private readonly workspaces = signal<Workspace[]>([]);
  private readonly sizeMb = signal<number | null>(null);
  protected readonly label = computed(() => (this.attempt() ? 'Resume in browser' : 'Open in browser'));

  /** Workspaces whose agent runs in the browser, in menu order. */
  private readonly usable = computed(() => {
    const me = this.session.me();
    const ws = this.workspaces().filter((w) => BROWSER_AGENTS[`${w.agent.owner}/${w.agent.name}`]);
    return orderWorkspaces(ws, me ? launchedWorkspaces(me.id) : []);
  });

  /** The workspace the button opens: the attempt's linked one, else the first of the menu; null: none yet. */
  protected readonly choice = computed<Workspace | null>(() => {
    const linked = this.attempt()?.workspace?.split('/')[1];
    const ws = this.usable();
    if (linked) return ws.find((w) => w.name === linked) ?? ws[0] ?? null;
    return ws[0] ?? null;
  });

  protected readonly items = computed<MenuItem[]>(() => {
    const me = this.session.me();
    const here = new Set(me ? launchedWorkspaces(me.id).map((l) => l.id) : []);
    const size = this.sizeMb();
    const items: MenuItem[] = this.usable().map((w) => ({
      label: here.has(w.id) ? `${w.name} · in this browser` : `${w.name} · set up first${size ? ` (≈ ${size} MB)` : ''}`,
      icon: 'workspace',
      run: () => this.go(w),
    }));
    items.push({ label: 'New workspace…', icon: 'add', run: () => this.go(null) });
    return items;
  });

  constructor() {
    void this.load();
  }

  private async load(): Promise<void> {
    if (this.unsupported()) return;
    try {
      const page = await this.api.get<WorkspaceListPage>('/api/v1/workspaces', { limit: 100 });
      const me = this.session.me();
      this.workspaces.set(page.workspaces.filter((w) => !me || w.owner === me.handle));
    } catch {
      // the button then leads to a new workspace
    } finally {
      this.loaded.set(true);
    }
    void fetch('/vm/index.json', { cache: 'no-cache' })
      .then((r) => (r.ok ? r.json() : null))
      .then((i: { images?: { size: number }[] } | null) => {
        if (i?.images) this.sizeMb.set(Math.round(i.images.reduce((n, x) => n + x.size, 0) / MB));
      })
      .catch(() => undefined);
  }

  /** To the workbench of `w` (or its browser setup first), or to a new workspace that then goes into the browser. */
  protected go(w: Workspace | null): void {
    const me = this.session.me();
    if (!me) return;
    const a = this.attempt();
    const k = this.kata();
    const params: Record<string, string> = a ? { attempt: a.name } : k ? { start: k } : {};
    if (!w) {
      void this.router.navigate(['/', me.handle, 'workspaces', 'new'], { queryParams: { then: 'browser', ...params } });
      return;
    }
    if (!hasConsent(me.id)) {
      void this.router.navigate(['/', me.handle, 'workspaces', w.id], { queryParams: { where: 'browser', setup: '1', ...params } });
      return;
    }
    void this.router.navigate(['/workbench', w.name], { queryParams: params });
  }
}
