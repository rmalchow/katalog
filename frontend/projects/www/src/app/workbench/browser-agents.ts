/** Agents with a browser build (workbench-images): the CLI harness and the program the agent terminal runs. */
export const BROWSER_AGENTS: Record<string, { harness: string; command: string; title: string }> = {
  'katalog/claude-code': { harness: 'claude-code', command: 'claude', title: 'Claude Code' },
};
