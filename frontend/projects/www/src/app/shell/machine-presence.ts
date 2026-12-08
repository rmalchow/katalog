import { Injectable, signal } from '@angular/core';

/**
 * Whether this tab runs (or starts, or lost) a machine: set by the workbench's MachineSession, read by the shell to
 * show the session pill. Its own tiny service so that the shell does not pull the machine code into the initial
 * bundle (workbench-machine design.md Decision 9).
 */
@Injectable({ providedIn: 'root' })
export class MachinePresence {
  readonly active = signal(false);
  /** The name of the workspace whose machine runs in this tab, or null (set by WorkbenchUi). */
  readonly workspace = signal<string | null>(null);
  /** Questionnaires open as workbench tabs (workbench-katas-and-questions Decision 4). */
  readonly questionnaireTabs = signal<string[]>([]);
}

/** Where a questionnaire opens in a tab that runs a machine: its tab in the workbench (Decision 4). */
export function workbenchQuestionnaireLink(workspace: string, id: string): { path: string[]; query: Record<string, string> } {
  return { path: ['/workbench', workspace], query: { q: id } };
}
