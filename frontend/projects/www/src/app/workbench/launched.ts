// Which workspaces were launched in this browser, and whether the user agreed to store data here: read by the
// "Open in browser" controls on the kata and attempt pages without loading the machine code
// (workbench-katas-and-questions Decision 2). The keys are DeviceStore's.

const KEY = 'katalog-workbench';

export interface Launched {
  id: string;
  name: string;
  /** ISO time of the last launch. */
  at: string;
}

function read<T>(key: string): T | null {
  try {
    const v = localStorage.getItem(key);
    return v ? (JSON.parse(v) as T) : null;
  } catch {
    return null;
  }
}

/** Workspaces launched in this browser by this user, the last launched first. */
export function launchedWorkspaces(userId: string): Launched[] {
  const list = read<Launched[]>(`${KEY}:${userId}:launched`) ?? [];
  return [...list].sort((a, b) => b.at.localeCompare(a.at));
}

export function rememberLaunch(userId: string, ws: { id: string; name: string }): void {
  const list = launchedWorkspaces(userId).filter((l) => l.id !== ws.id);
  list.unshift({ id: ws.id, name: ws.name, at: new Date().toISOString() });
  try {
    localStorage.setItem(`${KEY}:${userId}:launched`, JSON.stringify(list.slice(0, 50)));
  } catch {
    // no storage: the menu falls back to the most recently updated workspace
  }
}

/** The user agreed to store the machine's data in this browser (the first-time setup's consent). */
export function hasConsent(userId: string): boolean {
  return read<object>(`${KEY}:${userId}:consent`) !== null;
}
