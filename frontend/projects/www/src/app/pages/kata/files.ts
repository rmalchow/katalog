import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  Action,
  ApiClient,
  CopyCommand,
  Events,
  FileTree,
  FileView,
  Icon,
  Section,
  Split,
  State,
  type RepoFile,
  type RepoTree,
} from '@katalog/shared';
import { KataPage } from './kata';

/** `/katas/:owner/:name/files[/<path…>][?version=]`: the Files tab (kata-files design.md Decisions 5, 7, 8). */
@Component({
  selector: 'kt-kata-files',
  imports: [RouterLink, Action, CopyCommand, FileTree, FileView, Icon, Section, Split, State],
  template: `
    @if (!page.signedIn()) {
      <kt-section heading="Sign in to see the files" icon="lock">
        <p class="muted">The files of a kata are shown to signed-in users.</p>
        <p><a ktAction tone="primary" routerLink="/signin" [queryParams]="{ returnTo: router.url }">Sign in</a></p>
      </kt-section>
    } @else if (treeError()) {
      <kt-state kind="error" [error]="treeError()" (retry)="loadTree()" />
    } @else if (!tree()) {
      <kt-state kind="loading" />
    } @else if (tree()!.commit === null) {
      <kt-section heading="Nothing pushed yet" icon="branch">
        <p class="muted">The repository has no commits. Clone it, add your files and push them to <code>main</code>.</p>
        <kt-copy-command [command]="page.clone()" />
      </kt-section>
    } @else {
      <kt-split class="files">
        <div start class="side">
          <button type="button" class="disclosure" aria-controls="kata-files-tree" [attr.aria-expanded]="open()" (click)="open.set(!open())">
            <kt-icon [name]="open() ? 'chevron-down' : 'chevron-right'" /> Files @if (selected(); as s) { <span class="muted">· {{ s }}</span> }
          </button>
          <kt-file-tree id="kata-files-tree" [class.closed]="!open()" [entries]="tree()!.entries" [selected]="selected()" [link]="link" />
        </div>
        <div end class="file">
          @if (fileError()) {
            <kt-state kind="error" [error]="fileError()" (retry)="loadFile()" />
          } @else if (file(); as f) {
            <kt-file-view [file]="f" [cloneCommand]="page.clone()" [truncated]="!!tree()!.truncated" />
          } @else if (selected()) {
            <kt-state kind="loading" />
          } @else {
            <p class="muted">Select a file.</p>
          }
        </div>
      </kt-split>
    }
  `,
  styles: `
    :host { display: contents; }
    p { margin: 0; }
    /* Tree and file form one pane of fixed height; each scrolls inside it, the page does not. */
    .side, .file { display: flex; flex-direction: column; min-width: 0; min-height: 0; height: clamp(24rem, calc(100dvh - 14rem), 60rem); }
    .side { gap: var(--space-3); }
    kt-file-tree { flex: 1; min-height: 0; overflow: auto; padding: var(--space-1); border: 1px solid var(--color-border); border-radius: var(--radius-m); }
    .file > kt-file-view { flex: 1; }
    .disclosure { display: none; }
    /* The split stacks below 48rem (beside the kata sidebar, kata.ts): too narrow for tree and file, the tree goes behind its toggle. */
    @container kt-split (max-width: 48rem) {
      .side { height: auto; }
      kt-file-tree { flex: none; max-height: 50dvh; }
      .file { height: 75dvh; }
      .disclosure {
        display: flex; align-items: center; gap: var(--space-1); min-height: var(--control-height); padding: 0 var(--space-2);
        font: inherit; font-weight: 500; text-align: start; color: var(--color-text); background: none;
        border: 1px solid var(--color-border); border-radius: var(--radius-m); cursor: pointer; overflow-wrap: anywhere;
      }
      .disclosure:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 2px; }
      kt-file-tree.closed { display: none; }
    }
  `,
})
export class KataFilesPage {
  protected readonly page = inject(KataPage);
  protected readonly router = inject(Router);
  private readonly api = inject(ApiClient);

  /** From the matcher: the segments after `files/`, joined. */
  readonly path = input<string>();

  protected readonly tree = signal<RepoTree | null>(null);
  protected readonly treeError = signal<unknown>(null);
  protected readonly file = signal<RepoFile | null>(null);
  protected readonly fileError = signal<unknown>(null);
  /** The narrow-column disclosure; closed once a file is chosen. */
  protected readonly open = signal(false);

  /** The path in the address, else README.md when the tree has one. */
  protected readonly selected = computed(() => {
    const p = this.path();
    if (p) return p;
    return this.tree()?.entries.some((e) => e.path === 'README.md') ? 'README.md' : null;
  });
  /** The ref the tree resolved to (`?version=` or the api's default), carried by every file link. */
  protected readonly link = (path: string) =>
    this.router.createUrlTree(['/katas', this.page.owner(), this.page.name(), 'files', ...path.split('/')], {
      queryParams: { version: this.tree()?.ref ?? this.page.version() ?? null },
    });

  private loadedFor = '';
  private treeSeq = 0;
  private fileSeq = 0;

  constructor() {
    this.page.tab.set('files');
    effect(() => {
      const [owner, name, version, signedIn] = [this.page.owner(), this.page.name(), this.page.version(), this.page.signedIn()];
      untracked(() => {
        // A file link names the ref the tree already shows (`?version=` appears): nothing to reload.
        const t = this.tree();
        if (signedIn && t && t.ref === version && this.loadedFor === `${owner}/${name}`) return;
        this.tree.set(null);
        this.file.set(null);
        if (signedIn) void this.loadTree();
      });
    });
    effect(() => {
      const [path, tree] = [this.selected(), this.tree()];
      untracked(() => {
        if (this.file()?.path !== path) this.file.set(null);
        this.fileError.set(null);
        if (path && tree) void this.loadFile();
      });
    });
    effect(() => this.open.set(!this.selected()));
    // Tags never move: a version view refreshes only when a version is published; `main` on every push.
    inject(Events).on(
      ['kata.updated', 'kata.version.published'],
      (e) => this.page.isThis(e.kata) && (e.type === 'kata.version.published' || this.tree()?.ref === 'main'),
      () => this.loadTree(true),
    );
  }

  private base(): string {
    return `/api/v1/katas/${encodeURIComponent(this.page.owner())}/${encodeURIComponent(this.page.name())}`;
  }

  /** `quiet`: a live refresh keeps what is shown (setting the tree reloads the open file). */
  protected async loadTree(quiet = false): Promise<void> {
    const n = ++this.treeSeq;
    const [version, kata] = [this.page.version(), `${this.page.owner()}/${this.page.name()}`];
    if (!quiet) this.treeError.set(null);
    try {
      const t = await this.api.get<RepoTree>(`${this.base()}/tree`, version ? { ref: version } : {});
      if (n !== this.treeSeq) return;
      this.loadedFor = kata;
      this.tree.set(t);
    } catch (e) {
      if (n === this.treeSeq && !quiet) this.treeError.set(e);
    }
  }

  protected async loadFile(): Promise<void> {
    const [path, tree] = [this.selected(), this.tree()];
    if (!path || !tree) return;
    const n = ++this.fileSeq;
    const url = `${this.base()}/files/${path.split('/').map(encodeURIComponent).join('/')}`;
    try {
      const f = await this.api.get<RepoFile>(url, { ref: tree.ref });
      if (n === this.fileSeq) this.file.set(f);
    } catch (e) {
      if (n === this.fileSeq) this.fileError.set(e);
    }
  }
}
