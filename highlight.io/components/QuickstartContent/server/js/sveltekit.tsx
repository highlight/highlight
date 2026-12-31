import { siteUrl } from '../../../../utils/urls'
import { QuickStartContent } from '../../QuickstartContent'
import { jsGetSnippet } from './shared-snippets-monitoring'

export const SvelteKitServerContent: QuickStartContent = {
	title: 'SvelteKit on Node.js',
	subtitle:
		'Trace requests and report unexpected server errors in SvelteKit 3 with adapter-node. This setup is not for edge runtimes or static sites.',
	logoKey: 'sveltekit',
	products: ['Errors', 'Logs', 'Traces'],
	entries: [
		jsGetSnippet(['node']),
		{
			title: 'Instrument the server hooks.',
			content:
				'Add the following to `src/hooks.server.ts`, merging it with any existing [hooks](https://svelte.dev/docs/kit/hooks). Replace `<YOUR_PROJECT_ID>` and, if you self-host Highlight, set `HIGHLIGHT_OTLP_ENDPOINT` to your OTLP HTTP base URL (without `/v1/traces`). Initialize once outside the request handler, skipping prerendering. Use the route pattern rather than the URL so IDs and query strings stay out of span names. Pass a copy of the headers so trace propagation does not change the incoming request.',
			code: [
				{
					language: 'ts',
					text: `import { building } from '$app/env'
import { H } from '@highlight-run/node'
import type { Handle, HandleServerError } from '@sveltejs/kit/hooks'

if (!building) {
    H.init({
        projectID: '<YOUR_PROJECT_ID>',
        serviceName: 'sveltekit-server',
        otlpEndpoint: process.env.HIGHLIGHT_OTLP_ENDPOINT,
    })
}

export const handle: Handle = ({ event, resolve }) => {
    if (!H.isInitialized()) return resolve(event)

    return H.runWithHeaders(
        \`\${event.request.method} \${event.route.id ?? 'unmatched'}\`,
        Object.fromEntries(event.request.headers),
        () => resolve(event),
    )
}

export const handleError: HandleServerError = ({ kind, error, event }) => {
    if (kind !== 'unknown' || !H.isInitialized()) return

    const { secureSessionId, requestId } = H.parseHeaders(
        Object.fromEntries(event.request.headers),
    )
    H.consumeError(
        error instanceof Error ? error : new Error('Unexpected server error'),
        secureSessionId,
        requestId,
    )
}`,
				},
			],
		},
		{
			title: 'Connect browser sessions (optional).',
			content: `Use the same project ID in the [SvelteKit browser setup](${siteUrl('/docs/getting-started/browser/sveltekit')}). Enable \`networkRecording\` and include your API in \`tracingOrigins\`. Check for \`x-highlight-request\` on a browser fetch, not the initial page load: the client SDK has not started during that first request.`,
		},
		{
			title: 'Verify with a temporary endpoint.',
			content:
				"Add `src/routes/highlight-test/+server.ts` locally. From your app's browser console, run `fetch('/highlight-test')`. Expect a 500 response without the exception details. Look for `GET /highlight-test` in [Traces](https://app.highlight.io/traces) and the exception in [Errors](https://app.highlight.io/errors). SvelteKit 3 also calls `handleError` for expected errors such as `error(404, 'Not found')`; the `kind` check excludes those. Remove the test route when done.",
			code: [
				{
					language: 'ts',
					text: `export function GET() {
    throw new Error('Highlight SvelteKit test')
}`,
				},
			],
		},
	],
}
