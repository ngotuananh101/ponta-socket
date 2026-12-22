import { Avatar } from '@heroui/react/avatar';
import { Button } from '@heroui/react/button';
import { Chip } from '@heroui/react/chip';
import { Spinner } from '@heroui/react/spinner';
import { Table } from '@heroui/react/table';
import { router } from '@inertiajs/react';
import { RefreshCw, Unplug } from 'lucide-react';
import { useEffect, useState } from 'react';
import { ChannelChip, ConfirmAction, LiveDot, PanelCard, ReadOnlyChip, TableEmpty, useIsAdmin } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { ConnectionInfo } from '@/types';

export default function ConnectionsIndex({ connections }: { connections: ConnectionInfo[] }) {
    const [refreshing, setRefreshing] = useState(false);
    const isAdmin = useIsAdmin();

    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['connections'] }), 5000);
        return () => clearInterval(id);
    }, []);

    function refresh() {
        setRefreshing(true);
        router.reload({ only: ['connections'], onFinish: () => setRefreshing(false) });
    }

    return (
        <AppLayout title={`Live connections (${connections.length})`}>
            <PanelCard
                title="Connections"
                description="Every socket currently attached to this server"
                flush
                flat
                actions={
                    <div className="flex items-center gap-3">
                        <span className="hidden items-center gap-2 text-xs text-muted sm:inline-flex">
                            <LiveDot /> Auto-refresh 5s
                        </span>
                        <Button isPending={refreshing} size="sm" variant="secondary" onPress={refresh}>
                            {({ isPending }) => (
                                <>
                                    {isPending ? (
                                        <Spinner color="current" size="sm" />
                                    ) : (
                                        <RefreshCw className="size-4" />
                                    )}
                                    Refresh
                                </>
                            )}
                        </Button>
                    </div>
                }
            >
                <Table className="flat-table">
                    <Table.ScrollContainer>
                        <Table.Content aria-label="Live connections" className="min-w-[960px]">
                            <Table.Header>
                                <Table.Column isRowHeader>Socket</Table.Column>
                                <Table.Column>App</Table.Column>
                                <Table.Column>User</Table.Column>
                                <Table.Column>IP</Table.Column>
                                <Table.Column>Connected</Table.Column>
                                <Table.Column>Channels</Table.Column>
                                <Table.Column className="text-right">Actions</Table.Column>
                            </Table.Header>
                            <Table.Body renderEmptyState={() => <TableEmpty message="No live connections." />}>
                                {connections.map((c) => (
                                    <Table.Row key={c.socket_id} id={c.socket_id}>
                                        <Table.Cell>
                                            <span className="inline-flex items-center gap-2">
                                                <LiveDot />
                                                <code className="font-mono text-xs font-medium">{c.socket_id}</code>
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <code className="font-mono text-xs text-muted">{c.app_id}</code>
                                        </Table.Cell>
                                        <Table.Cell>
                                            {c.user_id ? (
                                                <span className="inline-flex items-center gap-2">
                                                    <Avatar color="accent" size="sm">
                                                        <Avatar.Fallback>
                                                            {c.user_id.slice(0, 2).toUpperCase()}
                                                        </Avatar.Fallback>
                                                    </Avatar>
                                                    <span className="font-mono text-xs">{c.user_id}</span>
                                                </span>
                                            ) : (
                                                <span className="text-muted">—</span>
                                            )}
                                        </Table.Cell>
                                        <Table.Cell>
                                            <span className="font-mono text-xs tabular-nums">{c.ip}</span>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <span className="tabular-nums whitespace-nowrap">
                                                {new Date(c.connected_at).toLocaleTimeString()}
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <div className="max-w-[420px]">
                                                {c.channels.length > 0 ? (
                                                    <div className="flex flex-wrap gap-1.5">
                                                        {c.channels.map((ch) => (
                                                            <ChannelChip key={ch} name={ch} />
                                                        ))}
                                                    </div>
                                                ) : (
                                                    <span className="text-sm text-muted">none</span>
                                                )}
                                                <p className="mt-1.5 truncate text-xs text-muted" title={c.user_agent}>
                                                    {c.user_agent}
                                                </p>
                                            </div>
                                        </Table.Cell>
                                        <Table.Cell className="text-right">
                                            {!isAdmin ? (
                                                <ReadOnlyChip />
                                            ) : (
                                                <ConfirmAction
                                                    danger
                                                    title={`Disconnect socket ${c.socket_id}?`}
                                                    description="The client will be dropped immediately. It may reconnect on its own."
                                                    confirmLabel="Disconnect"
                                                    onConfirm={() =>
                                                        router.delete(`/connections/${encodeURIComponent(c.socket_id)}`)
                                                    }
                                                    trigger={
                                                        <Button size="sm" variant="danger-soft">
                                                            <Unplug className="size-4" />
                                                            Disconnect
                                                        </Button>
                                                    }
                                                />
                                            )}
                                        </Table.Cell>
                                    </Table.Row>
                                ))}
                            </Table.Body>
                        </Table.Content>
                    </Table.ScrollContainer>
                </Table>
            </PanelCard>
            {connections.length > 0 && (
                <div className="mt-3 flex justify-end">
                    <Chip size="sm" variant="soft">
                        <Chip.Label className="tabular-nums">
                            {connections.reduce((sum, c) => sum + c.channels.length, 0)} channel subscription(s)
                        </Chip.Label>
                    </Chip>
                </div>
            )}
        </AppLayout>
    );
}
