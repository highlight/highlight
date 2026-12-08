import { Ariakit, Box, Button, Modal, Text } from '@highlight-run/ui/components'
import React, { useState } from 'react'

export const LAUNCHDARKLY_URL = 'https://app.launchdarkly.com'

export const DeprecationModal: React.FC = () => {
	const [open, setOpen] = useState(true)

	return (
		<Modal
			open={open}
			onClose={() => setOpen(false)}
			width={440}
			hideOnInteractOutside={false}
		>
			<Modal.Header>
				<Ariakit.DialogHeading
					render={
						<Box
							as="h2"
							style={{
								margin: 0,
								fontSize: 18,
								fontWeight: 600,
								lineHeight: '24px',
							}}
						/>
					}
				>
					Highlight is deprecated
				</Ariakit.DialogHeading>
			</Modal.Header>
			<Modal.Body>
				<Text>
					This Highlight instance is deprecated. Please use
					LaunchDarkly instead.
				</Text>
			</Modal.Body>
			<Modal.Footer
				actions={
					<Button
						kind="primary"
						render={
							<a
								href={LAUNCHDARKLY_URL}
								target="_blank"
								rel="noreferrer"
							/>
						}
					>
						Go to LaunchDarkly
					</Button>
				}
			/>
		</Modal>
	)
}
