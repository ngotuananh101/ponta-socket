import { Link, router, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

const nav = [
    { href: '/', label: 'Overview' },
    { href: '/apps', label: 'Apps' },
    { href: '/connections', label: 'Connections' },
    { href: '/channels', label: 'Channels' },
    { href: '/webhooks', label: 'Webhooks' },
    { href: '/debug', label: 'Debug Console' },
];

interface SharedProps {
    name?: string;
    auth?: { user: { id: number; name: string; email: string } };
    [key: string]: unknown;
}

export default function AppLayout({ title, children }: { title: string; children: ReactNode }) {
    const page = usePage<SharedProps>();
    const user = page.props.auth?.user;
    const url = page.url;

    return (
        <div className="flex min-h-screen bg-zinc-950 text-zinc-100">
            <aside className="flex w-60 shrink-0 flex-col border-r border-zinc-800 bg-zinc-900/60">
                <div className="border-b border-zinc-800 px-5 py-4">
                    <div className="text-base font-semibold tracking-tight">Ponta Socket</div>
                    <div className="text-xs text-zinc-500">Pusher-compatible server</div>
                </div>
                <nav className="flex-1 space-y-1 px-3 py-4">
                    {nav.map((item) => {
                        const active = item.href === '/' ? url === '/' : url.startsWith(item.href);
                        return (
                            <Link
                                key={item.href}
                                href={item.href}
                                className={`block rounded-md px-3 py-2 text-sm ${
                                    active ? 'bg-zinc-800 font-medium text-white' : 'text-zinc-400 hover:bg-zinc-800/60 hover:text-zinc-100'
                                }`}
                            >
                                {item.label}
                            </Link>
                        );
                    })}
                </nav>
                <div className="border-t border-zinc-800 px-5 py-4 text-sm">
                    <div className="truncate font-medium">{user?.name}</div>
                    <div className="truncate text-xs text-zinc-500">{user?.email}</div>
                    <button
                        onClick={() => router.post('/logout')}
                        className="mt-3 rounded-md border border-zinc-700 px-3 py-1.5 text-xs text-zinc-300 hover:bg-zinc-800"
                    >
                        Log out
                    </button>
                </div>
            </aside>
            <main className="min-w-0 flex-1 px-8 py-6">
                <h1 className="mb-6 text-xl font-semibold tracking-tight">{title}</h1>
                {children}
            </main>
        </div>
    );
}

export function Card({ children, className = '' }: { children: ReactNode; className?: string }) {
    return <div className={`rounded-lg border border-zinc-800 bg-zinc-900/60 ${className}`}>{children}</div>;
}

export const inputClass =
    'w-full rounded-md border border-zinc-700 bg-zinc-900 px-3 py-2 text-sm text-zinc-100 placeholder-zinc-500 focus:border-zinc-500 focus:outline-none';
export const labelClass = 'mb-1 block text-xs font-medium text-zinc-400';
export const primaryBtn =
    'rounded-md bg-emerald-600 px-4 py-2 text-sm font-medium text-white hover:bg-emerald-500 disabled:opacity-50';
export const ghostBtn =
    'rounded-md border border-zinc-700 px-3 py-1.5 text-xs text-zinc-300 hover:bg-zinc-800 disabled:opacity-50';
export const dangerBtn =
    'rounded-md border border-red-900 px-3 py-1.5 text-xs text-red-400 hover:bg-red-950 disabled:opacity-50';
