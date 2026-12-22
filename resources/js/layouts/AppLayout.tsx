import { Avatar } from '@heroui/react/avatar';
import { Button } from '@heroui/react/button';
import { Dropdown } from '@heroui/react/dropdown';
import { Label } from '@heroui/react/label';
import { Separator } from '@heroui/react/separator';
import { Tooltip } from '@heroui/react/tooltip';
import { router, usePage } from '@inertiajs/react';
import {
    Activity,
    BellRing,
    Boxes,
    Bug,
    Cable,
    Hash,
    LayoutDashboard,
    LogOut,
    Menu,
    Moon,
    Search,
    Sun,
    Users,
    Webhook,
    X,
} from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { LiveDot, LogoMark, RoleChip, useAuthUser } from '@/components/ui';
import ThemeShell, { useThemeMode } from './ThemeShell';

const nav = [
    { href: '/', label: 'Overview', icon: LayoutDashboard, section: 'Monitor', adminOnly: false },
    { href: '/apps', label: 'Apps', icon: Boxes, section: 'Monitor', adminOnly: false },
    { href: '/connections', label: 'Connections', icon: Cable, section: 'Monitor', adminOnly: false },
    { href: '/channels', label: 'Channels', icon: Hash, section: 'Monitor', adminOnly: false },
    { href: '/metrics/history', label: 'Metrics', icon: Activity, section: 'Monitor', adminOnly: false },
    { href: '/alerts', label: 'Alerts', icon: BellRing, section: 'Monitor', adminOnly: false },
    { href: '/webhooks', label: 'Webhooks', icon: Webhook, section: 'Tools', adminOnly: false },
    { href: '/debug', label: 'Debug Console', icon: Bug, section: 'Tools', adminOnly: false },
    // Admin-only: hidden from viewers in the sidebar and quick-jump,
    // and blocked by the backend guard for direct visits.
    { href: '/users', label: 'Users', icon: Users, section: 'Admin', adminOnly: true },
];

interface SharedProps {
    name?: string;
    [key: string]: unknown;
}

/** Nav entries the current user may open (viewers never see Users). */
function useVisibleNav() {
    const user = useAuthUser();
    return nav.filter((item) => !item.adminOnly || user?.is_admin);
}

function Brand({ compactOnMobile = false }: { compactOnMobile?: boolean }) {
    return (
        <div className="flex min-w-0 items-center gap-2.5">
            <LogoMark />
            <span
                className={`truncate text-[17px] font-medium tracking-tight ${compactOnMobile ? 'hidden sm:inline' : ''}`}
            >
                Ponta Socket
            </span>
        </div>
    );
}

function SidebarContent({
    url,
    onNavigate,
    showBrand = false,
}: {
    url: string;
    onNavigate?: () => void;
    showBrand?: boolean;
}) {
    const visibleNav = useVisibleNav();
    const user = useAuthUser();
    const sections = [...new Set(visibleNav.map((item) => item.section))];
    const selected =
        visibleNav.find((item) => (item.href === '/' ? url === '/' : url.startsWith(item.href)))?.href ?? '/';

    return (
        <div className="flex h-full flex-col">
            {showBrand && (
                <div className="px-5 pt-5 pb-2">
                    <Brand />
                </div>
            )}

            <nav aria-label="Dashboard" className="flex-1 px-3 py-2">
                {sections.map((section, index) => (
                    <div key={section}>
                        <p
                            className={`px-4 pb-1.5 text-[11px] font-semibold tracking-[0.08em] text-muted uppercase ${
                                index === 0 ? 'pt-2' : 'pt-5'
                            }`}
                        >
                            {section}
                        </p>
                        <div className="space-y-0.5">
                            {visibleNav
                                .filter((item) => item.section === section)
                                .map((item) => (
                                    <NavItem
                                        key={item.href}
                                        {...item}
                                        active={selected === item.href}
                                        onNavigate={onNavigate}
                                    />
                                ))}
                        </div>
                    </div>
                ))}
            </nav>

            <div className="space-y-2 px-3 pb-4">
                {user && (
                    <div className="flex items-center gap-2.5 rounded-full bg-fill/50 px-4 py-2.5">
                        <div className="min-w-0 flex-1 leading-tight">
                            <div className="truncate text-[13px] font-medium">{user.name}</div>
                            <div className="truncate text-[11px] text-muted">
                                {user.is_admin ? 'Full access' : 'Read-only access'}
                            </div>
                        </div>
                        <RoleChip role={user.role} />
                    </div>
                )}
                <div className="flex items-center gap-2.5 rounded-full bg-fill/50 px-4 py-2.5">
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
            className={`group flex w-full items-center gap-3.5 rounded-full px-4 py-2.5 text-sm transition-colors duration-150 ${
                active
                    ? 'bg-accent-soft font-medium text-accent-soft-foreground'
                    : 'text-muted hover:bg-fill hover:text-foreground'
            }`}
        >
            <Icon className={`size-[18px] shrink-0 ${active ? 'text-accent' : 'opacity-70 group-hover:opacity-100'}`} />
            <span className="truncate">{label}</span>
        </button>
    );
}

/** Drive-style search pill in the header: quick-jump to any dashboard page. */
function QuickJump() {
    const [query, setQuery] = useState('');
    const [open, setOpen] = useState(false);
    const rootRef = useRef<HTMLDivElement>(null);

    const visibleNav = useVisibleNav();
    const results = useMemo(() => {
        const q = query.trim().toLowerCase();
        return q ? visibleNav.filter((item) => item.label.toLowerCase().includes(q)) : visibleNav;
    }, [query, visibleNav]);

    useEffect(() => {
        function onPointerDown(event: PointerEvent) {
            if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
        }
        document.addEventListener('pointerdown', onPointerDown);
        return () => document.removeEventListener('pointerdown', onPointerDown);
    }, []);

    function go(href: string) {
        setOpen(false);
        setQuery('');
        router.visit(href);
    }

    return (
        <div ref={rootRef} className="relative min-w-0 flex-1">
            <div
                className={`mr-auto flex h-11 w-full max-w-2xl items-center gap-2.5 rounded-full px-4 sm:h-12 sm:gap-3 sm:px-5 transition-colors ${
                    open ? 'bg-panel shadow-surface' : 'bg-fill/70 hover:bg-fill'
                }`}
            >
                <Search className="size-5 shrink-0 text-muted" />
                <input
                    value={query}
                    onChange={(event) => {
                        setQuery(event.target.value);
                        setOpen(true);
                    }}
                    onFocus={() => setOpen(true)}
                    onKeyDown={(event) => {
                        if (event.key === 'Enter' && results[0]) go(results[0].href);
                        if (event.key === 'Escape') {
                            setOpen(false);
                            setQuery('');
                        }
                    }}
                    placeholder="Jump to a page…"
                    aria-label="Jump to a page"
                    className="min-w-0 flex-1 bg-transparent text-[15px] outline-none placeholder:text-muted"
                />
                {query && (
                    <button
                        type="button"
                        aria-label="Clear search"
                        onClick={() => setQuery('')}
                        className="shrink-0 rounded-full p-1 text-muted transition-colors hover:bg-fill hover:text-foreground"
                    >
                        <X className="size-4" />
                    </button>
                )}
            </div>

            {open && (
                <div className="absolute top-full left-0 z-30 mt-2 w-full max-w-2xl overflow-hidden rounded-3xl bg-panel p-2 shadow-overlay">
                    {results.length === 0 ? (
                        <p className="px-4 py-3 text-sm text-muted">No page matches “{query}”.</p>
                    ) : (
                        results.map((item) => (
                            <button
                                key={item.href}
                                type="button"
                                onClick={() => go(item.href)}
                                className="flex w-full items-center gap-3.5 rounded-full px-4 py-2.5 text-left text-sm transition-colors hover:bg-fill"
                            >
                                <item.icon className="size-[18px] shrink-0 text-muted" />
                                <span className="truncate">{item.label}</span>
                            </button>
                        ))
                    )}
                </div>
            )}
        </div>
    );
}

function Shell({ title, children }: { title: string; children: ReactNode }) {
    const page = usePage<SharedProps>();
    const user = useAuthUser();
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
        <div className="flex h-dvh flex-col bg-shell text-foreground">
            {/* Header — same shell surface as the sidebar, no dividing border */}
            <header className="flex h-16 shrink-0 items-center gap-3 px-3 sm:px-4">
                <div className="flex shrink-0 items-center gap-1 lg:w-[260px] lg:pl-2">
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
                    <Brand compactOnMobile />
                </div>

                <QuickJump />

                <div className="ml-auto flex shrink-0 items-center gap-1 sm:ml-0">
                    <span className="mr-1 hidden items-center gap-2 rounded-full bg-fill/70 px-3 py-1.5 md:inline-flex">
                        <LiveDot />
                        <span className="text-[11px] font-medium text-muted">Live</span>
                    </span>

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
                            <span className="hidden max-w-36 truncate text-sm font-medium md:block">{user?.name}</span>
                        </Button>
                        <Dropdown.Popover placement="bottom end">
                            <Dropdown.Menu onAction={(key) => key === 'logout' && router.post('/logout')}>
                                <Dropdown.Item id="account" textValue={user?.email ?? 'Account'} isDisabled>
                                    <div className="flex flex-col gap-1">
                                        <Label>{user?.name}</Label>
                                        <span className="text-xs text-muted">{user?.email}</span>
                                        {user && (
                                            <span className="mt-0.5 inline-flex">
                                                <RoleChip role={user.role} />
                                            </span>
                                        )}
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

            <div className="flex min-h-0 flex-1">
                {/* Desktop sidebar — flows into the shell background */}
                <aside className="hidden w-[276px] shrink-0 lg:block">
                    <SidebarContent url={page.url} />
                </aside>

                {/* Content panel — one rounded surface inset from the shell,
                    like Google Drive; scrolls independently of header/sidebar */}
                <main className="min-w-0 flex-1 px-2 pb-2 sm:pr-3 sm:pb-3 lg:pl-0">
                    <div className="content-panel h-full overflow-y-auto rounded-[28px] bg-panel">
                        <div className="page-enter mx-auto w-full max-w-[1440px] px-4 py-5 sm:px-6 sm:py-6 lg:px-8">
                            <h1 className="mb-5 text-[22px] font-medium tracking-tight">{title}</h1>
                            {children}
                        </div>
                    </div>
                </main>
            </div>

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
                    className={`absolute inset-y-0 left-0 w-72 rounded-r-[28px] bg-shell shadow-overlay transition-transform duration-250 ease-out ${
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
                    <SidebarContent url={page.url} onNavigate={() => setMobileOpen(false)} showBrand />
                </aside>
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
