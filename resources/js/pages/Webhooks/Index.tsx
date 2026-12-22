import { ReloadOutlined, RetweetOutlined } from '@ant-design/icons';
import { router, usePage } from '@inertiajs/react';
import { Alert, Button, Card, Descriptions, Drawer, List, Space, Table, Tag, Typography, theme } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useEffect, useState } from 'react';
import AppLayout from '@/layouts/AppLayout';
import type { SocketApp, WebhookDelivery } from '@/types';

const { Text } = Typography;

interface Props {
    deliveries: WebhookDelivery[];
    apps: SocketApp[];
    [key: string]: unknown;
}

function prettyPayload(payload: string): string {
    try {
        return JSON.stringify(JSON.parse(payload), null, 2);
    } catch {
        return payload;
    }
}

export default function WebhooksIndex({ deliveries, apps }: Props) {
    const page = usePage<Props>();
    const status = page.flash?.status as string | undefined;
    const [selected, setSelected] = useState<WebhookDelivery | null>(null);
    const [refreshing, setRefreshing] = useState(false);
    const { token } = theme.useToken();
    const configured = apps.filter((a) => a.webhook_url);

    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['deliveries'] }), 5000);
        return () => clearInterval(id);
    }, []);

    function refresh() {
        setRefreshing(true);
        router.reload({ only: ['deliveries'], onFinish: () => setRefreshing(false) });
    }

    const columns: ColumnsType<WebhookDelivery> = [
        {
            title: 'Time',
            key: 'time',
            fixed: 'left',
            render: (_, d) => <span style={{ whiteSpace: 'nowrap' }}>{new Date(d.created_at).toLocaleString()}</span>,
        },
        {
            title: 'App',
            key: 'app',
            render: (_, d) => (
                <div>
                    <div style={{ fontWeight: 550 }}>{d.app_name || d.app_id}</div>
                    <Text
                        code
                        type="secondary"
                        ellipsis={{ tooltip: d.url }}
                        style={{ display: 'block', maxWidth: 240, fontSize: 12 }}
                    >
                        {d.url}
                    </Text>
                </div>
            ),
        },
        {
            title: 'Events',
            key: 'events',
            render: (_, d) => (
                <Space size={[4, 4]} wrap>
                    {d.events.map((event) => (
                        <Tag key={event}>
                            <Text code style={{ fontSize: 12 }}>
                                {event}
                            </Text>
                        </Tag>
                    ))}
                </Space>
            ),
        },
        {
            title: 'Status',
            key: 'status',
            render: (_, d) =>
                d.status === 'success' ? <Tag color="success">success</Tag> : <Tag color="error">failed</Tag>,
        },
        { title: 'HTTP', key: 'http', align: 'right', render: (_, d) => d.http_status || '—' },
        { title: 'Attempts', dataIndex: 'attempts', key: 'attempts', align: 'right' },
        {
            title: 'Error',
            key: 'error',
            render: (_, d) =>
                d.error ? (
                    <Text type="danger" ellipsis={{ tooltip: d.error }} style={{ display: 'block', maxWidth: 260 }}>
                        {d.error}
                    </Text>
                ) : (
                    <Text type="secondary">—</Text>
                ),
        },
        {
            title: 'Actions',
            key: 'actions',
            fixed: 'right',
            render: (_, d) => (
                <Space wrap>
                    <Button size="small" onClick={() => setSelected(d)}>
                        Details
                    </Button>
                    {d.status === 'failed' && (
                        <Button
                            size="small"
                            icon={<RetweetOutlined />}
                            onClick={() => router.post(`/webhooks/${d.id}/retry`)}
                        >
                            Retry
                        </Button>
                    )}
                </Space>
            ),
        },
    ];

    return (
        <AppLayout title={`Webhooks (${deliveries.length})`}>
            {status && <Alert type="info" showIcon message={status} style={{ marginBottom: 16 }} />}

            <Card title="Configured endpoints" style={{ marginBottom: 16 }}>
                {configured.length === 0 ? (
                    <Text type="secondary">No app has a webhook URL yet. Set one under Apps → Edit.</Text>
                ) : (
                    <List
                        dataSource={configured}
                        renderItem={(a) => (
                            <List.Item>
                                <Space wrap size={[8, 4]}>
                                    <Text strong>{a.name}</Text>
                                    <Text code style={{ fontSize: 12 }}>
                                        {a.webhook_url}
                                    </Text>
                                    {a.webhook_events.length > 0 ? (
                                        a.webhook_events.map((event) => (
                                            <Tag key={event}>
                                                <Text code style={{ fontSize: 12 }}>
                                                    {event}
                                                </Text>
                                            </Tag>
                                        ))
                                    ) : (
                                        <Text type="secondary">no events enabled</Text>
                                    )}
                                </Space>
                            </List.Item>
                        )}
                    />
                )}
            </Card>

            <Card
                title="Recent deliveries"
                extra={
                    <Space>
                        <Text type="secondary">Auto-refresh 5s</Text>
                        <Button icon={<ReloadOutlined />} loading={refreshing} onClick={refresh}>
                            Refresh
                        </Button>
                    </Space>
                }
                styles={{ body: { padding: 0 } }}
            >
                <Table<WebhookDelivery>
                    rowKey="id"
                    columns={columns}
                    dataSource={deliveries}
                    pagination={{ pageSize: 20, showSizeChanger: false }}
                    scroll={{ x: 'max-content' }}
                    locale={{ emptyText: 'No webhook deliveries yet.' }}
                />
            </Card>

            <Drawer
                title={selected ? `Delivery #${selected.id}` : 'Delivery'}
                open={selected !== null}
                onClose={() => setSelected(null)}
                width={560}
                extra={
                    selected?.status === 'failed' ? (
                        <Button
                            icon={<RetweetOutlined />}
                            onClick={() => router.post(`/webhooks/${selected.id}/retry`)}
                        >
                            Retry
                        </Button>
                    ) : undefined
                }
            >
                {selected && (
                    <Space direction="vertical" size={16} style={{ width: '100%' }}>
                        <Descriptions column={1} bordered size="small">
                            <Descriptions.Item label="App">{selected.app_name || selected.app_id}</Descriptions.Item>
                            <Descriptions.Item label="URL">
                                <Text code copyable style={{ fontSize: 12, wordBreak: 'break-all' }}>
                                    {selected.url}
                                </Text>
                            </Descriptions.Item>
                            <Descriptions.Item label="Events">
                                <Space size={[4, 4]} wrap>
                                    {selected.events.map((event) => (
                                        <Tag key={event}>{event}</Tag>
                                    ))}
                                </Space>
                            </Descriptions.Item>
                            <Descriptions.Item label="Status">
                                {selected.status === 'success' ? (
                                    <Tag color="success">success</Tag>
                                ) : (
                                    <Tag color="error">failed</Tag>
                                )}
                            </Descriptions.Item>
                            <Descriptions.Item label="HTTP status">{selected.http_status || '—'}</Descriptions.Item>
                            <Descriptions.Item label="Attempts">{selected.attempts}</Descriptions.Item>
                            <Descriptions.Item label="Created">
                                {new Date(selected.created_at).toLocaleString()}
                            </Descriptions.Item>
                            {selected.error && (
                                <Descriptions.Item label="Error">
                                    <Text type="danger">{selected.error}</Text>
                                </Descriptions.Item>
                            )}
                        </Descriptions>
                        <div>
                            <Text strong>Payload</Text>
                            <pre
                                style={{
                                    marginTop: 8,
                                    padding: 12,
                                    borderRadius: token.borderRadius,
                                    background: token.colorFillQuaternary,
                                    fontFamily: token.fontFamilyCode,
                                    fontSize: 12,
                                    overflowX: 'auto',
                                    whiteSpace: 'pre-wrap',
                                    wordBreak: 'break-word',
                                }}
                            >
                                {prettyPayload(selected.payload)}
                            </pre>
                        </div>
                    </Space>
                )}
            </Drawer>
        </AppLayout>
    );
}
