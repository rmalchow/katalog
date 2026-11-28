import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { describe, expect, it } from 'vitest';
import type { RepoTreeEntry } from '../../models';
import { FileTree, buildFileTree, fileSize, parentFolders } from './file-tree';

const ENTRIES: RepoTreeEntry[] = [
  { path: 'README.md', size: 1840, kind: 'file' },
  { path: 'go.mod', size: 52, kind: 'file' },
  { path: 'internal/queue/queue.go', size: 48211, kind: 'file' },
  { path: 'internal/worker.go', size: 734, kind: 'file' },
  { path: 'pool.go', size: 734, kind: 'file' },
  { path: 'vendor/lib', size: 0, kind: 'submodule' },
];

@Component({
  imports: [FileTree],
  template: `<kt-file-tree [entries]="entries" [selected]="selected()" [link]="link" />`,
})
class Host {
  readonly entries = ENTRIES;
  readonly selected = signal<string | null>('internal/queue/queue.go');
  readonly link = (p: string) => ['/files', ...p.split('/')];
}

async function setup(selected: string | null = 'internal/queue/queue.go') {
  TestBed.configureTestingModule({ providers: [provideRouter([])] });
  const f = TestBed.createComponent(Host);
  f.componentInstance.selected.set(selected);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const items = () => [...el.querySelectorAll<HTMLElement>('[role=treeitem]')];
  const paths = () => items().map((i) => i.dataset['path']);
  const key = async (k: string) => {
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }));
    await f.whenStable();
  };
  const focused = () => (document.activeElement as HTMLElement).dataset['path'];
  return { f, el, items, paths, key, focused };
}

describe('buildFileTree', () => {
  it('builds folders from the paths, folders first, then files, each by name', () => {
    const t = buildFileTree(ENTRIES);
    expect(t.map((n) => `${n.kind}:${n.name}`)).toEqual(['folder:internal', 'folder:vendor', 'file:README.md', 'file:go.mod', 'file:pool.go']);
    const internal = t[0]!;
    expect(internal.children.map((n) => n.path)).toEqual(['internal/queue', 'internal/worker.go']);
    expect(internal.children[0]!.children[0]).toMatchObject({ name: 'queue.go', size: 48211, kind: 'file' });
  });

  it('names the folders on the way and formats sizes', () => {
    expect(parentFolders('internal/queue/queue.go')).toEqual(['internal', 'internal/queue']);
    expect(parentFolders('pool.go')).toEqual([]);
    expect([0, 734, 48211, 1258291].map(fileSize)).toEqual(['0 B', '734 B', '47 KB', '1.2 MB']);
  });
});

describe('FileTree', () => {
  it('expands the folders on the way to the selected file and links files', async () => {
    const { el, paths } = await setup();
    expect(el.querySelector('kt-file-tree')?.getAttribute('role')).toBe('tree');
    expect(paths()).toEqual(['internal', 'internal/queue', 'internal/queue/queue.go', 'internal/worker.go', 'vendor', 'README.md', 'go.mod', 'pool.go']);
    const sel = el.querySelector<HTMLAnchorElement>('[aria-selected=true]')!;
    expect(sel.dataset['path']).toBe('internal/queue/queue.go');
    expect(sel.getAttribute('href')).toBe('/files/internal/queue/queue.go');
    expect(sel.textContent).toContain('47 KB');
    expect(sel.getAttribute('aria-level')).toBe('3');
    expect(el.querySelector('[data-path=internal]')?.getAttribute('aria-expanded')).toBe('true');
  });

  it('starts collapsed without a selection and has one tab stop', async () => {
    const { items, paths } = await setup(null);
    expect(paths()).toEqual(['internal', 'vendor', 'README.md', 'go.mod', 'pool.go']);
    expect(items().map((i) => i.tabIndex)).toEqual([0, -1, -1, -1, -1]);
  });

  it('follows the tree keyboard pattern', async () => {
    const { items, paths, key, focused } = await setup(null);
    items()[0]!.focus();
    await key('ArrowRight'); // opens internal
    expect(paths()).toContain('internal/queue');
    expect(focused()).toBe('internal');
    await key('ArrowRight'); // enters it
    expect(focused()).toBe('internal/queue');
    await key('ArrowDown');
    expect(focused()).toBe('internal/worker.go');
    await key('ArrowLeft'); // a file goes to its parent
    expect(focused()).toBe('internal');
    await key('ArrowLeft'); // an open folder closes
    expect(paths()).not.toContain('internal/queue');
    await key('End');
    expect(focused()).toBe('pool.go');
    expect(items().filter((i) => i.tabIndex === 0).map((i) => i.dataset['path'])).toEqual(['pool.go']);
    await key('Home');
    expect(focused()).toBe('internal');
    await key('Enter'); // toggles a folder
    expect(paths()).toContain('internal/queue');
    await key('ArrowUp'); // stays at the top
    expect(focused()).toBe('internal');
  });

  it('keeps folders the user opened when the selection changes', async () => {
    const { f, el, paths } = await setup('pool.go');
    el.querySelector<HTMLElement>('[data-path=vendor]')!.click();
    f.componentInstance.selected.set('internal/worker.go');
    await f.whenStable();
    expect(paths()).toContain('vendor/lib');
    expect(paths()).toContain('internal/worker.go');
  });
});
