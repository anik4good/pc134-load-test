// Shared handleSummary used by every preset suite.
//
// Defining handleSummary replaces k6's default end-of-test text, so this
// prints a compact stdout summary AND, when REPORT_JSON is set (LoadTest
// Studio always sets it), writes the full machine-readable summary to that
// path for the HTML report renderer.
export function handleSummary(data) {
  const out = { stdout: miniSummary(data) };
  const path = __ENV.REPORT_JSON;
  if (path) out[path] = JSON.stringify(data);
  return out;
}

function miniSummary(data) {
  const m = data.metrics || {};
  const pick = (name) => (m[name] ? m[name].values || {} : {});
  const dur = pick('http_req_duration');
  const failed = pick('http_req_failed');
  const reqs = pick('http_reqs');
  const checks = pick('checks');
  const iters = pick('iterations');
  const f2 = (v) => (v || 0).toFixed(2);
  return [
    '',
    '    ✓ LoadTest Studio summary (full report: reports/run-*.html)',
    '    requests..............: ' + (reqs.count || 0) + ' (' + f2(reqs.rate) + '/s)',
    '    iterations............: ' + (iters.count || 0),
    '    failed................: ' + ((failed.rate || 0) * 100).toFixed(2) + '%',
    '    checks passed.........: ' + ((checks.rate || 0) * 100).toFixed(2) + '%',
    '    avg / p95 / p99 (ms)..: ' + f2(dur.avg) + ' / ' + f2(dur['p(95)']) + ' / ' + f2(dur['p(99)']),
    '',
  ].join('\n');
}
