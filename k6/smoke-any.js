// Universal smoke test — works against ANY app (no auth, no app contract):
// the home page must respond and common assets must not be server errors.
// The right first test for a new target; app-specific suites live beside it.
//   BASE_URL=http://your-app k6 run k6/smoke-any.js
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  vus: 1,
  iterations: 1,
  thresholds: {
    http_req_failed: ['rate<0.5'], // favicon/robots 404s are allowed; crashes are not
    http_req_duration: ['p(95)<3000'],
  },
};

const BASE = (__ENV.BASE_URL || 'http://127.0.0.1:8017').replace(/\/+$/, '');

export default function () {
  const home = http.get(`${BASE}/`, { tags: { name: 'GET /' } });
  check(home, { 'GET / responds (2xx/3xx)': (r) => r.status >= 200 && r.status < 400 });

  for (const path of ['/favicon.ico', '/robots.txt']) {
    const res = http.get(`${BASE}${path}`, { tags: { name: `GET ${path}` } });
    check(res, { [`GET ${path} not a server error`]: (r) => r.status < 500 });
  }

  sleep(0.2);
}

// Full summary goes to REPORT_JSON (set by LoadTest Studio) + compact stdout.
export { handleSummary } from './report.js';
