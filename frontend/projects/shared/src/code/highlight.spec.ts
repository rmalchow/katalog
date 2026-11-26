import hljs from 'highlight.js/lib/core';
import { describe, expect, it, vi } from 'vitest';
import { highlight } from './highlight';

describe('highlight', () => {
  it('marks Go keywords, one entry per line', async () => {
    const lines = await highlight('func main() {\n\treturn\n}\n', 'go');
    expect(lines).toHaveLength(3);
    expect(lines![0]).toContain('<span class="hljs-keyword">func</span>');
  });

  it('escapes HTML in the code', async () => {
    const lines = await highlight('</code><script>alert(1)</script>', 'xml');
    const t = document.createElement('template');
    t.innerHTML = lines!.join('');
    expect(t.content.querySelector('script, code')).toBeNull();
    expect(t.content.textContent).toBe('</code><script>alert(1)</script>');
  });

  it('is null for an unknown grammar', async () => {
    expect(await highlight('x', 'brainfuck')).toBeNull();
    expect(await highlight('x', 'toString')).toBeNull();
  });

  it('loads and registers a grammar once', async () => {
    const spy = vi.spyOn(hljs, 'registerLanguage');
    await Promise.all([highlight('a: 1', 'yaml'), highlight('b: 2', 'yaml')]);
    await highlight('c: 3', 'yaml');
    expect(spy.mock.calls.filter(([name]) => name === 'yaml')).toHaveLength(1);
    spy.mockRestore();
  });

  it('loads what a grammar hands its text to: a console command is bash', async () => {
    const lines = await highlight('$ echo "hi"', 'shell');
    expect(lines![0]).toContain('hljs-meta');
    expect(lines![0]).toContain('hljs-string');
  });
});
