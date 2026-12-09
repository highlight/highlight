import React, { act } from 'react'
import { createRoot, Root } from 'react-dom/client'

import { DeprecationModal, LAUNCHDARKLY_URL } from './DeprecationModal'

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true })

describe('DeprecationModal', () => {
	let container: HTMLDivElement
	let root: Root

	beforeEach(async () => {
		container = document.createElement('div')
		document.body.appendChild(container)
		root = createRoot(container)
		await act(async () => {
			root.render(<DeprecationModal />)
		})
	})

	afterEach(async () => {
		await act(async () => root.unmount())
		container.remove()
	})

	it('shows an accessible deprecation dialog with a LaunchDarkly link', () => {
		const dialog = document.querySelector('[role="dialog"]')
		expect(dialog).not.toBeNull()

		const heading = dialog?.querySelector('h2')
		expect(heading?.textContent).toBe('Highlight is deprecated')
		expect(dialog?.getAttribute('aria-labelledby')).toBe(heading?.id)
		expect(dialog?.textContent).toContain(
			'This Highlight instance is deprecated. Please use LaunchDarkly instead.',
		)

		const cta = dialog?.querySelector('a')
		expect(cta?.textContent).toBe('Go to LaunchDarkly')
		expect(cta?.getAttribute('href')).toBe(LAUNCHDARKLY_URL)
		expect(cta?.getAttribute('target')).toBe('_blank')
		expect(cta?.getAttribute('rel')).toBe('noreferrer')

		const closeButton = dialog?.querySelector(
			'button[aria-label="Close dialog"]',
		)
		expect(closeButton).not.toBeNull()
	})

	it('dismisses the dialog from the close control', async () => {
		const closeButton = document.querySelector<HTMLButtonElement>(
			'button[aria-label="Close dialog"]',
		)
		expect(closeButton).not.toBeNull()

		await act(async () => {
			closeButton?.click()
		})

		const dialog = document.querySelector('[role="dialog"]')
		expect(dialog).not.toBeNull()
		expect((dialog as HTMLElement).hidden).toBe(true)
	})
})
