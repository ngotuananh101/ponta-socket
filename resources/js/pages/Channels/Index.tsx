import { router } from '@inertiajs/react';
import { useEffect } from 'react';
import AppLayout, { Card } from '@/layouts/AppLayout';
import type { ChannelInfo } from '@/types';

export default function ChannelsIndex({ channels }: { channels: ChannelInfo[] }) {
    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['channels'] }), 5000);
        return () => clearInterval(id);
    }, []);

    return (
        <AppLayout title={`Channels (${channels.length})`}>
            <Card>
                <table className="w-full text-left text-sm">
                    <thead className="border-b border-zinc-800 text-xs text-zinc-500">
                        <tr>
                            <th className="px-4 py-3 font-medium">Channel</th>
                            <th className="px-4 py-3 font-medium">Type</th>
                            <th className="px-4 py-3 font-medium">App</th>
                            <th className="px-4 py-3 font-medium">Subscribers</th>
                            <th className="px-4 py-3 font-medium">Presence members</th>
                        </tr>
                    </thead>
                    <tbody>
                        {channels.map((ch) => (
                            <tr key={`${ch.app_id}-${ch.name}`} className="border-b border-zinc-800/60 last:border-0">
                                <td className="px-4 py-3 font-mono text-xs">{ch.name}</td>
                                <td className="px-4 py-3 capitalize text-zinc-400">{ch.type}</td>
                                <td className="px-4 py-3 font-mono text-xs text-zinc-400">{ch.app_id}</td>
                                <td className="px-4 py-3 tabular-nums">{ch.subscription_count}</td>
                                <td className="px-4 py-3">
                                    {ch.users && ch.users.length > 0 ? (
                                        <div className="flex flex-wrap gap-1">
                                            {ch.users.map((u) => (
                                                <span key={u} className="rounded bg-zinc-800 px-2 py-0.5 text-xs text-zinc-300">{u}</span>
                                            ))}
                                        </div>
                                    ) : (
                                        <span className="text-zinc-600">—</span>
                                    )}
                                </td>
                            </tr>
                        ))}
                        {channels.length === 0 && (
                            <tr>
                                <td colSpan={5} className="px-4 py-8 text-center text-zinc-500">No occupied channels.</td>
                            </tr>
                        )}
                    </tbody>
                </table>
            </Card>
        </AppLayout>
    );
}
