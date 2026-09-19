import type { ReactNode } from 'react';
import { useCurrentPermissions } from './useCurrentPermissions';

/** Guards the admin-only routes against being opened directly by URL —
 * their tab is already hidden from non-admins, but the route itself must
 * also refuse them. */
export default function AdminOnlyRoute({ children }: { children: ReactNode }) {
  const { isAdmin } = useCurrentPermissions();
  return isAdmin ? <>{children}</> : <> Not authorized</>;
}
