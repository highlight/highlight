---
toc: SvelteKit
title: SvelteKit server instrumentation
slug: sveltekit
---

## Monitor a SvelteKit 3 server

Use this guide with a self-hosted Highlight OTLP/HTTP receiver and a long-running
Node server built with `@sveltejs/adapter-node`. The examples use SvelteKit 3
and its [server hooks](https://svelte.dev/docs/kit/hooks). Version 2 has a
different error hook signature. Edge adapters need a runtime-specific SDK.

Install the Node SDK as a runtime dependency.

```sh
npm install @highlight-run/node
```

## Initialize before requests

In `src/instrumentation.server.ts`, initialize the SDK once per server process.
SvelteKit 3 detects this file automatically. Keep the SDK in server-only files.

```ts
import { H } from '@highlight-run/node'

const projectID = process.env.HIGHLIGHT_PROJECT_ID
const otlpEndpoint = process.env.HIGHLIGHT_OTLP_ENDPOINT

if (projectID && otlpEndpoint && !H.isInitialized()) {
  H.init({
    projectID,
    otlpEndpoint,
    serviceName: 'sveltekit-server',
    disableConsoleRecording: true
  })
}
```

Set both variables in the Node process environment when you start the built
server. Use the project ID from your instance and the receiver's base URL
without a trailing slash or `/v1/traces`. The SDK appends the signal path.
For example, if your receiver is listening locally on port 4318, run the
following after replacing the sample project ID.

```sh
HIGHLIGHT_PROJECT_ID=1234 HIGHLIGHT_OTLP_ENDPOINT=http://127.0.0.1:4318 node build
```

The guard leaves monitoring off when either value is missing. Console capture
is disabled in this example. Review exception messages, causes and stack
traces for sensitive data before enabling reporting.

## Connect the server hooks

Add the following to `src/hooks.server.ts`. If you already have hooks, wrap
your existing handler and keep its response and error mapping. Export each
hook only once.

```ts
import { H, HIGHLIGHT_REQUEST_HEADER } from '@highlight-run/node'
import type { Handle, HandleServerError } from '@sveltejs/kit/hooks'

export const handle: Handle = ({ event, resolve }) => {
  if (!H.isInitialized()) return resolve(event)

  const id = event.request.headers.get(HIGHLIGHT_REQUEST_HEADER)
  const headers = id ? { [HIGHLIGHT_REQUEST_HEADER]: id } : {}
  const name = event.request.method + ' ' + (event.route.id ?? 'unmatched')
  return H.runWithHeaders(name, headers, () => resolve(event))
}

export const handleError: HandleServerError = ({ kind, error, event }) => {
  if (kind !== 'unknown' || !H.isInitialized()) return

  const { secureSessionId, requestId } = H.parseHeaders(event.request.headers)
  const exception = error instanceof Error ? error : new Error('Non-Error throw')
  H.consumeError(exception, secureSessionId, requestId)
}
```

`handle` creates a span around `resolve(event)`. Use the route ID to group
requests by route template. Pass a fresh object to the SDK because it can
write propagation headers. Only the optional `x-highlight-request` value
from [frontend request mapping](../../2_frontend-backend-mapping.md) is
copied. Requests without it still get a span.

SvelteKit can turn an exception into a response inside `resolve`, so a
`try/catch` around it can miss the error. In SvelteKit 3, `handleError`
also sees application, framework and validation errors. Filtering for
`unknown` reports unexpected failures once and preserves normal handling
for intentional responses such as `error(404, ...)`. Returning nothing
keeps the framework's safe default response.

## Verify with two requests

Temporarily add `src/routes/highlight-check/+server.ts` in a local build.

```ts
import { error } from '@sveltejs/kit'
import type { RequestHandler } from './$types'

export const GET: RequestHandler = ({ url }) => {
  if (url.searchParams.has('expected')) error(404, 'Expected test response')
  throw new Error('SvelteKit Highlight test')
}
```

Rebuild, start the server with both variables, and request both paths.
The commands assume the default adapter port.

```sh
curl -i -H 'Accept: application/json' http://127.0.0.1:3000/highlight-check
curl -i -H 'Accept: application/json' 'http://127.0.0.1:3000/highlight-check?expected'
```

Both requests should produce a `GET /highlight-check` span. The first
returns a generic 500 and records an exception with the message
`SvelteKit Highlight test`. The second returns 404 with the expected test
message and records no exception. Check the receiver's trace batches after
a few seconds. If no spans arrive, verify the runtime environment, OTLP
address and adapter before checking browser session linkage.

Remove the test endpoint and rebuild before deploying.
