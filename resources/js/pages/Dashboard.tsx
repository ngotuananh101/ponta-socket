import { Card } from '@heroui/react/card';
import { Chip } from '@heroui/react/chip';
import { Table } from '@heroui/react/table';
import { router } from '@inertiajs/react';
import { ArrowDown, ArrowUp, Boxes, Cable, Clock3, Hash } from 'lucide-react';
import { useEffect, useRef } from 'react';
import type { ReactNode } from 'react';
import { EnabledChip, LiveDot, PanelCard, TableEmpty } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { AppStat, Overview } from '@/types';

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

/** Tiny hand-drawn SVG sparkline from the client-side polling history. */
function Sparkline({ points }: { points: number[] }) {
    const width = 96;
    const height = 28;
    const data = points.length >= 2 ? points : [points[0] ?? 0, points[0] ?? 0];
    const max = Math.max(...data);
    const min = Math.min(...data);
    const range = max - min || 1;
    const coords = data.map((value, i) => {
        const x = (i / (data.length - 1)) * (width - 4) + 2;
        const y = max === min ? height / 2 : height - 3 - ((value - min) / range) * (height - 8);
        return [x, y] as const;
    });
    const line = coords.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' ');
    const area = `2,${height} ${line} ${width - 2},${height}`;
    const [lastX, lastY] = coords[coords.length - 1];

    return (
        <svg aria-hidden className="h-7 w-24 shrink-0" viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none">
            <polygon points={area} fill="color-mix(in oklab, var(--live) 14%, transparent)" />
            <polyline
                points={line}
                fill="none"
                stroke="var(--live)"
                strokeWidth="1.8"
                strokeLinejoin="round"
                strokeLinecap="round"
            />
            <circle cx={lastX} cy={lastY} r="2.4" fill="var(--live)" />
        </svg>
    );
}

export default function Dashboard({ overview, apps }: Props) {
    const history = useRef<Record<string, number[]>>({});

    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['overview', 'apps'] }), 5000);
        return () => clearInterval(id);
    }, []);

    useEffect(() => {
        const sample: Record<string, number> = {
            apps: overview.apps,
            connections: overview.connections,
            channels: overview.channels,
            messages_in: overview.messages_in,
            messages_out: overview.messages_out,
        };
        for (const [key, value] of Object.entries(sample)) {
            const series = history.current[key] ?? [];
            if (series[series.length - 1] !== value || series.length < 2) {
                history.current[key] = [...series, value].slice(-30);
            }
        }
    }, [overview]);

    const stats: {
        key: string;
        label: string;
        value: string;
        sub: string;
        icon: ReactNode;
        spark?: boolean;
    }[] = [
        {
            key: 'apps',
            label: 'Apps',
            value: overview.apps.toLocaleString(),
            sub: 'registered socket apps',
            icon: <Boxes className="size-[18px]" />,
            spark: true,
        },
        {
            key: 'connections',
            label: 'Live connections',
            value: overview.connections.toLocaleString(),
            sub: 'sockets connected now',
            icon: <Cable className="size-[18px]" />,
            spark: true,
        },
        {
            key: 'channels',
            label: 'Active channels',
            value: overview.channels.toLocaleString(),
            sub: 'occupied channels',
            icon: <Hash className="size-[18px]" />,
            spark: true,
        },
        {
            key: 'messages_in',
            label: 'Messages in',
            value: overview.messages_in.toLocaleString(),
            sub: 'since server start',
            icon: <ArrowDown className="size-[18px]" />,
            spark: true,
        },
        {
            key: 'messages_out',
            label: 'Messages out',
            value: overview.messages_out.toLocaleString(),
            sub: 'since server start',
            icon: <ArrowUp className="size-[18px]" />,
            spark: true,
        },
        {
            key: 'uptime',
            label: 'Uptime',
            value: formatUptime(overview.uptime_sec),
            sub: 'current process',
            icon: <Clock3 className="size-[18px]" />,
        },
    ];

    return (
        <AppLayout title="Overview">
            <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
                <div>
                    <h2 className="text-xl font-semibold tracking-tight">Realtime at a glance</h2>
                    <p className="mt-1 text-sm text-muted">Live counters across every app on this server.</p>
                </div>
                <span className="inline-flex items-center gap-2 text-xs text-muted">
                    <LiveDot /> Auto-refresh every 5s
                </span>
            </div>

            <div className="mb-5 grid grid-cols-2 gap-3 sm:gap-4 md:grid-cols-3 xl:grid-cols-6">
                {stats.map((stat) => (
                    <Card
                        key={stat.key}
                        className="border border-border p-4 shadow-surface transition-transform duration-200 hover:-translate-y-0.5"
                    >
                        <div className="flex items-start justify-between gap-2">
                            <span className="inline-flex size-9 items-center justify-center rounded-xl bg-accent-soft text-accent-soft-foreground">
                                {stat.icon}
                            </span>
                            {stat.key === 'connections' && overview.connections > 0 && <LiveDot />}
                        </div>
                        <div className="mt-3 text-[26px] leading-none font-semibold tracking-tight tabular-nums">
                            {stat.value}
                        </div>
                        <div className="mt-1.5 text-[13px] font-medium">{stat.label}</div>
                        <div className="mt-0.5 flex items-end justify-between gap-2">
                            <span className="text-xs text-muted">{stat.sub}</span>
                        </div>
                        {stat.spark && (
                            <div className="mt-2 -mb-1">
                                <Sparkline points={history.current[stat.key] ?? []} />
                            </div>
                        )}
                    </Card>
                ))}
            </div>

            <PanelCard
                title="Apps"
                description="Traffic per socket app"
                flush
                actions={
                    <Chip size="sm" variant="soft">
                        <Chip.Label className="tabular-nums">{apps.length} total</Chip.Label>
                    </Chip>
                }
            >
                <Table>
                    <Table.ScrollContainer>
                        <Table.Content aria-label="Apps overview" className="min-w-[720px]">
                            <Table.Header>
                                <Table.Column isRowHeader>App</Table.Column>
                                <Table.Column>Status</Table.Column>
                                <Table.Column className="text-right">Connections</Table.Column>
                                <Table.Column className="text-right">Channels</Table.Column>
                                <Table.Column className="text-right">Messages in / out</Table.Column>
                            </Table.Header>
                            <Table.Body
                                renderEmptyState={() => <TableEmpty message="No apps yet. Create one under Apps." />}
                            >
                                {apps.map((app) => (
                                    <Table.Row key={app.id} id={app.id}>
                                        <Table.Cell>
                                            <div className="font-medium">{app.name}</div>
                                            <code className="font-mono text-xs text-muted">{app.app_id}</code>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <EnabledChip enabled={app.enabled} />
                                        </Table.Cell>
                                        <Table.Cell className="text-right tabular-nums">
                                            {app.connections.toLocaleString()}
                                        </Table.Cell>
                                        <Table.Cell className="text-right tabular-nums">
                                            {app.channels.toLocaleString()}
                                        </Table.Cell>
                                        <Table.Cell className="text-right tabular-nums">
                                            {app.messages_in.toLocaleString()}
                                            <span className="text-muted"> / </span>
                                            {app.messages_out.toLocaleString()}
                                        </Table.Cell>
                                    </Table.Row>
                                ))}
                            </Table.Body>
                        </Table.Content>
                    </Table.ScrollContainer>
                </Table>
            </PanelCard>
        </AppLayout>
    );
}
