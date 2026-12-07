// Shared config + auth helpers for the k6 load tests.
// Every value is overridable via env: BASE_URL, EMAIL, PASSWORD.
//
// IMPORTANT: both login routes are throttled (10 per 5 min per email+IP),
// so tests log in exactly ONCE in setup() and share the credential — never
// call these helpers per iteration or the limiter will 429 the run.
import http from 'k6/http';

export const BASE_URL = (__ENV.BASE_URL || 'http://127.0.0.1:8017').replace(/\/+$/, '');
export const EMAIL = __ENV.EMAIL || 'admin@test.com';
export const PASSWORD = __ENV.PASSWORD || 'password';

const LOGIN = { name: 'POST /api/v1/login' };
const WEB_LOGIN_GET = { name: 'GET /login' };
const WEB_LOGIN_POST = { name: 'POST /login' };

// POST /api/v1/login -> JWT string. Form fields: email, password.
// responseType:'text' opts this one request back in when a test sets
// discardResponseBodies:true — otherwise res.json() would see a null body.
// The error truncates the body: some servers (e.g. a Next.js 404 page) return
// huge HTML that would bury the log.
export function apiLogin() {
  const res = http.post(
    `${BASE_URL}/api/v1/login`,
    { email: EMAIL, password: PASSWORD },
    { tags: LOGIN, responseType: 'text' },
  );
  if (res.status !== 200) {
    const body = String(res.body || '').slice(0, 160);
    throw new Error(`API login failed: HTTP ${res.status} ${body}${body.length >= 160 ? '…' : ''}`);
  }
  return res.json('access_token');
}

// Bearer-token request params for the /api/v1 endpoints.
export function bearer(token) {
  return { headers: { Authorization: `Bearer ${token}` } };
}

// Web session login: fetch the login form, reuse its CSRF _token, POST
// credentials with redirects disabled so the 302 (and its session cookie)
// lands in res.cookies directly. Returns the vuexy_go_session cookie value.
export function webLogin() {
  const page = http.get(`${BASE_URL}/login`, { tags: WEB_LOGIN_GET });
  if (page.status !== 200) {
    throw new Error(`GET /login failed: HTTP ${page.status}`);
  }
  const csrf = page.html().find('input[name="_token"]').attr('value');
  if (!csrf) {
    throw new Error('could not extract _token from the login form');
  }
  const res = http.post(
    `${BASE_URL}/login`,
    { _token: csrf, email: EMAIL, password: PASSWORD },
    { tags: WEB_LOGIN_POST, redirects: 0 },
  );
  const jar = res.cookies['vuexy_go_session'] || res.cookies['VUEXY_GO_SESSION'] || [];
  if (res.status !== 302 || jar.length === 0) {
    throw new Error(`web login failed: HTTP ${res.status}`);
  }
  return jar[0].value;
}

// Install the shared session cookie into a VU's cookie jar.
export function useSession(sessionCookie) {
  http.cookieJar().set(BASE_URL, 'vuexy_go_session', sessionCookie, { path: '/' });
}
