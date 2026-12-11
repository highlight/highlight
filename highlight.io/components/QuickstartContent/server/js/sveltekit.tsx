import { QuickStartContent } from '../../QuickstartContent'
import { verifyLogs } from '../shared-snippets-logging'
import { frontendInstallSnippet } from '../shared-snippets-monitoring'
import { verifyTraces } from '../shared-snippets-tracing'
import { jsGetSnippet, verifyError } from './shared-snippets-monitoring'

export const svelteKitHooksServerSnippet = `// src/hooks.server.ts
import { H } from '@highlight-run/node'
import type { Handle, HandleServerError } from '@sveltejs/kit'

H.init({
	projectID: '<YOUR_PROJECT_ID>',
	serviceName: 'my-sveltekit-app',
	environment: 'production',
})

// Run every request inside a Highlight span. The request headers carry the
// x-highlight-request value set by the browser SDK, which links the span
// (and the errors and logs inside it) to the user's session.
export const handle: Handle = async ({ event, resolve }) => {
	const headers = Object.fromEntries(event.request.headers)
	const name = \`\${event.request.method} \${event.route.id ?? event.url.pathname}\`
	return H.runWithHeaders(name, headers, () => resolve(event))
}

// SvelteKit catches errors thrown in load functions, form actions and
// +server.ts endpoints and passes them here.
export const handleError: HandleServerError = ({ error, event }) => {
	const { secureSessionId, requestId } = H.parseHeaders(
		Object.fromEntries(event.request.headers),
	)
	H.consumeError(
		error instanceof Error ? error : new Error(String(error)),
		secureSessionId,
		requestId,
	)
	return { message: 'Internal Error' }
}`

export const svelteKitViteConfigSnippet = `// vite.config.ts
import { sveltekit } from '@sveltejs/kit/vite'
import { defineConfig } from 'vite'

export default defineConfig({
	plugins: [sveltekit()],
	ssr: {
		// keep the Highlight SDK (and its OpenTelemetry dependencies) out of the server bundle
		external: ['@highlight-run/node'],
	},
})`

export const svelteKitVerifyErrorSnippet = `// src/routes/api/error/+server.ts
export function GET() {
	throw new Error('example SvelteKit server error')
}`

export const svelteKitServerSteps = [
	jsGetSnippet(['node']),
	{
		title: 'Initialize the SDK in your server hooks.',
		content:
			'Create or update `src/hooks.server.ts`. ' +
			'`H.init` runs once when the server starts. ' +
			'The `handle` hook wraps each request in a span with `H.runWithHeaders`, so console logs and errors from load functions, form actions and `+server.ts` endpoints are tied to the request and to the frontend session. ' +
			'The `handleError` hook reports the errors SvelteKit catches with `H.consumeError`. ' +
			'This works with server adapters that run on Node.js, such as `@sveltejs/adapter-node` or the Node.js runtime of `@sveltejs/adapter-vercel`; edge runtimes are not supported by `@highlight-run/node`.',
		code: [
			{
				text: svelteKitHooksServerSnippet,
				language: 'ts',
			},
		],
	},
	{
		title: 'Keep the SDK external to the server bundle.',
		content:
			'The Node.js SDK uses OpenTelemetry instrumentation that hooks into `require`, so it should be loaded from `node_modules` at runtime instead of being bundled by Vite.',
		code: [
			{
				text: svelteKitViteConfigSnippet,
				language: 'ts',
			},
		],
	},
]

export const JSSvelteKitReorganizedContent: QuickStartContent = {
	title: 'SvelteKit',
	subtitle:
		'Learn how to set up highlight.io on the server side of your SvelteKit application.',
	logoKey: 'sveltekit',
	products: ['Errors', 'Logs', 'Traces'],
	entries: [
		frontendInstallSnippet,
		...svelteKitServerSteps,
		verifyError('SvelteKit', svelteKitVerifyErrorSnippet),
		verifyLogs,
		verifyTraces,
	],
}
