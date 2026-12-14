import { expect } from '@playwright/test';

// The E2E stack catches SES mail in LocalStack (docker-compose.test.yml), so
// reading the delivered email keeps auth flows black-box: no test-only token
// minting. Delivery is asynchronous, so every read polls the mailbox.
const MAILBOX_URL = process.env.E2E_MAILBOX_URL ?? 'http://localstack:4566/_aws/ses';

type Mail = {
	Destination?: { ToAddresses?: string[] };
	Body?: { html_part?: string; text_part?: string };
};

async function readMailbox(): Promise<Mail[]> {
	// Plain fetch: LocalStack rejects the browser Origin header the API context sends.
	const mailbox = await fetch(MAILBOX_URL);
	if (!mailbox.ok) return [];
	return ((await mailbox.json()).messages ?? []) as Mail[];
}

// Finds any delivered email to `email` whose body matches `pattern`; unlike the
// latest mail, parallel tests sending other mail to the same inbox cannot hide it.
export async function mailBodyTo(email: string, pattern: RegExp): Promise<string | undefined> {
	const messages = await readMailbox();
	const mail = [...messages]
		.reverse()
		.find(
			(message) => (message.Destination?.ToAddresses ?? []).includes(email) && pattern.test(message.Body?.html_part ?? message.Body?.text_part ?? '')
		);
	return mail ? (mail.Body?.html_part ?? mail.Body?.text_part) : undefined;
}

// Counts the delivered emails to `email` whose body matches `pattern`, so a
// throttle test can assert that a second request sent no second mail.
export async function mailCountTo(email: string, pattern: RegExp): Promise<number> {
	const messages = await readMailbox();
	return messages.filter(
		(message) => (message.Destination?.ToAddresses ?? []).includes(email) && pattern.test(message.Body?.html_part ?? message.Body?.text_part ?? '')
	).length;
}

// Returns the first capture group of `pattern` from the newest email sent to
// `email`, url-decoded (tokens are url-encoded in links).
export async function tokenFromMailbox(email: string, pattern: RegExp, timeout = 60_000): Promise<string> {
	let token: string | undefined;
	await expect
		.poll(
			async () => {
				// any matching mail, not just the latest: a later notice to the same
				// inbox must not hide the code
				const messages = await readMailbox();
				const mail = [...messages]
					.reverse()
					.find(
						(message) =>
							(message.Destination?.ToAddresses ?? []).includes(email) && pattern.test(message.Body?.html_part ?? message.Body?.text_part ?? '')
					);
				const html = mail?.Body?.html_part ?? mail?.Body?.text_part ?? '';
				token = html.match(pattern)?.[1];
				return token;
			},
			// mail goes through the outbox worker, which can lag under a loaded
			// stack (a failed SES send backs off a minute before retrying)
			{ timeout, message: `no email matching ${pattern} delivered to ${email}` }
		)
		.toBeTruthy();
	return decodeURIComponent(token!);
}
