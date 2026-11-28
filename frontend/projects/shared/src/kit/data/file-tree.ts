import { ChangeDetectionStrategy, Component, ElementRef, computed, inject, input, linkedSignal, signal } from '@angular/core';
import { RouterLink, type UrlTree } from '@angular/router';
import type { RepoEntryKind, RepoTreeEntry } from '../../models';
import { Icon } from '../icon';

/** A node of the tree built from flat paths; folders exist only as the paths' prefixes. */
export interface FileNode {
  name: string;
  path: string;
  kind: RepoEntryKind | 'folder';
  size: number;
  children: FileNode[];
}

/** What a file's link is: router commands or a UrlTree (to carry query parameters such as `version`). */
export type FileLink = (path: string) => string | readonly unknown[] | UrlTree;

const byName = (a: FileNode, b: FileNode) =>
  Number(b.kind === 'folder') - Number(a.kind === 'folder') || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0);

/** Folders from the entries' paths; per level folders first, then files, each by name (code points, as git orders). */
export function buildFileTree(entries: readonly RepoTreeEntry[]): FileNode[] {
  const root: FileNode = { name: '', path: '', kind: 'folder', size: 0, children: [] };
  const folders = new Map([['', root]]);
  const folder = (path: string): FileNode => {
    let f = folders.get(path);
    if (!f) {
      const cut = path.lastIndexOf('/');
      f = { name: path.slice(cut + 1), path, kind: 'folder', size: 0, children: [] };
      folder(cut < 0 ? '' : path.slice(0, cut)).children.push(f);
      folders.set(path, f);
    }
    return f;
  };
  for (const e of entries) {
    const cut = e.path.lastIndexOf('/');
    folder(cut < 0 ? '' : e.path.slice(0, cut)).children.push({ name: e.path.slice(cut + 1), path: e.path, kind: e.kind, size: e.size, children: [] });
  }
  for (const f of folders.values()) f.children.sort(byName);
  return root.children;
}

/** The folders on the way to a path: `a/b/c.go` → `a`, `a/b`. */
export function parentFolders(path: string): string[] {
  const parts = path.split('/').slice(0, -1);
  return parts.map((_, i) => parts.slice(0, i + 1).join('/'));
}

/** Bytes in the one human format the file views use: 734 B, 47 KB, 1.2 MB. */
export function fileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

interface Row {
  node: FileNode;
  level: number;
  setsize: number;
  posinset: number;
  parent: string | null;
}

/**
 * <kt-file-tree label="Files" [entries]="tree.entries" [selected]="path" [link]="linkFn" />: a repository's
 * files as a WAI-ARIA tree (kata-files design.md Decision 6). Folders start collapsed except those on
 * the way to `selected`. One tab stop; Up/Down move, Right opens or enters a folder, Left closes it or
 * goes to the parent, Home/End jump, Enter or Space toggles a folder; a file is a link (Enter follows it).
 */
@Component({
  selector: 'kt-file-tree',
  imports: [Icon, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'tree', '[attr.aria-label]': 'label()', '(keydown)': 'onKey($event)', '(focusin)': 'onFocus($event)' },
  template: `
    @for (r of rows(); track r.node.path) {
      @let n = r.node;
      @if (n.kind === 'folder') {
        <div role="treeitem" class="item" [attr.data-path]="n.path" [attr.aria-expanded]="isOpen(n.path)" [attr.aria-level]="r.level"
             [attr.aria-setsize]="r.setsize" [attr.aria-posinset]="r.posinset" [tabIndex]="n.path === tabbable() ? 0 : -1"
             [style.--level]="r.level - 1" (click)="toggle(n.path)">
          <kt-icon class="chevron" [name]="isOpen(n.path) ? 'chevron-down' : 'chevron-right'" />
          <kt-icon [name]="isOpen(n.path) ? 'folder-open' : 'folder'" /><span class="name">{{ n.name }}</span>
        </div>
      } @else if (n.kind === 'submodule') {
        <div role="treeitem" class="item" [attr.data-path]="n.path" [attr.aria-level]="r.level" [attr.aria-setsize]="r.setsize"
             [attr.aria-posinset]="r.posinset" [tabIndex]="n.path === tabbable() ? 0 : -1" [style.--level]="r.level - 1">
          <span class="chevron"></span><kt-icon name="repository" /><span class="name">{{ n.name }}</span><span class="size">submodule</span>
        </div>
      } @else {
        <a role="treeitem" class="item" [routerLink]="link()(n.path)" [attr.data-path]="n.path" [attr.aria-selected]="n.path === selected()"
           [attr.aria-level]="r.level" [attr.aria-setsize]="r.setsize" [attr.aria-posinset]="r.posinset"
           [tabIndex]="n.path === tabbable() ? 0 : -1" [style.--level]="r.level - 1">
          <span class="chevron"></span><kt-icon name="file" /><span class="name">{{ n.name }}</span><span class="size">{{ size(n.size) }}</span>
        </a>
      }
    }
  `,
  styles: `
    :host { display: block; font-size: var(--font-size-m); }
    .item {
      display: flex;
      align-items: center;
      gap: var(--space-1);
      min-height: 2rem;
      padding: 0 var(--space-2) 0 calc(var(--space-1) + var(--level) * 1.1rem);
      color: var(--color-text);
      text-decoration: none;
      border-radius: var(--radius-m);
      cursor: pointer;
      user-select: none;
    }
    .item:hover { background: var(--color-surface-hover); }
    .item:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
    .item[aria-selected='true'] { color: var(--color-primary); background: var(--color-primary-selected); font-weight: 500; }
    .chevron { flex: none; width: 1.1em; color: var(--color-text-muted); }
    .name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .size { flex: none; font-size: var(--font-size-s); color: var(--color-text-muted); font-variant-numeric: tabular-nums; }
  `,
})
export class FileTree {
  readonly label = input('Files');
  readonly entries = input.required<readonly RepoTreeEntry[]>();
  readonly selected = input<string | null>(null);
  readonly link = input.required<FileLink>();

  protected readonly size = fileSize;
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly tree = computed(() => buildFileTree(this.entries()));
  /** Folders the user opened stay open; a new selection opens the folders on its way. */
  private readonly expanded = linkedSignal<string | null, ReadonlySet<string>>({
    source: this.selected,
    computation: (sel, prev) => new Set([...(prev?.value ?? []), ...parentFolders(sel ?? '')]),
  });
  private readonly active = signal<string | null>(null);

  protected readonly rows = computed(() => {
    const out: Row[] = [];
    const open = this.expanded();
    const walk = (nodes: FileNode[], level: number, parent: string | null) =>
      nodes.forEach((node, i) => {
        out.push({ node, level, setsize: nodes.length, posinset: i + 1, parent });
        if (node.kind === 'folder' && open.has(node.path)) walk(node.children, level + 1, node.path);
      });
    walk(this.tree(), 1, null);
    return out;
  });

  /** The one item in the tab order: the last focused, else the selected file, else the first row. */
  protected readonly tabbable = computed(() => {
    const visible = new Set(this.rows().map((r) => r.node.path));
    return [this.active(), this.selected()].find((p) => p != null && visible.has(p)) ?? this.rows()[0]?.node.path ?? null;
  });

  protected isOpen(path: string): boolean {
    return this.expanded().has(path);
  }

  protected toggle(path: string): void {
    const next = new Set(this.expanded());
    if (!next.delete(path)) next.add(path);
    this.expanded.set(next);
    this.active.set(path);
  }

  protected onFocus(e: FocusEvent): void {
    const path = (e.target as HTMLElement).closest('[data-path]')?.getAttribute('data-path');
    if (path != null) this.active.set(path);
  }

  protected onKey(e: KeyboardEvent): void {
    const rows = this.rows();
    const i = rows.findIndex((r) => r.node.path === this.tabbable());
    const r = rows[i];
    if (!r) return;
    const folder = r.node.kind === 'folder';
    const open = folder && this.isOpen(r.node.path);
    let to: number | undefined;
    switch (e.key) {
      case 'ArrowDown': to = Math.min(i + 1, rows.length - 1); break;
      case 'ArrowUp': to = Math.max(i - 1, 0); break;
      case 'Home': to = 0; break;
      case 'End': to = rows.length - 1; break;
      case 'ArrowRight':
        if (folder && !open) this.toggle(r.node.path);
        else if (open) to = i + 1;
        break;
      case 'ArrowLeft':
        if (open) this.toggle(r.node.path);
        else if (r.parent !== null) to = rows.findIndex((x) => x.node.path === r.parent);
        break;
      case 'Enter':
      case ' ':
        if (!folder) return; // a file is a link: Enter follows it natively
        this.toggle(r.node.path);
        break;
      default:
        return;
    }
    e.preventDefault();
    const path = to === undefined ? undefined : rows[to]?.node.path;
    if (path === undefined) return;
    this.active.set(path);
    Array.from(this.host.querySelectorAll<HTMLElement>('[data-path]')).find((el) => el.dataset['path'] === path)?.focus();
  }
}
