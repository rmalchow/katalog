import { ChangeDetectionStrategy, Component } from '@angular/core';
import { List, Page, Row } from '@katalog/shared';
import { UNKERNEL_VERSION } from '../../workbench/machine/unkernel';

interface Part {
  name: string;
  what: string;
  licence: string;
  source: string;
}

/**
 * `/legal/workbench` (workbench-machine task 1.4): what runs in the browser workbench, with licences and sources.
 * Versions of the images are pinned in vm/pins.sh; the exact package set of a build is in its /lib/apk/db/installed.
 */
@Component({
  imports: [List, Page, Row],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="Software in the browser workbench">
      <p>
        The workbench runs a Linux machine in your browser tab. These are its parts, their licences and where their
        source is. Nothing of it is installed on your computer; your browser keeps what it downloaded in its cache.
      </p>
      <kt-list label="Parts">
        @for (p of parts; track p.name) {
          <li ktRow>
            {{ p.name }}
            <span secondary>{{ p.what }} · {{ p.licence }} · <a [href]="p.source" rel="noopener">Source</a></span>
          </li>
        }
      </kt-list>
    </kt-page>
  `,
  styles: 'p { margin: 0 0 var(--space-4); }',
})
export class LegalWorkbenchPage {
  protected readonly parts: Part[] = [
    {
      name: `unkernel ${UNKERNEL_VERSION}`,
      what: 'Linux compiled to WebAssembly, and the JavaScript that runs it',
      licence: 'MIT; the Linux kernel GPL-2.0-only',
      source: 'https://github.com/pithings/unkernel',
    },
    { name: 'Alpine Linux 3.24', what: 'the base system of the machine image', licence: 'per package (mostly GPL, MIT, BSD)', source: 'https://gitlab.alpinelinux.org/alpine/aports' },
    { name: 'git', what: 'version control in the machine', licence: 'GPL-2.0-only', source: 'https://git-scm.com/' },
    { name: 'Go and gopls', what: 'the Go layer', licence: 'BSD-3-Clause', source: 'https://go.dev/dl/' },
    { name: 'Node.js', what: 'the Node layer', licence: 'MIT', source: 'https://github.com/nodejs/node' },
    { name: 'Claude Code', what: 'the coding agent, signed in with your own Anthropic account', licence: "Anthropic's commercial terms", source: 'https://www.anthropic.com/legal/commercial-terms' },
    { name: 'Monaco Editor', what: 'the editor', licence: 'MIT', source: 'https://github.com/microsoft/monaco-editor' },
    { name: 'xterm.js', what: 'the terminals', licence: 'MIT', source: 'https://github.com/xtermjs/xterm.js' },
  ];
}
