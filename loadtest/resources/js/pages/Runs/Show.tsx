import { Form, Link, usePoll } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';
import StatusBadge from '@/components/StatusBadge';
import { duration, elapsedSeconds, when } from '@/components/format';
import AppLayout from '@/layouts/AppLayout';
import type { Run } from '@/types';

interface Props {
    run: Run;
    logTail: string;
    plannedSeconds: number;
    secrets: { env: string; label: string }[];
}

export default function Show({ run, logTail, plannedSeconds, secrets }: Props) {
    const active = run.status === 'queued' || run.status === 'running';
    const { stop } = usePoll(1500, { only: ['run', 'logTail'] });
    const [now, setNow] = useState(() => Date.now());
    const logRef = useRef<HTMLPreElement>(null);

    useEffect(() => {
        if (!active) stop();
    }, [active, stop]);

    useEffect(() => {
        if (!active) return;
        const t = setInterval(() => setNow(Date.now()), 1000);
        return () => clearInterval(t);
    }, [active]);

    useEffect(() => {
        logRef.current?.scrollTo({ top: logRef.current.scrollHeight });
    }, [logTail]);

    const elapsed = elapsedSeconds(run, now);
    const progress =
        run.status === 'running' && plannedSeconds > 0
            ? Math.min(100, (elapsed / plannedSeconds) * 100)
            : active
              ? 0
              : 100;
    const cfg = run.config;

    return (
        <AppLayout
            title={`Run #${run.id} — ${run.name}`}
            actions={
                <>
                    {active && (
                        <Form action={`/runs/${run.id}/cancellation`} method="post">
                            {({ processing }) => (
                                <button
                                    type="submit"
                                    className="btn-danger"
                                    disabled={processing || run.cancel_requested}
                                >
                                    {run.cancel_requested ? 'Cancelling…' : 'Cancel run'}
                                </button>
                            )}
                        </Form>
                    )}
                    {run.profile_id && (
                        <Link href={`/runs/create?from=${run.id}`} className="btn-secondary">
                            Run again
                        </Link>
                    )}
                </>
            }
        >
            <section className="card mb-5 p-4">
                <div className="flex flex-wrap items-center gap-x-6 gap-y-2 text-sm">
                    <StatusBadge status={run.status} />
                    <span>
                        Target <code className="rounded bg-zinc-100 px-1.5 font-mono text-xs">{cfg.baseUrl}</code>
                    </span>
                    <span className="text-zinc-600">
                        {cfg.endpoints.length} endpoints · {cfg.scenario.executor}
                        {run.suite && ` · suite ${run.suite}`}
                    </span>
                    <span className="text-zinc-600">Started {when(run.started_at)}</span>
                    <span className="text-zinc-600 tabular-nums">
                        Elapsed {duration(elapsed, run.started_at !== null)}
                        {plannedSeconds > 0 && ` / ~${duration(plannedSeconds)}`}
                    </span>
                    {run.exit_code !== null && <span className="text-zinc-600">k6 exit {run.exit_code}</span>}
                </div>
                <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-zinc-100">
                    <div
                        className={`h-full rounded-full transition-all ${run.status === 'failed' ? 'bg-red-500' : run.status === 'breached' ? 'bg-amber-500' : 'bg-zinc-900'}`}
                        style={{ width: `${run.status === 'queued' ? 2 : progress}%` }}
                    />
                </div>
                {run.status === 'queued' && (
                    <p className="mt-3 text-sm text-zinc-600">
                        Waiting for the queue worker to pick this run up (<code>laravel dev</code> runs one).
                    </p>
                )}
                {run.error && <p className="mt-3 rounded-md bg-red-50 px-3 py-2 text-sm text-red-800">{run.error}</p>}
                {secrets.length > 0 && (
                    <p className="mt-3 text-xs text-zinc-500">
                        Secrets used (env only, never stored): {secrets.map((s) => s.label).join(', ')}
                    </p>
                )}
            </section>

            {run.report_path && !active && (
                <section className="card mb-5 overflow-hidden">
                    <div className="flex items-center justify-between border-b border-zinc-200 px-4 py-2 text-sm">
                        <span className="font-semibold">Report</span>
                        <span className="flex gap-3 text-xs">
                            <a
                                href={`/runs/${run.id}/artifacts/report`}
                                target="_blank"
                                rel="noreferrer"
                                className="text-zinc-600 hover:text-zinc-900"
                            >
                                Open in new tab
                            </a>
                            <a
                                href={`/runs/${run.id}/artifacts/summary`}
                                target="_blank"
                                rel="noreferrer"
                                className="text-zinc-600 hover:text-zinc-900"
                            >
                                Raw summary JSON
                            </a>
                        </span>
                    </div>
                    <iframe
                        title="k6 report"
                        src={`/runs/${run.id}/artifacts/report`}
                        className="h-[900px] w-full bg-white"
                    />
                </section>
            )}

            <section className="card overflow-hidden">
                <div className="flex items-center justify-between border-b border-zinc-200 px-4 py-2 text-sm">
                    <span className="font-semibold">
                        k6 output {active && <span className="font-normal text-zinc-500">(live)</span>}
                    </span>
                    <span className="flex gap-3 text-xs">
                        <a
                            href={`/runs/${run.id}/artifacts/log`}
                            target="_blank"
                            rel="noreferrer"
                            className="text-zinc-600 hover:text-zinc-900"
                        >
                            Full log
                        </a>
                        <a
                            href={`/runs/${run.id}/artifacts/script`}
                            target="_blank"
                            rel="noreferrer"
                            className="text-zinc-600 hover:text-zinc-900"
                        >
                            Generated script
                        </a>
                    </span>
                </div>
                <pre
                    ref={logRef}
                    className="max-h-[420px] overflow-auto bg-zinc-950 p-4 font-mono text-xs leading-relaxed text-zinc-100"
                >
                    {logTail || (active ? 'Waiting for k6…' : 'No output.')}
                </pre>
            </section>
        </AppLayout>
    );
}
