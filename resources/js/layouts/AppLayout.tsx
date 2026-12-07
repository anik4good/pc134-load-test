import { Head, Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';
import type { SharedProps } from '@/types';

const nav = [
    { href: '/', label: 'Dashboard' },
    { href: '/runs/create', label: 'New test' },
    { href: '/runs', label: 'History' },
    { href: '/profiles', label: 'Profiles' },
];

export default function AppLayout({
    title,
    actions,
    children,
}: {
    title: string;
    actions?: ReactNode;
    children: ReactNode;
}) {
    const page = usePage<SharedProps>();
    const { k6Version } = page.props;
    const { toast, error } = page.flash as { toast?: unknown; error?: unknown };
    const path = page.url.split('?')[0];

    const active = (href: string) =>
        href === '/' ? path === '/' : path === href || (href !== '/runs' && path.startsWith(href));

    return (
        <div className="min-h-screen bg-zinc-50 text-zinc-900">
            <Head title={title} />
            <header className="border-b border-zinc-200 bg-white">
                <div className="mx-auto flex max-w-7xl items-center gap-6 px-6 py-3">
                    <Link href="/" className="flex items-center gap-2 font-semibold tracking-tight">
                        <span className="grid size-7 place-items-center rounded-md bg-zinc-900 font-mono text-xs text-white">
                            k6
                        </span>
                        LoadTest Studio
                    </Link>
                    <nav className="flex gap-1">
                        {nav.map((item) => (
                            <Link
                                key={item.href}
                                href={item.href}
                                className={`rounded-md px-3 py-1.5 text-sm ${active(item.href) ? 'bg-zinc-100 font-medium text-zinc-900' : 'text-zinc-600 hover:text-zinc-900'}`}
                            >
                                {item.label}
                            </Link>
                        ))}
                    </nav>
                    <div className="ml-auto text-xs">
                        {k6Version ? (
                            <span className="rounded-full bg-emerald-50 px-2 py-1 font-mono text-emerald-700">
                                {k6Version.split(' (')[0]}
                            </span>
                        ) : (
                            <span className="rounded-full bg-red-50 px-2 py-1 font-semibold text-red-700">
                                k6 NOT FOUND — set K6_BIN
                            </span>
                        )}
                    </div>
                </div>
            </header>

            <main className="mx-auto max-w-7xl px-6 py-6">
                <div className="mb-5 flex items-center justify-between gap-4">
                    <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
                    {actions && <div className="flex gap-2">{actions}</div>}
                </div>
                {typeof toast === 'string' && (
                    <div
                        role="status"
                        className="mb-4 rounded-md border border-emerald-200 bg-emerald-50 px-4 py-2 text-sm text-emerald-800"
                    >
                        {toast}
                    </div>
                )}
                {typeof error === 'string' && (
                    <div
                        role="alert"
                        className="mb-4 rounded-md border border-red-200 bg-red-50 px-4 py-2 text-sm text-red-800"
                    >
                        {error}
                    </div>
                )}
                {children}
            </main>
        </div>
    );
}
