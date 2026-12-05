import { QuickStartContent } from '../../QuickstartContent'
import { svelteKitServerSteps } from '../../server/js/sveltekit'
import { frontendInstallSnippet } from '../shared-snippets'
import { setupLogging, verifyError } from './shared-snippets'

export const JSSvelteKitContent: QuickStartContent = {
	title: 'SvelteKit',
	subtitle:
		'Learn how to set up highlight.io on the server side of your SvelteKit application.',
	entries: [
		frontendInstallSnippet,
		...svelteKitServerSteps,
		verifyError(
			'SvelteKit',
			`// src/routes/api/error/+server.ts
export function GET() {
	throw new Error('example SvelteKit server error')
}`,
		),
		setupLogging('sveltekit'),
	],
}
