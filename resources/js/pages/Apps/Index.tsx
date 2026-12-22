import { DeleteOutlined, EditOutlined, KeyOutlined, PlusOutlined } from '@ant-design/icons';
import { router, useForm, usePage } from '@inertiajs/react';
import {
    Alert,
    Button,
    Card,
    Checkbox,
    Col,
    Form,
    Input,
    InputNumber,
    Modal,
    Popconfirm,
    Row,
    Space,
    Switch,
    Table,
    Tag,
    Typography,
} from 'antd';
import type { ColumnsType } from 'antd/es/table';
import { useState } from 'react';
import AppLayout from '@/layouts/AppLayout';
import { WEBHOOK_EVENTS } from '@/types';
import type { AppStat, CreatedApp } from '@/types';

const { Text } = Typography;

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
    const [showForm, setShowForm] = useState(false);
    const form = useForm<AppFormData>({ ...emptyForm });

    function startCreate() {
        setEditing(null);
        form.clearErrors();
        form.setData({ ...emptyForm });
        setShowForm(true);
    }

    function startEdit(app: AppStat) {
        setEditing(app);
        form.clearErrors();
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
        setShowForm(true);
    }

    function submit() {
        const done = { onSuccess: () => setShowForm(false) };
        if (editing) {
            form.put(`/apps/${editing.id}`, done);
        } else {
            form.post('/apps', done);
        }
    }

    const columns: ColumnsType<AppStat> = [
        {
            title: 'App',
            key: 'app',
            fixed: 'left',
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
            title: 'Key',
            key: 'key',
            render: (_, app) => (
                <Text code copyable={{ text: app.key }} style={{ fontSize: 12 }}>
                    {app.key}
                </Text>
            ),
        },
        {
            title: 'Origins',
            key: 'origins',
            render: (_, app) => app.allowed_origins.join(', ') || '—',
        },
        {
            title: 'Live',
            key: 'live',
            render: (_, app) => `${app.connections} conn · ${app.channels} ch`,
        },
        {
            title: 'Webhook',
            key: 'webhook',
            render: (_, app) =>
                app.webhook_url ? (
                    <div style={{ maxWidth: 220 }}>
                        <Text code ellipsis={{ tooltip: app.webhook_url }} style={{ fontSize: 12, display: 'block' }}>
                            {app.webhook_url}
                        </Text>
                        <Text type="secondary" style={{ fontSize: 12 }}>
                            {app.webhook_events.length} event(s)
                        </Text>
                    </div>
                ) : (
                    '—'
                ),
        },
        {
            title: 'Status',
            key: 'status',
            render: (_, app) => (app.enabled ? <Tag color="success">Enabled</Tag> : <Tag color="error">Disabled</Tag>),
        },
        {
            title: 'Actions',
            key: 'actions',
            fixed: 'right',
            render: (_, app) => (
                <Space wrap>
                    <Button size="small" icon={<EditOutlined />} onClick={() => startEdit(app)}>
                        Edit
                    </Button>
                    <Popconfirm
                        title={`Rotate secret for ${app.name}?`}
                        description="Existing backends must be updated immediately."
                        okText="Rotate"
                        onConfirm={() => router.post(`/apps/${app.id}/rotate-secret`)}
                    >
                        <Button size="small" icon={<KeyOutlined />}>
                            Rotate secret
                        </Button>
                    </Popconfirm>
                    <Popconfirm
                        title={`Delete ${app.name}?`}
                        description="Live connections will be dropped."
                        okText="Delete"
                        okButtonProps={{ danger: true }}
                        onConfirm={() => router.delete(`/apps/${app.id}`)}
                    >
                        <Button size="small" danger icon={<DeleteOutlined />}>
                            Delete
                        </Button>
                    </Popconfirm>
                </Space>
            ),
        },
    ];

    return (
        <AppLayout title="Apps">
            {created && (
                <Alert
                    type="success"
                    showIcon
                    style={{ marginBottom: 16 }}
                    message={`Credentials for “${created.name}” — copy the secret now, it will not be shown again.`}
                    description={
                        <Space direction="vertical" size={2}>
                            <Text>
                                app_id:{' '}
                                <Text code copyable>
                                    {created.app_id}
                                </Text>
                            </Text>
                            <Text>
                                key:{' '}
                                <Text code copyable>
                                    {created.key}
                                </Text>
                            </Text>
                            <Text>
                                secret:{' '}
                                <Text code copyable>
                                    {created.secret}
                                </Text>
                            </Text>
                        </Space>
                    }
                />
            )}

            <Card
                title="Socket apps"
                extra={
                    <Button type="primary" icon={<PlusOutlined />} onClick={startCreate}>
                        New app
                    </Button>
                }
                styles={{ body: { padding: 0 } }}
            >
                <Table<AppStat>
                    rowKey="id"
                    columns={columns}
                    dataSource={apps}
                    pagination={false}
                    scroll={{ x: 'max-content' }}
                    locale={{ emptyText: 'No apps yet.' }}
                />
            </Card>

            <Modal
                title={editing ? `Edit ${editing.name}` : 'Create app'}
                open={showForm}
                onOk={submit}
                onCancel={() => setShowForm(false)}
                okText={editing ? 'Save changes' : 'Create app'}
                confirmLoading={form.processing}
                width={760}
                destroyOnHidden
            >
                <Form layout="vertical" requiredMark={false} style={{ marginTop: 16 }}>
                    <Row gutter={16}>
                        <Col xs={24} md={12}>
                            <Form.Item
                                label="Name"
                                validateStatus={form.errors.name ? 'error' : undefined}
                                help={form.errors.name}
                            >
                                <Input
                                    value={form.data.name}
                                    onChange={(e) => form.setData('name', e.target.value)}
                                    required
                                />
                            </Form.Item>
                        </Col>
                        <Col xs={24} md={12}>
                            <Form.Item label="Allowed origins (comma separated, * for all)">
                                <Input
                                    value={form.data.allowed_origins}
                                    onChange={(e) => form.setData('allowed_origins', e.target.value)}
                                    placeholder="example.com, *.example.com"
                                />
                            </Form.Item>
                        </Col>
                        <Col xs={24} md={8}>
                            <Form.Item label="Max connections (0 = unlimited)">
                                <InputNumber
                                    min={0}
                                    style={{ width: '100%' }}
                                    value={form.data.max_connections}
                                    onChange={(v) => form.setData('max_connections', v ?? 0)}
                                />
                            </Form.Item>
                        </Col>
                        <Col xs={24} md={8}>
                            <Form.Item label="Max channels per connection">
                                <InputNumber
                                    min={1}
                                    style={{ width: '100%' }}
                                    value={form.data.max_channels_per_connection}
                                    onChange={(v) => form.setData('max_channels_per_connection', v ?? 1)}
                                />
                            </Form.Item>
                        </Col>
                        <Col xs={24} md={8}>
                            <Form.Item label="Max message size (bytes)">
                                <InputNumber
                                    min={256}
                                    style={{ width: '100%' }}
                                    value={form.data.max_message_size}
                                    onChange={(v) => form.setData('max_message_size', v ?? 256)}
                                />
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Form.Item
                                label="Webhook URL (empty = webhooks off)"
                                validateStatus={form.errors.webhook_url ? 'error' : undefined}
                                help={form.errors.webhook_url}
                            >
                                <Input
                                    value={form.data.webhook_url}
                                    onChange={(e) => form.setData('webhook_url', e.target.value)}
                                    placeholder="https://example.com/pusher/webhook"
                                />
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Form.Item label="Webhook events">
                                <Checkbox.Group
                                    value={form.data.webhook_events}
                                    onChange={(values) => form.setData('webhook_events', values as string[])}
                                    options={WEBHOOK_EVENTS.map((event) => ({
                                        label: (
                                            <Text code style={{ fontSize: 12 }}>
                                                {event}
                                            </Text>
                                        ),
                                        value: event,
                                    }))}
                                />
                            </Form.Item>
                        </Col>
                        <Col span={24}>
                            <Form.Item label="Enabled">
                                <Switch
                                    checked={form.data.enabled}
                                    onChange={(checked) => form.setData('enabled', checked)}
                                    checkedChildren="On"
                                    unCheckedChildren="Off"
                                />
                            </Form.Item>
                        </Col>
                    </Row>
                </Form>
            </Modal>
        </AppLayout>
    );
}
