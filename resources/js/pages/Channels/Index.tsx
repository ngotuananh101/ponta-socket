import { Avatar } from '@heroui/react/avatar';
import { Button } from '@heroui/react/button';
import { Chip } from '@heroui/react/chip';
import { Spinner } from '@heroui/react/spinner';
import { Table } from '@heroui/react/table';
import { router } from '@inertiajs/react';
import { Hash, RefreshCw, Users } from 'lucide-react';
import { useEffect, useState } from 'react';
import { ChannelTypeChip, LiveDot, PanelCard, TableEmpty } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { ChannelInfo } from '@/types';

export default function ChannelsIndex({ channels }: { channels: ChannelInfo[] }) {
    const [refreshing, setRefreshing] = useState(false);

    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['channels'] }), 5000);
        return () => clearInterval(id);
    }, []);

    function refresh() {
        setRefreshing(true);
        router.reload({ only: ['channels'], onFinish: () => setRefreshing(false) });
    }

    const presence = channels.filter((ch) => ch.type.includes('presence')).length;

    return (
        <AppLayout title={`Channels (${channels.length})`}>
            <PanelCard
                title="Occupied channels"
                description="Channels with at least one subscriber right now"
                flush
                flat
                actions={
                    <div className="flex items-center gap-3">
                        {presence > 0 && (
                            <Chip color="accent" size="sm" variant="soft">
                                <Users className="size-3.5" />
                                <Chip.Label className="tabular-nums">{presence} presence</Chip.Label>
                            </Chip>
                        )}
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
                        <Table.Content aria-label="Occupied channels" className="min-w-[820px]">
                            <Table.Header>
                                <Table.Column isRowHeader>Channel</Table.Column>
                                <Table.Column>Type</Table.Column>
                                <Table.Column>App</Table.Column>
                                <Table.Column className="text-right">Subscribers</Table.Column>
                                <Table.Column>Presence members</Table.Column>
                            </Table.Header>
                            <Table.Body renderEmptyState={() => <TableEmpty message="No occupied channels." />}>
                                {channels.map((ch) => (
                                    <Table.Row key={`${ch.app_id}-${ch.name}`} id={`${ch.app_id}-${ch.name}`}>
                                        <Table.Cell>
                                            <span className="inline-flex items-center gap-2">
                                                <Hash className="size-4 shrink-0 text-accent" />
                                                <code className="font-mono text-xs font-medium">{ch.name}</code>
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <ChannelTypeChip type={ch.type} />
                                        </Table.Cell>
                                        <Table.Cell>
                                            <code className="font-mono text-xs text-muted">{ch.app_id}</code>
                                        </Table.Cell>
                                        <Table.Cell className="text-right font-medium tabular-nums">
                                            {ch.subscription_count.toLocaleString()}
                                        </Table.Cell>
                                        <Table.Cell>
                                            {ch.users && ch.users.length > 0 ? (
                                                <div className="flex flex-wrap items-center gap-2">
                                                    <div className="flex -space-x-2">
                                                        {ch.users.slice(0, 5).map((u) => (
                                                            <Avatar key={u} color="accent" size="sm">
                                                                <Avatar.Fallback>
                                                                    {u.slice(0, 2).toUpperCase()}
                                                                </Avatar.Fallback>
                                                            </Avatar>
                                                        ))}
                                                    </div>
                                                    <div className="flex flex-wrap gap-1.5">
                                                        {ch.users.map((u) => (
                                                            <Chip key={u} color="accent" size="sm" variant="soft">
                                                                <Chip.Label className="font-mono text-[11px]">
                                                                    {u}
                                                                </Chip.Label>
                                                            </Chip>
                                                        ))}
                                                    </div>
                                                    <span className="text-xs text-muted tabular-nums">
                                                        {ch.user_count ?? ch.users.length} user(s)
                                                    </span>
                                                </div>
                                            ) : (
                                                <span className="text-muted">—</span>
                                            )}
                                        </Table.Cell>
                                    </Table.Row>
                                ))}
                            </Table.Body>
                        </Table.Content>
                    </Table.ScrollContainer>
                </Table>
            </PanelCard>
        </AppLayout>
    );
}
