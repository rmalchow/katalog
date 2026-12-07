import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';
import { DeviceStore, type LayoutPreset } from './machine/device-store';
import { MachineSession } from './machine/machine-session';

/** An editor tab: a file of /work (MemoryFs path, starting with "/"). */
export interface EditorTab {
  path: string;
  title: string;
  /** Edits not yet written to the machine (only this tab, ux.html "three places"). */
  dirty: boolean;
  /** The guest changed the file while the tab had unsaved edits: the learner's text is kept. */
  changedInMachine: boolean;
  /** When the guest last changed it (follow edits). */
  guestEditAt: number | null;
  savedAt: number | null;
}

export type SideView = 'files' | 'sync';

/** Paths the editor never follows: git's own files and dependency folders. */
const IGNORED = /\/(\.git|node_modules|\.cache|vendor)(\/|$)/;

/**
 * The workbench frame's state (open tabs, active view, layout), kept in the root injector so that it survives
 * navigating away from the workbench and back, as the machine does.
 */
@Injectable({ providedIn: 'root' })
export class WorkbenchUi {
  private readonly machine = inject(MachineSession);
  private readonly device = inject(DeviceStore);

  readonly tabs = signal<EditorTab[]>([]);
  readonly active = signal<string | null>(null);
  readonly view = signal<SideView | null>('files');
  readonly preset = signal<LayoutPreset>(this.device.layoutPreset());
  readonly followEdits = signal(this.device.followEdits());
  readonly activeTab = computed(() => this.tabs().find((t) => t.path === this.active()) ?? null);
  /** The workspace whose tabs these are; another workspace starts with none. */
  private workspaceId: string | null = null;
  private burst: string[] = [];
  private burstTimer: ReturnType<typeof setTimeout> | null = null;

  constructor() {
    const sub = this.machine.fileChanges.subscribe((c) => {
      if (c.by !== 'guest') return;
      const path = c.to ?? c.path;
      this.patch(path, { guestEditAt: Date.now() });
      if (this.followEdits() && (c.type === 'write' || c.type === 'create' || c.type === 'rename') && !IGNORED.test(path)) this.queueFollow(path);
    });
    inject(DestroyRef).onDestroy(() => sub.unsubscribe());
  }

  /** Forget the tabs when another workspace launches. */
  forWorkspace(id: string): void {
    if (this.workspaceId === id) return;
    this.workspaceId = id;
    this.tabs.set([]);
    this.active.set(null);
  }

  open(path: string, background = false): void {
    if (!this.tabs().some((t) => t.path === path)) {
      const tab: EditorTab = { path, title: path.slice(path.lastIndexOf('/') + 1), dirty: false, changedInMachine: false, guestEditAt: null, savedAt: null };
      this.tabs.update((ts) => [...ts, tab]);
    }
    if (!background || !this.active()) this.active.set(path);
  }

  close(path: string): void {
    const ts = this.tabs();
    const i = ts.findIndex((t) => t.path === path);
    if (i < 0) return;
    const next = ts.filter((t) => t.path !== path);
    this.tabs.set(next);
    if (this.active() === path) this.active.set(next[Math.min(i, next.length - 1)]?.path ?? null);
  }

  patch(path: string, p: Partial<EditorTab>): void {
    if (!this.tabs().some((t) => t.path === path)) return;
    this.tabs.update((ts) => ts.map((t) => (t.path === path ? { ...t, ...p } : t)));
  }

  setPreset(p: LayoutPreset): void {
    this.preset.set(p);
    this.device.setLayoutPreset(p);
  }

  setFollowEdits(on: boolean): void {
    this.followEdits.set(on);
    this.device.setFollowEdits(on);
  }

  toggleView(v: SideView): void {
    this.view.update((cur) => (cur === v ? null : v));
  }

  /**
   * Follow edits: files the agent writes open in background tabs. A burst of many files (a checkout, a build) opens
   * none: only up to 3 distinct files within 1.5 s are followed.
   */
  private queueFollow(path: string): void {
    if (!this.burst.includes(path)) this.burst.push(path);
    this.burstTimer ??= setTimeout(() => {
      const files = this.burst;
      this.burst = [];
      this.burstTimer = null;
      if (files.length > 3) return;
      const fs = this.machine.files;
      for (const f of files) if (fs?.stat(f)?.type === 'file') this.open(f, true);
    }, 1500);
  }
}
