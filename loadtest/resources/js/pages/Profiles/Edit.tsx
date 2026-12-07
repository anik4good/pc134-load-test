import { Link, router, useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';
import AppLayout from '@/layouts/AppLayout';
import type { Auth, AuthMode, Endpoint, Profile } from '@/types';

interface ProfileForm {
    name: string;
    description: string;
    base_url: string;
    auth: Auth;
    variables: string[];
}

interface EndpointForm {
    method: string;
    path: string;
    body: string;
    auth: 'inherit' | 'none';
    expect: number;
    weight: number;
    group: string;
    description: string;
}

const methods = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];

function Errors({ errors, keys }: { errors: Record<string, string | undefined>; keys: string[] }) {
    const list = keys.map((k) => errors[k]).filter(Boolean);
    return list.length ? <p className="field-error">{list.join(' ')}</p> : null;
}

function TextField({
    label,
    value,
    onChange,
    mono,
    placeholder,
}: {
    label: string;
    value: string;
    onChange: (v: string) => void;
    mono?: boolean;
    placeholder?: string;
}) {
    return (
        <label className="block">
            <span className="label">{label}</span>
            <input
                className={`input ${mono ? 'font-mono' : ''}`}
                value={value}
                placeholder={placeholder}
                onChange={(e) => onChange(e.target.value)}
            />
        </label>
    );
}

function EndpointFields({ form }: { form: ReturnType<typeof useForm<EndpointForm>> }) {
    const { data, setData } = form;
    const errs = form.errors as Record<string, string | undefined>;
    return (
        <div className="grid gap-3 sm:grid-cols-6">
            <label className="block">
                <span className="label">Method</span>
                <select className="input" value={data.method} onChange={(e) => setData('method', e.target.value)}>
                    {methods.map((m) => (
                        <option key={m}>{m}</option>
                    ))}
                </select>
            </label>
            <label className="block sm:col-span-3">
                <span className="label">Path</span>
                <input
                    className="input font-mono"
                    value={data.path}
                    placeholder="/api/items?page={{iter}}"
                    onChange={(e) => setData('path', e.target.value)}
                />
            </label>
            <label className="block">
                <span className="label">Auth</span>
                <select
                    className="input"
                    value={data.auth}
                    onChange={(e) => setData('auth', e.target.value as 'inherit' | 'none')}
                >
                    <option value="inherit">inherit</option>
                    <option value="none">none (public)</option>
                </select>
            </label>
            <div className="grid grid-cols-2 gap-2">
                <label className="block">
                    <span className="label">Expect</span>
                    <input
                        type="number"
                        className="input"
                        value={data.expect}
                        onChange={(e) => setData('expect', Number(e.target.value))}
                    />
                </label>
                <label className="block">
                    <span className="label">Weight</span>
                    <input
                        type="number"
                        min={1}
                        max={50}
                        className="input"
                        value={data.weight}
                        onChange={(e) => setData('weight', Number(e.target.value))}
                    />
                </label>
            </div>
            <label className="block sm:col-span-6">
                <span className="label">Body (JSON if it starts with {'{'}, else form-encoded)</span>
                <textarea
                    rows={2}
                    className="input font-mono"
                    value={data.body}
                    placeholder='{"visitor_id": "lt-{{vu}}", "request": "{{uuid}}"}'
                    onChange={(e) => setData('body', e.target.value)}
                />
            </label>
            <div className="sm:col-span-2">
                <TextField label="Group" value={data.group} onChange={(v) => setData('group', v)} />
            </div>
            <div className="sm:col-span-4">
                <TextField label="Description" value={data.description} onChange={(v) => setData('description', v)} />
            </div>
            <div className="sm:col-span-6">
                <Errors
                    errors={errs}
                    keys={['method', 'path', 'body', 'auth', 'expect', 'weight', 'group', 'description']}
                />
            </div>
        </div>
    );
}

function EndpointRow({ endpoint }: { endpoint: Endpoint }) {
    const [editing, setEditing] = useState(false);
    const form = useForm<EndpointForm>({
        method: endpoint.method,
        path: endpoint.path,
        body: endpoint.body,
        auth: endpoint.auth,
        expect: endpoint.expect,
        weight: endpoint.weight,
        group: endpoint.group,
        description: endpoint.description,
    });

    function save(e: FormEvent) {
        e.preventDefault();
        form.put(`/endpoints/${endpoint.id}`, { preserveScroll: true, onSuccess: () => setEditing(false) });
    }

    function remove() {
        if (confirm(`Remove ${endpoint.method} ${endpoint.path}?`)) {
            router.delete(`/endpoints/${endpoint.id}`, { preserveScroll: true });
        }
    }

    if (editing) {
        return (
            <li className="bg-zinc-50 p-4">
                <form onSubmit={save} className="flex flex-col gap-3">
                    <EndpointFields form={form} />
                    <div className="flex gap-2">
                        <button type="submit" className="btn-primary" disabled={form.processing}>
                            Save
                        </button>
                        <button type="button" className="btn-secondary" onClick={() => setEditing(false)}>
                            Cancel
                        </button>
                    </div>
                </form>
            </li>
        );
    }

    return (
        <li className="flex items-center gap-3 px-4 py-2 text-sm">
            <span className="w-14 font-mono text-xs font-semibold text-zinc-500">{endpoint.method}</span>
            <span className="font-mono text-xs">{endpoint.path}</span>
            {endpoint.auth === 'none' && (
                <span className="rounded bg-zinc-100 px-1.5 text-[10px] text-zinc-500">public</span>
            )}
            {endpoint.body && <span className="rounded bg-zinc-100 px-1.5 text-[10px] text-zinc-500">body</span>}
            {endpoint.weight > 1 && <span className="text-[10px] text-zinc-500">×{endpoint.weight}</span>}
            <span className="text-xs text-zinc-400">→ {endpoint.expect}</span>
            <span className="ml-auto truncate text-xs text-zinc-500">{endpoint.description}</span>
            <button
                type="button"
                className="text-xs text-zinc-600 hover:text-zinc-900"
                onClick={() => setEditing(true)}
            >
                Edit
            </button>
            <button type="button" className="text-xs text-red-600 hover:text-red-800" onClick={remove}>
                Remove
            </button>
        </li>
    );
}

function NewEndpoint({ profileId }: { profileId: number }) {
    const form = useForm<EndpointForm>({
        method: 'GET',
        path: '',
        body: '',
        auth: 'inherit',
        expect: 200,
        weight: 1,
        group: '',
        description: '',
    });

    function add(e: FormEvent) {
        e.preventDefault();
        form.post(`/profiles/${profileId}/endpoints`, {
            preserveScroll: true,
            onSuccess: () => form.reset('path', 'body', 'description'),
        });
    }

    return (
        <form onSubmit={add} className="flex flex-col gap-3 border-t border-zinc-200 p-4">
            <h3 className="text-sm font-semibold">Add endpoint</h3>
            <EndpointFields form={form} />
            <button type="submit" className="btn-primary self-start" disabled={form.processing}>
                Add endpoint
            </button>
        </form>
    );
}

export default function Edit({ profile }: { profile: Profile | null }) {
    const form = useForm<ProfileForm>({
        name: profile?.name ?? '',
        description: profile?.description ?? '',
        base_url: profile?.base_url ?? 'http://127.0.0.1:8000',
        auth: profile?.auth ?? { mode: 'none' },
        variables: profile?.variables ?? [],
    });
    const { data, setData, processing } = form;
    const errs = form.errors as Record<string, string | undefined>;
    const [variablesText, setVariablesText] = useState((profile?.variables ?? []).join(', '));

    function auth<K extends keyof Auth>(key: K, value: Auth[K]) {
        setData('auth', { ...data.auth, [key]: value });
    }

    function save(e: FormEvent) {
        e.preventDefault();
        form.transform((d) => ({
            ...d,
            variables: variablesText
                .split(/[\s,]+/)
                .map((v) => v.trim())
                .filter(Boolean),
        }));
        if (profile) form.put(`/profiles/${profile.id}`, { preserveScroll: true });
        else form.post('/profiles');
    }

    function destroy() {
        if (profile && confirm(`Delete profile ${profile.name} and its endpoints? Past runs are kept.`)) {
            router.delete(`/profiles/${profile.id}`);
        }
    }

    const groups = new Map<string, Endpoint[]>();
    for (const ep of profile?.endpoints ?? []) {
        const g = ep.group || 'Ungrouped';
        groups.set(g, [...(groups.get(g) ?? []), ep]);
    }

    return (
        <AppLayout
            title={profile ? `Profile · ${profile.name}` : 'New profile'}
            actions={
                profile && (
                    <>
                        <Link href={`/runs/create?profile=${profile.id}`} className="btn-primary">
                            Test this profile
                        </Link>
                        <button type="button" className="btn-danger" onClick={destroy}>
                            Delete
                        </button>
                    </>
                )
            }
        >
            <div className="grid gap-5 lg:grid-cols-[420px_minmax(0,1fr)]">
                <form onSubmit={save} className="card flex flex-col gap-3 self-start p-4">
                    <h2 className="text-sm font-semibold">Settings</h2>
                    <TextField
                        label="Name"
                        mono
                        value={data.name}
                        placeholder="my-app"
                        onChange={(v) => setData('name', v)}
                    />
                    <Errors errors={errs} keys={['name']} />
                    <TextField label="Base URL" mono value={data.base_url} onChange={(v) => setData('base_url', v)} />
                    <Errors errors={errs} keys={['base_url']} />
                    <label className="block">
                        <span className="label">Description / notes</span>
                        <textarea
                            rows={4}
                            className="input"
                            value={data.description}
                            onChange={(e) => setData('description', e.target.value)}
                        />
                    </label>
                    <label className="block">
                        <span className="label">Run variables</span>
                        <input
                            className="input font-mono"
                            value={variablesText}
                            placeholder="widget_token, tenant_id"
                            onChange={(e) => setVariablesText(e.target.value)}
                        />
                        <span className="mt-1 block text-xs text-zinc-500">
                            Use as {'{{name}}'} in paths/bodies; values are asked for at run time and passed to k6 as
                            LT_VAR_NAME.
                        </span>
                    </label>
                    <Errors errors={errs} keys={Object.keys(errs).filter((k) => k.startsWith('variables'))} />

                    <label className="block">
                        <span className="label">Authentication</span>
                        <select
                            className="input"
                            value={data.auth.mode}
                            onChange={(e) => auth('mode', e.target.value as AuthMode)}
                        >
                            <option value="none">None</option>
                            <option value="token">Static token (entered at run time)</option>
                            <option value="login">Login request → token from JSON</option>
                            <option value="session">Session (form + cookie)</option>
                        </select>
                    </label>
                    {data.auth.mode === 'login' && (
                        <div className="grid grid-cols-3 gap-2">
                            <TextField
                                label="Method"
                                mono
                                value={data.auth.loginMethod ?? 'POST'}
                                onChange={(v) => auth('loginMethod', v)}
                            />
                            <div className="col-span-2">
                                <TextField
                                    label="Login path"
                                    mono
                                    value={data.auth.loginPath ?? ''}
                                    placeholder="/api/auth/login"
                                    onChange={(v) => auth('loginPath', v)}
                                />
                            </div>
                            <div className="col-span-3">
                                <TextField
                                    label="Body ({{email}} / {{password}} filled at run time)"
                                    mono
                                    value={data.auth.loginBody ?? ''}
                                    placeholder='{"email": "{{email}}", "password": "{{password}}"}'
                                    onChange={(v) => auth('loginBody', v)}
                                />
                            </div>
                            <div className="col-span-2">
                                <TextField
                                    label="Token JSON path"
                                    mono
                                    value={data.auth.loginTokenKey ?? ''}
                                    placeholder="access_token"
                                    onChange={(v) => auth('loginTokenKey', v)}
                                />
                            </div>
                            <TextField
                                label="Prefix"
                                mono
                                value={data.auth.loginPrefix ?? 'Bearer '}
                                onChange={(v) => auth('loginPrefix', v)}
                            />
                        </div>
                    )}
                    {data.auth.mode === 'session' && (
                        <div className="grid grid-cols-2 gap-2">
                            <TextField
                                label="Login page (for CSRF)"
                                mono
                                value={data.auth.sessionLoginPage ?? ''}
                                placeholder="/login"
                                onChange={(v) => auth('sessionLoginPage', v)}
                            />
                            <TextField
                                label="CSRF field"
                                mono
                                value={data.auth.sessionCsrfField ?? ''}
                                placeholder="_token"
                                onChange={(v) => auth('sessionCsrfField', v)}
                            />
                            <TextField
                                label="Login POST path"
                                mono
                                value={data.auth.sessionLoginPath ?? ''}
                                placeholder="/login"
                                onChange={(v) => auth('sessionLoginPath', v)}
                            />
                            <TextField
                                label="Session cookie"
                                mono
                                value={data.auth.sessionCookie ?? ''}
                                onChange={(v) => auth('sessionCookie', v)}
                            />
                            <div className="col-span-2">
                                <TextField
                                    label="Body"
                                    mono
                                    value={data.auth.sessionBody ?? ''}
                                    placeholder="email={{email}}&password={{password}}&_token={{csrf}}"
                                    onChange={(v) => auth('sessionBody', v)}
                                />
                            </div>
                        </div>
                    )}
                    <label className="block">
                        <span className="label">Extra headers (one per line, Name: value)</span>
                        <textarea
                            rows={2}
                            className="input font-mono"
                            value={data.auth.extraHeaders ?? ''}
                            onChange={(e) => auth('extraHeaders', e.target.value)}
                        />
                    </label>
                    <Errors errors={errs} keys={Object.keys(errs).filter((k) => k.startsWith('auth'))} />

                    <button type="submit" className="btn-primary self-start" disabled={processing}>
                        {profile ? 'Save profile' : 'Create profile'}
                    </button>
                </form>

                {profile ? (
                    <section className="card self-start overflow-hidden">
                        <div className="border-b border-zinc-200 px-4 py-3">
                            <h2 className="text-sm font-semibold">Endpoints ({profile.endpoints?.length ?? 0})</h2>
                            <p className="mt-0.5 text-xs text-zinc-500">
                                Placeholders: {'{{vu}}'}, {'{{iter}}'}, {'{{uuid}}'}, {'{{email}}'}, {'{{password}}'},
                                and this profile's variables. Add write endpoints only against disposable test data —
                                every hit replays the body.
                            </p>
                        </div>
                        {[...groups.entries()].map(([group, eps]) => (
                            <div key={group}>
                                <div className="bg-zinc-50 px-4 py-1.5 text-xs font-semibold tracking-wide text-zinc-500 uppercase">
                                    {group}
                                </div>
                                <ul className="divide-y divide-zinc-100">
                                    {eps.map((ep) => (
                                        <EndpointRow
                                            key={`${ep.id}-${ep.path}-${ep.method}-${ep.weight}`}
                                            endpoint={ep}
                                        />
                                    ))}
                                </ul>
                            </div>
                        ))}
                        <NewEndpoint profileId={profile.id} />
                    </section>
                ) : (
                    <p className="text-sm text-zinc-500">Create the profile first, then add its endpoints.</p>
                )}
            </div>
        </AppLayout>
    );
}
