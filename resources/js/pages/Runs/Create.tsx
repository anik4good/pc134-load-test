import { useForm } from '@inertiajs/react';
import { useMemo, type FormEvent, type ReactNode } from 'react';
import AppLayout from '@/layouts/AppLayout';
import type { AuthMode, Endpoint, Executor, Profile, Run, Scenario, Stage, Suite, Thresholds } from '@/types';

interface Props {
    profiles: Profile[];
    suites: Suite[];
    selectedProfile: number;
    selectedSuite: string;
    from: Run | null;
    savedSecrets: Record<number, string[]>;
}

interface RunForm {
    profile_id: number;
    name: string;
    suite: string;
    base_url: string;
    endpoint_ids: number[];
    auth_mode: AuthMode;
    scenario: Scenario;
    thresholds: Thresholds;
    advanced_options: string;
    secrets: Record<string, string>;
}

const executors: { value: Executor; label: string }[] = [
    { value: 'ramping-vus', label: 'Ramping VUs (stages)' },
    { value: 'constant-vus', label: 'Constant VUs' },
    { value: 'constant-arrival-rate', label: 'Constant arrival rate (req/s)' },
    { value: 'shared-iterations', label: 'Fixed iterations (smoke)' },
];

const authModes: { value: AuthMode; label: string; hint: string }[] = [
    { value: 'none', label: 'None', hint: 'Hit endpoints as-is.' },
    { value: 'token', label: 'Static token', hint: 'Sent as the Authorization header value (any scheme).' },
    {
        value: 'login',
        label: 'Login request',
        hint: 'One login in setup(); the token from the JSON response is shared by every VU.',
    },
    {
        value: 'session',
        label: 'Session (form + cookie)',
        hint: 'Form login in setup(); the session cookie is shared by every VU.',
    },
];

// Pre-select only public reads: writes (and anything that may call an LLM or
// send mail) should be a deliberate choice...
function isSafeDefault(e: Endpoint): boolean {
    return e.auth === 'none' && e.method === 'GET';
}

function emptyScenario(): Scenario {
    return {
        executor: 'ramping-vus',
        vus: 0,
        iterations: 0,
        duration: '',
        rate: 0,
        preAllocated: 0,
        maxVUs: 0,
        stages: [],
        thinkMin: 0,
        thinkMax: 0,
    };
}

function withSuite(suite: Suite | undefined): { scenario: Scenario; thresholds: Thresholds } {
    const scenario = { ...emptyScenario(), ...suite?.scenario };
    scenario.stages = (scenario.stages ?? []).map((s) => ({ ...s }));
    return {
        scenario,
        thresholds: { p95ms: 0, p99ms: 0, failRatePct: 0, checksMinPct: 0, ...suite?.thresholds },
    };
}

function requiredSecrets(
    profile: Profile | undefined,
    selected: Endpoint[],
    mode: AuthMode,
): { env: string; label: string; secret: boolean }[] {
    if (!profile) return [];
    const out: { env: string; label: string; secret: boolean }[] = [];
    const usesAuth = mode !== 'none' && selected.some((e) => e.auth !== 'none');
    if (usesAuth && mode === 'token')
        out.push({ env: 'AUTH_TOKEN', label: 'Authorization header value', secret: true });
    if (usesAuth && (mode === 'login' || mode === 'session')) {
        const body = (profile.auth.loginBody ?? '') + (profile.auth.sessionBody ?? '');
        if (body.includes('{{email}}')) out.push({ env: 'EMAIL', label: 'Email', secret: false });
        if (body.includes('{{password}}')) out.push({ env: 'PASSWORD', label: 'Password', secret: true });
    }
    for (const v of profile.variables ?? []) {
        const token = `{{${v}}}`;
        if (selected.some((e) => e.path.includes(token) || e.body.includes(token))) {
            out.push({ env: `LT_VAR_${v.toUpperCase()}`, label: v, secret: true });
        }
    }
    return out;
}

function Section({ title, hint, children }: { title: string; hint?: string; children: ReactNode }) {
    return (
        <section className="card p-4">
            <h2 className="text-sm font-semibold">{title}</h2>
            {hint && <p className="mt-0.5 text-xs text-zinc-500">{hint}</p>}
            <div className="mt-3">{children}</div>
        </section>
    );
}

function NumberField({
    label,
    value,
    onChange,
    step,
}: {
    label: string;
    value: number;
    onChange: (v: number) => void;
    step?: string;
}) {
    return (
        <label className="block">
            <span className="label">{label}</span>
            <input
                type="number"
                min={0}
                step={step ?? '1'}
                className="input"
                value={value}
                onChange={(e) => onChange(Number(e.target.value))}
            />
        </label>
    );
}

export default function Create({ profiles, suites, selectedProfile, selectedSuite, from, savedSecrets }: Props) {
    const initial = useMemo<RunForm>(() => {
        const profile = profiles.find((p) => p.id === (from?.profile_id ?? selectedProfile)) ?? profiles[0];
        const suite = suites.find((s) => s.name === (selectedSuite || 'smoke')) ?? suites[0];
        if (from && profile) {
            const wanted = new Set(from.config.endpoints.map((e) => `${e.method} ${e.path}`));
            return {
                profile_id: profile.id,
                name: `${from.name} (rerun)`,
                suite: from.suite,
                base_url: from.config.baseUrl,
                endpoint_ids: (profile.endpoints ?? [])
                    .filter((e) => wanted.has(`${e.method} ${e.path}`))
                    .map((e) => e.id),
                auth_mode: from.config.auth.mode,
                scenario: { ...emptyScenario(), ...from.config.scenario, stages: from.config.scenario.stages ?? [] },
                thresholds: from.config.thresholds,
                advanced_options: from.config.advancedOptions ?? '',
                secrets: {},
            };
        }
        return {
            profile_id: profile?.id ?? 0,
            name: '',
            suite: suite?.name ?? 'custom',
            base_url: profile?.base_url ?? '',
            endpoint_ids: (profile?.endpoints ?? []).filter(isSafeDefault).map((e) => e.id),
            auth_mode: profile?.auth.mode ?? 'none',
            ...withSuite(suite),
            advanced_options: '',
            secrets: {},
        };
    }, [profiles, suites, selectedProfile, selectedSuite, from]);

    const form = useForm<RunForm>(initial);
    const { data, setData, errors, processing } = form;
    const errs = errors as Record<string, string | undefined>;

    const profile = profiles.find((p) => p.id === data.profile_id);
    const endpoints = profile?.endpoints ?? [];
    const selected = endpoints.filter((e) => data.endpoint_ids.includes(e.id));
    const secrets = requiredSecrets(profile, selected, data.auth_mode);
    const saved = (profile && savedSecrets[profile.id]) ?? [];
    const missing = secrets.filter((s) => !saved.includes(s.env));
    const groups = useMemo(() => {
        const map = new Map<string, Endpoint[]>();
        for (const e of endpoints) {
            const g = e.group || 'Ungrouped';
            map.set(g, [...(map.get(g) ?? []), e]);
        }
        return [...map.entries()];
    }, [endpoints]);

    function pickProfile(id: number) {
        const p = profiles.find((x) => x.id === id);
        setData((d) => ({
            ...d,
            profile_id: id,
            base_url: p?.base_url ?? '',
            auth_mode: p?.auth.mode ?? 'none',
            endpoint_ids: (p?.endpoints ?? []).filter(isSafeDefault).map((e) => e.id),
            secrets: {},
        }));
    }

    function pickSuite(name: string) {
        const suite = suites.find((s) => s.name === name);
        setData((d) => ({ ...d, suite: name, ...(suite ? withSuite(suite) : {}) }));
    }

    function toggle(ids: number[], on: boolean) {
        setData(
            'endpoint_ids',
            on ? [...new Set([...data.endpoint_ids, ...ids])] : data.endpoint_ids.filter((id) => !ids.includes(id)),
        );
    }

    function scenario<K extends keyof Scenario>(key: K, value: Scenario[K]) {
        setData((d) => ({ ...d, suite: 'custom', scenario: { ...d.scenario, [key]: value } }));
    }

    function thresholds<K extends keyof Thresholds>(key: K, value: Thresholds[K]) {
        setData((d) => ({ ...d, thresholds: { ...d.thresholds, [key]: value } }));
    }

    function stage(i: number, patch: Partial<Stage>) {
        scenario(
            'stages',
            (data.scenario.stages ?? []).map((s, j) => (j === i ? { ...s, ...patch } : s)),
        );
    }

    function submit(e: FormEvent) {
        e.preventDefault();
        form.post('/runs', { preserveScroll: true, onSuccess: () => form.setData('secrets', {}) });
    }

    if (profiles.length === 0) {
        return (
            <AppLayout title="New test">
                <p className="text-sm text-zinc-600">No profiles yet — run the seeders or create one under Profiles.</p>
            </AppLayout>
        );
    }

    const sc = data.scenario;

    return (
        <AppLayout title="New test">
            <form onSubmit={submit} className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_380px]" autoComplete="off">
                <div className="flex flex-col gap-5">
                    {(errs.run || errs.config) && (
                        <div
                            role="alert"
                            className="rounded-md border border-red-200 bg-red-50 px-4 py-2 text-sm text-red-800"
                        >
                            {errs.run ?? errs.config}
                        </div>
                    )}

                    <Section title="Target">
                        <div className="grid gap-3 sm:grid-cols-2">
                            <label className="block">
                                <span className="label">Profile</span>
                                <select
                                    className="input"
                                    value={data.profile_id}
                                    onChange={(e) => pickProfile(Number(e.target.value))}
                                >
                                    {profiles.map((p) => (
                                        <option key={p.id} value={p.id}>
                                            {p.name}
                                        </option>
                                    ))}
                                </select>
                            </label>
                            <label className="block">
                                <span className="label">Base URL</span>
                                <input
                                    className="input font-mono"
                                    value={data.base_url}
                                    onChange={(e) => setData('base_url', e.target.value)}
                                />
                                {errs.base_url && <p className="field-error">{errs.base_url}</p>}
                            </label>
                            <label className="block sm:col-span-2">
                                <span className="label">Run name (optional)</span>
                                <input
                                    className="input"
                                    value={data.name}
                                    placeholder={`${profile?.name ?? ''} · ${data.suite}`}
                                    onChange={(e) => setData('name', e.target.value)}
                                />
                            </label>
                        </div>
                        {profile?.description && (
                            <p className="mt-3 text-xs leading-relaxed text-zinc-500">{profile.description}</p>
                        )}
                    </Section>

                    <Section
                        title={`Endpoints (${selected.length}/${endpoints.length})`}
                        hint="Paths and bodies may use {{vu}}, {{iter}}, {{uuid}} (per-VU/iteration values) and the profile's run variables."
                    >
                        {errs.endpoint_ids && <p className="field-error mb-2">{errs.endpoint_ids}</p>}
                        <div className="flex flex-col gap-4">
                            {groups.map(([group, eps]) => {
                                const ids = eps.map((e) => e.id);
                                const all = ids.every((id) => data.endpoint_ids.includes(id));
                                return (
                                    <div key={group}>
                                        <label className="mb-1 flex items-center gap-2 text-xs font-semibold tracking-wide text-zinc-500 uppercase">
                                            <input
                                                type="checkbox"
                                                checked={all}
                                                onChange={(e) => toggle(ids, e.target.checked)}
                                            />
                                            {group}
                                        </label>
                                        <ul className="divide-y divide-zinc-100 rounded-md border border-zinc-200">
                                            {eps.map((ep) => (
                                                <li key={ep.id}>
                                                    <label className="flex cursor-pointer items-center gap-3 px-3 py-1.5 text-sm hover:bg-zinc-50">
                                                        <input
                                                            type="checkbox"
                                                            checked={data.endpoint_ids.includes(ep.id)}
                                                            onChange={(e) => toggle([ep.id], e.target.checked)}
                                                        />
                                                        <span className="w-14 font-mono text-xs font-semibold text-zinc-500">
                                                            {ep.method}
                                                        </span>
                                                        <span className="font-mono text-xs">{ep.path}</span>
                                                        {ep.auth === 'none' && (
                                                            <span className="rounded bg-zinc-100 px-1.5 text-[10px] text-zinc-500">
                                                                public
                                                            </span>
                                                        )}
                                                        {ep.weight > 1 && (
                                                            <span className="text-[10px] text-zinc-500">
                                                                ×{ep.weight}
                                                            </span>
                                                        )}
                                                        <span className="ml-auto truncate text-xs text-zinc-500">
                                                            {ep.description}
                                                        </span>
                                                    </label>
                                                </li>
                                            ))}
                                        </ul>
                                    </div>
                                );
                            })}
                        </div>
                    </Section>

                    <Section
                        title="Load profile"
                        hint="Pick a suite, then tweak anything — edits switch the suite to custom."
                    >
                        <div className="mb-4 flex flex-wrap gap-2">
                            {suites.map((s) => (
                                <button
                                    type="button"
                                    key={s.name}
                                    title={s.description}
                                    onClick={() => pickSuite(s.name)}
                                    className={data.suite === s.name ? 'btn-primary' : 'btn-secondary'}
                                >
                                    {s.label}
                                </button>
                            ))}
                            <span
                                className={`rounded-md px-3 py-1.5 text-sm ${data.suite === 'custom' ? 'bg-zinc-100 font-semibold' : 'text-zinc-400'}`}
                            >
                                Custom
                            </span>
                        </div>
                        {suites.find((s) => s.name === data.suite) && (
                            <p className="mb-3 text-xs text-zinc-500">
                                {suites.find((s) => s.name === data.suite)?.description}
                            </p>
                        )}

                        <div className="grid gap-3 sm:grid-cols-3">
                            <label className="block sm:col-span-3">
                                <span className="label">Executor</span>
                                <select
                                    className="input"
                                    value={sc.executor}
                                    onChange={(e) => scenario('executor', e.target.value as Executor)}
                                >
                                    {executors.map((x) => (
                                        <option key={x.value} value={x.value}>
                                            {x.label}
                                        </option>
                                    ))}
                                </select>
                            </label>

                            {sc.executor === 'ramping-vus' && (
                                <div className="sm:col-span-3">
                                    <span className="label">Stages</span>
                                    <div className="flex flex-col gap-2">
                                        {(sc.stages ?? []).map((s, i) => (
                                            <div key={i} className="flex items-center gap-2">
                                                <input
                                                    className="input w-28 font-mono"
                                                    value={s.duration}
                                                    placeholder="30s"
                                                    onChange={(e) => stage(i, { duration: e.target.value })}
                                                />
                                                <span className="text-xs text-zinc-500">to</span>
                                                <input
                                                    type="number"
                                                    min={0}
                                                    className="input w-24"
                                                    value={s.target}
                                                    onChange={(e) => stage(i, { target: Number(e.target.value) })}
                                                />
                                                <span className="text-xs text-zinc-500">VUs</span>
                                                <button
                                                    type="button"
                                                    className="btn-secondary ml-auto"
                                                    onClick={() =>
                                                        scenario(
                                                            'stages',
                                                            (sc.stages ?? []).filter((_, j) => j !== i),
                                                        )
                                                    }
                                                >
                                                    Remove
                                                </button>
                                            </div>
                                        ))}
                                        <button
                                            type="button"
                                            className="btn-secondary self-start"
                                            onClick={() =>
                                                scenario('stages', [
                                                    ...(sc.stages ?? []),
                                                    { duration: '30s', target: 10 },
                                                ])
                                            }
                                        >
                                            Add stage
                                        </button>
                                    </div>
                                </div>
                            )}
                            {(sc.executor === 'constant-vus' || sc.executor === 'shared-iterations') && (
                                <NumberField label="VUs" value={sc.vus} onChange={(v) => scenario('vus', v)} />
                            )}
                            {sc.executor === 'shared-iterations' && (
                                <NumberField
                                    label="Iterations (0 = each endpoint once)"
                                    value={sc.iterations}
                                    onChange={(v) => scenario('iterations', v)}
                                />
                            )}
                            {sc.executor === 'constant-arrival-rate' && (
                                <>
                                    <NumberField
                                        label="Rate (req/s)"
                                        value={sc.rate}
                                        onChange={(v) => scenario('rate', v)}
                                    />
                                    <NumberField
                                        label="Pre-allocated VUs"
                                        value={sc.preAllocated}
                                        onChange={(v) => scenario('preAllocated', v)}
                                    />
                                    <NumberField
                                        label="Max VUs"
                                        value={sc.maxVUs}
                                        onChange={(v) => scenario('maxVUs', v)}
                                    />
                                </>
                            )}
                            {(sc.executor === 'constant-vus' || sc.executor === 'constant-arrival-rate') && (
                                <label className="block">
                                    <span className="label">Duration</span>
                                    <input
                                        className="input font-mono"
                                        value={sc.duration}
                                        placeholder="1m"
                                        onChange={(e) => scenario('duration', e.target.value)}
                                    />
                                </label>
                            )}
                            <NumberField
                                label="Think min (s)"
                                step="0.1"
                                value={sc.thinkMin}
                                onChange={(v) => scenario('thinkMin', v)}
                            />
                            <NumberField
                                label="Think max (s)"
                                step="0.1"
                                value={sc.thinkMax}
                                onChange={(v) => scenario('thinkMax', v)}
                            />
                        </div>
                    </Section>

                    <Section
                        title="Thresholds"
                        hint="k6 exits 99 when one breaches; the run is marked breached and the report is still written. 0 = off."
                    >
                        <div className="grid gap-3 sm:grid-cols-4">
                            <NumberField
                                label="p95 < ms"
                                value={data.thresholds.p95ms}
                                onChange={(v) => thresholds('p95ms', v)}
                            />
                            <NumberField
                                label="p99 < ms"
                                value={data.thresholds.p99ms}
                                onChange={(v) => thresholds('p99ms', v)}
                            />
                            <NumberField
                                label="Errors < %"
                                step="0.1"
                                value={data.thresholds.failRatePct}
                                onChange={(v) => thresholds('failRatePct', v)}
                            />
                            <NumberField
                                label="Checks > %"
                                step="0.1"
                                value={data.thresholds.checksMinPct}
                                onChange={(v) => thresholds('checksMinPct', v)}
                            />
                        </div>
                    </Section>

                    <Section
                        title="Advanced k6 options"
                        hint='JSON deep-merged over the generated options (e.g. {"noConnectionReuse": true}).'
                    >
                        <textarea
                            rows={3}
                            className="input font-mono"
                            value={data.advanced_options}
                            placeholder="{}"
                            onChange={(e) => setData('advanced_options', e.target.value)}
                        />
                        {errs.advanced_options && <p className="field-error">{errs.advanced_options}</p>}
                    </Section>
                </div>

                <aside className="flex flex-col gap-5 lg:sticky lg:top-6 lg:self-start">
                    <Section title="Authentication" hint={authModes.find((m) => m.value === data.auth_mode)?.hint}>
                        <select
                            className="input"
                            value={data.auth_mode}
                            onChange={(e) => setData('auth_mode', e.target.value as AuthMode)}
                        >
                            {authModes.map((m) => (
                                <option key={m.value} value={m.value}>
                                    {m.label}
                                    {profile?.auth.mode === m.value ? ' (profile default)' : ''}
                                </option>
                            ))}
                        </select>
                        {data.auth_mode === 'login' && profile?.auth.loginPath && (
                            <p className="mt-2 font-mono text-xs text-zinc-500">
                                {profile.auth.loginMethod || 'POST'} {profile.auth.loginPath} →{' '}
                                {profile.auth.loginTokenKey}
                            </p>
                        )}
                        {data.auth_mode !== 'none' && !selected.some((e) => e.auth !== 'none') && (
                            <p className="mt-2 text-xs text-zinc-500">
                                Every selected endpoint is public, so this run skips login.
                            </p>
                        )}
                    </Section>

                    <Section
                        title="Run secrets"
                        hint="Passed to the k6 process environment only — never written to the run, the script, or the report. Saved secrets come from the profile import (encrypted with APP_KEY)."
                    >
                        {secrets.length === 0 && (
                            <p className="text-sm text-zinc-500">This selection needs no secrets.</p>
                        )}
                        {secrets.length > 0 && missing.length === 0 && (
                            <p className="mb-3 text-sm text-emerald-700">
                                ✓ All secrets are saved on this profile — nothing to enter.
                            </p>
                        )}
                        <div className="flex flex-col gap-3">
                            {secrets.map((s) => (
                                <label key={s.env} className="block">
                                    <span className="label">
                                        {s.label}{' '}
                                        <span className="font-mono text-[10px] text-zinc-400 normal-case">{s.env}</span>
                                    </span>
                                    <input
                                        type={s.secret ? 'password' : 'text'}
                                        autoComplete="off"
                                        className="input font-mono"
                                        placeholder={saved.includes(s.env) ? 'saved — leave blank to use it' : ''}
                                        value={data.secrets[s.env] ?? ''}
                                        onChange={(e) =>
                                            setData('secrets', { ...data.secrets, [s.env]: e.target.value })
                                        }
                                    />
                                    {errs[`secrets.${s.env}`] && (
                                        <p className="field-error">{errs[`secrets.${s.env}`]}</p>
                                    )}
                                </label>
                            ))}
                        </div>
                    </Section>

                    <button
                        type="submit"
                        className="btn-primary py-2.5 text-base"
                        disabled={processing || selected.length === 0}
                    >
                        {processing ? 'Starting…' : `Start test (${selected.length} endpoints)`}
                    </button>
                    <p className="text-xs leading-relaxed text-zinc-500">
                        Only point tests at machines you own. One run at a time — a second start is refused while one is
                        queued or running.
                    </p>
                </aside>
            </form>
        </AppLayout>
    );
}
