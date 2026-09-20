import { lazy, Suspense, useMemo } from 'react';
import { Navigate, Outlet, Route, Routes, useParams } from 'react-router-dom';
import { CssBaseline, StyledEngineProvider, ThemeProvider, useMediaQuery } from '@mui/material';
import { AuthProvider } from './auth/AuthContext';
import { CurrentPermissionsProvider } from './auth/CurrentPermissionsContext';
import ProtectedRoute from './auth/ProtectedRoute';
import IndexRedirect from './auth/IndexRedirect';
import AdminOnlyRoute from './auth/AdminOnlyRoute';
import RouteFallback from './components/RouteFallback';
import LoginPage from './pages/LoginPage';
import { createAppTheme } from './theme';
import { MapsProvider } from './features/maps/MapsContext.tsx';
import { UsersProvider } from './features/users/UsersContext.tsx';
import { GroupsProvider } from './features/groups/GroupsContext.tsx';
import BaseLayout from './components/BaseLayout.tsx';
import { ApiProvider } from './api/ApiContext.tsx';
import { MapProvider } from './context/MapContext.tsx';

// Route-level components are code-split so a user only downloads the tabs
// they actually visit (admin-only tabs, the geo-objects editor) instead of
// bundling everything into the main chunk.
const MapsListPage = lazy(() => import('./pages/MapsListPage.tsx'));
const MapPreviewPage = lazy(() => import('./features/maps/map-preview-page/MapPreviewContent.tsx'));
const UsersTab = lazy(() => import('./features/users/UsersTab.tsx'));
const GroupsTab = lazy(() => import('./features/groups/GroupsTab.tsx'));
const SyncTab = lazy(() => import('./features/sync/SyncTab.tsx'));
const AuditTab = lazy(() => import('./features/audit/AuditTab.tsx'));

function MapProviderFromRoute() {
  const { uuid } = useParams<{ uuid: string }>();
  return (
    <MapProvider uuid={uuid || null}>
      <Outlet />
    </MapProvider>
  );
}

export default function App() {
  const prefersDarkMode = useMediaQuery('(prefers-color-scheme: dark)');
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
        <AuthProvider>
          <ApiProvider>
            <CurrentPermissionsProvider>
              <MapsProvider>
                <UsersProvider>
                  <GroupsProvider>
                    <Suspense fallback={<RouteFallback />}>
                      <Routes>
                        <Route index element={<IndexRedirect />} />
                        <Route path="/ui/login" element={<LoginPage />} />
                        <Route element={<BaseLayout />}>
                          <Route path="ui" element={<ProtectedRoute />}>
                            <Route index element={<Navigate to={'/ui/maps'} replace />} />
                            <Route path="maps">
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
                              <Route path="users" element={<UsersTab />} />
                              <Route path="groups" element={<GroupsTab />} />
                              <Route path="sync" element={<SyncTab />} />
                              <Route path="audit" element={<AuditTab />} />
                            </Route>
                          </Route>
                        </Route>
                        <Route path="*" element={<IndexRedirect />} />
                      </Routes>
                    </Suspense>
                  </GroupsProvider>
                </UsersProvider>
              </MapsProvider>
            </CurrentPermissionsProvider>
          </ApiProvider>
        </AuthProvider>
      </ThemeProvider>
    </StyledEngineProvider>
  );
}
