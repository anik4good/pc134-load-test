import type { Run } from '@/types';

export function ms(v: number | undefined): string {
    if (v === undefined) return '—';
    return v < 1 ? `${v.toFixed(3)} ms` : `${v.toFixed(v < 100 ? 1 : 0)} ms`;
}

export function pct(v: number | undefined): string {
    return v === undefined ? '—' : `${v.toFixed(2)}%`;
}

export function when(iso: string | null): string {
    if (!iso) return '—';
    return new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
}

export function elapsedSeconds(run: Run, now: number = Date.now()): number {
    if (!run.started_at) return 0;
    const end = run.finished_at ? new Date(run.finished_at).getTime() : now;
    return Math.max(0, Math.round((end - new Date(run.started_at).getTime()) / 1000));
}

export function duration(seconds: number, started = false): string {
    if (seconds <= 0) return started ? '<1s' : '—';
    const m = Math.floor(seconds / 60);
    const s = seconds % 60;
    return m > 0 ? `${m}m ${s}s` : `${s}s`;
}
