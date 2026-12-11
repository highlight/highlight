---
toc: SvelteKit
title: Monitor a SvelteKit Node server
slug: svelte-kit
---

For a SvelteKit 2 app deployed with `@sveltejs/adapter-node`, a server hook can trace each request and associate unexpected errors with the browser session that triggered them.

Install the Node SDK in the app and set `HIGHLIGHT_PROJECT_ID` in the server process's environment. Use the same project as your [SvelteKit browser integration](/docs/getting-started/browser/svelte-kit).

```sh
npm install @highlight-run/node
```

### Trace requests and report errors

Add the following to `src/hooks.server.ts`. Initializing once at module scope lets the long-running server batch exports across requests. The build guard also covers prerendering.

```ts
import { building } from '$app/environment'
import { H } from '@highlight-run/node'
import type { Handle, HandleServerError } from '@sveltejs/kit'

const projectID = process.env.HIGHLIGHT_PROJECT_ID
if (!building && projectID) {
    H.init({ projectID, serviceName: 'sveltekit-server' })
}

export const handle: Handle = ({ event, resolve }) => {
    if (!H.isInitialized()) return resolve(event)

    const name = event.request.method + ' ' + (event.route.id ?? 'unmatched')
    const headers = Object.fromEntries(event.request.headers)
    return H.runWithHeaders(name, headers, () => resolve(event))
}

export const handleError: HandleServerError = ({ error, event }) => {
    if (!H.isInitialized()) return

    const { secureSessionId, requestId } = H.parseHeaders(event.request.headers)
    H.consumeError(
        error instanceof Error ? error : new Error(String(error)),
        secureSessionId,
        requestId,
    )
}
```

The trace name uses the route pattern, so requests to different customer IDs are grouped together. SvelteKit turns unexpected exceptions into error responses inside `resolve`, which is why the example reports them in `handleError`. If you already export hooks, compose your request handlers with SvelteKit's `sequence` and add the reporting call to your existing error handler so its public error response stays intact. [SvelteKit server hooks](https://svelte.dev/docs/kit/hooks)

### Verify the integration

Temporarily create `src/routes/highlight-test/+server.ts` in development.

```ts
export const GET = () => {
    throw new Error('SvelteKit server monitoring test')
}
```

From a page with the browser SDK initialized, run `fetch('/highlight-test')` in the browser console. The request should return HTTP 500. Look for the test message in Highlight Errors and the `GET /highlight-test` operation in Traces. Open the associated session to verify correlation. If the error appears without a session, inspect the request's `x-highlight-request` header and check that the browser SDK traces the server's origin. A direct request from curl can verify server reporting on its own. Remove the test route when finished.
