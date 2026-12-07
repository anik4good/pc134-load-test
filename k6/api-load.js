// API load test: realistic authenticated traffic mix against /api/v1.
// Ramps 0 -> 25 -> 50 virtual users, each VU hammering a weighted mix of the
// read endpoints (the same shape a real client app produces).
//   k6 run loadtest/api-load.js
//   BASE_URL=https://staging.example.com k6 run loadtest/api-load.js
import http from 'k6/http';
import { check, sleep } from 'k6';
import { BASE_URL, apiLogin, bearer } from './lib.js';

export const options = {
  discardResponseBodies: true, // we only need statuses; saves memory at 50 VUs
  stages: [
    { duration: '30s', target: 25 }, // ramp below
    { duration: '1m', target: 25 },
    { duration: '30s', target: 50 }, // ramp to peak
    { duration: '1m', target: 50 },
    { duration: '30s', target: 0 },
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
    http_req_duration: ['p(95)<600', 'p(99)<1200'],
    // the list endpoint does the most SQL (users + preloaded companies)
    'http_req_duration{name:GET /api/v1/users}': ['p(95)<500'],
  },
};

export function setup() {
  return { token: apiLogin() };
}

export default function (data) {
  const params = (name) => ({ ...bearer(data.token), tags: { name } });

  // Weighted traffic mix, roughly how the admin panel polls the API.
  const roll = Math.random();
  let path;
  if (roll < 0.35) path = '/api/v1/users';
  else if (roll < 0.60) path = '/api/v1/profile';
  else if (roll < 0.75) path = `/api/v1/user/${1 + Math.floor(Math.random() * 5)}`;
  else if (roll < 0.90) path = '/api/v1/roles';
  else path = '/api/v1/permissions';

  const res = http.get(`${BASE_URL}${path}`, params(`GET ${path}`));
  check(res, { [`GET ${path} -> 200`]: (r) => r.status === 200 });

  // Think time: API clients poll/act every few hundred ms, not in a tight loop.
  sleep(0.2 + Math.random() * 0.4);
}

// Full summary goes to REPORT_JSON (set by LoadTest Studio) + compact stdout.
export { handleSummary } from './report.js';
