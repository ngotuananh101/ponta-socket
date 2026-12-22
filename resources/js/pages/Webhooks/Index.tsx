import { Alert } from '@heroui/react/alert';
import { Button } from '@heroui/react/button';
import { Chip } from '@heroui/react/chip';
import { Drawer } from '@heroui/react/drawer';
import { Pagination } from '@heroui/react/pagination';
import { Spinner } from '@heroui/react/spinner';
import { Table } from '@heroui/react/table';
import { router, usePage } from '@inertiajs/react';
import { CheckCircle2, Eye, RefreshCw, RotateCcw, Webhook, XCircle } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { CopyText, JsonView, LiveDot, PanelCard, TableEmpty, useIsAdmin } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { SocketApp, WebhookDelivery } from '@/types';

interface Props {
    deliveries: WebhookDelivery[];
    apps: SocketApp[];
    [key: string]: unknown;
}

const PAGE_SIZE = 20;

function StatusChip({ status }: { status: WebhookDelivery['status'] }) {
    return status === 'success' ? (
        <Chip color="success" size="sm" variant="soft">
            <CheckCircle2 className="size-3.5" />
            <Chip.Label>success</Chip.Label>
        </Chip>
    ) : (
        <Chip color="danger" size="sm" variant="soft">
            <XCircle className="size-3.5" />
            <Chip.Label>failed</Chip.Label>
        </Chip>
    );
}

function EventChips({ events }: { events: string[] }) {
    return (
        <div className="flex flex-wrap gap-1.5">
            {events.map((event) => (
                <Chip key={event} size="sm" variant="soft">
                    <Chip.Label className="font-mono text-[11px]">{event}</Chip.Label>
                </Chip>
            ))}
        </div>
    );
}

export default function WebhooksIndex({ deliveries, apps }: Props) {
    const page = usePage<Props>();
    const status = page.flash?.status as string | undefined;
    const [selected, setSelected] = useState<WebhookDelivery | null>(null);
    const [refreshing, setRefreshing] = useState(false);
    const [currentPage, setCurrentPage] = useState(1);
    const configured = apps.filter((a) => a.webhook_url);
    const isAdmin = useIsAdmin();

    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['deliveries'] }), 5000);
        return () => clearInterval(id);
    }, []);

    function refresh() {
        setRefreshing(true);
        router.reload({ only: ['deliveries'], onFinish: () => setRefreshing(false) });
    }

    const totalPages = Math.max(1, Math.ceil(deliveries.length / PAGE_SIZE));
    const pageItems = useMemo(
        () => deliveries.slice((currentPage - 1) * PAGE_SIZE, currentPage * PAGE_SIZE),
        [deliveries, currentPage],
    );
    const failed = deliveries.filter((d) => d.status === 'failed').length;

    return (
        <AppLayout title={`Webhooks (${deliveries.length})`}>
            {status && (
                <Alert status="accent" className="mb-5">
                    <Alert.Indicator />
                    <Alert.Content>
                        <Alert.Title>{status}</Alert.Title>
                    </Alert.Content>
                </Alert>
            )}

            <div className="mb-5">
                <PanelCard flat title="Configured endpoints" description="Apps that receive signed webhook deliveries">
                    {configured.length === 0 ? (
                        <p className="text-sm text-muted">No app has a webhook URL yet. Set one under Apps → Edit.</p>
                    ) : (
                        <ul className="divide-y divide-separator">
                            {configured.map((a) => (
                                <li
                                    key={a.id}
                                    className="flex flex-wrap items-center gap-x-4 gap-y-2 py-3 first:pt-0 last:pb-0"
                                >
                                    <span className="inline-flex min-w-32 items-center gap-2 font-medium">
                                        <Webhook className="size-4 shrink-0 text-accent" />
                                        {a.name}
                                    </span>
                                    <code
                                        className="min-w-0 flex-1 truncate font-mono text-xs text-muted"
                                        title={a.webhook_url}
                                    >
                                        {a.webhook_url}
                                    </code>
                                    {a.webhook_events.length > 0 ? (
                                        <EventChips events={a.webhook_events} />
                                    ) : (
                                        <span className="text-xs text-muted">no events enabled</span>
                                    )}
                                </li>
                            ))}
                        </ul>
                    )}
                </PanelCard>
            </div>

            <PanelCard
                title="Recent deliveries"
                description={failed > 0 ? `${failed} failed delivery(ies) can be retried` : 'Latest webhook attempts'}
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
                        <Table.Content aria-label="Webhook deliveries" className="min-w-[1020px]">
                            <Table.Header>
                                <Table.Column isRowHeader>Time</Table.Column>
                                <Table.Column>App</Table.Column>
                                <Table.Column>Events</Table.Column>
                                <Table.Column>Status</Table.Column>
                                <Table.Column className="text-right">HTTP</Table.Column>
                                <Table.Column className="text-right">Attempts</Table.Column>
                                <Table.Column>Error</Table.Column>
                                <Table.Column className="text-right">Actions</Table.Column>
                            </Table.Header>
                            <Table.Body renderEmptyState={() => <TableEmpty message="No webhook deliveries yet." />}>
                                {pageItems.map((d) => (
                                    <Table.Row key={d.id} id={d.id}>
                                        <Table.Cell>
                                            <span className="tabular-nums whitespace-nowrap">
                                                {new Date(d.created_at).toLocaleString()}
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <div className="font-medium">{d.app_name || d.app_id}</div>
                                            <code
                                                className="block max-w-60 truncate font-mono text-xs text-muted"
                                                title={d.url}
                                            >
                                                {d.url}
                                            </code>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <EventChips events={d.events} />
                                        </Table.Cell>
                                        <Table.Cell>
                                            <StatusChip status={d.status} />
                                        </Table.Cell>
                                        <Table.Cell className="text-right tabular-nums">
                                            {d.http_status || '—'}
                                        </Table.Cell>
                                        <Table.Cell className="text-right tabular-nums">{d.attempts}</Table.Cell>
                                        <Table.Cell>
                                            {d.error ? (
                                                <span
                                                    className="block max-w-64 truncate text-sm text-danger"
                                                    title={d.error}
                                                >
                                                    {d.error}
                                                </span>
                                            ) : (
                                                <span className="text-muted">—</span>
                                            )}
                                        </Table.Cell>
                                        <Table.Cell className="text-right">
                                            <div className="flex justify-end gap-1.5">
                                                <Button size="sm" variant="secondary" onPress={() => setSelected(d)}>
                                                    <Eye className="size-4" />
                                                    Details
                                                </Button>
                                                {isAdmin && d.status === 'failed' && (
                                                    <Button
                                                        size="sm"
                                                        variant="tertiary"
                                                        onPress={() => router.post(`/webhooks/${d.id}/retry`)}
                                                    >
                                                        <RotateCcw className="size-4" />
                                                        Retry
                                                    </Button>
                                                )}
                                            </div>
                                        </Table.Cell>
                                    </Table.Row>
                                ))}
                            </Table.Body>
                        </Table.Content>
                    </Table.ScrollContainer>
                </Table>
                {totalPages > 1 && (
                    <div className="flex flex-wrap items-center justify-between gap-3 py-3">
                        <span className="text-xs text-muted tabular-nums">
                            Showing {(currentPage - 1) * PAGE_SIZE + 1}–
                            {Math.min(currentPage * PAGE_SIZE, deliveries.length)} of {deliveries.length}
                        </span>
                        <Pagination size="sm">
                            <Pagination.Content>
                                <Pagination.Item>
                                    <Pagination.Previous
                                        isDisabled={currentPage === 1}
                                        onPress={() => setCurrentPage((p) => Math.max(1, p - 1))}
                                    >
                                        <Pagination.PreviousIcon />
                                        <span>Previous</span>
                                    </Pagination.Previous>
                                </Pagination.Item>
                                {Array.from({ length: totalPages }, (_, i) => i + 1).map((p) => (
                                    <Pagination.Item key={p}>
                                        <Pagination.Link isActive={p === currentPage} onPress={() => setCurrentPage(p)}>
                                            {p}
                                        </Pagination.Link>
                                    </Pagination.Item>
                                ))}
                                <Pagination.Item>
                                    <Pagination.Next
                                        isDisabled={currentPage === totalPages}
                                        onPress={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
                                    >
                                        <span>Next</span>
                                        <Pagination.NextIcon />
                                    </Pagination.Next>
                                </Pagination.Item>
                            </Pagination.Content>
                        </Pagination>
                    </div>
                )}
            </PanelCard>

            <Drawer.Backdrop isOpen={selected !== null} onOpenChange={(open) => !open && setSelected(null)}>
                <Drawer.Content placement="right">
                    <Drawer.Dialog className="w-full sm:max-w-[560px]">
                        <Drawer.CloseTrigger />
                        <Drawer.Header>
                            <Drawer.Heading>{selected ? `Delivery #${selected.id}` : 'Delivery'}</Drawer.Heading>
                            {selected && (
                                <div className="mt-1">
                                    <StatusChip status={selected.status} />
                                </div>
                            )}
                        </Drawer.Header>
                        <Drawer.Body className="thin-scroll space-y-5 overflow-y-auto">
                            {selected && (
                                <>
                                    <dl className="grid grid-cols-[110px_1fr] gap-x-4 gap-y-3 rounded-2xl border border-separator bg-surface-secondary/50 p-4 text-sm">
                                        <dt className="text-muted">App</dt>
                                        <dd className="min-w-0 font-medium">{selected.app_name || selected.app_id}</dd>
                                        <dt className="text-muted">URL</dt>
                                        <dd className="min-w-0">
                                            <CopyText text={selected.url} className="w-full" />
                                        </dd>
                                        <dt className="text-muted">Events</dt>
                                        <dd>
                                            <EventChips events={selected.events} />
                                        </dd>
                                        <dt className="text-muted">HTTP status</dt>
                                        <dd className="tabular-nums">{selected.http_status || '—'}</dd>
                                        <dt className="text-muted">Attempts</dt>
                                        <dd className="tabular-nums">{selected.attempts}</dd>
                                        <dt className="text-muted">Created</dt>
                                        <dd className="tabular-nums">
                                            {new Date(selected.created_at).toLocaleString()}
                                        </dd>
                                        {selected.error && (
                                            <>
                                                <dt className="text-muted">Error</dt>
                                                <dd className="min-w-0 break-words text-danger">{selected.error}</dd>
                                            </>
                                        )}
                                    </dl>
                                    <div>
                                        <h3 className="mb-2 text-sm font-semibold">Payload</h3>
                                        <JsonView value={selected.payload} />
                                    </div>
                                </>
                            )}
                        </Drawer.Body>
                        {isAdmin && selected?.status === 'failed' && (
                            <Drawer.Footer>
                                <Button variant="tertiary" slot="close">
                                    Close
                                </Button>
                                <Button onPress={() => router.post(`/webhooks/${selected.id}/retry`)}>
                                    <RotateCcw className="size-4" />
                                    Retry delivery
                                </Button>
                            </Drawer.Footer>
                        )}
                    </Drawer.Dialog>
                </Drawer.Content>
            </Drawer.Backdrop>
        </AppLayout>
    );
}
