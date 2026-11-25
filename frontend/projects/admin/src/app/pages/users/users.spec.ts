import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { UsersPage } from './users';

describe('UsersPage', () => {
  it('forwards q and status from the URL to the api', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(UsersPage);
    fixture.componentRef.setInput('q', 'ali');
    fixture.componentRef.setInput('status', 'pending');
    await fixture.whenStable();
    const req = TestBed.inject(HttpTestingController).expectOne((r) => r.url === '/api/v1/admin/users');
    expect(req.request.params.get('q')).toBe('ali');
    expect(req.request.params.get('status')).toBe('pending');
    req.flush({ users: [] });
  });
});
