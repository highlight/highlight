---
title: SvelteKit Walkthrough
slug: sveltekit
heading: SvelteKit Walkthrough
createdAt: 2025-01-01T00:00:00.000Z
updatedAt: 2025-01-01T00:00:00.000Z
---

## Overview

Highlight gives you full-stack visibility into your SvelteKit app: session
replay and client-side errors in the browser, and errors, logs, and traces on
the server — all mapped to the same user session.

1. Use `H.init` in `hooks.client.ts` to track session replay and client-side errors.
1. Use `H` from `@highlight-run/node` in `hooks.server.ts` to instrument your SvelteKit server.

## Installation

```shell
# with npm
npm install highlight.run @highlight-run/node
```

## Client Instrumentation

Initialize Highlight in `hooks.client.ts` so every page load records a session.
Set `tracingOrigins` and `networkRecording` so the `x-highlight-request` header
is sent with your server requests and frontend sessions are paired with backend
errors and traces.

```typescript
// src/hooks.client.ts
import { H } from 'highlight.run'

H.init('<YOUR_PROJECT_ID>', {
	environment: 'production',
	version: 'commit:abcdefg12345',
	tracingOrigins: true,
	networkRecording: {
		enabled: true,
		recordHeadersAndBody: true,
		urlBlocklist: [
			// URLs you don't want to record (Highlight blocks some by default)
			'https://www.googleapis.com/identitytoolkit',
			'https://securetoken.googleapis.com',
		],
	},
})
```

## Server Instrumentation

SvelteKit server code runs through `hooks.server.ts`. Initialize the Node SDK
there, wrap requests with `H.runWithHeaders` in the `handle` hook, and report
unexpected errors in `handleError`.

```typescript
// src/hooks.server.ts
import { H } from '@highlight-run/node'
import type { Handle, HandleServerError } from '@sveltejs/kit'

H.init({
	projectID: '<YOUR_PROJECT_ID>',
	serviceName: 'my-sveltekit-app',
	environment: 'production',
})

export const handle: Handle = async ({ event, resolve }) => {
	return H.runWithHeaders(
		`${event.request.method} ${event.url.pathname}`,
		event.request.headers,
		() => resolve(event),
	)
}

export const handleError: HandleServerError = ({ error, event }) => {
	const { secureSessionId, requestId } = H.parseHeaders(
		event.request.headers,
	)

	H.consumeError(
		error instanceof Error ? error : new Error(String(error)),
		secureSessionId,
		requestId,
	)
}
```

`H.runWithHeaders` reads the `x-highlight-request` header injected by the
browser SDK and attaches the trace to the correct frontend session. Errors
reported via `handleError` are linked to the same session and request.

## Reporting errors manually

If you catch an error yourself — for example inside a `+page.server.ts` load
function or a `+server.ts` endpoint — report it with `H.consumeError`:

```typescript
// src/routes/api/example/+server.ts
import { json } from '@sveltejs/kit'
import { H } from '@highlight-run/node'
import type { RequestHandler } from './$types'

export const GET: RequestHandler = async ({ request }) => {
	try {
		// your logic here
	} catch (error) {
		const { secureSessionId, requestId } = H.parseHeaders(
			request.headers,
		)
		H.consumeError(
			error instanceof Error ? error : new Error(String(error)),
			secureSessionId,
			requestId,
		)
		return json({ error: 'Something went wrong' }, { status: 500 })
	}

	return json({ ok: true })
}
```

## Verifying your setup

Throw an error from a server load function and confirm it appears under
[Errors](https://app.highlight.io/errors), then check that the error is linked
to a session replay:

```typescript
// src/routes/+page.server.ts
export function load() {
	throw new Error('example error!')
}
```

Logs are captured automatically from `console` methods on the server. Traces
appear under [Traces](https://app.highlight.io/traces) for each request handled
by `H.runWithHeaders`.

## Serverless / edge deployments

If you deploy SvelteKit to a serverless platform (Vercel, Netlify, Cloudflare),
flush pending telemetry before the function exits by awaiting `H.flush()` or
using `H.consumeAndFlush` for errors:

```typescript
export const handleError: HandleServerError = async ({ error, event }) => {
	const { secureSessionId, requestId } = H.parseHeaders(
		event.request.headers,
	)

	await H.consumeAndFlush(
		error instanceof Error ? error : new Error(String(error)),
		secureSessionId,
		requestId,
	)
}
```

See the [server-side JavaScript docs](../server/js/overview) for more details
on logs and traces.
