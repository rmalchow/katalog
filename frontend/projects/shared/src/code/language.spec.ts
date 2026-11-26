import { describe, expect, it } from 'vitest';
import { GRAMMAR_NAMES } from './grammar-names';
import { GRAMMARS } from './highlight';
import { FENCE_ONLY, GRAMMAR_BY_TECH, codeLanguage, fenceWord } from './language';
import { TECH } from '../kit/tech/registry';

describe('codeLanguage', () => {
  it('leaves an unlabelled fence empty and plain', () => {
    expect(codeLanguage(null)).toEqual({ word: null, label: '', tech: null, grammar: null });
    expect(codeLanguage('')).toEqual({ word: null, label: '', tech: null, grammar: null });
  });

  it('resolves registry keys and aliases case-insensitively, keeping the word as written', () => {
    expect(codeLanguage('golang')).toEqual({ word: 'golang', label: 'Go', tech: 'go', grammar: 'go' });
    expect(codeLanguage('GO')).toEqual({ word: 'GO', label: 'Go', tech: 'go', grammar: 'go' });
    expect(codeLanguage('yml')).toEqual({ word: 'yml', label: 'YAML', tech: 'yaml', grammar: 'yaml' });
    expect(codeLanguage('Dockerfile')).toEqual({ word: 'Dockerfile', label: 'Docker', tech: 'docker', grammar: 'dockerfile' });
    expect(codeLanguage('html')).toMatchObject({ label: 'HTML', tech: 'html', grammar: 'xml' });
  });

  it('shows a known technology without a grammar plain', () => {
    expect(codeLanguage('tf')).toEqual({ word: 'tf', label: 'Terraform', tech: 'terraform', grammar: null });
  });

  it('resolves fence-only words without a logo', () => {
    expect(codeLanguage('console')).toEqual({ word: 'console', label: 'Console', tech: null, grammar: 'shell' });
    expect(codeLanguage('text')).toEqual({ word: 'text', label: 'Text', tech: null, grammar: null });
    expect(codeLanguage('JSX')).toEqual({ word: 'JSX', label: 'JSX', tech: null, grammar: 'javascript' });
  });

  it('shows an unknown word as written, plain', () => {
    expect(codeLanguage('brainfuck')).toEqual({ word: 'brainfuck', label: 'brainfuck', tech: null, grammar: null });
    expect(codeLanguage('toString')).toEqual({ word: 'toString', label: 'toString', tech: null, grammar: null });
  });

  it('maps only registry keys, and only to grammar names', () => {
    const keys = new Set(TECH.map((e) => e.key));
    for (const k of Object.keys(GRAMMAR_BY_TECH)) expect(keys.has(k), k).toBe(true);
    const named = new Set<string>(GRAMMAR_NAMES);
    for (const g of [...Object.values(GRAMMAR_BY_TECH), ...Object.values(FENCE_ONLY).map((f) => f.grammar)]) {
      if (g) expect(named.has(g), g).toBe(true);
    }
  });

  it('every grammar name has a loader, and every loader a name', () => {
    expect(Object.keys(GRAMMARS).sort()).toEqual([...GRAMMAR_NAMES].sort());
  });
});

describe('fenceWord', () => {
  const code = (cls?: string) => {
    const el = document.createElement('code');
    if (cls !== undefined) el.className = cls;
    return el;
  };

  it('reads the word from the language- class', () => {
    expect(fenceWord(code('language-go'))).toBe('go');
    expect(fenceWord(code('x language-c++ y'))).toBe('c++');
  });

  it('is null without one', () => {
    expect(fenceWord(code())).toBeNull();
    expect(fenceWord(code('hljs'))).toBeNull();
    expect(fenceWord(code('nolanguage-go'))).toBeNull();
  });
});
