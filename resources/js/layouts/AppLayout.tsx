import {
    ApiOutlined,
    AppstoreOutlined,
    BugOutlined,
    DashboardOutlined,
    LogoutOutlined,
    MenuFoldOutlined,
    MenuUnfoldOutlined,
    MoonOutlined,
    PartitionOutlined,
    SunOutlined,
    SendOutlined,
} from '@ant-design/icons';
import { router, usePage } from '@inertiajs/react';
import { Avatar, Button, Dropdown, Flex, Grid, Layout, Menu, Space, Switch, Typography, theme } from 'antd';
import { useState } from 'react';
import type { ReactNode } from 'react';
import ThemeShell, { useThemeMode } from './ThemeShell';

const { Header, Sider, Content } = Layout;
const { Text, Title } = Typography;

const nav = [
    { key: '/', href: '/', label: 'Overview', icon: <DashboardOutlined /> },
    { key: '/apps', href: '/apps', label: 'Apps', icon: <AppstoreOutlined /> },
    { key: '/connections', href: '/connections', label: 'Connections', icon: <ApiOutlined /> },
    { key: '/channels', href: '/channels', label: 'Channels', icon: <PartitionOutlined /> },
    { key: '/webhooks', href: '/webhooks', label: 'Webhooks', icon: <SendOutlined /> },
    { key: '/debug', href: '/debug', label: 'Debug Console', icon: <BugOutlined /> },
];

interface SharedProps {
    name?: string;
    auth?: { user: { id: number; name: string; email: string } };
    [key: string]: unknown;
}

function Shell({ title, children }: { title: string; children: ReactNode }) {
    const page = usePage<SharedProps>();
    const user = page.props.auth?.user;
    const url = page.url;
    const { token } = theme.useToken();
    const { mode, toggle } = useThemeMode();
    const screens = Grid.useBreakpoint();
    const [collapsed, setCollapsed] = useState(false);

    const selected = nav.find((item) => (item.href === '/' ? url === '/' : url.startsWith(item.href)))?.key ?? '/';

    return (
        <Layout style={{ minHeight: '100vh' }}>
            <Sider
                breakpoint="lg"
                collapsedWidth={0}
                collapsible
                collapsed={collapsed}
                onCollapse={setCollapsed}
                trigger={null}
                width={232}
                style={{
                    borderRight: `1px solid ${token.colorBorderSecondary}`,
                    position: screens.lg ? 'sticky' : 'fixed',
                    top: 0,
                    height: '100vh',
                    zIndex: 20,
                }}
            >
                <Flex vertical style={{ height: '100%' }}>
                    <div style={{ padding: '18px 20px 14px' }}>
                        <Flex align="center" gap={10}>
                            <span
                                aria-hidden
                                style={{
                                    display: 'inline-flex',
                                    alignItems: 'center',
                                    justifyContent: 'center',
                                    width: 32,
                                    height: 32,
                                    borderRadius: 9,
                                    background: token.colorPrimary,
                                    color: '#fff',
                                    fontSize: 17,
                                }}
                            >
                                <ApiOutlined />
                            </span>
                            <div>
                                <div style={{ fontWeight: 650, lineHeight: 1.2, color: token.colorText }}>
                                    Ponta Socket
                                </div>
                                <Text type="secondary" style={{ fontSize: 12 }}>
                                    Pusher-compatible server
                                </Text>
                            </div>
                        </Flex>
                    </div>
                    <Menu
                        mode="inline"
                        theme={mode}
                        selectedKeys={[selected]}
                        items={nav.map(({ key, label, icon }) => ({ key, label, icon }))}
                        onClick={({ key }) => router.visit(key)}
                        style={{ flex: 1, borderInlineEnd: 'none', background: 'transparent' }}
                    />
                    <div style={{ padding: 16, borderTop: `1px solid ${token.colorBorderSecondary}` }}>
                        <Flex align="center" gap={10}>
                            <Avatar style={{ background: token.colorPrimary, flexShrink: 0 }}>
                                {(user?.name ?? '?').slice(0, 1).toUpperCase()}
                            </Avatar>
                            <div style={{ minWidth: 0, flex: 1 }}>
                                <div
                                    style={{
                                        fontWeight: 550,
                                        color: token.colorText,
                                        whiteSpace: 'nowrap',
                                        overflow: 'hidden',
                                        textOverflow: 'ellipsis',
                                    }}
                                >
                                    {user?.name}
                                </div>
                                <Text type="secondary" ellipsis style={{ fontSize: 12, display: 'block' }}>
                                    {user?.email}
                                </Text>
                            </div>
                            <Dropdown
                                menu={{
                                    items: [
                                        {
                                            key: 'logout',
                                            icon: <LogoutOutlined />,
                                            label: 'Log out',
                                            onClick: () => router.post('/logout'),
                                        },
                                    ],
                                }}
                                trigger={['click']}
                            >
                                <Button type="text" icon={<LogoutOutlined />} aria-label="Log out" />
                            </Dropdown>
                        </Flex>
                    </div>
                </Flex>
            </Sider>
            <Layout>
                <Header
                    style={{
                        position: 'sticky',
                        top: 0,
                        zIndex: 10,
                        display: 'flex',
                        alignItems: 'center',
                        gap: 12,
                        padding: screens.md ? '0 28px' : '0 16px',
                        borderBottom: `1px solid ${token.colorBorderSecondary}`,
                    }}
                >
                    <Button
                        type="text"
                        aria-label={collapsed ? 'Expand navigation' : 'Collapse navigation'}
                        icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
                        onClick={() => setCollapsed(!collapsed)}
                    />
                    <Title level={4} style={{ margin: 0, flex: 1, minWidth: 0 }} ellipsis>
                        {title}
                    </Title>
                    <Space size={8}>
                        <SunOutlined
                            style={{ color: mode === 'light' ? token.colorWarning : token.colorTextTertiary }}
                        />
                        <Switch
                            checked={mode === 'dark'}
                            onChange={toggle}
                            aria-label="Toggle dark mode"
                            checkedChildren={<MoonOutlined />}
                            unCheckedChildren={<SunOutlined />}
                        />
                        <MoonOutlined
                            style={{ color: mode === 'dark' ? token.colorPrimary : token.colorTextTertiary }}
                        />
                    </Space>
                </Header>
                <Content style={{ padding: screens.md ? 28 : 16, maxWidth: 1440, width: '100%', margin: '0 auto' }}>
                    {children}
                </Content>
            </Layout>
        </Layout>
    );
}

export default function AppLayout({ title, children }: { title: string; children: ReactNode }) {
    return (
        <ThemeShell>
            <Shell title={title}>{children}</Shell>
        </ThemeShell>
    );
}
