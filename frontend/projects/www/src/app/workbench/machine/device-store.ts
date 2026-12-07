import { Injectable } from '@angular/core';
import { loadUnkernel } from './unkernel';
import { mirrorBytes, mirrorRoot, type MirrorDir } from './work-mirror';
import type { RepoPlace } from './types';

// What this browser keeps for the workbench, keyed by Katalog user (ux.html "Where things live", design.md
// Decisions 4 and 5). Never reads the agent home's contents: only names, existence and sizes.

/** unkernel's data disk format version (DATA_DISK_VERSION); its OPFS directory is kwdisk/<name>-<version>. */
const DISK_VERSION = 'v1';
const KEY = 'katalog-workbench';

export interface Consent {
  at: string;
  /** navigator.storage.persist()'s answer at consent. */
  persisted: boolean;
}

/** The last sync summary of a workspace's local copy, written by MachineSession for the "This browser" card. */
export interface LocalCopySummary {
  place: RepoPlace;
  text: string;
  at: string;
}

export interface StorageState {
  persisted: boolean;
  /** Bytes free to this site (quota - usage), null when the browser does not say. */
  free: number | null;
  usage: number | null;
}

/** Storage that is unkernel's but not the workbench's (the spike's disk, older experiments). */
export interface Leftover {
  kind: 'idb' | 'opfs';
  name: string;
}

export type LayoutPreset = 'agent' | 'code';

/** The data disk of a (Katalog user, agent): `katalog-<userId>-<agent owner>-<agent name>`. */
export function dataDiskName(userId: string, agent: string): string {
  return `katalog-${userId}-${agent.replace('/', '-')}`;
}

async function opfsRoot(): Promise<MirrorDir | null> {
  try {
    return (await navigator.storage.getDirectory()) as unknown as MirrorDir;
  } catch {
    return null;
  }
}

async function child(dir: MirrorDir, ...names: string[]): Promise<MirrorDir | null> {
  let d = dir;
  for (const n of names) {
    try {
      d = await d.getDirectoryHandle(n);
    } catch {
      return null;
    }
  }
  return d;
}

function readJson<T>(key: string): T | null {
  try {
    const v = localStorage.getItem(key);
    return v ? (JSON.parse(v) as T) : null;
  } catch {
    return null;
  }
}

@Injectable({ providedIn: 'root' })
export class DeviceStore {
  consent(userId: string): Consent | null {
    return readJson<Consent>(`${KEY}:${userId}:consent`);
  }

  setConsent(userId: string, c: Consent): void {
    localStorage.setItem(`${KEY}:${userId}:consent`, JSON.stringify(c));
  }

  /** Ask the browser to keep this site's storage when space runs low. */
  async persist(): Promise<boolean> {
    try {
      return (await navigator.storage?.persist?.()) ?? false;
    } catch {
      return false;
    }
  }

  async storage(): Promise<StorageState> {
    const persisted = (await navigator.storage?.persisted?.().catch(() => false)) ?? false;
    const e = await navigator.storage?.estimate?.().catch(() => null);
    const free = e?.quota !== undefined && e.usage !== undefined ? e.quota - e.usage : null;
    return { persisted, free, usage: e?.usage ?? null };
  }

  /** Whether the agent's home disk exists and how much it keeps (extent file sizes, nothing read). */
  async dataDisk(userId: string, agent: string): Promise<{ exists: boolean; bytes: number }> {
    const root = await opfsRoot();
    const d = root && (await child(root, 'kwdisk', `${dataDiskName(userId, agent)}-${DISK_VERSION}`));
    if (!d) return { exists: false, bytes: 0 };
    return { exists: true, bytes: await mirrorBytes(d).catch(() => 0) };
  }

  /**
   * Whether the agent was signed in when a workbench last checked its home on this browser (true / false), or null
   * when no workbench checked yet. The disk itself is not read (that needs the machine): UAT finding 7.
   */
  agentLogin(userId: string, agent: string): boolean | null {
    const v = readJson<boolean>(`${KEY}:${userId}:${dataDiskName(userId, agent)}:login`);
    return typeof v === 'boolean' ? v : null;
  }

  setAgentLogin(userId: string, agent: string, signedIn: boolean | null): void {
    const k = `${KEY}:${userId}:${dataDiskName(userId, agent)}:login`;
    if (signedIn === null) localStorage.removeItem(k);
    else localStorage.setItem(k, JSON.stringify(signedIn));
  }

  /** Forget the agent login: delete the agent's home disk. The machine using it must be stopped first. */
  async resetDataDisk(userId: string, agent: string): Promise<void> {
    const uk = await loadUnkernel();
    const name = dataDiskName(userId, agent);
    await uk.resetDataDisk({ name, backend: 'opfs' });
    // The IndexedDB fallback (a browser without OPFS in workers) under the same name.
    await uk.resetDataDisk({ name, backend: 'idb' }).catch(() => undefined);
  }

  /** The local copy of a workspace: its size and the last known sync summary. */
  async localCopy(userId: string, workspaceId: string): Promise<{ exists: boolean; bytes: number; summary: LocalCopySummary | null }> {
    const summary = readJson<LocalCopySummary>(`${KEY}:${userId}:${workspaceId}:sync`);
    const root = await opfsRoot();
    const d = root && (await child(root, 'katalog', userId, 'work', workspaceId));
    if (!d) return { exists: false, bytes: 0, summary: null };
    return { exists: true, bytes: await mirrorBytes(d).catch(() => 0), summary };
  }

  setLocalCopySummary(userId: string, workspaceId: string, s: LocalCopySummary): void {
    localStorage.setItem(`${KEY}:${userId}:${workspaceId}:sync`, JSON.stringify(s));
  }

  /** The OPFS directory of a workspace's /work mirror. */
  async mirrorDir(userId: string, workspaceId: string): Promise<MirrorDir> {
    const root = await opfsRoot();
    if (!root) throw new Error('This browser does not give the site a private file system (a private window?).');
    return mirrorRoot(root, userId, workspaceId);
  }

  /** Forget a local copy: delete its mirror. The machine of that workspace must be stopped first. */
  async deleteLocalCopy(userId: string, workspaceId: string): Promise<void> {
    const root = await opfsRoot();
    const d = root && (await child(root, 'katalog', userId, 'work'));
    await d?.removeEntry(workspaceId, { recursive: true }).catch(() => undefined);
    localStorage.removeItem(`${KEY}:${userId}:${workspaceId}:sync`);
  }

  /** Workspaces of this user that have a local copy in this browser. */
  async localWorkspaces(userId: string): Promise<string[]> {
    const root = await opfsRoot();
    const d = root && (await child(root, 'katalog', userId, 'work'));
    const ids: string[] = [];
    if (d) for await (const [name, h] of d.entries()) if (h.kind === 'directory') ids.push(name);
    return ids;
  }

  /** Forget everything of this user in this browser: local copies, agent homes, consent. */
  async forgetEverything(userId: string): Promise<void> {
    const root = await opfsRoot();
    if (root) {
      await (await child(root, 'katalog'))?.removeEntry(userId, { recursive: true }).catch(() => undefined);
      const disks = await child(root, 'kwdisk');
      if (disks) {
        const mine: string[] = [];
        for await (const [name] of disks.entries()) if (name.startsWith(`katalog-${userId}-`)) mine.push(name);
        for (const name of mine) await disks.removeEntry(name, { recursive: true }).catch(() => undefined);
      }
    }
    for (const k of Object.keys(localStorage)) if (k.startsWith(`${KEY}:${userId}:`)) localStorage.removeItem(k);
  }

  /**
   * unkernel storage on this origin that is not the workbench's (e.g. an earlier experiment's disk): IndexedDB
   * databases `kwdisk:*` and OPFS directories `kwdisk/*` whose names do not start with `katalog-`. Listed by name
   * only; their contents are never read.
   */
  async leftovers(): Promise<Leftover[]> {
    const out: Leftover[] = [];
    try {
      for (const db of (await indexedDB.databases?.()) ?? []) {
        if (db.name?.startsWith('kwdisk:') && !db.name.startsWith('kwdisk:katalog-')) out.push({ kind: 'idb', name: db.name });
      }
    } catch {
      // indexedDB.databases() is missing in some browsers
    }
    const root = await opfsRoot();
    const disks = root && (await child(root, 'kwdisk'));
    if (disks) for await (const [name] of disks.entries()) if (!name.startsWith('katalog-')) out.push({ kind: 'opfs', name });
    return out;
  }

  async deleteLeftovers(items: Leftover[]): Promise<void> {
    const root = await opfsRoot();
    const disks = root && (await child(root, 'kwdisk'));
    for (const l of items) {
      if (l.kind === 'idb') {
        await new Promise<void>((resolve) => {
          const r = indexedDB.deleteDatabase(l.name);
          r.onsuccess = r.onerror = r.onblocked = () => resolve();
        });
      } else {
        await disks?.removeEntry(l.name, { recursive: true }).catch(() => undefined);
      }
    }
  }

  layoutPreset(): LayoutPreset {
    return localStorage.getItem(`${KEY}:layout`) === 'code' ? 'code' : 'agent';
  }

  setLayoutPreset(p: LayoutPreset): void {
    localStorage.setItem(`${KEY}:layout`, p);
  }

  followEdits(): boolean {
    return localStorage.getItem(`${KEY}:follow-edits`) !== 'off';
  }

  setFollowEdits(on: boolean): void {
    localStorage.setItem(`${KEY}:follow-edits`, on ? 'on' : 'off');
  }
}
