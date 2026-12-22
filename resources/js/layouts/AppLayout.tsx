import { Avatar } from '@heroui/react/avatar';
import { Button } from '@heroui/react/button';
import { Dropdown } from '@heroui/react/dropdown';
import { Label } from '@heroui/react/label';
import { Separator } from '@heroui/react/separator';
import { Tooltip } from '@heroui/react/tooltip';
import { router, usePage } from '@inertiajs/react';
import { Boxes, Bug, Cable, Hash, LayoutDashboard, LogOut, Menu, Moon, Sun, Webhook, X } from 'lucide-react';
import { useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { LiveDot, LogoMark } from '@/components/ui';
import ThemeShell, { useThemeMode } from './ThemeShell';

const nav = [
    { href: '/', label: 'Overview', icon: LayoutDashboard },
    { href: '/apps', label: 'Apps', icon: Boxes },
    { href: '/connections', label: 'Connections', icon: Cable },
    { href: '/channels', label: 'Channels', icon: Hash },
    { href: '/webhooks', label: 'Webhooks', icon: Webhook },
    { href: '/debug', label: 'Debug Console', icon: Bug },
];

interface SharedProps {
    name?: string;
    auth?: { user: { id: number; name: string; email: string } };
    [key: string]: unknown;
}

function SidebarContent({ url, onNavigate }: { url: string; onNavigate?: () => void }) {
    const selected = nav.find((item) => (item.href === '/' ? url === '/' : url.startsWith(item.href)))?.href ?? '/';

    return (
        <div className="flex h-full flex-col">
            <div className="flex items-center gap-3 px-5 pt-5 pb-4">
                <LogoMark />
                <div className="min-w-0">
                    <div className="truncate text-[15px] leading-tight font-semibold tracking-tight">Ponta Socket</div>
                    <div className="truncate text-xs text-muted">Pusher-compatible server</div>
                </div>
            </div>

            <nav aria-label="Dashboard" className="flex-1 space-y-1 px-3 py-2">
                <p className="px-2.5 pt-2 pb-1.5 text-[11px] font-semibold tracking-[0.08em] text-muted uppercase">
                    Monitor
                </p>
                {nav.slice(0, 4).map((item) => (
                    <NavItem key={item.href} {...item} active={selected === item.href} onNavigate={onNavigate} />
                ))}
                <p className="px-2.5 pt-4 pb-1.5 text-[11px] font-semibold tracking-[0.08em] text-muted uppercase">
                    Tools
                </p>
                {nav.slice(4).map((item) => (
                    <NavItem key={item.href} {...item} active={selected === item.href} onNavigate={onNavigate} />
                ))}
            </nav>

            <div className="px-5 py-4">
                <div className="flex items-center gap-2.5 rounded-xl border border-separator bg-surface-secondary/60 px-3 py-2.5">
                    <LiveDot />
                    <div className="min-w-0 leading-tight">
                        <div className="text-[13px] font-medium">Server live</div>
                        <div className="truncate text-[11px] text-muted">Accepting socket connections</div>
                    </div>
                </div>
            </div>
        </div>
    );
}

function NavItem({
    href,
    label,
    icon: Icon,
    active,
    onNavigate,
}: {
    href: string;
    label: string;
    icon: typeof LayoutDashboard;
    active: boolean;
    onNavigate?: () => void;
}) {
    return (
        <button
            type="button"
            aria-current={active ? 'page' : undefined}
            onClick={() => {
                onNavigate?.();
                router.visit(href);
            }}
            className={`group relative flex w-full items-center gap-3 rounded-xl px-3 py-2 text-sm transition-colors duration-150 ${
                active
                    ? 'bg-accent-soft font-medium text-accent-soft-foreground'
                    : 'text-muted hover:bg-fill hover:text-foreground'
            }`}
        >
            {active && (
                <span
                    aria-hidden
                    className="absolute top-1/2 left-0 h-5 w-[3px] -translate-y-1/2 rounded-full bg-accent"
                />
            )}
            <Icon className={`size-[18px] shrink-0 ${active ? 'text-accent' : 'opacity-70 group-hover:opacity-100'}`} />
            <span className="truncate">{label}</span>
        </button>
    );
}

function Shell({ title, children }: { title: string; children: ReactNode }) {
    const page = usePage<SharedProps>();
    const user = page.props.auth?.user;
    const { mode, toggle } = useThemeMode();
    const [mobileOpen, setMobileOpen] = useState(false);

    useEffect(() => {
        setMobileOpen(false);
    }, [page.url]);

    const initials = (user?.name ?? '?')
        .split(/\s+/)
        .slice(0, 2)
        .map((part) => part.slice(0, 1).toUpperCase())
        .join('');

    return (
        <div className="app-canvas min-h-screen bg-background text-foreground">
            {/* Desktop sidebar */}
            <aside className="fixed inset-y-0 left-0 z-30 hidden w-60 border-r border-separator bg-surface/70 backdrop-blur-xl lg:block">
                <SidebarContent url={page.url} />
            </aside>

            {/* Mobile drawer */}
            <div
                className={`fixed inset-0 z-40 lg:hidden ${mobileOpen ? '' : 'pointer-events-none'}`}
                aria-hidden={!mobileOpen}
            >
                <button
                    type="button"
                    aria-label="Close navigation"
                    tabIndex={mobileOpen ? 0 : -1}
                    onClick={() => setMobileOpen(false)}
                    className={`absolute inset-0 bg-black/50 backdrop-blur-[2px] transition-opacity duration-200 ${mobileOpen ? 'opacity-100' : 'opacity-0'}`}
                />
                <aside
                    className={`absolute inset-y-0 left-0 w-64 border-r border-separator bg-surface shadow-overlay transition-transform duration-250 ease-out ${
                        mobileOpen ? 'translate-x-0' : '-translate-x-full'
                    }`}
                >
                    <Button
                        isIconOnly
                        aria-label="Close navigation"
                        className="absolute top-4 right-3 z-10"
                        size="sm"
                        variant="ghost"
                        onPress={() => setMobileOpen(false)}
                    >
                        <X className="size-4" />
                    </Button>
                    <SidebarContent url={page.url} onNavigate={() => setMobileOpen(false)} />
                </aside>
            </div>

            <div className="lg:pl-60">
                <header className="sticky top-0 z-20 border-b border-separator bg-background/75 backdrop-blur-xl">
                    <div className="mx-auto flex h-14 w-full max-w-[1440px] items-center gap-2 px-4 sm:px-6 lg:px-8">
                        <Button
                            isIconOnly
                            aria-label="Open navigation"
                            className="lg:hidden"
                            size="sm"
                            variant="ghost"
                            onPress={() => setMobileOpen(true)}
                        >
                            <Menu className="size-5" />
                        </Button>
                        <div className="flex min-w-0 flex-1 items-center gap-3">
                            <h1 className="truncate text-[17px] font-semibold tracking-tight">{title}</h1>
                            <span className="hidden items-center gap-2 rounded-full border border-separator bg-surface px-2.5 py-1 sm:inline-flex">
                                <LiveDot />
                                <span className="text-[11px] font-medium text-muted">Live</span>
                            </span>
                        </div>

                        <Tooltip delay={300}>
                            <Button
                                isIconOnly
                                aria-label={mode === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
                                size="sm"
                                variant="ghost"
                                onPress={toggle}
                            >
                                {mode === 'dark' ? <Sun className="size-[18px]" /> : <Moon className="size-[18px]" />}
                            </Button>
                            <Tooltip.Content>{mode === 'dark' ? 'Light mode' : 'Dark mode'}</Tooltip.Content>
                        </Tooltip>

                        <Dropdown>
                            <Button aria-label="Account menu" className="gap-2.5 pr-2 pl-1.5" size="sm" variant="ghost">
                                <Avatar color="accent" size="sm">
                                    <Avatar.Fallback>{initials}</Avatar.Fallback>
                                </Avatar>
                                <span className="hidden max-w-36 truncate text-sm font-medium md:block">
                                    {user?.name}
                                </span>
                            </Button>
                            <Dropdown.Popover placement="bottom end">
                                <Dropdown.Menu onAction={(key) => key === 'logout' && router.post('/logout')}>
                                    <Dropdown.Item id="account" textValue={user?.email ?? 'Account'} isDisabled>
                                        <div className="flex flex-col">
                                            <Label>{user?.name}</Label>
                                            <span className="text-xs text-muted">{user?.email}</span>
                                        </div>
                                    </Dropdown.Item>
                                    <Separator />
                                    <Dropdown.Item id="logout" textValue="Log out" variant="danger">
                                        <LogOut className="size-4 shrink-0 text-danger" />
                                        <Label>Log out</Label>
                                    </Dropdown.Item>
                                </Dropdown.Menu>
                            </Dropdown.Popover>
                        </Dropdown>
                    </div>
                </header>

                <main className="page-enter mx-auto w-full max-w-[1440px] px-4 py-5 sm:px-6 sm:py-7 lg:px-8">
                    {children}
                </main>
            </div>
        </div>
    );
}

export default function AppLayout({ title, children }: { title: string; children: ReactNode }) {
    return (
        <ThemeShell>
            <Shell title={title}>{children}</Shell>
        </ThemeShell>
    );
}
