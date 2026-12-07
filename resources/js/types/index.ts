export type AuthMode = 'none' | 'token' | 'login' | 'session';

export interface Auth {
    mode: AuthMode;
    loginMethod?: string;
    loginPath?: string;
    loginBody?: string;
    loginTokenKey?: string;
    loginPrefix?: string;
    sessionLoginPage?: string;
    sessionCsrfField?: string;
    sessionLoginPath?: string;
    sessionBody?: string;
    sessionCookie?: string;
    extraHeaders?: string;
}

export interface Endpoint {
    id: number;
    profile_id: number;
    method: string;
    path: string;
    body: string;
    auth: 'inherit' | 'none';
    expect: number;
    weight: number;
    group: string;
    description: string;
}

export interface Profile {
    id: number;
    name: string;
    description: string;
    base_url: string;
    auth: Auth;
    variables: string[];
    endpoints?: Endpoint[];
    endpoints_count?: number;
}

export type Executor = 'ramping-vus' | 'constant-vus' | 'constant-arrival-rate' | 'shared-iterations';

export interface Stage {
    duration: string;
    target: number;
}

export interface Scenario {
    executor: Executor;
    vus: number;
    iterations: number;
    duration: string;
    rate: number;
    preAllocated: number;
    maxVUs: number;
    stages: Stage[] | null;
    thinkMin: number;
    thinkMax: number;
}

export interface Thresholds {
    p95ms: number;
    p99ms: number;
    failRatePct: number;
    checksMinPct: number;
}

export interface Suite {
    name: string;
    label: string;
    description: string;
    scenario: Scenario;
    thresholds: Thresholds;
}

export interface SpecEndpoint {
    method: string;
    path: string;
    auth: 'inherit' | 'none';
    body?: string;
    expect: number;
    weight?: number;
    group?: string;
    desc?: string;
}

export interface RunConfig {
    name: string;
    baseUrl: string;
    auth: Auth;
    variables?: string[] | null;
    endpoints: SpecEndpoint[];
    scenario: Scenario;
    thresholds: Thresholds;
    advancedOptions?: string;
}

export type RunStatus = 'queued' | 'running' | 'passed' | 'breached' | 'failed' | 'cancelled';

export interface Summary {
    reqs: number;
    rps: number;
    avgMs: number;
    p95Ms: number;
    p99Ms: number;
    maxMs: number;
    failPct: number;
    checksPct: number;
    allPassed: boolean;
}

export interface Run {
    id: number;
    profile_id: number | null;
    name: string;
    suite: string;
    config: RunConfig;
    status: RunStatus;
    exit_code: number | null;
    error: string;
    cancel_requested: boolean;
    started_at: string | null;
    finished_at: string | null;
    summary: Summary | null;
    report_path: string;
    created_at: string;
}

export interface SharedProps {
    name: string;
    k6Version: string;
    [key: string]: unknown;
}
