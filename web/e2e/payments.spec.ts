import { expect, test } from './fixtures';

// Stripe is not configured in the E2E stack (no test keys), so only the stub
// surface exists. shortcut: no Stripe test keys in the stack, so these specs
// assert the stubs; upgrade to real checkout specs when test keys exist.
test.describe('payments (stub)', () => {
	test('the stripe config endpoint returns an empty public key', async ({ request, fixtures }) => {
		const response = await request.get(`/api/${fixtures.workspace.id}/payments/stripe/config`);
		expect(response.status()).toBe(200);
		expect(await response.json()).toEqual({ publicKey: '' });
	});

	test('creating a payment intent returns the stub body', async ({ request, fixtures }) => {
		const response = await request.post(`/api/${fixtures.workspace.id}/payments/stripe/create-payment-intent`);
		expect(response.status()).toBe(200);
		expect(await response.text()).toBe('createStripePaymentIntent');
	});
});
