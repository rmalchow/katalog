// workbench-machine task 1.3: the page loads unkernel from /unkernel/<version>/, which angular.json copies from the
// installed package. The three must name the same version, and it must be the one the VM images were built for
// (vm/pins.sh); a mismatch shows the "page and images don't match" card at launch.
import { describe, expect, it } from 'vitest';
import angular from '../../../../../../angular.json';
import pkg from '../../../../../../package.json';
import { UNKERNEL_BASE, UNKERNEL_VERSION } from './unkernel';

describe('unkernel version', () => {
  it('matches package.json exactly (no range)', () => {
    expect(pkg.dependencies.unkernel).toBe(UNKERNEL_VERSION);
  });
  it('matches the asset folder angular.json copies the package to', () => {
    const assets = angular.projects.www.architect.build.options.assets as ({ input?: string; output?: string } | string)[];
    const a = assets.find((x) => typeof x === 'object' && x.input === 'node_modules/unkernel/dist') as { output: string };
    expect(a.output).toBe(`unkernel/${UNKERNEL_VERSION}`);
    expect(UNKERNEL_BASE).toBe(`/unkernel/${UNKERNEL_VERSION}/`);
  });
});
