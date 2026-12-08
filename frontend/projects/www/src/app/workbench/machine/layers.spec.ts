import { describe, expect, it, vi } from 'vitest';
import { chooseLayers, missingFor, named, needLabel, needsOf } from './layers';
import type { VmIndex } from './machine-session';

const img = (name: string, role: 'distro' | 'layer', size: number, provides?: string[]) => ({
  name, role, label: name, file: `${name}.erofs`, size, unpacked: size * 2, sha256: '', ...(provides ? { provides } : {}),
});
const MB = 1024 * 1024;
const index: VmIndex = {
  format: 1, version: 'v', unkernel: 'u',
  images: [img('base', 'distro', 250 * MB, ['git', 'bash', 'make']), img('go', 'layer', 130 * MB), img('node', 'layer', 74 * MB), img('python', 'layer', 60 * MB, ['python', 'pip', 'uv'])],
};
const names = (xs: { name: string }[]) => xs.map((x) => x.name);

describe('chooseLayers', () => {
  it('attaches every layer while nothing is known', () => {
    expect(names(chooseLayers(index, []).layers)).toEqual(['go', 'node', 'python']);
  });
  it('picks layers by provides, falling back to the image name', () => {
    expect(names(chooseLayers(index, ['go']).layers)).toEqual(['go']);
    expect(names(chooseLayers(index, ['python', 'typescript']).layers)).toEqual(['node', 'python']);
  });
  it('needs the distro covers add nothing; remembered layers stay', () => {
    expect(names(chooseLayers(index, ['make']).layers)).toEqual([]);
    expect(names(chooseLayers(index, ['go'], ['python']).layers)).toEqual(['go', 'python']);
  });
  it('reports languages no image provides, not unknown tools', () => {
    expect(chooseLayers(index, ['go', 'rust', 'docker', 'sql']).unsupported).toEqual(['rust', 'sql']);
  });
});

describe('requires', () => {
  const req = (name: string, size: number, provides: string[], requires: string[]) => ({ ...img(name, 'layer', size, provides), requires });
  // kotlin is listed before java on purpose: boot order still puts java first.
  const jvm: VmIndex = {
    ...index,
    images: [...index.images, req('kotlin', 90 * MB, ['kotlin', 'kotlinc'], ['java']), img('java', 'layer', 130 * MB), req('scala', 50 * MB, ['scala'], ['kotlin', 'java', 'nope'])],
  };
  it('attaches required layers first, transitively and once', () => {
    expect(names(chooseLayers(jvm, ['kotlin']).layers)).toEqual(['java', 'kotlin']);
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    expect(names(chooseLayers(jvm, ['scala', 'java']).layers)).toEqual(['java', 'kotlin', 'scala']);
    expect(warn).toHaveBeenCalledWith(expect.stringContaining('nope'));
    expect(names(chooseLayers(jvm, []).layers)).toEqual(['go', 'node', 'python', 'java', 'kotlin', 'scala']);
    warn.mockRestore();
  });
  it('counts a missing required layer in what to add, but names only the needed one', () => {
    const m = missingFor(jvm, ['go'], ['kotlin']);
    expect(names(m.add)).toEqual(['java', 'kotlin']);
    expect(m.add.reduce((n, l) => n + l.size, 0)).toBe(220 * MB);
    expect(names(named(m.add))).toEqual(['kotlin']);
    expect(names(missingFor(jvm, ['java'], ['kotlin']).add)).toEqual(['kotlin']);
  });
});

describe('missingFor', () => {
  it('names the layers a running machine lacks', () => {
    const m = missingFor(index, ['go'], needsOf({ languages: ['Python'], tools: ['git'] }));
    expect(names(m.add)).toEqual(['python']);
    expect(m.unsupported).toEqual([]);
  });
  it('is empty when the machine has everything or nothing is needed', () => {
    expect(missingFor(index, ['go'], ['go']).add).toEqual([]);
    expect(missingFor(index, ['go'], []).add).toEqual([]);
  });
});

it('labels needs', () => {
  expect(needLabel('python')).toBe('Python');
  expect(needLabel('typescript')).toBe('TypeScript');
});
