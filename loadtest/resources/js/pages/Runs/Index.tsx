import { Link } from '@inertiajs/react';
import RunsTable from '@/components/RunsTable';
import AppLayout from '@/layouts/AppLayout';
import type { Run } from '@/types';

export default function Index({ runs }: { runs: Run[] }) {
    return (
        <AppLayout
            title="History"
            actions={
                <Link href="/runs/create" className="btn-primary">
                    New test
                </Link>
            }
        >
            <section className="card overflow-x-auto">
                <RunsTable runs={runs} />
            </section>
        </AppLayout>
    );
}
