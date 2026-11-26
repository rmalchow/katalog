import { describe, expect, it } from 'vitest';
import { splitHighlighted, splitPlain } from './lines';

describe('splitPlain', () => {
  it('splits on newlines, dropping one trailing newline', () => {
    expect(splitPlain('a\nb\n')).toEqual(['a', 'b']);
    expect(splitPlain('a\nb')).toEqual(['a', 'b']);
    expect(splitPlain('a\n\n')).toEqual(['a', '']);
    expect(splitPlain('')).toEqual(['']);
  });

  it('keeps empty lines', () => {
    expect(splitPlain('a\n\nb')).toEqual(['a', '', 'b']);
  });
});

describe('splitHighlighted', () => {
  it('closes and reopens a span that crosses a line', () => {
    expect(splitHighlighted('<span class="hljs-comment">/* one\ntwo */</span> x')).toEqual([
      '<span class="hljs-comment">/* one</span>',
      '<span class="hljs-comment">two */</span> x',
    ]);
  });

  it('closes and reopens nested spans in order', () => {
    expect(splitHighlighted('<span class="a">x<span class="b c">y\nz</span>w</span>')).toEqual([
      '<span class="a">x<span class="b c">y</span></span>',
      '<span class="a"><span class="b c">z</span>w</span>',
    ]);
  });

  it('keeps empty lines and drops one trailing empty line', () => {
    expect(splitHighlighted('a\n\nb\n')).toEqual(['a', '', 'b']);
    expect(splitHighlighted('<span class="s">a\n</span>')).toEqual(['<span class="s">a</span>']);
    expect(splitHighlighted('a\n\n')).toEqual(['a', '']);
    expect(splitHighlighted('')).toEqual(['']);
  });

  it('leaves escaped text untouched', () => {
    expect(splitHighlighted('&lt;b&gt; &amp;&quot;&#x27;\n<span class="k">&lt;/code&gt;</span>')).toEqual([
      '&lt;b&gt; &amp;&quot;&#x27;',
      '<span class="k">&lt;/code&gt;</span>',
    ]);
  });
});
