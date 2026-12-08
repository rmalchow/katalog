import { ChangeDetectionStrategy, Component } from '@angular/core';
import { CHANNEL, type ChannelMessage } from '../../workbench/machine/locks';

/**
 * /signin/done (workbench-machine design.md Decision 8): where the workbench's sign-in popup ends. It tells the
 * workbench over a BroadcastChannel, then closes. Not through `window.opener`: a sign-in through an OIDC provider
 * leaves the origin, and with `Cross-Origin-Opener-Policy: same-origin` the popup loses its opener on the way back.
 */
@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h1>You're signed in</h1>
    <p>Your workbench continues where it was. You can close this window.</p>
  `,
  styles: 'h1 { font-size: var(--font-size-l, 1.25rem); margin: 0 0 var(--space-2); } p { margin: 0; }',
})
export class SigninDonePage {
  constructor() {
    const msg: ChannelMessage = { type: 'katalog-signed-in' };
    if (typeof BroadcastChannel !== 'undefined') {
      const c = new BroadcastChannel(CHANNEL);
      c.postMessage(msg);
      c.close();
    }
    if (window.opener || window.name === 'katalog-signin') setTimeout(() => window.close(), 300);
  }
}
