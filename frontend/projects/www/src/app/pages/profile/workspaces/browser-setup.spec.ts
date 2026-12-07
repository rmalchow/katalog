// workbench-machine task 3.9: the setup dialog's steps with the device and network checks faked.
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { Session, type Me, type Workspace } from '@katalog/shared';
import { DeviceStore } from '../../../workbench/machine/device-store';
import { BrowserSetupDialog } from './browser-setup';

const ws = {
  id: 'w1', owner: 'bob', name: 'my-ws', agent: { owner: 'katalog', name: 'claude-code', title: 'Claude Code' },
} as Workspace;
const index = { format: 1, version: 'v', unkernel: 'u', images: [
  { name: 'base', role: 'distro', label: 'kwroot', file: 'b', size: 250 * 1024 * 1024, unpacked: 1, sha256: '' },
  { name: 'go', role: 'layer', label: 'kl-go', file: 'g', size: 130 * 1024 * 1024, unpacked: 1, sha256: '' },
  { name: 'python', role: 'layer', label: 'kl-python', file: 'p', size: 40 * 1024 * 1024, unpacked: 1, sha256: '', provides: ['python'] },
] };

describe('browser setup dialog', () => {
  it('checks, stores consent with persistence, then launches', async () => {
    Object.defineProperty(WebAssembly, 'Suspending', { value: function () {}, configurable: true });
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (u) =>
      String(u).includes('/relay/v1/ping')
        ? new Response(null, { status: 204 })
        : String(u).includes('/api/v1/attempts')
          ? new Response(JSON.stringify({ attempts: [{ workspaceId: 'w1', kata: { languages: ['go'] } }] }), { status: 200 })
          : new Response(JSON.stringify(index), { status: 200 }),
    );
    const device = { storage: vi.fn().mockResolvedValue({ persisted: false, free: 50 * 1024 ** 3, usage: 0 }), persist: vi.fn().mockResolvedValue(true), setConsent: vi.fn() };
    TestBed.configureTestingModule({ providers: [provideRouter([]), { provide: DeviceStore, useValue: device }] });
    TestBed.inject(Session).me.set({ id: 'u1', handle: 'bob' } as Me);
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const f = TestBed.createComponent(BrowserSetupDialog);
    f.componentRef.setInput('workspace', ws);
    f.componentInstance.start();
    f.detectChanges();
    await new Promise((r) => setTimeout(r, 20));
    await f.whenStable();
    f.detectChanges();
    const body = () => document.body.textContent ?? '';
    expect(body()).toContain('Network relay reachable');
    const button = (label: string) => [...document.querySelectorAll('.cdk-overlay-container button')].find((b) => b.textContent?.includes(label)) as HTMLButtonElement;
    button('Continue').click();
    f.detectChanges();
    // Only what this workspace needs (a Go attempt): the base and the Go layer, Python on demand.
    expect(body()).toContain('up to 380 MB');
    expect(body()).toContain('Go toolchain');
    expect(body()).toContain('More on demand, when a kata needs it: Python');
    expect(body()).not.toMatch(/\bpython\b/);
    (document.querySelector('[data-testid="store-and-download"]') as HTMLButtonElement).click();
    await f.whenStable();
    f.detectChanges();
    expect(device.persist).toHaveBeenCalled();
    expect(device.setConsent).toHaveBeenCalledWith('u1', expect.objectContaining({ persisted: true }));
    (document.querySelector('[data-testid="launch-after-setup"]') as HTMLButtonElement).click();
    expect(nav).toHaveBeenCalledWith(['/workbench', 'my-ws'], { queryParams: {} });
  });
});
