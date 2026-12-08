import { describe, expect, it } from 'vitest';
import { chooseLayers, missingFor, needLabel, needsOf } from './layers';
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
