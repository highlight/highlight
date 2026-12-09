const LAUNCHDARKLY_URL = 'https://app.launchdarkly.com'

const expectDeprecationModal = () => {
	cy.get('[role="dialog"]')
		.should('be.visible')
		.within(() => {
			cy.get('h2').should('have.text', 'Highlight is deprecated')
			cy.contains(
				'This Highlight instance is deprecated. Please use LaunchDarkly instead.',
			)
			cy.get('a')
				.should('have.text', 'Go to LaunchDarkly')
				.and('have.attr', 'href', LAUNCHDARKLY_URL)
		})
}

const dismissDeprecationModal = () => {
	cy.get('[role="dialog"]').find('button[aria-label="Close dialog"]').click()
	cy.get('[role="dialog"]').should('not.be.visible')
}

describe('login spec', () => {
	beforeEach(() => {
		cy.intercept('POST', '/private/login').as('passwordLogin')
	})

	it('shows the deprecation dialog and keeps password login working', () => {
		cy.visit('/1/buttons')

		cy.location('pathname').should('eq', '/sign_in')
		expectDeprecationModal()
		dismissDeprecationModal()

		cy.get('[name="email"]').type('demo@user.com').blur()
		cy.get('[name="password"]').should('be.visible').type('password')
		cy.get('button[type="submit"]').click()

		cy.wait('@passwordLogin').its('response.statusCode').should('eq', 200)

		// Password auth is intentionally unchanged by the OAuth-only
		// deprecation, so the pre-PR password login still succeeds.
		cy.window().then((win) => {
			const data = JSON.parse(
				win.localStorage.getItem('XNnrgjSyZjjEANuxFBG4nXw4p8GvMtrK') ||
					'{}',
			)
			expect(data.token).to.be.a('string').and.not.be.empty
		})
	})
})
