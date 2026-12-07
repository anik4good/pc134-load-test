import { Link } from '@inertiajs/react';
import AppLayout from '@/layouts/AppLayout';
import type { Profile } from '@/types';

export default function Index({ profiles }: { profiles: Profile[] }) {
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
                A profile is one project under test: its base URL, how to sign in (never the secrets), run-time
                variables, and the endpoints runs can hit.
            </p>
            <section className="card overflow-x-auto">
                <table className="w-full text-sm">
                    <thead className="border-b border-zinc-200 bg-zinc-50 text-left text-xs tracking-wide text-zinc-500 uppercase">
                        <tr>
                            <th className="px-4 py-2">Name</th>
                            <th className="px-4 py-2">Base URL</th>
                            <th className="px-4 py-2">Auth</th>
                            <th className="px-4 py-2">Variables</th>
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
