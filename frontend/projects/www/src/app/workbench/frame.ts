import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { Action, Icon } from '@katalog/shared';
import { EditorArea } from './editor/editor-area';
import { MachineSession, isLocalCallbackSignIn } from './machine/machine-session';
import { WorkbenchNotices } from './notices';
import { StatusBar } from './status-bar';
import { TerminalPanel } from './terminal/terminal-panel';
import { KataView } from './kata/kata-view';
import { QuestionsView } from './questions/questions-view';
import { FilesView } from './views/files-view';
import { SyncView } from './views/sync-view';
import { WorkbenchUi, isNewTerminalKey, questionnaireIdOf, type SideView } from './workbench-ui';

/** Share of the editor column the bottom panel takes in each preset. */
const PRESET_PANEL: Record<'agent' | 'code', number> = { agent: 0.62, code: 0.3 };

/**
 * The workbench frame (ux.html § 6): activity bar switching the side bar's views (Kata, Files, Questions, Sync), editor
 * tabs, the bottom panel of terminals, the status bar, two splitters.
 */
@Component({
  selector: 'kt-workbench-frame',
  imports: [Action, Icon, EditorArea, KataView, FilesView, QuestionsView, SyncView, TerminalPanel, StatusBar, WorkbenchNotices],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-workbench-notices />
    @if (offer(); as url) {
      <div class="offer" role="status">
        <span>The machine wants to open <a [href]="url" target="_blank" rel="noopener">{{ short(url) }}</a></span>
        <a ktAction kind="text" icon="external" [href]="url" target="_blank" rel="noopener" (click)="offer.set(null)">Open</a>
        <button ktAction kind="text" (click)="offer.set(null)">Dismiss</button>
      </div>
    }
    <div class="main" #main [style.--side]="side() + 'px'" [class.no-side]="!ui.view()">
      <nav class="activity" aria-label="Workbench views">
        @for (v of views; track v.id) {
          <button type="button" [class.on]="ui.view() === v.id" [attr.aria-pressed]="ui.view() === v.id" [attr.aria-label]="v.label" [title]="v.label"
                  [attr.data-view]="v.id" (click)="ui.toggleView(v.id)">
            <kt-icon [name]="v.icon" />
            @if (v.id === 'sync' && unpushedCount()) { <span class="badge">{{ unpushedCount() }}</span> }
            @if (v.id === 'questions' && ui.unanswered()) { <span class="badge" data-testid="questions-badge">{{ ui.unanswered() }}</span> }
          </button>
        }
      </nav>
      @if (ui.view(); as v) {
        <aside class="sidebar" [attr.aria-label]="labels[v]">
          @switch (v) {
            @case ('kata') { <kt-kata-view /> }
            @case ('files') { <kt-files-view /> }
            @case ('questions') { <kt-questions-view /> }
            @default { <kt-sync-view /> }
          }
        </aside>
        <div class="splitter v" role="separator" aria-orientation="vertical" aria-label="Resize the side bar" (pointerdown)="drag($event, 'side')"></div>
      }
      <div class="column" #column [style.--panel]="panel() * 100 + '%'">
        <kt-editor-area class="editor" />
        <div class="splitter h" role="separator" aria-orientation="horizontal" aria-label="Resize the terminal panel" (pointerdown)="drag($event, 'panel')"></div>
        <kt-terminal-panel class="panel" />
      </div>
    </div>
    <kt-status-bar />
  `,
  styles: `
    :host { display: flex; flex-direction: column; height: 100%; min-height: 0; background: var(--color-bg); }
    .offer { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-1) var(--space-3); font-size: var(--font-size-s); background: var(--color-surface); border-bottom: 1px solid var(--color-border); }
    .offer > span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .main { flex: 1; min-height: 0; display: grid; grid-template-columns: 3rem var(--side) 4px minmax(0, 1fr); }
    .main.no-side { grid-template-columns: 3rem minmax(0, 1fr); }
    .activity { display: flex; flex-direction: column; align-items: center; gap: var(--space-1); padding-top: var(--space-2); background: var(--color-surface-sunken); border-right: 1px solid var(--color-border); }
    .activity button { position: relative; min-height: 0; width: 2.4rem; height: 2.4rem; padding: 0; color: var(--color-text-muted); background: transparent; border: 0; border-radius: var(--radius-m); }
    .activity button.on { color: var(--color-text); box-shadow: inset 2px 0 0 var(--color-primary); }
    .activity button:hover { background: var(--color-surface-hover); }
    .badge { position: absolute; top: 2px; right: 2px; min-width: 1rem; padding: 0 3px; font-size: 0.65rem; line-height: 1rem; border-radius: var(--radius-pill); color: var(--color-text-inverse, #fff); background: var(--color-ember); }
    .sidebar { min-width: 0; overflow: auto; background: var(--color-surface); }
    .splitter { background: var(--color-border); touch-action: none; }
    .splitter.v { cursor: col-resize; }
    .splitter.h { height: 4px; cursor: row-resize; flex: none; }
    .splitter:hover { background: var(--color-primary); }
    .column { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
    .editor { flex: 1 1 calc(100% - var(--panel)); min-height: 3rem; }
    .panel { flex: 0 0 var(--panel); min-height: 4rem; }
    @media (max-width: 48rem) { .main { grid-template-columns: 3rem minmax(0, 1fr); } .sidebar, .splitter.v { display: none; } }
  `,
})
export class WorkbenchFrame {
  protected readonly machine = inject(MachineSession);
  protected readonly ui = inject(WorkbenchUi);
  private readonly main = viewChild.required<ElementRef<HTMLElement>>('main');
  private readonly column = viewChild.required<ElementRef<HTMLElement>>('column');
  protected readonly views: { id: SideView; label: string; icon: 'kata' | 'file' | 'question' | 'sync' }[] = [
    { id: 'kata', label: 'Kata', icon: 'kata' },
    { id: 'files', label: 'Files', icon: 'file' },
    { id: 'questions', label: 'Questions', icon: 'question' },
    { id: 'sync', label: 'Sync', icon: 'sync' },
  ];
  protected readonly labels: Record<SideView, string> = { kata: 'Kata', files: 'Files', questions: 'Questions', sync: 'Sync' };
  protected readonly side = signal(280);
  protected readonly panel = signal(PRESET_PANEL[this.ui.preset()]);
  protected readonly unpushedCount = computed(() => this.machine.unpushed().length);
  /** A URL the guest asked to open (xdg-open), offered rather than opened (spec "Machine environment"). */
  protected readonly offer = signal<string | null>(null);

  constructor() {
    effect(() => this.panel.set(PRESET_PANEL[this.ui.preset()]));
    // A questionnaire is a form: in the Terminal focus layout its half is too small to use (UAT round 2, finding 7).
    // Shown in front, it switches to Editor focus for now (the saved preset stays).
    effect(() => {
      if (this.ui.activeTab()?.kind === 'questionnaire' && untracked(() => this.ui.preset()) === 'agent') this.ui.preset.set('code');
    });
    const sub = this.machine.openUrl.subscribe((url) => {
      // The agent's sign-in URL has its own control in the connect strip.
      // A questionnaire's address opens its tab instead (WorkbenchUi).
      // Claude Code's local-callback sign-in is never offered: one sign-in path, the strip's (UAT finding 4).
      if (isLocalCallbackSignIn(url)) return;
      if (this.machine.agentSignIn().url !== url && !questionnaireIdOf(url, [location.origin, this.machine.publicUrl()])) this.offer.set(url);
    });
    // Ctrl+Shift+` opens a new shell terminal wherever the focus is (editor, terminal, page), as in VS Code: caught
    // before Monaco or xterm.js see it.
    const keys = (e: KeyboardEvent) => {
      if (!isNewTerminalKey(e)) return;
      e.preventDefault();
      e.stopPropagation();
      if (e.type === 'keydown' && !e.repeat && this.machine.state() === 'running') void this.ui.newShell();
    };
    window.addEventListener('keydown', keys, true);
    inject(DestroyRef).onDestroy(() => {
      sub.unsubscribe();
      window.removeEventListener('keydown', keys, true);
    });
  }

  protected short(url: string): string {
    return url.length > 80 ? `${url.slice(0, 77)}…` : url;
  }

  protected drag(e: PointerEvent, what: 'side' | 'panel'): void {
    e.preventDefault();
    const el = e.target as HTMLElement;
    el.setPointerCapture(e.pointerId);
    const main = this.main().nativeElement.getBoundingClientRect();
    const col = this.column().nativeElement.getBoundingClientRect();
    const move = (m: PointerEvent) => {
      if (what === 'side') this.side.set(Math.max(160, Math.min(main.width * 0.5, m.clientX - main.left - 48)));
      else this.panel.set(Math.max(0.12, Math.min(0.88, (col.bottom - m.clientY) / col.height)));
    };
    const up = () => {
      el.removeEventListener('pointermove', move);
      el.removeEventListener('pointerup', up);
    };
    el.addEventListener('pointermove', move);
    el.addEventListener('pointerup', up);
  }
}
