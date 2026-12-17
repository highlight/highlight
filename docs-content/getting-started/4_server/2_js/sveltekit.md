---
toc: SvelteKit
title: Monitor a SvelteKit server on Node.js
heading: SvelteKit server instrumentation
slug: sveltekit
---

This guide covers SvelteKit 2 with `@sveltejs/adapter-node`. A static export has no live Node server to instrument. To record browser sessions as well, complete the separate SvelteKit browser setup.

## Add the server SDK

```bash
npm install @highlight-run/node
```

Set `HIGHLIGHT_PROJECT_ID` in the server environment. Leave `HIGHLIGHT_OTLP_ENDPOINT` unset to use Highlight's default endpoint. For a local test, point it at an OTLP/HTTP receiver, for example `http://127.0.0.1:4318`.

## Wrap the request in a server hook

Add the following to `src/hooks.server.js`. If your app already has hooks, merge the error callback into your existing `handleError` and compose the handlers with [sequence](https://svelte.dev/docs/kit/@sveltejs-kit-hooks#sequence). Keep the tracing handler on the outside so it covers the rest of the request.

```js
import { building } from '$app/environment'
import { env } from '$env/dynamic/private'
import { H } from '@highlight-run/node'

if (!building && env.HIGHLIGHT_PROJECT_ID && !H.isInitialized()) {
  H.init({
    projectID: env.HIGHLIGHT_PROJECT_ID,
    serviceName: 'sveltekit-server',
    disableConsoleRecording: true,
    otlpEndpoint: env.HIGHLIGHT_OTLP_ENDPOINT || undefined
  })
}

export async function handle({ event, resolve }) {
  if (building || !H.isInitialized()) return resolve(event)

  const route = event.route.id ?? 'unmatched'
  const headers = event.request.headers
  return H.runWithHeaders(`${event.request.method} ${route}`, headers, async (span) => {
    event.locals.recordHighlightError = (error) => span.recordException(error)
    const response = await resolve(event)
    span.setAttribute('http.response.status_code', response.status)
    return response
  })
}

export function handleError({ error, event, status, message }) {
  if (status >= 500 && error instanceof Error) {
    event.locals.recordHighlightError?.(error)
  }
  return { message }
}
```

- SvelteKit runs application code while [building and prerendering](https://svelte.dev/docs/kit/$app-environment#building). The guard skips initialization during those phases and lets an unconfigured server run normally.
- `event.route.id` groups requests for different items under one route name, such as `GET /probe/[id]`. It keeps specific item IDs and query strings out of the span name.
- `H.runWithHeaders` reads the incoming Highlight context. A request without a browser session still gets a server span.
- SvelteKit can turn a thrown exception into an HTTP response before `resolve` returns. [handleError](https://svelte.dev/docs/kit/hooks) records unexpected server exceptions on the request's span. The callback lives on `event.locals` so overlapping requests cannot overwrite one another's callback. The response contains the framework's safe message. Exclude secrets and personal data from any error you send to telemetry.

For TypeScript, add `recordHighlightError?: (error: Error) => void` to `App.Locals` in `src/app.d.ts` and type the hooks as `Handle` and `HandleServerError`.

## Verify the result

1. For a local check, set the project ID and local collector endpoint in your shell for both the build and the server process. Start the collector, add a prerendered page, and run `npm run build`. No Highlight spans should arrive during the build.
2. Start the server with `node build`. In a temporary local route such as `/probe/[id]`, delay request A, let request B finish successfully and have A throw a test error. Give the two requests different synthetic `x-highlight-request` headers, for example `session-A/request-A` and `session-B/request-B`.
3. Look for two separate traces with spans named `GET /probe/[id]`. The session B span should have status code 200 and no exception. Only the session A span should have status code 500 and the test exception. The SDK batches exports, so allow time for them to appear.

Remove the test route and synthetic headers before deployment.
