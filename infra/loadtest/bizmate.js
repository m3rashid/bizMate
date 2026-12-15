// k6 load test for the BizMate API: a read-heavy browsing scenario and a
// public form-submit scenario sharing one seeded account and form.
//
// Against the e2e stack (from the repo root):
//   docker run --rm -i --network bizmate-test --add-host bizmate.test:172.28.0.10 \
//     -e BASE_URL=https://bizmate.test \
//     grafana/k6 run - < infra/loadtest/bizmate.js
//
// Against a local dev stack, raise RATE_LIMIT_MAX first: the public submit
// endpoint throttles 60 responses per minute per form and IP.
import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:4000';
const EMAIL = __ENV.EMAIL || 'e2e-owner@bizmate.test';
const PASSWORD = __ENV.PASSWORD || 'password123';
// Optional agent scenario: AGENT_ID=<id> adds a run-create + poll mix
// (AGENT_VUS concurrent runs, 50 by default) on top of the read scenarios.
const AGENT_ID = __ENV.AGENT_ID || '';

// The public submit endpoint throttles 60 responses per minute per form and
// IP. Without raising that limit a load test sees 429s, which are the throttle
// working - not an error - so they are expected statuses and counted apart.
const acceptedSubmits = new Counter('form_submits_accepted');
http.setResponseCallback(http.expectedStatuses(200, 201, 429));

export const options = {
	scenarios: {
		browse: {
			executor: 'ramping-vus',
			startVUs: 1,
			stages: [
				{ duration: '20s', target: 10 },
				{ duration: '1m', target: 10 },
				{ duration: '10s', target: 0 },
			],
			exec: 'browse',
		},
		submit: {
			executor: 'constant-vus',
			vus: 5,
			duration: '1m20s',
			startTime: '10s',
			exec: 'submitResponse',
		},
		...(AGENT_ID
			? {
					agentAsk: {
						executor: 'constant-vus',
						vus: Number(__ENV.AGENT_VUS || 50),
						duration: '1m',
						startTime: '10s',
						exec: 'agentAsk',
					},
				}
			: {}),
	},
	thresholds: {
		http_req_failed: ['rate<0.01'],
		'http_req_duration{scenario:browse}': ['p(95)<300'],
		'http_req_duration{scenario:submit}': ['p(95)<500'],
	},
};

function headers(token) {
	return {
		'Content-Type': 'application/json',
		// the API checks Origin for cookie-authenticated writes
		Origin: BASE_URL,
		Cookie: `token=${token}`,
	};
}

// setup logs in once, picks a workspace and creates a throwaway form for the
// submit scenario; teardown deletes it.
export function setup() {
	const login = http.post(`${BASE_URL}/api/auth/login`, JSON.stringify({ email: EMAIL, password: PASSWORD }), {
		headers: { 'Content-Type': 'application/json' },
	});
	check(login, { 'login succeeds': (r) => r.status === 200 });
	if (login.status !== 200) throw new Error(`login failed for ${EMAIL}: ${login.status} ${login.body}`);

	const cookie = login.headers['Set-Cookie'] || '';
	const match = /token=([^;]+)/.exec(cookie);
	if (!match) throw new Error('login set no token cookie');
	const token = match[1];

	const workspaces = http.get(`${BASE_URL}/api/auth/workspaces`, { headers: headers(token) });
	const workspaceId = workspaces.json('data.0.id');
	if (!workspaceId) throw new Error('the load-test user has no workspace');

	const create = http.post(
		`${BASE_URL}/api/${workspaceId}/forms/create`,
		JSON.stringify({
			title: 'k6 load test form',
			description: 'throwaway form created by the load test',
			active: true,
			allow_anonymous_responses: true,
			allow_multiple_responses: true,
			send_response_email: false,
			submit_text: 'Submit',
			cancel_text: 'Cancel',
			form_body: [{ id: 'lt-name', name: 'input', props: { name: 'name', label: 'Name' } }],
		}),
		{ headers: headers(token) }
	);
	check(create, { 'form created': (r) => r.status === 200 || r.status === 201 });
	// the create endpoint answers with the new form id as a bare string
	const created = create.json('data');
	const formId = typeof created === 'string' ? created : created?.id;
	if (!formId) throw new Error(`form creation failed: ${create.status} ${create.body}`);

	return { token, workspaceId, formId };
}

export function teardown(data) {
	http.post(`${BASE_URL}/api/${data.workspaceId}/forms/delete/${data.formId}`, null, { headers: headers(data.token) });
}

// browse: the authenticated read mix a user generates while working.
export function browse(data) {
	const h = headers(data.token);
	check(http.get(`${BASE_URL}/api/auth/workspaces`, { headers: h }), { 'workspaces 200': (r) => r.status === 200 });
	check(http.get(`${BASE_URL}/api/${data.workspaceId}/forms/all?page=1&limit=10`, { headers: h }), {
		'forms list 200': (r) => r.status === 200,
	});
	check(http.get(`${BASE_URL}/api/${data.workspaceId}/notifications/unread-count`, { headers: h }), {
		'unread count 200': (r) => r.status === 200,
	});
	check(http.get(`${BASE_URL}/api/${data.workspaceId}/tasks/all?page=1&limit=10`, { headers: h }), {
		'tasks list 200': (r) => r.status === 200,
	});
	sleep(1);
}

// agentAsk: concurrent agent runs - create a run and poll it to a terminal
// state, exercising budget reservation, the worker claim and the run API.
export function agentAsk(data) {
	const h = headers(data.token);
	const create = http.post(
		`${BASE_URL}/api/${data.workspaceId}/agents/one/${AGENT_ID}/runs`,
		JSON.stringify({ prompt: 'List the open tasks' }),
		{ headers: h }
	);
	check(create, { 'run created': (r) => r.status === 201 });
	if (create.status !== 201) {
		sleep(1);
		return;
	}
	const runId = create.json('data.id');
	for (let i = 0; i < 20; i++) {
		const poll = http.get(`${BASE_URL}/api/${data.workspaceId}/agents/runs/${runId}`, { headers: h });
		check(poll, { 'run polled': (r) => r.status === 200 });
		const status = poll.json('data.run.status');
		if (status === 'success' || status === 'failed' || status === 'canceled') break;
		sleep(0.5);
	}
}

// submitResponse: the anonymous public write path.
export function submitResponse(data) {
	const res = http.post(
		`${BASE_URL}/api/${data.workspaceId}/forms/response/${data.formId}/submit`,
		JSON.stringify({ response: { name: `k6-${__VU}-${__ITER}` } }),
		{ headers: { 'Content-Type': 'application/json' } }
	);
	check(res, { 'response accepted or throttled': (r) => r.status === 201 || r.status === 429 });
	if (res.status === 201) acceptedSubmits.add(1);
	sleep(Math.random() * 2);
}
