---
toc: SvelteKit
title: SvelteKit Quick Start
slug: sveltekit
createdAt: 2026-12-01T07:38:00.000Z
updatedAt: 2026-12-01T07:38:00.000Z
---

Highlight supports backend error monitoring, logging, and tracing in SvelteKit applications using `@highlight-run/node` inside `src/hooks.server.ts`.

## Installation

Install the Node.js SDK:

```bash
npm install @highlight-run/node
```

## Initialize Highlight in `hooks.server.ts`

Initialize `H.init` once at module scope in `src/hooks.server.ts`, then capture unhandled server errors with `handleError` and trace incoming requests with `handle`:

```typescript
import type { Handle, HandleServerError } from '@sveltejs/kit'
import { H } from '@highlight-run/node'

H.init({
	projectID: '<YOUR_PROJECT_ID>',
	serviceName: 'sveltekit-backend',
	environment: 'production',
})

export const handle: Handle = async ({ event, resolve }) => {
	return H.runWithHeaders(
		`${event.request.method} ${event.url.pathname}`,
		Object.fromEntries(event.request.headers),
		async () => {
			return resolve(event)
		},
	)
}

export const handleError: HandleServerError = ({ error, event }) => {
	const parsed = H.parseHeaders(Object.fromEntries(event.request.headers))
	H.consumeError(
		error instanceof Error ? error : new Error(String(error)),
		parsed.secureSessionId,
		parsed.requestId,
	)

	return {
		message: 'Internal Error',
	}
}
```

## Verify Installation

Trigger a test error in a `+server.ts` route or `load` function and confirm the error and trace appear in your Highlight dashboard.
