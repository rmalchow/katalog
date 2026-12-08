import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { Icon, Theme } from '@katalog/shared';
import { MachineSession } from '../machine/machine-session';
import { QuestionnaireTab } from '../questions/questionnaire-tab';
import { MarkdownTab } from './markdown-tab';
import { WorkbenchUi, shownPath } from '../workbench-ui';
import * as monaco from './monaco';

// Monaco tabs over /work (ux.html § 6, design.md Decision 9): one model per open file, saved to the machine one
// second after the last edit; a file the guest changes updates its tab unless the tab has unsaved edits.

(self as unknown as { MonacoEnvironment: monaco.Environment }).MonacoEnvironment = {
  getWorker: () => new Worker(new URL('./editor.worker', import.meta.url), { type: 'module' }),
};

const SAVE_DELAY_MS = 1000;
const MAX_BYTES = 2 * 1024 * 1024;

/** Models outlive the component (navigating away and back keeps unsaved text and undo). */
const models = new Map<string, monaco.editor.ITextModel>();
const saveTimers = new Map<string, ReturnType<typeof setTimeout>>();

function languageOf(path: string): string | undefined {
  const name = path.slice(path.lastIndexOf('/') + 1).toLowerCase();
  if (name === 'dockerfile') return 'dockerfile';
  if (name === 'makefile') return 'shell';
  const ext = name.includes('.') ? `.${name.split('.').pop()}` : '';
  return monaco.languages.getLanguages().find((l) => l.extensions?.includes(ext))?.id;
}

/** Set while the machine's version of a file is applied to its model. */
let applyingGuest = false;

@Component({
  selector: 'kt-editor-area',
  imports: [Icon, MarkdownTab, QuestionnaireTab],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="tabs" #tabs role="tablist" aria-label="Open files">
      @for (t of ui.tabs(); track t.path) {
        <div class="tab" role="tab" [attr.aria-selected]="t.path === ui.active()" [class.active]="t.path === ui.active()" [class.questionnaire]="t.kind === 'questionnaire'"
             [attr.data-path]="t.path" [attr.data-kind]="t.kind" (click)="ui.active.set(t.path)" (keydown.enter)="ui.active.set(t.path)" tabindex="0" [title]="t.kind === 'questionnaire' ? t.title : shown(t.ref ?? t.path)">
          @if (t.kind === 'questionnaire') { <kt-icon name="question" class="kind" /> } @else if (t.kind === 'markdown') { <kt-icon name="file" class="kind" /> }
          <span class="name">{{ t.title }}</span>
          @if (t.dirty) { <span class="dot" aria-label="unsaved"></span> }
          <button type="button" class="x" [attr.aria-label]="'Close ' + t.title" (click)="close(t.path, $event)"><kt-icon name="close" /></button>
        </div>
      }
    </div>
    @if (fileTab(); as t) {
      <div class="bar">
        <span class="path kit-mono" data-testid="editor-path" [title]="shown(t.path)">{{ crumbs(t.path) }}</span>
        @if (t.changedInMachine) {
          <span class="changed" role="status">Changed in the machine. Your text is kept.
            <button type="button" class="link" (click)="reload(t.path)">Load the machine's version</button></span>
        } @else if (agentEdited()) {
          <span class="muted">Edited by {{ machine.agentTitle() }}</span>
        }
        <span class="keys" data-testid="editor-keys">Esc leaves the editor · Ctrl+M: Tab moves focus</span>
        <label class="follow"><input type="checkbox" [checked]="ui.followEdits()" (change)="ui.setFollowEdits($any($event.target).checked)" /> Follow edits</label>
      </div>
    }
    <div class="host" #host [class.hidden]="!fileTab() || unreadable()"></div>
    @if (ui.activeTab(); as t) {
      @if (t.kind === 'questionnaire') {
        <!-- One instance per questionnaire: switching tabs saves the drafts of the one left. -->
        @for (x of [t]; track x.path) { <kt-questionnaire-tab class="doc" [id]="x.ref!" /> }
      } @else if (t.kind === 'markdown') {
        <kt-markdown-tab class="doc" [path]="t.ref!" />
      }
    }
    @if (unreadable(); as why) {
      <div class="empty"><kt-icon name="file" /> {{ why }}</div>
    } @else if (!ui.activeTab()) {
      <div class="empty">
        <kt-icon name="file" />
        <p>Open a file from the Files view. With Follow edits on, files {{ machine.agentTitle() }} changes open here by themselves.</p>
      </div>
    }
  `,
  styles: `
    :host { display: flex; flex-direction: column; min-height: 0; min-width: 0; height: 100%; background: var(--color-surface); }
    .tabs { display: flex; overflow-x: auto; background: var(--color-surface-sunken); border-bottom: 1px solid var(--color-border); flex: none; }
    .tab {
      display: inline-flex; align-items: center; gap: var(--space-1); padding: 0 var(--space-1) 0 var(--space-3); height: 2.1rem;
      font-size: var(--font-size-s); color: var(--color-text-muted); border-right: 1px solid var(--color-border); cursor: pointer; white-space: nowrap;
    }
    .tab.active { color: var(--color-text); background: var(--color-surface); box-shadow: inset 0 2px 0 var(--color-primary); }
    .tab.questionnaire .kind { color: var(--color-ember); }
    .tab.questionnaire.active { box-shadow: inset 0 2px 0 var(--color-ember); }
    .doc { flex: 1; min-height: 0; overflow: auto; }
    .dot { width: 0.5rem; height: 0.5rem; border-radius: 50%; background: var(--color-ember); }
    .x { min-height: 0; height: 1.5rem; width: 1.5rem; padding: 0; background: transparent; border: 0; color: inherit; }
    .x:hover { background: var(--color-surface-hover); }
    .bar { display: flex; align-items: center; gap: var(--space-3); padding: 2px var(--space-3); font-size: var(--font-size-xs); color: var(--color-text-muted); border-bottom: 1px solid var(--color-border); flex: none; }
    .path { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .changed { color: var(--tone-warn); }
    .link { min-height: 0; padding: 0; border: 0; background: none; color: var(--color-primary); text-decoration: underline; font-size: inherit; }
    .follow { display: inline-flex; align-items: center; gap: 4px; }
    .keys { white-space: nowrap; }
    @media (max-width: 64rem) { .keys { display: none; } }
    .host { flex: 1; min-height: 0; }
    .host.hidden { display: none; }
    .empty { flex: 1; display: grid; place-content: center; justify-items: center; gap: var(--space-2); padding: var(--space-5); color: var(--color-text-muted); text-align: center; max-width: 32rem; margin: 0 auto; }
  `,
})
export class EditorArea {
  protected readonly machine = inject(MachineSession);
  protected readonly ui = inject(WorkbenchUi);
  private readonly theme = inject(Theme);
  protected readonly shown = shownPath;
  /** The path bar: from the attempt or workspace folder on, as breadcrumbs (`go-worker-pool-1 › pool.go`). */
  protected crumbs(path: string): string {
    return shownPath(path).split('/').join(' › ');
  }
  private readonly host = viewChild.required<ElementRef<HTMLElement>>('host');
  private readonly tabsEl = viewChild.required<ElementRef<HTMLElement>>('tabs');
  private editor: monaco.editor.IStandaloneCodeEditor | null = null;
  private readonly now = signal(Date.now());
  /** Why the active file is not shown in the editor (binary, too large, gone), or null. */
  protected readonly unreadable = signal<string | null>(null);
  /** The active tab when it is a file (Monaco), else null. */
  protected readonly fileTab = computed(() => {
    const t = this.ui.activeTab();
    return t?.kind === 'file' ? t : null;
  });
  protected readonly agentEdited = computed(() => {
    const t = this.ui.activeTab();
    return !!t?.guestEditAt && this.now() - t.guestEditAt < 60_000;
  });

  constructor() {
    const destroy = inject(DestroyRef);
    afterNextRender(() => {
      this.editor = monaco.editor.create(this.host().nativeElement, {
        automaticLayout: true,
        fontFamily: 'JetBrains Mono Variable, JetBrains Mono, ui-monospace, monospace',
        fontLigatures: false,
        fontSize: 13,
        minimap: { enabled: false },
        scrollBeyondLastLine: false,
        // Sticky scroll drew over the first lines under the tab bar (UAT finding 11).
        stickyScroll: { enabled: false },
        ariaLabel: 'Editor. Press Escape to leave it, or Ctrl+M so that Tab moves focus.',
        theme: this.theme.mode() === 'dark' ? 'vs-dark' : 'vs',
      });
      // Keyboard users can leave the editor (UAT finding 9): Escape, when no widget or extra cursor wants it, focuses
      // the active tab; Ctrl+M (Monaco's tabFocusMode) makes Tab move focus instead of indenting.
      this.editor.addCommand(
        monaco.KeyCode.Escape,
        () => (this.tabsEl().nativeElement.querySelector<HTMLElement>('.tab.active') ?? this.tabsEl().nativeElement.querySelector<HTMLElement>('.tab'))?.focus(),
        '!suggestWidgetVisible && !findWidgetVisible && !parameterHintsVisible && !renameInputVisible && !inSnippetMode && !editorHasMultipleSelections && !inReferenceSearchEditor && !accessibilityHelpWidgetVisible',
      );
      this.show(untracked(this.fileTab)?.path ?? null);
    });
    effect(() => {
      const path = this.fileTab()?.path ?? null;
      if (this.editor) this.show(path);
    });
    effect(() => monaco.editor.setTheme(this.theme.mode() === 'dark' ? 'vs-dark' : 'vs'));
    const sub = this.machine.fileChanges.subscribe((c) => {
      if (c.by !== 'guest') return;
      for (const p of [c.path, c.to]) if (p && models.has(p)) this.onGuestChange(p);
    });
    const tick = setInterval(() => this.now.set(Date.now()), 10_000);
    destroy.onDestroy(() => {
      sub.unsubscribe();
      clearInterval(tick);
      for (const p of [...saveTimers.keys()]) this.save(p);
      this.editor?.dispose();
      this.editor = null;
    });
  }

  private read(path: string): string | null {
    const fs = this.machine.files;
    const st = fs?.stat(path);
    if (!fs || st?.type !== 'file') {
      this.unreadable.set('This file is not in the machine any more.');
      return null;
    }
    if ((st.size ?? 0) > MAX_BYTES) {
      this.unreadable.set('This file is too large for the editor. Open it in a shell terminal.');
      return null;
    }
    const bytes = fs.readFile(path);
    if (bytes.subarray(0, 8000).includes(0)) {
      this.unreadable.set('Binary file: not shown.');
      return null;
    }
    this.unreadable.set(null);
    return new TextDecoder().decode(bytes);
  }

  private model(path: string): monaco.editor.ITextModel | null {
    let m = models.get(path);
    if (m && !m.isDisposed()) {
      this.unreadable.set(null);
      return m;
    }
    const text = this.read(path);
    if (text === null) return null;
    m = monaco.editor.createModel(text, languageOf(path), monaco.Uri.file(path));
    m.onDidChangeContent((e) => {
      if (e.isFlush) return;
      // The machine's version applied (onGuestChange) is not the learner typing (Decision 4).
      if (!e.isUndoing && !e.isRedoing && !applyingGuest) this.ui.typed();
      this.ui.patch(path, { dirty: true });
      clearTimeout(saveTimers.get(path));
      saveTimers.set(path, setTimeout(() => this.save(path), SAVE_DELAY_MS));
    });
    models.set(path, m);
    return m;
  }

  private show(path: string | null): void {
    if (!this.editor) return;
    if (!path) {
      this.editor.setModel(null);
      this.unreadable.set(null);
      return;
    }
    this.editor.setModel(this.model(path));
  }

  /** Write the tab's text into /work: the guest sees it within a second (ux.html "saved to machine"). */
  private save(path: string): void {
    clearTimeout(saveTimers.get(path));
    saveTimers.delete(path);
    const m = models.get(path);
    if (!m || m.isDisposed()) return;
    this.machine.writeFile(path, m.getValue());
    this.ui.patch(path, { dirty: false, changedInMachine: false, savedAt: Date.now() });
  }

  private onGuestChange(path: string): void {
    const m = models.get(path);
    if (!m || m.isDisposed()) return;
    const tab = this.ui.tabs().find((t) => t.path === path);
    if (tab?.dirty) {
      this.ui.patch(path, { changedInMachine: true });
      return;
    }
    const st = this.machine.files?.stat(path);
    if (st?.type !== 'file') return;
    const text = new TextDecoder().decode(this.machine.files!.readFile(path));
    if (text === m.getValue()) return;
    // An edit operation, not setValue: the learner's undo stack and cursor survive the agent's change.
    applyingGuest = true;
    try {
      m.pushEditOperations([], [{ range: m.getFullModelRange(), text }], () => null);
    } finally {
      applyingGuest = false;
    }
    clearTimeout(saveTimers.get(path)); // the content came from the machine: nothing to save
    saveTimers.delete(path);
    this.ui.patch(path, { dirty: false });
  }

  /** Drop the learner's unsaved text for the machine's version. */
  protected reload(path: string): void {
    const m = models.get(path);
    const text = this.read(path);
    if (!m || text === null) return;
    clearTimeout(saveTimers.get(path));
    saveTimers.delete(path);
    m.setValue(text);
    this.ui.patch(path, { dirty: false, changedInMachine: false });
  }

  protected close(path: string, e: Event): void {
    e.stopPropagation();
    if (!path.startsWith('/')) {
      this.ui.close(path); // a questionnaire or a rendered file
      return;
    }
    if (saveTimers.has(path)) this.save(path);
    models.get(path)?.dispose();
    models.delete(path);
    this.ui.close(path);
  }
}
