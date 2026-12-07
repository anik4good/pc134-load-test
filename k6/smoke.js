// Smoke test: one pass over every endpoint class before running a real load
// test. Verifies auth works and responses are well-formed — not a perf test.
//   k6 run loadtest/smoke.js
import http from 'k6/http';
import { check, group } from 'k6';
import { BASE_URL, apiLogin, bearer, webLogin, useSession } from './lib.js';

export const options = {
  vus: 1,
  iterations: 1,
  thresholds: {
    checks: ['rate>0.99'],
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<1500'],
  },
};

export function setup() {
  return { token: apiLogin(), session: webLogin() };
}

export default function (data) {
  group('health', () => {
    const up = http.get(`${BASE_URL}/up`, { tags: { name: 'GET /up' } });
    check(up, { 'GET /up -> 200': (r) => r.status === 200 });
  });

  group('api/v1 (JWT)', () => {
    const p = http.get(`${BASE_URL}/api/v1/profile`, { ...bearer(data.token), tags: { name: 'GET /api/v1/profile' } });
    check(p, {
      'GET /api/v1/profile -> 200': (r) => r.status === 200,
      'profile has success:1': (r) => r.json('success') === 1,
    });

    for (const path of ['/api/v1/users', '/api/v1/roles', '/api/v1/permissions']) {
      const res = http.get(`${BASE_URL}${path}`, { ...bearer(data.token), tags: { name: `GET ${path}` } });
      check(res, { [`GET ${path} -> 200`]: (r) => r.status === 200 });
    }

    const u = http.get(`${BASE_URL}/api/v1/user/1`, { ...bearer(data.token), tags: { name: 'GET /api/v1/user/1' } });
    check(u, { 'GET /api/v1/user/1 -> 200': (r) => r.status === 200 });
  });

  group('web (session)', () => {
    useSession(data.session);
    const dash = http.get(`${BASE_URL}/dashboard`, { tags: { name: 'GET /dashboard' } });
    check(dash, { 'GET /dashboard -> 200': (r) => r.status === 200 });

    const list = http.get(`${BASE_URL}/user/get-list`, { tags: { name: 'GET /user/get-list' } });
    check(list, {
      'GET /user/get-list -> 200': (r) => r.status === 200,
      'DataTables envelope has data': (r) => Array.isArray(r.json('data')),
    });

    const count = http.get(`${BASE_URL}/notifications/unread-count`, { tags: { name: 'GET /notifications/unread-count' } });
    check(count, { 'GET /notifications/unread-count -> 200': (r) => r.status === 200 });
  });
}

// Full summary goes to REPORT_JSON (set by LoadTest Studio) + compact stdout.
export { handleSummary } from './report.js';
