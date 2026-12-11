---
toc: SvelteKit
title: SvelteKit Server Monitoring
slug: sveltekit
---

Use the Highlight Node.js SDK to trace requests and capture unexpected server errors in a SvelteKit 2 app deployed with `@sveltejs/adapter-node`. Use the adapter's Node runtime for this setup. Edge and static adapters require a different integration.

## Install the SDK

```sh
npm install @highlight-run/node
```

Set `HIGHLIGHT_PROJECT_ID` in the Node server's environment. When running locally, you can export it in your shell before starting the server. An unset value leaves monitoring disabled. For browser session correlation, use the same project in the [SvelteKit browser setup](/docs/getting-started/browser/svelte-kit).

## Initialize Highlight before the application loads

Enable server instrumentation in the existing SvelteKit 2 configuration. Keep any other options already present in your configuration.

```js
import adapter from '@sveltejs/adapter-node'

export default {
  kit: {
    adapter: adapter(),
    experimental: { instrumentation: { server: true } },
  },
}
```

Create `src/instrumentation.server.ts`. Using the server instrumentation entry point lets the SDK register its instrumentation before SvelteKit loads the application. `HIGHLIGHT_OTLP_ENDPOINT` is optional and is only needed to override the default Highlight collector. Set it to the base collector URL without a `/v1/traces` suffix.

```ts
import { H } from '@highlight-run/node'

const projectID = process.env.HIGHLIGHT_PROJECT_ID

if (projectID && !H.isInitialized()) {
  H.init({
    projectID,
    serviceName: 'sveltekit-server',
    otlpEndpoint: process.env.HIGHLIGHT_OTLP_ENDPOINT || undefined,
  })
}
```

## Trace requests and report errors

Create `src/hooks.server.ts`. If you already have server hooks, integrate this logic into them so your existing handlers keep running.

```ts
import { H } from '@highlight-run/node'
import type { Handle, HandleServerError } from '@sveltejs/kit'

export const handle: Handle = ({ event, resolve }) => {
  if (!H.isInitialized() || !event.route.id) {
    return resolve(event)
  }

  const headers = Object.fromEntries(event.request.headers)
  return H.runWithHeaders(
    `${event.request.method} ${event.route.id}`,
    headers,
    () => resolve(event),
  )
}

export const handleError: HandleServerError = ({ error, event, status, message }) => {
  if (H.isInitialized() && status >= 500) {
    const { secureSessionId, requestId } = H.parseHeaders(event.request.headers)
    const exception = error instanceof Error ? error : new Error('Unexpected server error')
    const headers = Object.fromEntries(event.request.headers)
    const { span } = H.startWithHeaders('sveltekit.server.error', headers)
    H.consumeError(exception, secureSessionId, requestId, undefined, { span })
  }

  return { message }
}
```

The request span uses SvelteKit's route ID, so a dynamic route such as `/users/[id]` does not put individual user IDs into span names. The SDK injects trace context into the header object it receives. Passing a copy keeps the incoming request unchanged. The error hook uses a dedicated span so reporting a caught exception does not end the request span early. The hook keeps SvelteKit's safe response message and leaves expected 4xx responses out of error reporting.

For browser correlation, configure the browser SDK to send tracing headers for the relevant requests. The server reads `x-highlight-request` when it is present. Requests without that header still produce server traces and errors. Keep server secrets and sensitive payloads out of exception messages and telemetry attributes.

## Verify the integration

In a local development app, add a temporary endpoint at `src/routes/verify-highlight/+server.ts`.

```ts
import { error, json } from '@sveltejs/kit'
import type { RequestHandler } from './$types'

export const GET: RequestHandler = ({ url }) => {
  switch (url.searchParams.get('mode')) {
    case 'unexpected':
      throw new Error('Highlight SvelteKit verification error')
    case 'expected':
      error(404, 'Expected verification response')
    default:
      return json({ ok: true })
  }
}
```

Build and run the Node output with `HIGHLIGHT_PROJECT_ID` set:

```sh
npm run build
HOST=127.0.0.1 PORT=3000 node build
```

- Request `http://127.0.0.1:3000/verify-highlight` and expect HTTP 200 and `{"ok":true}`.
- Request the same URL with `?mode=unexpected` and expect HTTP 500 with a generic client response. In Highlight, look for `Highlight SvelteKit verification error` from the `sveltekit-server` service.
- Request the same URL with `?mode=expected` and expect HTTP 404. This response should not create a Highlight error.
- If browser tracing is enabled for the endpoint, repeat the unexpected request from a browser session and check the error's session link.

Remove the temporary endpoint before deploying.
