import { defineConfig } from 'vitest/config';

// Shared Vitest settings for `ng test` (angular.json "runnerConfig"). CI runners are slower and
// busier than a laptop: component tests that render, flush timers and wait for stability can take
// longer than Vitest's 5 s default without anything being wrong.
export default defineConfig({
  test: {
    testTimeout: 30_000,
    hookTimeout: 30_000,
  },
});
