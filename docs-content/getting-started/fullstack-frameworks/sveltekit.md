---
title: SvelteKit
slug: sveltekit
heading: SvelteKit Backend Instrumentation
createdAt: 2026-12-27T00:00:00.000Z
updatedAt: 2026-12-27T00:00:00.000Z
---

## Overview

Instrumenting your SvelteKit server with `@highlight-run/node` enables automatic error capture, distributed tracing, and structured logging across `hooks.server.ts`, `+page.server.ts` / `+layout.server.ts` load functions, form actions, and `+server.ts` API endpoints.

## Installation

Install the Highlight Node.js SDK in your SvelteKit project:

```shell
npm install @highlight-run/node
```

## Server Instrumentation (`hooks.server.ts`)

Initialize `H.init` once at the top level of `src/hooks.server.ts`, wrap incoming requests with `H.runWithHeaders` in the `handle` hook so traces and logs are automatically correlated with the frontend session, and capture unhandled server errors in `handleError` with `H.consumeError`.

```typescript
// src/hooks.server.ts
import type { Handle, HandleServerError } from '@sveltejs/kit'
import { H } from '@highlight-run/node'

H.init({
	projectID: process.env.PUBLIC_HIGHLIGHT_PROJECT_ID ?? '<YOUR_PROJECT_ID>',
	serviceName: 'my-sveltekit-backend',
	environment: process.env.NODE_ENV ?? 'production',
})

export const handle: Handle = async ({ event, resolve }) => {
	return await H.runWithHeaders(
		`${event.request.method} ${event.url.pathname}`,
		event.request.headers,
		async () => {
			return await resolve(event)
		},
	)
}

export const handleError: HandleServerError = async ({
	error,
	event,
	status,
	message,
}) => {
	const parsed = H.parseHeaders(event.request.headers)
	const err = error instanceof Error ? error : new Error(String(error))

	H.consumeError(err, parsed.secureSessionId, parsed.requestId, {
		'http.route': event.url.pathname,
		'http.method': event.request.method,
		'http.status_code': status,
	})

	return {
		message,
	}
}
```

> **Serverless Adapters (`@sveltejs/adapter-vercel`, `@sveltejs/adapter-netlify`, etc.)**: In serverless environments where the function isolate may freeze immediately after returning a response, use `await H.consumeAndFlush(err, parsed.secureSessionId, parsed.requestId, metadata)` inside `handleError` (or `await H.flush()` before returning) to ensure telemetry is flushed.

## Instrumenting `+server.ts` and `+page.server.ts`

Inside any server route or load function, `H.consumeError` and `H.log` automatically inherit the active trace context established by `H.runWithHeaders`:

```typescript
// src/routes/api/example/+server.ts
import { json } from '@sveltejs/kit'
import type { RequestHandler } from './$types'
import { H } from '@highlight-run/node'

export const GET: RequestHandler = async ({ url }) => {
	try {
		const id = url.searchParams.get('id')
		if (!id) {
			throw new Error('Missing required query parameter: id')
		}
		return json({ ok: true, id })
	} catch (error) {
		const err = error instanceof Error ? error : new Error(String(error))
		H.consumeError(err)
		return json({ error: err.message }, { status: 400 })
	}
}
```

## Frontend-to-Backend Trace Linking

To correlate frontend sessions with SvelteKit backend traces and errors, enable `tracingOrigins` in your client-side `H.init` call (see the [SvelteKit Client Quickstart](/docs/getting-started/browser/svelte-kit)):

```typescript
H.init('<YOUR_PROJECT_ID>', {
	serviceName: 'my-sveltekit-frontend',
	tracingOrigins: true,
	networkRecording: {
		enabled: true,
		recordHeadersAndBody: true,
	},
})
```
