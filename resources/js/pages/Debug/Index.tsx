import { Alert } from '@heroui/react/alert';
import { Button } from '@heroui/react/button';
import { Chip } from '@heroui/react/chip';
import { FieldError } from '@heroui/react/field-error';
import { Input } from '@heroui/react/input';
import { Label } from '@heroui/react/label';
import { ListBox } from '@heroui/react/list-box';
import { Select } from '@heroui/react/select';
import { Spinner } from '@heroui/react/spinner';
import { TextArea } from '@heroui/react/textarea';
import { TextField } from '@heroui/react/textfield';
import { router, useForm, usePage } from '@inertiajs/react';
import { Pause, Play, Send, Terminal } from 'lucide-react';
import { useEffect, useState } from 'react';
import { ChannelChip, JsonView, LiveDot, PanelCard, ReadOnlyChip, useIsAdmin } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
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
    const isAdmin = useIsAdmin();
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

    return (
        <AppLayout title="Debug Console">
            <div className={`grid items-start gap-5 ${isAdmin ? 'xl:grid-cols-[380px_1fr]' : ''}`}>
                {isAdmin && (
                    <PanelCard title="Publish test event" description="Send an event as if from your backend">
                        <form
                            className="flex flex-col gap-4"
                            onSubmit={(event) => {
                                event.preventDefault();
                                form.post('/debug/publish', { preserveScroll: true });
                            }}
                        >
                            <Select
                                fullWidth
                                isInvalid={Boolean(form.errors.app_id)}
                                name="app_id"
                                placeholder="Select an app"
                                value={form.data.app_id || null}
                                onChange={(value) => form.setData('app_id', String(value ?? ''))}
                            >
                                <Label>App</Label>
                                <Select.Trigger>
                                    <Select.Value />
                                    <Select.Indicator />
                                </Select.Trigger>
                                {form.errors.app_id && <FieldError>{form.errors.app_id}</FieldError>}
                                <Select.Popover>
                                    <ListBox>
                                        {apps.map((app) => (
                                            <ListBox.Item
                                                key={app.app_id}
                                                id={app.app_id}
                                                textValue={`${app.name} (${app.app_id})`}
                                            >
                                                <span className="font-medium">{app.name}</span>
                                                <code className="ml-2 font-mono text-xs text-muted">{app.app_id}</code>
                                                <ListBox.ItemIndicator />
                                            </ListBox.Item>
                                        ))}
                                    </ListBox>
                                </Select.Popover>
                            </Select>

                            <TextField
                                fullWidth
                                isRequired
                                name="channel"
                                value={form.data.channel}
                                onChange={(value) => form.setData('channel', value)}
                            >
                                <Label>Channel</Label>
                                <Input className="font-mono" placeholder="public-test" />
                            </TextField>

                            <TextField
                                fullWidth
                                isRequired
                                name="event"
                                value={form.data.event}
                                onChange={(value) => form.setData('event', value)}
                            >
                                <Label>Event</Label>
                                <Input className="font-mono" placeholder="test-event" />
                            </TextField>

                            <TextField
                                fullWidth
                                isInvalid={Boolean(form.errors.data)}
                                name="data"
                                value={form.data.data}
                                onChange={(value) => form.setData('data', value)}
                            >
                                <Label>Data (JSON)</Label>
                                <TextArea className="font-mono text-[13px] leading-relaxed" rows={7} />
                                {form.errors.data && <FieldError>{form.errors.data}</FieldError>}
                            </TextField>

                            <Button
                                className="w-full"
                                isDisabled={apps.length === 0}
                                isPending={form.processing}
                                type="submit"
                            >
                                {({ isPending }) => (
                                    <>
                                        {isPending ? (
                                            <Spinner color="current" size="sm" />
                                        ) : (
                                            <Send className="size-4" />
                                        )}
                                        Publish
                                    </>
                                )}
                            </Button>
                            {apps.length === 0 && (
                                <p className="text-center text-xs text-muted">Create an app first.</p>
                            )}

                            {typeof delivered === 'number' && (
                                <Alert status="success">
                                    <Alert.Indicator />
                                    <Alert.Content>
                                        <Alert.Title>Delivered to {delivered} connection(s).</Alert.Title>
                                    </Alert.Content>
                                </Alert>
                            )}
                        </form>
                    </PanelCard>
                )}

                <PanelCard
                    title="Recent events"
                    description="Everything flowing through the server, newest first"
                    flush
                    actions={
                        <div className="flex items-center gap-3">
                            {!isAdmin && <ReadOnlyChip />}
                            {paused ? (
                                <Chip color="warning" size="sm" variant="soft">
                                    <Pause className="size-3.5" />
                                    <Chip.Label>Paused</Chip.Label>
                                </Chip>
                            ) : (
                                <span className="hidden items-center gap-2 text-xs text-muted sm:inline-flex">
                                    <LiveDot /> Auto-refresh 3s
                                </span>
                            )}
                            <Button
                                size="sm"
                                variant={paused ? 'primary' : 'secondary'}
                                onPress={() => setPaused(!paused)}
                            >
                                {paused ? <Play className="size-4" /> : <Pause className="size-4" />}
                                {paused ? 'Resume' : 'Pause'}
                            </Button>
                        </div>
                    }
                >
                    <div className="flex items-center gap-2 border-b border-separator bg-surface-secondary/60 px-5 py-2.5">
                        <span aria-hidden className="flex gap-1.5">
                            <span className="size-2.5 rounded-full bg-danger/70" />
                            <span className="size-2.5 rounded-full bg-warning/80" />
                            <span className="size-2.5 rounded-full bg-success/80" />
                        </span>
                        <span className="inline-flex items-center gap-1.5 font-mono text-xs text-muted">
                            <Terminal className="size-3.5" />
                            event-stream
                        </span>
                        <span className="ml-auto font-mono text-xs text-muted tabular-nums">
                            {events.length} event(s)
                        </span>
                    </div>
                    <div className="thin-scroll max-h-[70vh] overflow-y-auto">
                        {events.length === 0 ? (
                            <div className="flex flex-col items-center gap-2 px-6 py-14 text-center">
                                <Terminal className="size-6 text-muted" />
                                <p className="text-sm text-muted">
                                    No events yet. Publish a test event to see it here.
                                </p>
                            </div>
                        ) : (
                            <ul className="divide-y divide-separator">
                                {events.map((ev, i) => (
                                    <li
                                        key={`${ev.time}-${i}`}
                                        className="px-5 py-3.5 transition-colors hover:bg-fill/60"
                                    >
                                        <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5">
                                            <code className="font-mono text-[13px] font-semibold text-accent-soft-foreground">
                                                {ev.event}
                                            </code>
                                            <ChannelChip name={ev.channel} />
                                            <Chip size="sm" variant="soft">
                                                <Chip.Label className="font-mono text-[11px]">{ev.source}</Chip.Label>
                                            </Chip>
                                            <code className="font-mono text-[11px] text-muted">{ev.app_id}</code>
                                            <span className="ml-auto font-mono text-xs text-muted tabular-nums">
                                                {new Date(ev.time).toLocaleTimeString()}
                                            </span>
                                        </div>
                                        <JsonView value={ev.data} className="mt-2.5" />
                                    </li>
                                ))}
                            </ul>
                        )}
                    </div>
                </PanelCard>
            </div>
        </AppLayout>
    );
}
