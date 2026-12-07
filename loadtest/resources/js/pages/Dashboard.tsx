import { Link } from '@inertiajs/react';
import RunsTable from '@/components/RunsTable';
import StatusBadge from '@/components/StatusBadge';
import AppLayout from '@/layouts/AppLayout';
import type { Profile, Run, Suite } from '@/types';

interface Props {
    activeRun: Run | null;
    runs: Run[];
    profiles: Profile[];
    suites: Suite[];
}

export default function Dashboard({ activeRun, runs, profiles, suites }: Props) {
    return (
        <AppLayout
            title="Dashboard"
            actions={
                <Link href="/runs/create" className="btn-primary">
                    New test
                </Link>
            }
        >
            {activeRun && (
                <Link
                    href={`/runs/${activeRun.id}`}
                    className="mb-5 flex items-center gap-3 rounded-lg border border-sky-200 bg-sky-50 px-4 py-3 text-sm"
                >
                    <StatusBadge status={activeRun.status} />
                    <span className="font-medium">
                        Run #{activeRun.id} — {activeRun.name}
                    </span>
                    <span className="ml-auto text-sky-700">Open live view →</span>
                </Link>
            )}

            <div className="grid gap-5 lg:grid-cols-3">
                <section className="card overflow-hidden lg:col-span-2">
                    <div className="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                        <h2 className="text-sm font-semibold">Recent runs</h2>
                        <Link href="/runs" className="text-xs text-zinc-500 hover:text-zinc-900">
                            Full history →
                        </Link>
                    </div>
                    <div className="overflow-x-auto">
                        <RunsTable runs={runs} />
                    </div>
                </section>

                <section className="card">
                    <div className="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                        <h2 className="text-sm font-semibold">Profiles</h2>
                        <Link href="/profiles" className="text-xs text-zinc-500 hover:text-zinc-900">
                            Manage →
                        </Link>
                    </div>
                    <ul className="divide-y divide-zinc-100">
                        {profiles.map((p) => (
                            <li key={p.id} className="px-4 py-3">
                                <div className="flex items-center justify-between gap-2">
                                    <span className="font-medium">{p.name}</span>
                                    <span className="text-xs text-zinc-500">{p.endpoints_count ?? 0} endpoints</span>
                                </div>
                                <div className="truncate font-mono text-xs text-zinc-500">{p.base_url}</div>
                                <div className="mt-2 flex flex-wrap gap-1.5">
                                    {suites.map((s) => (
                                        <Link
                                            key={s.name}
                                            href={`/runs/create?profile=${p.id}&suite=${s.name}`}
                                            className="rounded border border-zinc-200 px-2 py-0.5 text-xs text-zinc-700 hover:border-zinc-400"
                                            title={s.description}
                                        >
                                            {s.label}
                                        </Link>
                                    ))}
                                </div>
                            </li>
                        ))}
                        {profiles.length === 0 && (
                            <li className="px-4 py-6 text-sm text-zinc-500">No profiles — run the seeders.</li>
                        )}
                    </ul>
                </section>
            </div>
        </AppLayout>
    );
}
