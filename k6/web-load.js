// Web load test: drives the real browser flow — session login (CSRF + cookie),
// then rendered pages and the AJAX endpoints the UI polls. Think times mimic
// a human clicking through the admin panel.
//   k6 run loadtest/web-load.js
import http from 'k6/http';
import { check, sleep } from 'k6';
import { BASE_URL, webLogin, useSession } from './lib.js';

export const options = {
  stages: [
    { duration: '20s', target: 10 },
    { duration: '1m', target: 10 },
    { duration: '20s', target: 20 },
    { duration: '1m', target: 20 },
    { duration: '20s', target: 0 },
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
    http_req_duration: ['p(95)<1200', 'p(99)<2500'],
    'http_req_duration{name:GET /dashboard}': ['p(95)<1000'],
    'http_req_duration{name:GET /user/get-list}': ['p(95)<600'],
  },
};

export function setup() {
  return { session: webLogin() };
}

export default function (data) {
  useSession(data.session);

  // Weighted page mix — what a logged-in admin actually does.
  const roll = Math.random();
  const pages =
    roll < 0.30 ? ['/dashboard'] :
    roll < 0.50 ? ['/users'] :
    roll < 0.65 ? ['/roles'] :
    roll < 0.80 ? ['/user/get-list'] :
    roll < 0.95 ? ['/notifications/unread-count'] :
    ['/server-status/log'];

  for (const path of pages) {
    const res = http.get(`${BASE_URL}${path}`, { tags: { name: `GET ${path}` } });
    check(res, { [`GET ${path} -> 200`]: (r) => r.status === 200 });
  }

  // Human think time between page loads.
  sleep(1 + Math.random() * 2);
}

// Full summary goes to REPORT_JSON (set by LoadTest Studio) + compact stdout.
export { handleSummary } from './report.js';
