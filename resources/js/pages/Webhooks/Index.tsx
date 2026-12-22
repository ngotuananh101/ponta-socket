import { router, usePage } from '@inertiajs/react';
import { useEffect } from 'react';
import AppLayout, { Card, ghostBtn } from '@/layouts/AppLayout';
import type { SocketApp, WebhookDelivery } from '@/types';

interface Props {
    deliveries: WebhookDelivery[];
    apps: SocketApp[];
    [key: string]: unknown;
}

export default function WebhooksIndex({ deliveries, apps }: Props) {
    const page = usePage<Props>();
    const status = page.flash?.status as string | undefined;

    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['deliveries'] }), 5000);
        return () => clearInterval(id);
    }, []);

    return (
        <AppLayout title={`Webhooks (${deliveries.length})`}>
            {status && (
                <Card className="mb-6 border-zinc-700 p-4 text-sm text-zinc-200">{status}</Card>
            )}

            <Card className="mb-6 p-4">
                <h2 className="mb-2 font-medium">Configured endpoints</h2>
                {apps.filter((a) => a.webhook_url).length === 0 ? (
                    <p className="text-sm text-zinc-500">
                        No app has a webhook URL yet. Set one under Apps → Edit.
                    </p>
                ) : (
                    <ul className="space-y-1 text-sm">
                        {apps
                            .filter((a) => a.webhook_url)
                            .map((a) => (
                                <li key={a.id} className="flex flex-wrap gap-x-3">
                                    <span className="font-medium">{a.name}</span>
                                    <span className="font-mono text-xs text-zinc-400">{a.webhook_url}</span>
                                    <span className="text-xs text-zinc-500">{a.webhook_events.join(', ') || 'no events enabled'}</span>
                                </li>
                            ))}
                    </ul>
                )}
            </Card>

            <Card>
                <table className="w-full text-left text-sm">
                    <thead className="border-b border-zinc-800 text-xs text-zinc-500">
                        <tr>
                            <th className="px-4 py-3 font-medium">Time</th>
                            <th className="px-4 py-3 font-medium">App</th>
                            <th className="px-4 py-3 font-medium">Events</th>
                            <th className="px-4 py-3 font-medium">Status</th>
                            <th className="px-4 py-3 font-medium">HTTP</th>
                            <th className="px-4 py-3 font-medium">Attempts</th>
                            <th className="px-4 py-3 font-medium">Error / payload</th>
                            <th className="px-4 py-3 font-medium">Actions</th>
                        </tr>
                    </thead>
                    <tbody>
                        {deliveries.map((d) => (
                            <tr key={d.id} className="border-b border-zinc-800/60 align-top last:border-0">
                                <td className="whitespace-nowrap px-4 py-3 text-xs text-zinc-400">
                                    {new Date(d.created_at).toLocaleString()}
                                </td>
                                <td className="px-4 py-3">
                                    <div className="font-medium">{d.app_name || d.app_id}</div>
                                    <div className="max-w-56 truncate font-mono text-xs text-zinc-500" title={d.url}>{d.url}</div>
                                </td>
                                <td className="px-4 py-3 text-xs text-zinc-300">{d.events.join(', ')}</td>
                                <td className="px-4 py-3">
                                    <span className={d.status === 'success' ? 'text-emerald-400' : 'text-red-400'}>
                                        {d.status}
                                    </span>
                                </td>
                                <td className="px-4 py-3 tabular-nums">{d.http_status || '—'}</td>
                                <td className="px-4 py-3 tabular-nums">{d.attempts}</td>
                                <td className="max-w-72 px-4 py-3 text-xs text-zinc-400">
                                    {d.error && <div className="mb-1 break-words text-red-400">{d.error}</div>}
                                    <details>
                                        <summary className="cursor-pointer text-zinc-500">payload</summary>
                                        <pre className="mt-1 max-h-40 overflow-auto whitespace-pre-wrap break-all rounded bg-zinc-950 p-2 font-mono text-[11px]">
                                            {d.payload}
                                        </pre>
                                    </details>
                                </td>
                                <td className="px-4 py-3">
                                    {d.status === 'failed' && (
                                        <button
                                            onClick={() => router.post(`/webhooks/${d.id}/retry`)}
                                            className={ghostBtn}
                                        >
                                            Retry
                                        </button>
                                    )}
                                </td>
                            </tr>
                        ))}
                        {deliveries.length === 0 && (
                            <tr>
                                <td colSpan={8} className="px-4 py-8 text-center text-zinc-500">
                                    No webhook deliveries yet.
                                </td>
                            </tr>
                        )}
                    </tbody>
                </table>
            </Card>
        </AppLayout>
    );
}
