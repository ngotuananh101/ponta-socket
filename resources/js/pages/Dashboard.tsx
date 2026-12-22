import {
    ApiOutlined,
    AppstoreOutlined,
    ArrowDownOutlined,
    ArrowUpOutlined,
    ClockCircleOutlined,
    PartitionOutlined,
} from '@ant-design/icons';
import { router } from '@inertiajs/react';
import { Card, Col, Row, Statistic, Table, Tag, Typography } from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useEffect } from 'react';
import type { ReactNode } from 'react';
import AppLayout from '@/layouts/AppLayout';
import type { AppStat, Overview } from '@/types';

const { Text } = Typography;

interface Props {
    overview: Overview;
    apps: AppStat[];
}

function formatUptime(sec: number): string {
    if (sec < 60) return `${sec}s`;
    if (sec < 3600) return `${Math.floor(sec / 60)}m`;
    if (sec < 86400) return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m`;
    return `${Math.floor(sec / 86400)}d ${Math.floor((sec % 86400) / 3600)}h`;
}

const columns: ColumnsType<AppStat> = [
    {
        title: 'App',
        key: 'app',
        render: (_, app) => (
            <div>
                <div style={{ fontWeight: 550 }}>{app.name}</div>
                <Text type="secondary" code style={{ fontSize: 12 }}>
                    {app.app_id}
                </Text>
            </div>
        ),
    },
    {
        title: 'Status',
        key: 'status',
        render: (_, app) => (app.enabled ? <Tag color="success">Enabled</Tag> : <Tag color="error">Disabled</Tag>),
    },
    { title: 'Connections', dataIndex: 'connections', key: 'connections', align: 'right' },
    { title: 'Channels', dataIndex: 'channels', key: 'channels', align: 'right' },
    {
        title: 'Messages in/out',
        key: 'messages',
        align: 'right',
        render: (_, app) => `${app.messages_in.toLocaleString()} / ${app.messages_out.toLocaleString()}`,
    },
];

export default function Dashboard({ overview, apps }: Props) {
    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['overview', 'apps'] }), 5000);
        return () => clearInterval(id);
    }, []);

    const stats: { label: string; value: number | string; icon: ReactNode }[] = [
        { label: 'Apps', value: overview.apps, icon: <AppstoreOutlined /> },
        { label: 'Live connections', value: overview.connections, icon: <ApiOutlined /> },
        { label: 'Active channels', value: overview.channels, icon: <PartitionOutlined /> },
        { label: 'Messages in', value: overview.messages_in, icon: <ArrowDownOutlined /> },
        { label: 'Messages out', value: overview.messages_out, icon: <ArrowUpOutlined /> },
        { label: 'Uptime', value: formatUptime(overview.uptime_sec), icon: <ClockCircleOutlined /> },
    ];

    return (
        <AppLayout title="Overview">
            <Row gutter={[16, 16]} style={{ marginBottom: 16 }}>
                {stats.map((s) => (
                    <Col key={s.label} xs={12} md={8} xl={4}>
                        <Card>
                            <Statistic title={s.label} value={s.value} prefix={s.icon} />
                        </Card>
                    </Col>
                ))}
            </Row>
            <Card title="Apps" styles={{ body: { padding: 0 } }}>
                <Table<AppStat>
                    rowKey="id"
                    columns={columns}
                    dataSource={apps}
                    pagination={false}
                    scroll={{ x: 'max-content' }}
                    locale={{ emptyText: 'No apps yet. Create one under Apps.' }}
                />
            </Card>
        </AppLayout>
    );
}
