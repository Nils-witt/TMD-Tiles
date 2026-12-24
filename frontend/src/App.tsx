import { lazy, Suspense, useMemo, useState } from 'react';
import { Navigate, Outlet, Route, Routes, useParams } from 'react-router';
import { QueryClientProvider } from '@tanstack/react-query';
import { CssBaseline, StyledEngineProvider, ThemeProvider, useMediaQuery } from '@mui/material';
import { AuthProvider } from './contexts/AuthProvider';
import ProtectedRoute from './auth/ProtectedRoute';
import IndexRedirect from './auth/IndexRedirect';
import AdminOnlyRoute from './auth/AdminOnlyRoute';
import SsoOnlyRoute from './auth/SsoOnlyRoute';
import RouteFallback from './components/RouteFallback';
import DocumentTitle from './components/DocumentTitle';
import LoginPage from './pages/LoginPage';
import CallbackPage from './pages/CallbackPage';
import NotFoundPage from './pages/NotFoundPage';
import { createAppTheme } from './theme';
import BaseLayout from './components/BaseLayout.tsx';
import { ApiProvider } from './contexts/ApiProvider.tsx';
import { createQueryClient } from './api/queryClient.ts';
import { MapProvider } from './contexts/MapProvider.tsx';
import { RealtimeProvider } from './contexts/RealtimeProvider.tsx';
import { ConfirmProvider } from './contexts/ConfirmProvider.tsx';
import { ROUTES, ROUTE_SEGMENTS } from './routes.ts';

// Route-level components are code-split so a user only downloads the tabs
// they actually visit (admin-only tabs, the geo-objects editor) instead of
// bundling everything into the main chunk.
const MapsListPage = lazy(() => import('./pages/MapsListPage.tsx'));
const MapPreviewPage = lazy(() => import('./pages/MapPreviewPage.tsx'));
const UsersPage = lazy(() => import('./pages/UsersPage.tsx'));
const GroupsPage = lazy(() => import('./pages/GroupsPage.tsx'));
const SyncPage = lazy(() => import('./pages/SyncPage.tsx'));
const AuditPage = lazy(() => import('./pages/AuditPage.tsx'));
const McpTokensPage = lazy(() => import('./pages/McpTokensPage.tsx'));
const ApiTokensPage = lazy(() => import('./pages/ApiTokensPage.tsx'));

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
                <RealtimeProvider>
                  <DocumentTitle />
                  <Suspense fallback={<RouteFallback />}>
                    <Routes>
                      <Route index element={<IndexRedirect />} />
                      <Route path={ROUTE_SEGMENTS.base}>
                        <Route path={ROUTE_SEGMENTS.login} element={<LoginPage />} />
                        <Route path={ROUTE_SEGMENTS.callback} element={<CallbackPage />} />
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
                                <SsoOnlyRoute>
                                  <Outlet />
                                </SsoOnlyRoute>
                              }
                            >
                              <Route path={ROUTE_SEGMENTS.mcpTokens} element={<McpTokensPage />} />
                              <Route path={ROUTE_SEGMENTS.apiTokens} element={<ApiTokensPage />} />
                            </Route>
                            <Route
                              element={
                                <AdminOnlyRoute>
                                  <Outlet />
                                </AdminOnlyRoute>
                              }
                            >
                              <Route path={ROUTE_SEGMENTS.users} element={<UsersPage />} />
                              <Route path={ROUTE_SEGMENTS.groups} element={<GroupsPage />} />
                              <Route path={ROUTE_SEGMENTS.sync} element={<SyncPage />} />
                              <Route path={ROUTE_SEGMENTS.audit} element={<AuditPage />} />
                            </Route>
                            <Route path="*" element={<NotFoundPage />} />
                          </Route>
                        </Route>
                      </Route>
                      <Route path="*" element={<IndexRedirect />} />
                    </Routes>
                  </Suspense>
                </RealtimeProvider>
              </ApiProvider>
            </AuthProvider>
          </ConfirmProvider>
        </QueryClientProvider>
      </ThemeProvider>
    </StyledEngineProvider>
  );
}
