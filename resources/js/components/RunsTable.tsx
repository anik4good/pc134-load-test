import { Link } from '@inertiajs/react';
import StatusBadge from '@/components/StatusBadge';
import { duration, elapsedSeconds, ms, pct, when } from '@/components/format';
import type { Run } from '@/types';

export default function RunsTable({ runs }: { runs: Run[] }) {
    if (runs.length === 0) {
        return <p className="p-6 text-sm text-zinc-500">No runs yet — start one from “New test”.</p>;
    }

    return (
        <table className="w-full text-sm">
            <thead className="border-b border-zinc-200 bg-zinc-50 text-left text-xs tracking-wide text-zinc-500 uppercase">
                <tr>
                    <th className="px-4 py-2">#</th>
                    <th className="px-4 py-2">Run</th>
                    <th className="px-4 py-2">Target</th>
                    <th className="px-4 py-2">Status</th>
                    <th className="px-4 py-2 text-right">Reqs</th>
                    <th className="px-4 py-2 text-right">p95</th>
                    <th className="px-4 py-2 text-right">Failed</th>
                    <th className="px-4 py-2">Started</th>
                    <th className="px-4 py-2">Wall</th>
                </tr>
            </thead>
            <tbody className="divide-y divide-zinc-100">
                {runs.map((run) => (
                    <tr key={run.id} className="hover:bg-zinc-50">
                        <td className="px-4 py-2 text-zinc-500 tabular-nums">{run.id}</td>
                        <td className="px-4 py-2">
                            <Link href={`/runs/${run.id}`} className="font-medium text-zinc-900 hover:underline">
                                {run.name}
                            </Link>
                        </td>
                        <td className="px-4 py-2 font-mono text-xs text-zinc-600">{run.config.baseUrl}</td>
                        <td className="px-4 py-2">
                            <StatusBadge status={run.status} />
                        </td>
                        <td className="px-4 py-2 text-right tabular-nums">{run.summary?.reqs ?? '—'}</td>
                        <td className="px-4 py-2 text-right tabular-nums">{ms(run.summary?.p95Ms)}</td>
                        <td className="px-4 py-2 text-right tabular-nums">{pct(run.summary?.failPct)}</td>
                        <td className="px-4 py-2 text-zinc-600">{when(run.started_at ?? run.created_at)}</td>
                        <td className="px-4 py-2 text-zinc-600 tabular-nums">
                            {duration(elapsedSeconds(run), run.started_at !== null)}
                        </td>
                    </tr>
                ))}
            </tbody>
        </table>
    );
}
