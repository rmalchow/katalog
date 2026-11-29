import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { fileLanguage } from '../../code/language';
import type { RepoFile } from '../../models';
import { FileView } from './file-view';

const CLONE = 'git clone https://www.katalog.test/git/alice/go-worker-pool.git';
const at = (f: Partial<RepoFile> & { path: string }): RepoFile => ({ ref: 'v1.0.0', commit: '3f1c', size: 734, kind: 'file', ...f });
const GO = at({ path: 'pool.go', content: Array.from({ length: 40 }, (_, i) => `// line ${i + 1}`).join('\n') });

@Component({
  imports: [FileView],
  template: `<kt-file-view [file]="file()" [cloneCommand]="clone" [truncated]="truncated()" />`,
})
class Host {
  readonly clone = CLONE;
  readonly file = signal<RepoFile>(GO);
  readonly truncated = signal(false);
}

async function setup(file: RepoFile) {
  const f = TestBed.createComponent(Host);
  f.componentInstance.file.set(file);
  await f.whenStable();
  return { f, el: f.nativeElement as HTMLElement };
}

describe('fileLanguage', () => {
  it('derives the language from the extension or the whole name through the tech registry', () => {
    expect(fileLanguage('pool.go')).toBe('go');
    expect(fileLanguage('internal/queue/queue.go')).toBe('go');
    expect(fileLanguage('katalog.yaml')).toBe('yaml');
    expect(fileLanguage('deploy/Dockerfile')).toBe('dockerfile');
    expect(fileLanguage('Makefile')).toBe('makefile');
    expect(fileLanguage('README.md')).toBe('md');
    expect(fileLanguage('go.mod')).toBeNull();
    expect(fileLanguage('.gitignore')).toBeNull();
  });
});

describe('FileView', () => {
  it('shows a text file in full in a code block with its language', async () => {
    const { el } = await setup(GO);
    expect(el.querySelector('.tab')?.textContent?.trim()).toBe('pool.go');
    expect(el.querySelector('.size')?.textContent).toBe('734 B');
    expect(el.querySelector('kt-code-block .label')?.textContent).toBe('Go');
    expect(el.querySelectorAll('.kt-code-line').length).toBe(40);
    expect(el.textContent).not.toContain('Show all');
    expect(el.querySelector('[role=tab]')).toBeNull();
  });

  it('says why a binary or too large file is not shown and offers the clone command', async () => {
    const { f, el } = await setup(at({ path: 'docs/diagram.png', size: 48211, binary: true }));
    expect(el.querySelector('.tab')?.textContent?.trim()).toBe('diagram.png');
    expect(el.querySelector('.size')?.getAttribute('title')).toBe('docs/diagram.png');
    expect(el.querySelector('.size')?.textContent).toBe('47 KB');
    expect(el.querySelector('[data-testid=unshown]')?.textContent).toContain('binary file');
    expect(el.querySelector('kt-copy-command')?.textContent).toContain(CLONE);
    expect(el.querySelector('kt-code-block')).toBeNull();
    f.componentInstance.file.set(at({ path: 'data.json', size: 2_000_000, tooLarge: true }));
    await f.whenStable();
    expect(el.querySelector('[data-testid=unshown]')?.textContent).toContain('larger than 1 MiB');
  });

  it('notes a truncated tree', async () => {
    const { f, el } = await setup(GO);
    expect(el.querySelector('kt-notice')).toBeNull();
    f.componentInstance.truncated.set(true);
    await f.whenStable();
    expect(el.querySelector('kt-notice')?.textContent).toContain('more files than listed');
  });

  it('renders Markdown, with Preview and Source tabs', async () => {
    const { f, el } = await setup(at({ path: 'TEACHER.md', content: '# Teacher\n\nHints **here**.' }));
    await vi.waitFor(() => expect(el.querySelector('.prose h2')?.textContent).toBe('Teacher'), { timeout: 10_000 });
    const [rendered, source] = [...el.querySelectorAll<HTMLButtonElement>('[role=tab]')];
    expect(rendered!.textContent?.trim()).toBe('TEACHER.md');
    expect(rendered!.getAttribute('aria-selected')).toBe('true');
    expect(source!.textContent?.trim()).toBe('Source');
    source!.click();
    await f.whenStable();
    expect(el.querySelector('.prose')).toBeNull();
    expect(el.querySelector('kt-code-block .label')?.textContent).toBe('Markdown');
    expect(el.querySelector('kt-code-block')?.textContent).toContain('Hints **here**.');
  });
});
