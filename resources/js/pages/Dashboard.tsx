import { router } from '@inertiajs/react';
import { useEffect } from 'react';
import AppLayout, { Card } from '@/layouts/AppLayout';
import type { AppStat, Overview } from '@/types';

interface Props {
    overview: Overview;
    apps: AppStat[];
}

function formatUptime(sec: number): string {
    if (sec < 60) return `${sec}s`;
    if (sec < 3600) return `${Math.floor(sec / 60)}m`;
    if (sec < 86400) return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m`;
    return `${Math.floor(sec / 86400)}d ${Math.floor((sec % 86400) / 3600)}h`;
}

export default function Dashboard({ overview, apps }: Props) {
    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['overview', 'apps'] }), 5000);
        return () => clearInterval(id);
    }, []);

    const stats = [
        { label: 'Apps', value: overview.apps },
        { label: 'Live connections', value: overview.connections },
        { label: 'Active channels', value: overview.channels },
        { label: 'Messages in', value: overview.messages_in },
        { label: 'Messages out', value: overview.messages_out },
        { label: 'Uptime', value: formatUptime(overview.uptime_sec) },
    ];

    return (
        <AppLayout title="Overview">
            <div className="mb-6 grid grid-cols-2 gap-4 md:grid-cols-3 xl:grid-cols-6">
                {stats.map((s) => (
                    <Card key={s.label} className="p-4">
                        <div className="text-xs text-zinc-500">{s.label}</div>
                        <div className="mt-1 text-2xl font-semibold tabular-nums">{s.value}</div>
                    </Card>
                ))}
            </div>
            <Card>
                <table className="w-full text-left text-sm">
                    <thead className="border-b border-zinc-800 text-xs text-zinc-500">
                        <tr>
                            <th className="px-4 py-3 font-medium">App</th>
                            <th className="px-4 py-3 font-medium">Status</th>
                            <th className="px-4 py-3 font-medium">Connections</th>
                            <th className="px-4 py-3 font-medium">Channels</th>
                            <th className="px-4 py-3 font-medium">Messages in/out</th>
                        </tr>
                    </thead>
                    <tbody>
                        {apps.map((app) => (
                            <tr key={app.id} className="border-b border-zinc-800/60 last:border-0">
                                <td className="px-4 py-3">
                                    <div className="font-medium">{app.name}</div>
                                    <div className="font-mono text-xs text-zinc-500">{app.app_id}</div>
                                </td>
                                <td className="px-4 py-3">
                                    <span className={app.enabled ? 'text-emerald-400' : 'text-red-400'}>
                                        {app.enabled ? 'Enabled' : 'Disabled'}
                                    </span>
                                </td>
                                <td className="px-4 py-3 tabular-nums">{app.connections}</td>
                                <td className="px-4 py-3 tabular-nums">{app.channels}</td>
                                <td className="px-4 py-3 tabular-nums">
                                    {app.messages_in} / {app.messages_out}
                                </td>
                            </tr>
                        ))}
                        {apps.length === 0 && (
                            <tr>
                                <td colSpan={5} className="px-4 py-8 text-center text-zinc-500">
                                    No apps yet. Create one under Apps.
                                </td>
                            </tr>
                        )}
                    </tbody>
                </table>
            </Card>
        </AppLayout>
    );
}
