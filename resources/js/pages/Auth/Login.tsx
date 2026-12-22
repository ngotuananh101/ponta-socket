import { ApiOutlined, LockOutlined, UserOutlined } from '@ant-design/icons';
import { useForm } from '@inertiajs/react';
import { Alert, Button, Card, Checkbox, Flex, Form, Input, Typography, theme } from 'antd';
import ThemeShell from '@/layouts/ThemeShell';

const { Text, Title } = Typography;

function LoginForm() {
    const form = useForm({ email: '', password: '', remember: false });
    const { token } = theme.useToken();
    const generalError = form.errors.email && form.errors.password ? form.errors.email : undefined;

    return (
        <Flex
            align="center"
            justify="center"
            style={{ minHeight: '100vh', padding: 16, background: token.colorBgLayout }}
        >
            <Card style={{ width: '100%', maxWidth: 400 }} styles={{ body: { padding: 32 } }}>
                <Flex vertical align="center" gap={6} style={{ marginBottom: 24, textAlign: 'center' }}>
                    <span
                        aria-hidden
                        style={{
                            display: 'inline-flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            width: 44,
                            height: 44,
                            borderRadius: 12,
                            background: token.colorPrimary,
                            color: '#fff',
                            fontSize: 22,
                        }}
                    >
                        <ApiOutlined />
                    </span>
                    <Title level={3} style={{ margin: '8px 0 0' }}>
                        Ponta Socket
                    </Title>
                    <Text type="secondary">Sign in to the dashboard</Text>
                </Flex>
                {generalError && <Alert type="error" showIcon message={generalError} style={{ marginBottom: 16 }} />}
                <Form layout="vertical" onFinish={() => form.post('/login')} requiredMark={false}>
                    <Form.Item
                        label="Email"
                        validateStatus={form.errors.email ? 'error' : undefined}
                        help={form.errors.email}
                    >
                        <Input
                            type="email"
                            prefix={<UserOutlined />}
                            value={form.data.email}
                            onChange={(e) => form.setData('email', e.target.value)}
                            autoComplete="username"
                            required
                            size="large"
                        />
                    </Form.Item>
                    <Form.Item
                        label="Password"
                        validateStatus={form.errors.password ? 'error' : undefined}
                        help={form.errors.password}
                    >
                        <Input.Password
                            prefix={<LockOutlined />}
                            value={form.data.password}
                            onChange={(e) => form.setData('password', e.target.value)}
                            autoComplete="current-password"
                            required
                            size="large"
                        />
                    </Form.Item>
                    <Form.Item>
                        <Checkbox
                            checked={form.data.remember}
                            onChange={(e) => form.setData('remember', e.target.checked)}
                        >
                            Remember me
                        </Checkbox>
                    </Form.Item>
                    <Button type="primary" htmlType="submit" block size="large" loading={form.processing}>
                        Sign in
                    </Button>
                </Form>
            </Card>
        </Flex>
    );
}

export default function Login() {
    return (
        <ThemeShell>
            <LoginForm />
        </ThemeShell>
    );
}
