import { TestBed } from '@angular/core/testing';
import { CopyCommand } from './copy-command';

describe('CopyCommand', () => {
  it('writes the command to the clipboard and says "Copied"', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    const fixture = TestBed.createComponent(CopyCommand);
    fixture.componentRef.setInput('command', 'katalog start alice/worker-pool');
    await fixture.whenStable();

    const button = (fixture.nativeElement as HTMLElement).querySelector('button')!;
    button.click();
    await fixture.whenStable();

    expect(writeText).toHaveBeenCalledWith('katalog start alice/worker-pool');
    expect(button.textContent).toContain('Copied');
  });
});
