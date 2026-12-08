# React + TypeScript + Vite

This template provides a minimal setup to get React working in Vite with HMR and some Oxlint rules.

Currently, two official plugins are available:

- [@vitejs/plugin-react](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react) uses [Oxc](https://oxc.rs)
- [@vitejs/plugin-react-swc](https://github.com/vitejs/vite-plugin-react/blob/main/packages/plugin-react-swc) uses [SWC](https://swc.rs/)

## React Compiler

The React Compiler is not enabled on this template because of its impact on dev & build performances. To add it, see [this documentation](https://react.dev/learn/react-compiler/installation).

## Expanding the Oxlint configuration

If you are developing a production application, we recommend enabling type-aware lint rules by installing `oxlint-tsgolint` and editing `.oxlintrc.json`:

```json
{
  "$schema": "./node_modules/oxlint/configuration_schema.json",
  "plugins": ["react", "typescript", "oxc"],
  "options": {
    "typeAware": true
  },
  "rules": {
    "react/rules-of-hooks": "error",
    "react/only-export-components": ["warn", { "allowConstantExport": true }]
  }
}
```

See the [Oxlint rules documentation](https://oxc.rs/docs/guide/usage/linter/rules) for the full list of rules and categories.

## Source layout

- `src/pages/` – one file per route (`XxxPage.tsx`); a page's own parts live in a sibling
  `xxx-page/` folder.
- `src/contexts/` – each React context (`XxxContext.ts`) next to its provider (`XxxProvider.tsx`).
- `src/hooks/` – all hooks: `useX()` accessors for the contexts and the data hooks (`useMaps()`, ...).
- `src/components/` – shared, page-independent UI.
- `src/features/` – domain-specific dialogs, panels and tables that pages compose.
- `src/api/` – `ApiClient`, the OIDC client (`oidc.ts`), query keys and API types (no React state).

## Conventions

- **Reading data:** one hook per resource (`src/hooks/use*.ts`, e.g. `useMaps()`), built on
  `useApiQuery` (`src/hooks/useApiQuery.ts`), which wraps TanStack Query. Every query key lives in
  `src/api/queryKeys.ts`. Hooks return `{ data, error, reload }`-style values; call the returned
  `reloadX()` after a mutation. The cache is cleared when the session ends, so it never outlives
  the user it belongs to. Data behind a dialog that is edited from what it shows uses `fresh: true`.
- **Staying current:** while signed in, `RealtimeProvider` (`src/contexts/`) listens to the server's
  WebSocket (`GET /ws`) and invalidates the affected query keys when someone else changes something
  (`src/api/realtimeInvalidation.ts` maps each notice to keys). A new query needs no wiring beyond having
  its key under a prefix that mapping already covers; add a case there for a new entity type.
- **Talking to the server:** only through `ApiClient` (`src/api/ApiClient.ts`); it sends the access
  token and renews it once on a 401, so components don't.
- **Signing in:** the UI signs in at the OpenID provider itself with oidc-client-ts (authorization
  code flow with PKCE), with the settings from `GET /ui-config`. `AuthProvider` owns the session: it
  keeps the tokens in `sessionStorage` and renews the access token with the refresh token before it
  expires. The provider sends the browser back to `/ui/callback` (`CallbackPage`). `useAuth().username`
  is only a display name; to compare with map owners or user rows, use
  `useCurrentPermissions().username`, the server's name for the account.
- **Styling:** SCSS next to the component, using MUI's CSS variables (`var(--mui-palette-*)`).
  Don't use `sx`; MUI's own styles are injected first (`StyledEngineProvider injectFirst`) so a
  single-class selector in the component's `.scss` wins.
- **Paths:** never write `/ui/...` literally; use `ROUTES` from `src/routes.ts`.
- **Confirmations:** `useConfirm()` (`src/hooks/useConfirm.ts`), never `window.confirm/prompt/alert`.
- **Checks before committing:** `npm run build && npm run lint && npm run format:check`.
