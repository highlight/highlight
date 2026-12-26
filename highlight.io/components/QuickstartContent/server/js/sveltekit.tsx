import { QuickStartContent } from '../../QuickstartContent'
import { verifyLogs } from '../shared-snippets-logging'
import { frontendInstallSnippet } from '../shared-snippets-monitoring'
import { verifyTraces } from '../shared-snippets-tracing'
import {
	initializeNodeSDK,
	jsGetSnippet,
	verifyError,
} from './shared-snippets-monitoring'

export const JSSvelteKitReorganizedContent: QuickStartContent = {
	title: 'SvelteKit',
	subtitle:
		'Learn how to set up highlight.io in your SvelteKit application.',
	logoKey: 'sveltekit',
	products: ['Errors', 'Logs', 'Traces'],
	entries: [
		frontendInstallSnippet,
		jsGetSnippet(['node']),
		initializeNodeSDK('node'),
		{
			title: 'Instrument your SvelteKit server hooks',
			content:
				'SvelteKit runs your server code through `hooks.server.ts`. ' +
				'Use the `handle` hook to trace every request with `H.runWithHeaders`, ' +
				'which also propagates the `x-highlight-request` header so backend ' +
				'errors and traces are paired with the correct frontend session. ' +
				'Use `handleError` to report unexpected errors to Highlight.',
			code: [
				{
					text: `// src/hooks.server.ts
import { H } from '@highlight-run/node'
import type { Handle, HandleServerError } from '@sveltejs/kit'

H.init({
	projectID: '<YOUR_PROJECT_ID>',
	serviceName: 'my-sveltekit-app',
	environment: 'production',
})

export const handle: Handle = async ({ event, resolve }) => {
	return H.runWithHeaders(
		\`\${event.request.method} \${event.url.pathname}\`,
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
}`,
					language: 'ts',
				},
			],
		},
		{
			title: 'Report errors manually when needed',
			content:
				'Outside of `handleError`, for example in a SvelteKit action or ' +
				'load function where you catch an error yourself, report it with ' +
				'`H.consumeError` using the session and request IDs parsed from ' +
				'the incoming request headers.',
			code: [
				{
					text: `// src/routes/api/example/+server.ts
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
}`,
					language: 'ts',
				},
			],
		},
		verifyError(
			'sveltekit',
			`// src/routes/+page.server.ts
export function load() {
	throw new Error('example error!')
}`,
		),
		verifyLogs,
		verifyTraces,
	],
}
