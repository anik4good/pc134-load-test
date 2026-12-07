import { Link, router, usePage } from '@inertiajs/react';
import AppLayout from '@/layouts/AppLayout';
import type { Profile } from '@/types';

interface Props {
    profiles: Profile[];
    importFiles: string[];
    savedSecrets: Record<number, string[]>;
}

export default function Index({ profiles, importFiles, savedSecrets }: Props) {
    const { errors } = usePage().props as { errors?: Record<string, string> };

    return (
        <AppLayout
            title="Profiles"
            actions={
                <Link href="/profiles/create" className="btn-primary">
                    New profile
                </Link>
            }
        >
            <p className="mb-4 max-w-3xl text-sm text-zinc-600">
                A profile is one project under test: its base URL, how to sign in, run-time variables, and the endpoints
                runs can hit.
            </p>
            <section className="card mb-4 p-4">
                <h2 className="text-sm font-semibold">Import from profiles/</h2>
                <p className="mt-0.5 text-xs text-zinc-500">
                    One click loads a profile file with its endpoints and secrets (saved encrypted with APP_KEY), so
                    runs start without typing anything. Importing replaces that profile&apos;s settings, endpoints and
                    saved secrets; run history is kept. Files are gitignored — copy a <code>*.example.json</code> and
                    fill in its secrets.
                </p>
                <div className="mt-3 flex flex-wrap gap-2">
                    {importFiles.length === 0 && <p className="text-sm text-zinc-500">No files in profiles/ yet.</p>}
                    {importFiles.map((f) => (
                        <button
                            key={f}
                            type="button"
                            className="btn-secondary font-mono text-xs"
                            onClick={() => router.post('/profile-imports', { file: f }, { preserveScroll: true })}
                        >
                            Import {f}
                        </button>
                    ))}
                </div>
                {errors?.file && <p className="field-error mt-2">{errors.file}</p>}
            </section>
            <section className="card overflow-x-auto">
                <table className="w-full text-sm">
                    <thead className="border-b border-zinc-200 bg-zinc-50 text-left text-xs tracking-wide text-zinc-500 uppercase">
                        <tr>
                            <th className="px-4 py-2">Name</th>
                            <th className="px-4 py-2">Base URL</th>
                            <th className="px-4 py-2">Auth</th>
                            <th className="px-4 py-2">Variables</th>
                            <th className="px-4 py-2">Saved secrets</th>
                            <th className="px-4 py-2 text-right">Endpoints</th>
                            <th className="px-4 py-2" />
                        </tr>
                    </thead>
                    <tbody className="divide-y divide-zinc-100">
                        {profiles.map((p) => (
                            <tr key={p.id} className="hover:bg-zinc-50">
                                <td className="px-4 py-2 font-medium">
                                    <Link href={`/profiles/${p.id}/edit`} className="hover:underline">
                                        {p.name}
                                    </Link>
                                </td>
                                <td className="px-4 py-2 font-mono text-xs text-zinc-600">{p.base_url}</td>
                                <td className="px-4 py-2 text-zinc-600">{p.auth.mode}</td>
                                <td className="px-4 py-2 font-mono text-xs text-zinc-600">
                                    {(p.variables ?? []).join(', ') || '—'}
                                </td>
                                <td className="px-4 py-2 font-mono text-xs text-zinc-600">
                                    {(savedSecrets[p.id] ?? []).join(', ') || '—'}
                                </td>
                                <td className="px-4 py-2 text-right tabular-nums">{p.endpoints_count ?? 0}</td>
                                <td className="px-4 py-2 text-right">
                                    <Link
                                        href={`/runs/create?profile=${p.id}`}
                                        className="text-xs text-zinc-600 hover:text-zinc-900"
                                    >
                                        Test →
                                    </Link>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            </section>
        </AppLayout>
    );
}
