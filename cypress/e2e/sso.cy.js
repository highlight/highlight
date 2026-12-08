const LAUNCHDARKLY_URL = 'https://app.launchdarkly.com'
const PRIVATE_GRAPH_ORIGIN = 'http://localhost:8082'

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

describe('SSO login', () => {
	beforeEach(() => {
		cy.intercept('POST', '/public', (req) => {
			if (req.body.operationName === 'GetSSOLogin') {
				req.alias = `ssoLogin-${req.body.variables.domain}`
			}
		})
	})

	it('denies SSO login instead of redirecting to Google', () => {
		// The OAuth entry point is a local 403, not an identity-provider
		// redirect.
		cy.request({
			url: `${PRIVATE_GRAPH_ORIGIN}/private/oauth/login`,
			failOnStatusCode: false,
			followRedirect: false,
		}).then((response) => {
			expect(response.status).to.eq(403)
			expect(response.body).to.contain(
				'Highlight is deprecated. Please use LaunchDarkly instead.',
			)
		})

		for (const domain of ['highlight.io', 'highlight.run']) {
			cy.visit('/sign_in')

			expectDeprecationModal()
			dismissDeprecationModal()

			cy.get('[name="email"]').type(`vadim@${domain}`).blur()
			cy.wait(`@ssoLogin-${domain}`)
				.its('response.body.data.sso_login.client_id')
				.should('not.be.empty')
			cy.get('[name="password"]').should('not.exist')
			cy.get('button[type="submit"]').click()

			// The submit must stay on the local backend's deprecation
			// response rather than leaving for an external provider.
			cy.origin(PRIVATE_GRAPH_ORIGIN, () => {
				cy.url().should('include', '/private/oauth/login')
				cy.contains(
					'Highlight is deprecated. Please use LaunchDarkly instead.',
				).should('be.visible')
			})
		}
	})
})
