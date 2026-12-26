import { inject } from '@angular/core';
import { CanActivateFn, CanDeactivateFn, Router, RouterStateSnapshot } from '@angular/router';
import { AuthService } from './auth.service';

export const authenticatedGuard: CanActivateFn = async (_route, state: RouterStateSnapshot) => {
  const auth = inject(AuthService);
  const router = inject(Router);
  return await auth.initialize() || router.createUrlTree(['/login'], { queryParams: { returnUrl: state.url } });
};

export const guestGuard: CanActivateFn = async () => {
  const auth = inject(AuthService);
  const router = inject(Router);
  return await auth.initialize() ? router.createUrlTree(['/']) : true;
};

// The player route owns an active playback lease; wait for its confirmed
// DELETE before Angular leaves the route.
export const deactivatePlaybackGuard: CanDeactivateFn<{ prepareForRoute: (url: string) => Promise<boolean> }> =
  (component, _current, _state, next) => component.prepareForRoute(next.url);
