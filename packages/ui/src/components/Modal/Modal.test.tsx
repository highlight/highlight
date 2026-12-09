import { render, screen } from '@testing-library/react'

import { Modal } from './Modal'

describe('Modal', () => {
	it('exists', async () => {
		render(<Modal>Testing</Modal>)

		await screen.findByText('Testing')
	})

	it('gives the close control an accessible name', async () => {
		render(
			<Modal open>
				<Modal.Header>Heading</Modal.Header>
			</Modal>,
		)

		expect(
			await screen.findByRole('button', { name: 'Close dialog' }),
		).toBeInTheDocument()
	})
})
