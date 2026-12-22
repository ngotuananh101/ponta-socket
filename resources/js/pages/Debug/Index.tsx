import { router, useForm, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import AppLayout, { Card, inputClass, labelClass, primaryBtn } from '@/layouts/AppLayout';
import type { EventRecord, SocketApp } from '@/types';

interface Props {
    apps: SocketApp[];
    events: EventRecord[];
    [key: string]: unknown;
}

export default function DebugIndex({ apps, events }: Props) {
    const page = usePage<Props>();
    const delivered = page.flash?.status;
    const [paused, setPaused] = useState(false);
    const form = useForm({
        app_id: apps[0]?.app_id ?? '',
        channel: 'public-test',
        event: 'test-event',
        data: '{\n  "message": "hello"\n}',
    });

    useEffect(() => {
        if (paused) return;
        const id = setInterval(() => router.reload({ only: ['events'] }), 3000);
        return () => clearInterval(id);
    }, [paused]);

    function submit(e: FormEvent) {
        e.preventDefault();
        form.post('/debug/publish', { preserveScroll: true });
    }

    return (
        <AppLayout title="Debug Console">
            <div className="grid gap-6 xl:grid-cols-[380px_1fr]">
                <Card className="h-fit p-5">
                    <h2 className="mb-4 font-medium">Publish test event</h2>
                    <form onSubmit={submit} className="space-y-4">
                        <div>
                            <label className={labelClass}>App</label>
                            <select className={inputClass} value={form.data.app_id} onChange={(e) => form.setData('app_id', e.target.value)}>
                                {apps.map((app) => (
                                    <option key={app.id} value={app.app_id}>
                                        {app.name} ({app.app_id})
                                    </option>
                                ))}
                            </select>
                            {form.errors.app_id && <p className="mt-1 text-xs text-red-400">{form.errors.app_id}</p>}
                        </div>
                        <div>
                            <label className={labelClass}>Channel</label>
                            <input className={inputClass} value={form.data.channel} onChange={(e) => form.setData('channel', e.target.value)} required />
                        </div>
                        <div>
                            <label className={labelClass}>Event</label>
                            <input className={inputClass} value={form.data.event} onChange={(e) => form.setData('event', e.target.value)} required />
                        </div>
                        <div>
                            <label className={labelClass}>Data (JSON)</label>
                            <textarea rows={6} className={`${inputClass} font-mono`} value={form.data.data} onChange={(e) => form.setData('data', e.target.value)} />
                            {form.errors.data && <p className="mt-1 text-xs text-red-400">{form.errors.data}</p>}
                        </div>
                        <button type="submit" disabled={form.processing || apps.length === 0} className={primaryBtn}>
                            Publish
                        </button>
                        {typeof delivered === 'number' && (
                            <p className="text-sm text-emerald-400">Delivered to {delivered} connection(s).</p>
                        )}
                    </form>
                </Card>

                <Card>
                    <div className="flex items-center justify-between border-b border-zinc-800 px-4 py-3">
                        <h2 className="font-medium">Recent events</h2>
                        <button onClick={() => setPaused(!paused)} className="rounded-md border border-zinc-700 px-3 py-1.5 text-xs text-zinc-300 hover:bg-zinc-800">
                            {paused ? 'Resume' : 'Pause'}
                        </button>
                    </div>
                    <div className="max-h-[70vh] overflow-y-auto">
                        {events.map((ev, i) => (
                            <div key={`${ev.time}-${i}`} className="border-b border-zinc-800/60 px-4 py-3 last:border-0">
                                <div className="flex flex-wrap items-baseline gap-2 text-sm">
                                    <span className="font-mono font-medium">{ev.event}</span>
                                    <span className="font-mono text-xs text-zinc-500">{ev.channel}</span>
                                    <span className="rounded bg-zinc-800 px-2 py-0.5 text-xs text-zinc-400">{ev.source}</span>
                                    <span className="ml-auto text-xs text-zinc-600">{new Date(ev.time).toLocaleTimeString()}</span>
                                </div>
                                <pre className="mt-1 overflow-x-auto font-mono text-xs text-zinc-400">{ev.data}</pre>
                            </div>
                        ))}
                        {events.length === 0 && <div className="px-4 py-8 text-center text-sm text-zinc-500">No events yet.</div>}
                    </div>
                </Card>
            </div>
        </AppLayout>
    );
}
