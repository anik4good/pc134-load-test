// Stress test: constant-arrival-rate (requests/second, no think time) to find
// where the API saturates. Unlike the load tests this keeps the server pegged
// so the summary shows the true ceiling, not client-paced numbers.
//   k6 run loadtest/stress.js
import http from 'k6/http';
import { check } from 'k6';
import { BASE_URL, apiLogin, bearer } from './lib.js';

export const options = {
  discardResponseBodies: true,
  scenarios: {
    stress: {
      executor: 'ramping-arrival-rate',
      startRate: 50,
      timeUnit: '1s',
      preAllocatedVUs: 100,
      maxVUs: 500,
      stages: [
        { duration: '30s', target: 200 }, // warm-up
        { duration: '30s', target: 500 }, // push
        { duration: '1m', target: 500 },  // hold at pressure
        { duration: '15s', target: 0 },
      ],
    },
  },
  thresholds: {
    // discovery run: only assert the server stays mostly healthy — latency
    // numbers here are the finding, not a pass/fail bar.
    http_req_failed: ['rate<0.05'],
    http_req_duration: ['p(95)<1000'],
  },
};

export function setup() {
  return { token: apiLogin() };
}

export default function (data) {
  const path = Math.random() < 0.7 ? '/api/v1/users' : '/api/v1/profile';
  const res = http.get(`${BASE_URL}${path}`, {
    ...bearer(data.token),
    tags: { name: `GET ${path}` },
  });
  check(res, { '200': (r) => r.status === 200 });
}

// Full summary goes to REPORT_JSON (set by LoadTest Studio) + compact stdout.
export { handleSummary } from './report.js';
