import { router, useForm, usePage } from '@inertiajs/react';
import { useState } from 'react';
import type { FormEvent } from 'react';
import AppLayout, { Card, dangerBtn, ghostBtn, inputClass, labelClass, primaryBtn } from '@/layouts/AppLayout';
import { WEBHOOK_EVENTS } from '@/types';
import type { AppStat, CreatedApp } from '@/types';

interface Props {
    apps: AppStat[];
    [key: string]: unknown;
}

interface AppFormData {
    name: string;
    allowed_origins: string;
    enabled: boolean;
    max_connections: number;
    max_channels_per_connection: number;
    max_message_size: number;
    webhook_url: string;
    webhook_events: string[];
    [key: string]: string | number | boolean | string[];
}

const emptyForm: AppFormData = {
    name: '',
    allowed_origins: '*',
    enabled: true,
    max_connections: 0,
    max_channels_per_connection: 100,
    max_message_size: 10240,
    webhook_url: '',
    webhook_events: [],
};

export default function AppsIndex({ apps }: Props) {
    const page = usePage<Props>();
    const created = page.flash?.createdApp as CreatedApp | undefined;
    const [editing, setEditing] = useState<AppStat | null>(null);
    const [showCreate, setShowCreate] = useState(false);
    const form = useForm<AppFormData>({ ...emptyForm });

    function startCreate() {
        setEditing(null);
        form.setData({ ...emptyForm });
        setShowCreate(true);
    }

    function startEdit(app: AppStat) {
        setEditing(app);
        form.setData({
            name: app.name,
            allowed_origins: app.allowed_origins.join(', '),
            enabled: app.enabled,
            max_connections: app.max_connections,
            max_channels_per_connection: app.max_channels_per_connection,
            max_message_size: app.max_message_size,
            webhook_url: app.webhook_url ?? '',
            webhook_events: app.webhook_events ?? [],
        });
        setShowCreate(true);
    }

    function submit(e: FormEvent) {
        e.preventDefault();
        const done = { onSuccess: () => setShowCreate(false) };
        if (editing) {
            form.put(`/apps/${editing.id}`, done);
        } else {
            form.post('/apps', done);
        }
    }

    return (
        <AppLayout title="Apps">
            {created && (
                <Card className="mb-6 border-emerald-900 bg-emerald-950/40 p-4">
                    <div className="mb-2 font-medium text-emerald-300">
                        Credentials for “{created.name}” — copy the secret now, it will not be shown again.
                    </div>
                    <pre className="overflow-x-auto rounded bg-zinc-950 p-3 font-mono text-xs text-zinc-200">
                        {`app_id: ${created.app_id}\nkey:    ${created.key}\nsecret: ${created.secret}`}
                    </pre>
                </Card>
            )}

            <div className="mb-4 flex justify-end">
                <button onClick={startCreate} className={primaryBtn}>
                    New app
                </button>
            </div>

            {showCreate && (
                <Card className="mb-6 p-5">
                    <h2 className="mb-4 font-medium">{editing ? `Edit ${editing.name}` : 'Create app'}</h2>
                    <form onSubmit={submit} className="grid gap-4 md:grid-cols-2">
                        <div>
                            <label className={labelClass}>Name</label>
                            <input className={inputClass} value={form.data.name} onChange={(e) => form.setData('name', e.target.value)} required />
                            {form.errors.name && <p className="mt-1 text-xs text-red-400">{form.errors.name}</p>}
                        </div>
                        <div>
                            <label className={labelClass}>Allowed origins (comma separated, * for all)</label>
                            <input
                                className={inputClass}
                                value={form.data.allowed_origins}
                                onChange={(e) => form.setData('allowed_origins', e.target.value)}
                                placeholder="example.com, *.example.com"
                            />
                        </div>
                        <div>
                            <label className={labelClass}>Max connections (0 = unlimited)</label>
                            <input type="number" min={0} className={inputClass} value={form.data.max_connections} onChange={(e) => form.setData('max_connections', Number(e.target.value))} />
                        </div>
                        <div>
                            <label className={labelClass}>Max channels per connection</label>
                            <input type="number" min={1} className={inputClass} value={form.data.max_channels_per_connection} onChange={(e) => form.setData('max_channels_per_connection', Number(e.target.value))} />
                        </div>
                        <div>
                            <label className={labelClass}>Max message size (bytes)</label>
                            <input type="number" min={256} className={inputClass} value={form.data.max_message_size} onChange={(e) => form.setData('max_message_size', Number(e.target.value))} />
                        </div>
                        <div className="md:col-span-2">
                            <label className={labelClass}>Webhook URL (empty = webhooks off)</label>
                            <input
                                className={inputClass}
                                value={form.data.webhook_url}
                                onChange={(e) => form.setData('webhook_url', e.target.value)}
                                placeholder="https://example.com/pusher/webhook"
                            />
                            {form.errors.webhook_url && <p className="mt-1 text-xs text-red-400">{form.errors.webhook_url}</p>}
                        </div>
                        <fieldset className="md:col-span-2">
                            <legend className={labelClass}>Webhook events</legend>
                            <div className="flex flex-wrap gap-x-5 gap-y-2">
                                {WEBHOOK_EVENTS.map((event) => (
                                    <label key={event} className="flex items-center gap-2 text-sm text-zinc-300">
                                        <input
                                            type="checkbox"
                                            checked={form.data.webhook_events.includes(event)}
                                            onChange={(e) =>
                                                form.setData(
                                                    'webhook_events',
                                                    e.target.checked
                                                        ? [...form.data.webhook_events, event]
                                                        : form.data.webhook_events.filter((x) => x !== event),
                                                )
                                            }
                                            className="rounded border-zinc-700 bg-zinc-900"
                                        />
                                        <span className="font-mono text-xs">{event}</span>
                                    </label>
                                ))}
                            </div>
                        </fieldset>
                        <label className="flex items-end gap-2 pb-2 text-sm text-zinc-300">
                            <input type="checkbox" checked={form.data.enabled} onChange={(e) => form.setData('enabled', e.target.checked)} className="rounded border-zinc-700 bg-zinc-900" />
                            Enabled
                        </label>
                        <div className="flex gap-2 md:col-span-2">
                            <button type="submit" disabled={form.processing} className={primaryBtn}>
                                {editing ? 'Save changes' : 'Create app'}
                            </button>
                            <button type="button" onClick={() => setShowCreate(false)} className={ghostBtn}>
                                Cancel
                            </button>
                        </div>
                    </form>
                </Card>
            )}

            <Card>
                <table className="w-full text-left text-sm">
                    <thead className="border-b border-zinc-800 text-xs text-zinc-500">
                        <tr>
                            <th className="px-4 py-3 font-medium">App</th>
                            <th className="px-4 py-3 font-medium">Key</th>
                            <th className="px-4 py-3 font-medium">Origins</th>
                            <th className="px-4 py-3 font-medium">Live</th>
                            <th className="px-4 py-3 font-medium">Webhook</th>
                            <th className="px-4 py-3 font-medium">Status</th>
                            <th className="px-4 py-3 font-medium">Actions</th>
                        </tr>
                    </thead>
                    <tbody>
                        {apps.map((app) => (
                            <tr key={app.id} className="border-b border-zinc-800/60 last:border-0">
                                <td className="px-4 py-3">
                                    <div className="font-medium">{app.name}</div>
                                    <div className="font-mono text-xs text-zinc-500">{app.app_id}</div>
                                </td>
                                <td className="px-4 py-3 font-mono text-xs text-zinc-400">{app.key}</td>
                                <td className="px-4 py-3 text-xs text-zinc-400">{app.allowed_origins.join(', ') || '—'}</td>
                                <td className="px-4 py-3 tabular-nums">
                                    {app.connections} conn · {app.channels} ch
                                </td>
                                <td className="max-w-48 px-4 py-3 text-xs text-zinc-400">
                                    {app.webhook_url ? (
                                        <>
                                            <div className="truncate font-mono" title={app.webhook_url}>{app.webhook_url}</div>
                                            <div className="text-zinc-500">{app.webhook_events.length} event(s)</div>
                                        </>
                                    ) : (
                                        '—'
                                    )}
                                </td>
                                <td className="px-4 py-3">
                                    <span className={app.enabled ? 'text-emerald-400' : 'text-red-400'}>{app.enabled ? 'Enabled' : 'Disabled'}</span>
                                </td>
                                <td className="px-4 py-3">
                                    <div className="flex flex-wrap gap-2">
                                        <button onClick={() => startEdit(app)} className={ghostBtn}>Edit</button>
                                        <button
                                            onClick={() => {
                                                if (confirm(`Rotate secret for ${app.name}? Existing backends must be updated immediately.`)) {
                                                    router.post(`/apps/${app.id}/rotate-secret`);
                                                }
                                            }}
                                            className={ghostBtn}
                                        >
                                            Rotate secret
                                        </button>
                                        <button
                                            onClick={() => {
                                                if (confirm(`Delete ${app.name}? Live connections will be dropped.`)) {
                                                    router.delete(`/apps/${app.id}`);
                                                }
                                            }}
                                            className={dangerBtn}
                                        >
                                            Delete
                                        </button>
                                    </div>
                                </td>
                            </tr>
                        ))}
                        {apps.length === 0 && (
                            <tr>
                                <td colSpan={7} className="px-4 py-8 text-center text-zinc-500">No apps yet.</td>
                            </tr>
                        )}
                    </tbody>
                </table>
            </Card>
        </AppLayout>
    );
}
