import { lazy, Suspense, useMemo, useState } from 'react';
import { Navigate, Outlet, Route, Routes, useParams } from 'react-router-dom';
import { QueryClientProvider } from '@tanstack/react-query';
import { CssBaseline, StyledEngineProvider, ThemeProvider, useMediaQuery } from '@mui/material';
import { AuthProvider } from './auth/AuthContext';
import ProtectedRoute from './auth/ProtectedRoute';
import IndexRedirect from './auth/IndexRedirect';
import AdminOnlyRoute from './auth/AdminOnlyRoute';
import RouteFallback from './components/RouteFallback';
import LoginPage from './pages/LoginPage';
import NotFoundPage from './pages/NotFoundPage';
import { createAppTheme } from './theme';
import BaseLayout from './components/BaseLayout.tsx';
import { ApiProvider } from './api/ApiContext.tsx';
import { createQueryClient } from './api/queryClient.ts';
import { MapProvider } from './features/maps/MapContext.tsx';
import { ConfirmProvider } from './components/confirm/ConfirmProvider.tsx';
import { ROUTES, ROUTE_SEGMENTS } from './routes.ts';

// Route-level components are code-split so a user only downloads the tabs
// they actually visit (admin-only tabs, the geo-objects editor) instead of
// bundling everything into the main chunk.
const MapsListPage = lazy(() => import('./pages/MapsListPage.tsx'));
const MapPreviewPage = lazy(() => import('./features/maps/map-preview-page/MapPreviewContent.tsx'));
const UsersTab = lazy(() => import('./features/users/UsersTab.tsx'));
const GroupsTab = lazy(() => import('./features/groups/GroupsTab.tsx'));
const SyncTab = lazy(() => import('./features/sync/sync-tab/SyncTab.tsx'));
const AuditTab = lazy(() => import('./features/audit/audit-tab/AuditTab.tsx'));

function MapProviderFromRoute() {
  const { uuid } = useParams<{ uuid: string }>();
  return (
    <MapProvider uuid={uuid || null}>
      <Outlet />
    </MapProvider>
  );
}

export default function App() {
  const prefersDarkMode = useMediaQuery('(prefers-color-scheme: dark)', { noSsr: true });
  const [queryClient] = useState(createQueryClient);
  const theme = useMemo(
    () => createAppTheme(prefersDarkMode ? 'dark' : 'light'),
    [prefersDarkMode],
  );

  // injectFirst puts MUI's styles before the component .scss files in the
  // cascade, so a plain single-class selector there wins over MUI's defaults.
  return (
    <StyledEngineProvider injectFirst>
      <ThemeProvider theme={theme}>
        <CssBaseline />
        <QueryClientProvider client={queryClient}>
          <ConfirmProvider>
            <AuthProvider>
              <ApiProvider>
                <Suspense fallback={<RouteFallback />}>
                  <Routes>
                    <Route index element={<IndexRedirect />} />
                    <Route path={ROUTE_SEGMENTS.base}>
                      <Route path={ROUTE_SEGMENTS.login} element={<LoginPage />} />
                      <Route element={<ProtectedRoute />}>
                        <Route element={<BaseLayout />}>
                          <Route index element={<Navigate to={ROUTES.maps} replace />} />
                          <Route path={ROUTE_SEGMENTS.maps}>
                            <Route index element={<MapsListPage />} />
                            <Route path=":uuid" element={<MapProviderFromRoute />}>
                              <Route index element={<MapPreviewPage />} />
                            </Route>
                          </Route>
                          <Route
                            element={
                              <AdminOnlyRoute>
                                <Outlet />
                              </AdminOnlyRoute>
                            }
                          >
                            <Route path={ROUTE_SEGMENTS.users} element={<UsersTab />} />
                            <Route path={ROUTE_SEGMENTS.groups} element={<GroupsTab />} />
                            <Route path={ROUTE_SEGMENTS.sync} element={<SyncTab />} />
                            <Route path={ROUTE_SEGMENTS.audit} element={<AuditTab />} />
                          </Route>
                          <Route path="*" element={<NotFoundPage />} />
                        </Route>
                      </Route>
                    </Route>
                    <Route path="*" element={<IndexRedirect />} />
                  </Routes>
                </Suspense>
              </ApiProvider>
            </AuthProvider>
          </ConfirmProvider>
        </QueryClientProvider>
      </ThemeProvider>
    </StyledEngineProvider>
  );
}
