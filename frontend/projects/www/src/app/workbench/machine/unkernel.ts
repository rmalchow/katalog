import type * as Unkernel from 'unkernel/web';

/**
 * The unkernel version the page bundles. angular.json copies `node_modules/unkernel/dist/` to
 * `/unkernel/<this>/`; `vm/pins.sh` pins the same version for the images (vm/test.sh compares it with
 * package.json, unkernel.spec.ts compares package.json and angular.json with this).
 */
export const UNKERNEL_VERSION = '0.3.0-261202-b033dc7';
export const UNKERNEL_BASE = `/unkernel/${UNKERNEL_VERSION}/`;

export type UnkernelModule = typeof Unkernel;

let loading: Promise<UnkernelModule> | undefined;

/**
 * unkernel, imported at run time from its copied assets (design.md Decision 9), so that its workers and wasm
 * resolve next to it and the bundler never rewrites them. A failed load is retried on the next call.
 */
export function loadUnkernel(): Promise<UnkernelModule> {
  loading ??= (import(/* @vite-ignore */ `${UNKERNEL_BASE}web.mjs`) as Promise<UnkernelModule>).catch((e: unknown) => {
    loading = undefined;
    throw e;
  });
  return loading;
}

/** WebAssembly JSPI, checked without loading unkernel (the workspace page's cheap support check). */
export function hasJspi(): boolean {
  const wa = (globalThis as { WebAssembly?: Record<string, unknown> }).WebAssembly;
  return !!wa && typeof wa['Suspending'] === 'function' && typeof wa['promising'] === 'function';
}

/** A phone or tablet (ux.html: not supported). */
export function isMobileDevice(): boolean {
  return (typeof matchMedia === 'function' && matchMedia('(pointer: coarse)').matches && !matchMedia('(pointer: fine)').matches) ||
    /Android|iPhone|iPad|Mobile/i.test(navigator.userAgent);
}

/** Why this browser cannot run the machine, or null. */
export function unsupportedReason(): string | null {
  if (isMobileDevice()) return 'Phones and tablets are not supported.';
  if (!hasJspi()) return 'It needs WebAssembly JSPI, available in current Chrome and Edge.';
  if (typeof navigator.storage?.getDirectory !== 'function') return 'It needs the origin private file system (not available in a private window).';
  return null;
}

/** CPUs for the machine (design.md Decision 3): several only on a cross-origin isolated page. */
export function machineCpus(): number {
  if (!globalThis.crossOriginIsolated) return 1;
  return Math.max(1, Math.min(4, Math.floor((navigator.hardwareConcurrency || 2) / 2)));
}
