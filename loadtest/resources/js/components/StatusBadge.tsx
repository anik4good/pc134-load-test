import type { RunStatus } from '@/types';

const styles: Record<RunStatus, string> = {
    queued: 'bg-zinc-100 text-zinc-700',
    running: 'bg-sky-100 text-sky-800 animate-pulse',
    passed: 'bg-emerald-100 text-emerald-800',
    breached: 'bg-amber-100 text-amber-800',
    failed: 'bg-red-100 text-red-800',
    cancelled: 'bg-zinc-200 text-zinc-600',
};

export default function StatusBadge({ status }: { status: RunStatus }) {
    return (
        <span className={`inline-block rounded-full px-2 py-0.5 text-xs font-semibold ${styles[status]}`}>
            {status}
        </span>
    );
}
