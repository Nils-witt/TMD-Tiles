import react from '@vitejs/plugin-react';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';

// Proxies the server's paths to the local Go server during `npm run dev`, so
// the UI gets live reload without rebuilding the Go binary. Run the server
// with HTTP_ADDR=:8085. The list follows the routes the server registers
// (internal/delivery/http/routes.go, tmd-kit's health and token routes);
// everything else, /ui/ included, is the dev server's.
const backendTarget = 'http://localhost:8085';
const proxiedPaths = [
  '/api', // tmd-kit: /api/status and the token routes
  '/health',
  '/ready',
  '/version',
  '/ui-config',
  '/openapi.yaml',
  '/mcp',
  '/login/oidc',
  '/maps',
  '/users',
  '/groups',
  '/sync',
  '/keys',
  '/server',
  '/audit-logs',
  '/permissions',
  '/address-search',
  '/address-reverse',
];

const targetConfig = { target: backendTarget, changeOrigin: true };

// The realtime WebSocket. Unlike the paths above it must keep the browser's
// Host header (changeOrigin: false): the server only accepts a WebSocket whose
// Origin matches its Host, and the dev page's Origin is this dev server.
const websocketConfig = { target: backendTarget, ws: true, changeOrigin: false };

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  build: {
    rolldownOptions: {
      output: {
        // Stable, named vendor chunks: they change only when the dependency
        // does, so a redeploy of the app code leaves them cached in browsers.
        // Deliberately not matching @mui/icons-material or maplibre-gl, which
        // only lazy routes use and would otherwise be pulled into first load.
        codeSplitting: {
          groups: [
            {
              name: 'react-vendor',
              test: /node_modules[\\/](react|react-dom|react-router|react-router-dom|scheduler)[\\/]/,
            },
            {
              name: 'mui-vendor',
              test: /node_modules[\\/](@mui[\\/](material|system|utils|styled-engine|private-theming|types)|@emotion)[\\/]/,
            },
            { name: 'query-vendor', test: /node_modules[\\/]@tanstack[\\/]/ },
          ],
        },
      },
    },
  },
  server: {
    proxy: {
      ...Object.fromEntries(proxiedPaths.map((path) => [path, targetConfig])),
      '/ws': websocketConfig,
    },
  },
});
