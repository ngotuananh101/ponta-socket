import { ReloadOutlined } from '@ant-design/icons';
import { router } from '@inertiajs/react';
import { Button, Card, Space, Table, Tag, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useEffect, useState } from 'react';
import AppLayout from '@/layouts/AppLayout';
import type { ChannelInfo } from '@/types';

const { Text } = Typography;

function typeColor(type: string): string {
    if (type.includes('presence')) return 'purple';
    if (type.includes('private')) return 'blue';
    if (type.includes('cache')) return 'gold';
    return 'green';
}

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

    const columns: ColumnsType<ChannelInfo> = [
        {
            title: 'Channel',
            key: 'name',
            fixed: 'left',
            render: (_, ch) => (
                <Text code style={{ fontSize: 12 }}>
                    {ch.name}
                </Text>
            ),
        },
        {
            title: 'Type',
            key: 'type',
            render: (_, ch) => <Tag color={typeColor(ch.type)}>{ch.type}</Tag>,
        },
        {
            title: 'App',
            key: 'app',
            render: (_, ch) => (
                <Text code type="secondary" style={{ fontSize: 12 }}>
                    {ch.app_id}
                </Text>
            ),
        },
        { title: 'Subscribers', dataIndex: 'subscription_count', key: 'subscribers', align: 'right' },
        {
            title: 'Presence members',
            key: 'members',
            render: (_, ch) =>
                ch.users && ch.users.length > 0 ? (
                    <Space size={[4, 4]} wrap>
                        {ch.users.map((u) => (
                            <Tag key={u}>{u}</Tag>
                        ))}
                    </Space>
                ) : (
                    <Text type="secondary">—</Text>
                ),
        },
    ];

    return (
        <AppLayout title={`Channels (${channels.length})`}>
            <Card
                title="Occupied channels"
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
                <Table<ChannelInfo>
                    rowKey={(ch) => `${ch.app_id}-${ch.name}`}
                    columns={columns}
                    dataSource={channels}
                    pagination={false}
                    scroll={{ x: 'max-content' }}
                    expandable={{
                        rowExpandable: (ch) => Boolean(ch.users && ch.users.length > 0),
                        expandedRowRender: (ch) => (
                            <Space direction="vertical" size={4}>
                                <Text type="secondary">
                                    {ch.user_count ?? ch.users?.length ?? 0} presence user(s), {ch.subscription_count}{' '}
                                    subscription(s)
                                </Text>
                                <Space size={[4, 4]} wrap>
                                    {(ch.users ?? []).map((u) => (
                                        <Tag key={u} color="purple">
                                            {u}
                                        </Tag>
                                    ))}
                                </Space>
                            </Space>
                        ),
                    }}
                    locale={{ emptyText: 'No occupied channels.' }}
                />
            </Card>
        </AppLayout>
    );
}
