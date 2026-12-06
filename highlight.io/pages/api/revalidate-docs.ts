import { createHash, timingSafeEqual } from 'crypto'
import { NextApiRequest, NextApiResponse } from 'next'

const sha256 = (value: string) =>
	createHash('sha256').update(value).digest()

// Constant-time compare; hashing both sides gives timingSafeEqual equal-length
// buffers. An unset secret or a non-string query value never matches.
const hasValidSecret = (provided: unknown) => {
	const secret = process.env.REVALIDATION_SECRET
	if (!secret || typeof provided !== 'string') return false
	return timingSafeEqual(sha256(provided), sha256(secret))
}

export default async function handler(
	req: NextApiRequest,
	res: NextApiResponse,
) {
	// Check for secret to confirm this is a valid request
	// You should set this as an environment variable
	if (!hasValidSecret(req.query.secret)) {
		return res.status(401).json({ message: 'Invalid token' })
	}

	try {
		const { path } = req.query

		if (path && typeof path === 'string') {
			// Revalidate a specific doc page
			await res.revalidate(`/docs/${path}`)
			return res.json({ revalidated: true, path: `/docs/${path}` })
		} else {
			// Revalidate common doc pages
			const pathsToRevalidate = [
				'/docs',
				'/docs/general/welcome',
				'/docs/general/getting-started',
				'/docs/getting-started/overview',
				'/docs/sdk/client',
				'/docs/sdk/nextjs',
				'/docs/sdk/nodejs',
				'/docs/sdk/python',
				'/docs/sdk/go',
			]

			await Promise.all(pathsToRevalidate.map((p) => res.revalidate(p)))

			return res.json({ revalidated: true, paths: pathsToRevalidate })
		}
	} catch (err) {
		// If there was an error, Next.js will continue
		// to show the last successfully generated page
		console.error('Error revalidating:', err)
		return res.status(500).send('Error revalidating')
	}
}
