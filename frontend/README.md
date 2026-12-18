# OpenRMF AI browser app

React, TypeScript and Vite. Start the backend first using the [local development guide](../docs/local-development.md). With Node 24, run `npm ci` and `npm run dev` in this directory. Open http://localhost:5173. Stop any Compose frontend using that port first.

- src/routes.tsx defines the browser routes. Authentication and organization context wrap the application. Use the shared API client for session cookies, CSRF and the active organization header.
- The Docs screen is in src/pages/DocsPage.tsx. Keep it consistent with the [user guide](../docs/user-guide.md), including names of permissions and supported exports.
- Use `npx tsc --noEmit`, `npm run lint`, `npm test` and `npm run build`. The production build runs project-wide TypeScript compilation. Browser tests in e2e require a disposable running application.
- Nginx serves the built frontend and proxies /api. VITE variables are public at build time. Do not put secrets in them.

The package is private to prevent accidental npm publication. Source licensing is defined by the [repository license](../LICENSE).
