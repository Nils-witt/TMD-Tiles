import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import PageNotice from '../components/PageNotice';
import RouteFallback from '../components/RouteFallback';
import { useCurrentPermissions } from '../hooks/useCurrentPermissions';

/** Guards the admin-only routes against being opened directly by URL —
 * their tab is already hidden from non-admins, but the route itself must
 * also refuse them. */
export default function AdminOnlyRoute({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const { isAdmin, loading } = useCurrentPermissions();
  // Until the permissions arrive, an admin opening a page directly would
  // otherwise see "not authorized" flash by.
  if (loading) return <RouteFallback />;
  if (isAdmin) return <>{children}</>;
  return <PageNotice message={t('adminOnly.message')} />;
}
