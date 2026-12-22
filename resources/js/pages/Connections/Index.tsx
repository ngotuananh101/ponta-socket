import { DisconnectOutlined, ReloadOutlined } from '@ant-design/icons';
import { router } from '@inertiajs/react';
import { Button, Card, Popconfirm, Space, Table, Tag, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useEffect, useState } from 'react';
import AppLayout from '@/layouts/AppLayout';
import type { ConnectionInfo } from '@/types';

const { Text } = Typography;

export default function ConnectionsIndex({ connections }: { connections: ConnectionInfo[] }) {
    const [refreshing, setRefreshing] = useState(false);

    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['connections'] }), 5000);
        return () => clearInterval(id);
    }, []);

    function refresh() {
        setRefreshing(true);
        router.reload({ only: ['connections'], onFinish: () => setRefreshing(false) });
    }

    const columns: ColumnsType<ConnectionInfo> = [
        {
            title: 'Socket',
            key: 'socket',
            fixed: 'left',
            render: (_, c) => (
                <Text code style={{ fontSize: 12 }}>
                    {c.socket_id}
                </Text>
            ),
        },
        {
            title: 'App',
            key: 'app',
            render: (_, c) => (
                <Text code type="secondary" style={{ fontSize: 12 }}>
                    {c.app_id}
                </Text>
            ),
        },
        { title: 'User', key: 'user', render: (_, c) => c.user_id || '—' },
        { title: 'IP', dataIndex: 'ip', key: 'ip' },
        {
            title: 'Connected',
            key: 'connected',
            render: (_, c) => new Date(c.connected_at).toLocaleTimeString(),
        },
        {
            title: 'Channels',
            key: 'channels',
            render: (_, c) => (
                <div>
                    {c.channels.length > 0 ? (
                        <Space size={[4, 4]} wrap>
                            {c.channels.map((ch) => (
                                <Tag key={ch}>
                                    <Text code style={{ fontSize: 12 }}>
                                        {ch}
                                    </Text>
                                </Tag>
                            ))}
                        </Space>
                    ) : (
                        <Text type="secondary">none</Text>
                    )}
                    <Text
                        type="secondary"
                        ellipsis={{ tooltip: c.user_agent }}
                        style={{ display: 'block', maxWidth: 420, fontSize: 12, marginTop: 4 }}
                    >
                        {c.user_agent}
                    </Text>
                </div>
            ),
        },
        {
            title: 'Actions',
            key: 'actions',
            fixed: 'right',
            render: (_, c) => (
                <Popconfirm
                    title={`Disconnect socket ${c.socket_id}?`}
                    okText="Disconnect"
                    okButtonProps={{ danger: true }}
                    onConfirm={() => router.delete(`/connections/${encodeURIComponent(c.socket_id)}`)}
                >
                    <Button size="small" danger icon={<DisconnectOutlined />}>
                        Disconnect
                    </Button>
                </Popconfirm>
            ),
        },
    ];

    return (
        <AppLayout title={`Live connections (${connections.length})`}>
            <Card
                title="Connections"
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
                <Table<ConnectionInfo>
                    rowKey="socket_id"
                    columns={columns}
                    dataSource={connections}
                    pagination={false}
                    scroll={{ x: 'max-content' }}
                    locale={{ emptyText: 'No live connections.' }}
                />
            </Card>
        </AppLayout>
    );
}
