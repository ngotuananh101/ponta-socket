import { PauseCircleOutlined, PlayCircleOutlined, SendOutlined } from '@ant-design/icons';
import { router, useForm, usePage } from '@inertiajs/react';
import {
    Alert,
    Button,
    Card,
    Col,
    Empty,
    Flex,
    Form,
    Input,
    List,
    Row,
    Select,
    Space,
    Tag,
    Typography,
    theme,
} from 'antd';
import { useEffect, useState } from 'react';
import AppLayout from '@/layouts/AppLayout';
import type { EventRecord, SocketApp } from '@/types';

const { Text } = Typography;

interface Props {
    apps: SocketApp[];
    events: EventRecord[];
    [key: string]: unknown;
}

function prettyData(data: string): string {
    try {
        return JSON.stringify(JSON.parse(data), null, 2);
    } catch {
        return data;
    }
}

export default function DebugIndex({ apps, events }: Props) {
    const page = usePage<Props>();
    const delivered = page.flash?.status;
    const [paused, setPaused] = useState(false);
    const { token } = theme.useToken();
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
            <Row gutter={[16, 16]}>
                <Col xs={24} xl={8}>
                    <Card title="Publish test event">
                        <Form
                            layout="vertical"
                            requiredMark={false}
                            onFinish={() => form.post('/debug/publish', { preserveScroll: true })}
                        >
                            <Form.Item
                                label="App"
                                validateStatus={form.errors.app_id ? 'error' : undefined}
                                help={form.errors.app_id}
                            >
                                <Select
                                    value={form.data.app_id || undefined}
                                    onChange={(v) => form.setData('app_id', v)}
                                    placeholder="Select an app"
                                    options={apps.map((app) => ({
                                        value: app.app_id,
                                        label: `${app.name} (${app.app_id})`,
                                    }))}
                                />
                            </Form.Item>
                            <Form.Item label="Channel">
                                <Input
                                    value={form.data.channel}
                                    onChange={(e) => form.setData('channel', e.target.value)}
                                    required
                                />
                            </Form.Item>
                            <Form.Item label="Event">
                                <Input
                                    value={form.data.event}
                                    onChange={(e) => form.setData('event', e.target.value)}
                                    required
                                />
                            </Form.Item>
                            <Form.Item
                                label="Data (JSON)"
                                validateStatus={form.errors.data ? 'error' : undefined}
                                help={form.errors.data}
                            >
                                <Input.TextArea
                                    rows={6}
                                    value={form.data.data}
                                    onChange={(e) => form.setData('data', e.target.value)}
                                    style={{ fontFamily: token.fontFamilyCode }}
                                />
                            </Form.Item>
                            <Button
                                type="primary"
                                htmlType="submit"
                                icon={<SendOutlined />}
                                loading={form.processing}
                                disabled={apps.length === 0}
                            >
                                Publish
                            </Button>
                            {typeof delivered === 'number' && (
                                <Alert
                                    type="success"
                                    showIcon
                                    style={{ marginTop: 16 }}
                                    message={`Delivered to ${delivered} connection(s).`}
                                />
                            )}
                        </Form>
                    </Card>
                </Col>
                <Col xs={24} xl={16}>
                    <Card
                        title="Recent events"
                        extra={
                            <Space>
                                <Text type="secondary">{paused ? 'Paused' : 'Auto-refresh 3s'}</Text>
                                <Button
                                    icon={paused ? <PlayCircleOutlined /> : <PauseCircleOutlined />}
                                    onClick={() => setPaused(!paused)}
                                >
                                    {paused ? 'Resume' : 'Pause'}
                                </Button>
                            </Space>
                        }
                        styles={{ body: { padding: 0 } }}
                    >
                        <div style={{ maxHeight: '70vh', overflowY: 'auto' }}>
                            <List
                                dataSource={events}
                                locale={{ emptyText: <Empty description="No events yet." /> }}
                                renderItem={(ev, i) => (
                                    <List.Item key={`${ev.time}-${i}`} style={{ paddingInline: 20 }}>
                                        <div style={{ width: '100%' }}>
                                            <Flex align="baseline" gap={8} wrap>
                                                <Text code strong>
                                                    {ev.event}
                                                </Text>
                                                <Text code type="secondary" style={{ fontSize: 12 }}>
                                                    {ev.channel}
                                                </Text>
                                                <Tag>{ev.source}</Tag>
                                                <Text type="secondary" style={{ marginLeft: 'auto', fontSize: 12 }}>
                                                    {new Date(ev.time).toLocaleTimeString()}
                                                </Text>
                                            </Flex>
                                            <pre
                                                style={{
                                                    margin: '8px 0 0',
                                                    padding: 10,
                                                    borderRadius: token.borderRadius,
                                                    background: token.colorFillQuaternary,
                                                    fontFamily: token.fontFamilyCode,
                                                    fontSize: 12,
                                                    overflowX: 'auto',
                                                    whiteSpace: 'pre-wrap',
                                                    wordBreak: 'break-word',
                                                }}
                                            >
                                                {prettyData(ev.data)}
                                            </pre>
                                        </div>
                                    </List.Item>
                                )}
                            />
                        </div>
                    </Card>
                </Col>
            </Row>
        </AppLayout>
    );
}
