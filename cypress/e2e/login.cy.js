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

	it('denies password login and shows the deprecation dialog', () => {
		cy.visit('/1/buttons')

		cy.location('pathname').should('eq', '/sign_in')
		expectDeprecationModal()
		dismissDeprecationModal()

		cy.get('[name="email"]').type('demo@user.com').blur()
		cy.get('[name="password"]').should('be.visible').type('password')
		cy.get('button[type="submit"]').click()

		cy.wait('@passwordLogin').its('response.statusCode').should('eq', 403)

		// A denied login must leave the user on the auth page with no
		// password-auth token persisted in the browser.
		cy.location('pathname').should('eq', '/sign_in')
		cy.contains('Invalid credentials').should('be.visible')
		cy.window().then((win) => {
			expect(win.localStorage.getItem('XNnrgjSyZjjEANuxFBG4nXw4p8GvMtrK'))
				.to.be.null
		})
	})
})
