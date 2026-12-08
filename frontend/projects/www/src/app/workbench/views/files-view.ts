import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { Router } from '@angular/router';
import { FileTree, Icon, type RepoTreeEntry } from '@katalog/shared';
import { WorkbenchKata } from '../kata/workbench-kata';
import { MachineSession } from '../machine/machine-session';
import { WorkbenchUi } from '../workbench-ui';

/** What the Files view never lists. */
const HIDDEN = new Set(['.git', 'node_modules']);
const MAX_ENTRIES = 5000;

/**
 * The Files view (ux.html § 6). With a current attempt (UAT round 3: the learner did not know to look in
 * `attempts/`), its folder is the root on top, named after it (`go-worker-pool-1`), tree paths relative to it; the
 * workspace (AGENTS.md, the other attempts) follows, folded, under "Workspace". Without one, the workspace is the
 * root. The workspace tree folds the attempts folder in (the workspace's `attempts` link points at ../../attempts).
 * A file opens in an editor tab.
 */
@Component({
  selector: 'kt-files-view',
  imports: [FileTree, Icon, NgTemplateOutlet],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (attemptName(); as name) {
      <section class="attempt" data-testid="files-attempt" [attr.data-attempt]="name">
        <h2 class="head"><span class="what">Current kata</span></h2>
        <div class="root" [title]="kata.current()?.kata?.title ?? name"><kt-icon name="folder-open" /><span class="kit-mono">{{ name }}</span></div>
        @if (attemptEntries().length) {
          <kt-file-tree [label]="name" [entries]="attemptEntries()" [selected]="attemptSelected()" [link]="link" (click)="pickIn($event, attemptDir())" />
        } @else {
          <p class="muted none">No files yet.</p>
        }
      </section>
      <details class="workspace" data-testid="files-workspace" [open]="workspaceOpen()" (toggle)="workspaceOpen.set($any($event.target).open)">
        <summary class="head">Workspace · {{ machine.workspace()?.name }}</summary>
        <ng-container *ngTemplateOutlet="workspaceTree" />
      </details>
    } @else {
      <h2 class="head">{{ machine.workspace()?.name }}</h2>
      <ng-container *ngTemplateOutlet="workspaceTree" />
    }
    <ng-template #workspaceTree>
      @if (entries().length) {
        <kt-file-tree label="Workspace files" [entries]="entries()" [selected]="selected()" [link]="link" (click)="pick($event)" />
      } @else {
        <p class="muted none">No files yet.</p>
      }
      @if (truncated()) { <p class="muted none">Showing the first {{ max }} files.</p> }
    </ng-template>
  `,
  styles: `
    :host { display: block; padding: var(--space-2); }
    .head { margin: 0 0 var(--space-2); padding: 0 var(--space-2); font-size: var(--font-size-xs); font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; color: var(--color-text-muted); }
    kt-file-tree { font-size: var(--font-size-s); }
    .root { display: flex; align-items: center; gap: var(--space-1); padding: 0 var(--space-2) var(--space-1); font-weight: 600; font-size: var(--font-size-s); }
    .attempt { margin-bottom: var(--space-3); }
    .workspace { border-top: 1px solid var(--color-border); padding-top: var(--space-2); }
    summary.head { cursor: pointer; list-style-position: inside; }
    .none { padding: 0 var(--space-2); font-size: var(--font-size-s); }
  `,
})
export class FilesView {
  protected readonly machine = inject(MachineSession);
  protected readonly kata = inject(WorkbenchKata);
  private readonly ui = inject(WorkbenchUi);
  /** The current attempt's folder (MemoryFs path) and name. */
  protected readonly attemptDir = this.ui.attemptDir;
  protected readonly attemptName = computed(() => this.attemptDir()?.split('/').pop() ?? null);
  /** The Workspace section under a current attempt starts folded. */
  protected readonly workspaceOpen = signal(false);
  private readonly router = inject(Router);
  protected readonly max = MAX_ENTRIES;
  private readonly version = signal(0);

  /** MemoryFs path of the workspace folder (/work stripped), e.g. /katalog.localhost/bob/workspaces/go-practice. */
  private readonly root = computed(() => this.machine.workspace()?.dir.slice('/work'.length) ?? null);

  protected readonly entries = computed<RepoTreeEntry[]>(() => {
    this.version();
    return this.list(this.root());
  });

  protected readonly attemptEntries = computed<RepoTreeEntry[]>(() => {
    this.version();
    return this.list(this.attemptDir());
  });

  /** The files under `root` (MemoryFs path), paths relative to it; symlinked folders outside it folded in. */
  private list(root: string | null): RepoTreeEntry[] {
    const fs = this.machine.files;
    if (!fs || !root) return [];
    const out: RepoTreeEntry[] = [];
    const walk = (real: string, shown: string, depth: number) => {
      if (out.length >= MAX_ENTRIES || depth > 12) return;
      let names: string[];
      try {
        names = fs.list(real);
      } catch {
        return;
      }
      for (const n of names) {
        if (HIDDEN.has(n)) continue;
        const p = `${real}/${n}`;
        const rel = shown ? `${shown}/${n}` : n;
        const st = fs.stat(p);
        if (!st) continue;
        if (st.type === 'dir') walk(p, rel, depth + 1);
        else if (st.type === 'symlink') {
          // The attempts link: fold the real attempts folder in under its name.
          const target = this.resolve(p, fs.readlink(p));
          if (target && fs.stat(target)?.type === 'dir' && !target.startsWith(`${root}/`) && target !== root) walk(target, rel, depth + 1);
          else out.push({ path: rel, size: 0, kind: 'symlink' });
        } else out.push({ path: rel, size: st.size ?? 0, kind: 'file' });
        if (out.length >= MAX_ENTRIES) break;
      }
    };
    walk(root, '', 0);
    return out;
  }

  protected readonly truncated = computed(() => this.entries().length >= MAX_ENTRIES);

  /** The open file in the workspace tree, unless the attempt's tree shows it (the folded section stays folded). */
  protected readonly selected = computed(() => {
    const a = this.ui.active();
    return a && !this.attemptSelected() ? this.shownPath(a) : null;
  });

  protected readonly attemptSelected = computed(() => {
    const a = this.ui.active();
    const dir = this.attemptDir();
    return a && dir && a.startsWith(`${dir}/`) ? a.slice(dir.length + 1) : null;
  });

  /** Files are not router links here: clicking opens a tab (pick); the link keeps the page where it is. */
  protected readonly link = (path: string) => this.router.createUrlTree([], { queryParams: { file: path }, queryParamsHandling: 'merge' });

  constructor() {
    let t: ReturnType<typeof setTimeout> | null = null;
    const sub = this.machine.fileChanges.subscribe((c) => {
      if (c.type === 'write' || c.type === 'truncate' || c.type === 'setattr') return; // the tree does not change
      t ??= setTimeout(() => {
        t = null;
        this.version.update((v) => v + 1);
      }, 300);
    });
    inject(DestroyRef).onDestroy(() => {
      sub.unsubscribe();
      if (t) clearTimeout(t);
    });
  }

  /** Clicking a file opens its tab instead of following the link. */
  protected pick(e: MouseEvent): void {
    const a = (e.target as HTMLElement).closest('a[data-path]');
    if (!a) return;
    e.preventDefault();
    const shown = a.getAttribute('data-path')!;
    const real = this.realPath(shown);
    if (real) this.ui.open(real);
  }

  /** Clicking a file of the attempt's tree (paths relative to `dir`). */
  protected pickIn(e: MouseEvent, dir: string | null): void {
    const a = (e.target as HTMLElement).closest('a[data-path]');
    if (!a || !dir) return;
    e.preventDefault();
    this.ui.open(`${dir}/${a.getAttribute('data-path')!}`);
  }

  /** The MemoryFs path of a tree path (resolving the attempts link). */
  realPath(shown: string): string | null {
    const fs = this.machine.files;
    const root = this.root();
    if (!fs || !root) return null;
    let cur = root;
    for (const seg of shown.split('/')) {
      const p = `${cur}/${seg}`;
      const st = fs.stat(p);
      if (st?.type === 'symlink') cur = this.resolve(p, fs.readlink(p)) ?? p;
      else cur = p;
    }
    return cur;
  }

  /** The tree path of a MemoryFs path (attempts shown under the workspace's attempts link). */
  private shownPath(real: string): string | null {
    const root = this.root();
    if (!root) return null;
    if (real.startsWith(`${root}/`)) return real.slice(root.length + 1);
    const attempts = root.replace(/\/workspaces\/[^/]+$/, '/attempts');
    if (real.startsWith(`${attempts}/`)) return `attempts/${real.slice(attempts.length + 1)}`;
    return null;
  }

  private resolve(link: string, target: string): string | null {
    const base = target.startsWith('/') ? [] : link.split('/').slice(0, -1);
    const segs = [...base, ...target.split('/')];
    const out: string[] = [];
    for (const s of segs) {
      if (!s || s === '.') continue;
      if (s === '..') out.pop();
      else out.push(s);
    }
    // An absolute target names a guest path: only /work/… is in the MemoryFs.
    const p = `/${out.join('/')}`;
    if (target.startsWith('/')) return p.startsWith('/work/') ? p.slice('/work'.length) : null;
    return p;
  }
}
