import { router } from '@inertiajs/react';
import { useEffect } from 'react';
import AppLayout, { Card, dangerBtn } from '@/layouts/AppLayout';
import type { ConnectionInfo } from '@/types';

export default function ConnectionsIndex({ connections }: { connections: ConnectionInfo[] }) {
    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['connections'] }), 5000);
        return () => clearInterval(id);
    }, []);

    return (
        <AppLayout title={`Live connections (${connections.length})`}>
            <Card>
                <table className="w-full text-left text-sm">
                    <thead className="border-b border-zinc-800 text-xs text-zinc-500">
                        <tr>
                            <th className="px-4 py-3 font-medium">Socket</th>
                            <th className="px-4 py-3 font-medium">App</th>
                            <th className="px-4 py-3 font-medium">User</th>
                            <th className="px-4 py-3 font-medium">IP</th>
                            <th className="px-4 py-3 font-medium">Connected</th>
                            <th className="px-4 py-3 font-medium">Channels</th>
                            <th className="px-4 py-3 font-medium">Actions</th>
                        </tr>
                    </thead>
                    <tbody>
                        {connections.map((c) => (
                            <tr key={c.socket_id} className="border-b border-zinc-800/60 last:border-0">
                                <td className="px-4 py-3 font-mono text-xs">{c.socket_id}</td>
                                <td className="px-4 py-3 font-mono text-xs text-zinc-400">{c.app_id}</td>
                                <td className="px-4 py-3">{c.user_id || '—'}</td>
                                <td className="px-4 py-3 text-zinc-400">{c.ip}</td>
                                <td className="px-4 py-3 text-zinc-400">{new Date(c.connected_at).toLocaleTimeString()}</td>
                                <td className="px-4 py-3">
                                    <div className="flex flex-wrap gap-1">
                                        {c.channels.map((ch) => (
                                            <span key={ch} className="rounded bg-zinc-800 px-2 py-0.5 font-mono text-xs text-zinc-300">{ch}</span>
                                        ))}
                                        {c.channels.length === 0 && <span className="text-zinc-600">none</span>}
                                    </div>
                                    <div className="mt-1 max-w-md truncate text-xs text-zinc-600" title={c.user_agent}>{c.user_agent}</div>
                                </td>
                                <td className="px-4 py-3">
                                    <button
                                        onClick={() => {
                                            if (confirm(`Disconnect socket ${c.socket_id}?`)) {
                                                router.delete(`/connections/${encodeURIComponent(c.socket_id)}`);
                                            }
                                        }}
                                        className={dangerBtn}
                                    >
                                        Disconnect
                                    </button>
                                </td>
                            </tr>
                        ))}
                        {connections.length === 0 && (
                            <tr>
                                <td colSpan={7} className="px-4 py-8 text-center text-zinc-500">No live connections.</td>
                            </tr>
                        )}
                    </tbody>
                </table>
            </Card>
        </AppLayout>
    );
}
