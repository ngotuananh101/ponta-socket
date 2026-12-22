import { Card } from '@heroui/react/card';
import { Chip } from '@heroui/react/chip';
import { router } from '@inertiajs/react';
import { ArrowDown, ArrowUp, Cable, Clock3, Hash, Webhook } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { LiveDot, PanelCard, TableEmpty } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { MetricPoint, MetricsCurrent } from '@/types';

interface Props {
    range: string;
    points: MetricPoint[];
    current: MetricsCurrent;
    sampleIntervalSec: number;
    retentionDays: number;
}

const RANGES = [
    { key: '1h', label: '1h' },
    { key: '24h', label: '24h' },
    { key: '7d', label: '7d' },
    { key: '30d', label: '30d' },
] as const;

interface Series {
    key: keyof Omit<MetricPoint, 'time'>;
    label: string;
    color: string;
}

function formatValue(value: number): string {
    if (value >= 1000) return value.toLocaleString(undefined, { maximumFractionDigits: 0 });
    if (Number.isInteger(value)) return value.toLocaleString();
    return value.toFixed(value < 10 ? 2 : 1).replace(/\.?0+$/, '');
}

function formatTime(iso: string, range: string): string {
    const date = new Date(iso);
    if (range === '1h' || range === '24h') {
        return date.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });
    }
    if (range === '7d') {
        return date.toLocaleDateString(undefined, { weekday: 'short', hour: '2-digit' });
    }
    return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
}

function formatUptime(sec: number): string {
    if (sec < 60) return `${sec}s`;
    if (sec < 3600) return `${Math.floor(sec / 60)}m`;
    if (sec < 86400) return `${Math.floor(sec / 3600)}h ${Math.floor((sec % 3600) / 60)}m`;
    return `${Math.floor(sec / 86400)}d ${Math.floor((sec % 86400) / 3600)}h`;
}

/** Hand-drawn SVG line chart in the dashboard style (no chart library). */
function HistoryChart({
    title,
    description,
    points,
    series,
    range,
    unit,
}: {
    title: string;
    description: string;
    points: MetricPoint[];
    series: Series[];
    range: string;
    unit?: string;
}) {
    const [hover, setHover] = useState<number | null>(null);
    const wrapRef = useRef<HTMLDivElement>(null);

    const width = 720;
    const height = 210;
    const pad = { left: 46, right: 14, top: 14, bottom: 28 };
    const innerW = width - pad.left - pad.right;
    const innerH = height - pad.top - pad.bottom;

    const { max, coords } = useMemo(() => {
        let peak = 0;
        for (const point of points) {
            for (const s of series) peak = Math.max(peak, point[s.key]);
        }
        const ceiling = peak > 0 ? peak * 1.15 : 1;
        const bySeries = series.map((s) =>
            points.map((point, i) => {
                const x = pad.left + (points.length === 1 ? innerW / 2 : (i / (points.length - 1)) * innerW);
                const y = pad.top + innerH - (point[s.key] / ceiling) * innerH;
                return [x, y] as const;
            }),
        );
        return { max: ceiling, coords: bySeries };
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [points, series]);

    const peak = Math.max(0, ...points.flatMap((point) => series.map((s) => point[s.key])));
    const gridLines = [0, 0.25, 0.5, 0.75, 1];
    const xTicks = [0, 0.33, 0.66, 1].map((f) => Math.min(points.length - 1, Math.round(f * (points.length - 1))));

    function onMove(event: React.MouseEvent) {
        const rect = wrapRef.current?.getBoundingClientRect();
        if (!rect || points.length === 0) return;
        const ratio = (event.clientX - rect.left) / rect.width;
        const x = ratio * width;
        const index = Math.round(((x - pad.left) / innerW) * (points.length - 1));
        setHover(Math.max(0, Math.min(points.length - 1, index)));
    }

    const hoverPoint = hover !== null ? points[hover] : null;

    return (
        <PanelCard
            title={title}
            description={description}
            flat
            actions={
                <span className="flex items-center gap-3">
                    {series.map((s) => (
                        <span key={s.key} className="inline-flex items-center gap-1.5 text-xs text-muted">
                            <span className="size-2 rounded-full" style={{ background: s.color }} aria-hidden />
                            {s.label}
                        </span>
                    ))}
                    <Chip size="sm" variant="soft">
                        <Chip.Label className="tabular-nums">
                            peak {formatValue(peak)}
                            {unit ?? ''}
                        </Chip.Label>
                    </Chip>
                </span>
            }
        >
            <div
                ref={wrapRef}
                className="relative"
                onMouseMove={onMove}
                onMouseLeave={() => setHover(null)}
                role="img"
                aria-label={`${title} history chart, peak ${formatValue(peak)}${unit ?? ''}`}
            >
                <svg viewBox={`0 0 ${width} ${height}`} className="w-full" preserveAspectRatio="none" aria-hidden>
                    {gridLines.map((f) => {
                        const y = pad.top + innerH - f * innerH;
                        return (
                            <g key={f}>
                                <line
                                    x1={pad.left}
                                    x2={width - pad.right}
                                    y1={y}
                                    y2={y}
                                    stroke="var(--separator)"
                                    strokeWidth="1"
                                    strokeDasharray={f === 0 ? undefined : '3 4'}
                                />
                                <text x={pad.left - 8} y={y + 4} textAnchor="end" fontSize="11" fill="var(--muted)">
                                    {formatValue(max * f)}
                                </text>
                            </g>
                        );
                    })}
                    {xTicks.map((index) => (
                        <text
                            key={index}
                            x={coords[0]?.[index]?.[0] ?? pad.left}
                            y={height - 8}
                            textAnchor="middle"
                            fontSize="11"
                            fill="var(--muted)"
                        >
                            {points[index] ? formatTime(points[index].time, range) : ''}
                        </text>
                    ))}
                    {series.map((s, si) => {
                        const line = coords[si].map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(' ');
                        const area = `${pad.left},${pad.top + innerH} ${line} ${width - pad.right},${pad.top + innerH}`;
                        return (
                            <g key={s.key}>
                                {series.length === 1 && points.length > 1 && (
                                    <polygon
                                        points={area}
                                        fill={`color-mix(in oklab, ${s.color} 13%, transparent)`}
                                    />
                                )}
                                <polyline
                                    points={line}
                                    fill="none"
                                    stroke={s.color}
                                    strokeWidth="2"
                                    strokeLinejoin="round"
                                    strokeLinecap="round"
                                    vectorEffect="non-scaling-stroke"
                                />
                            </g>
                        );
                    })}
                    {hover !== null &&
                        series.map((s, si) => {
                            const coord = coords[si][hover];
                            if (!coord) return null;
                            return (
                                <circle
                                    key={s.key}
                                    cx={coord[0]}
                                    cy={coord[1]}
                                    r="3.5"
                                    fill={s.color}
                                    stroke="var(--panel)"
                                    strokeWidth="1.5"
                                />
                            );
                        })}
                    {hover !== null && coords[0]?.[hover] && (
                        <line
                            x1={coords[0][hover][0]}
                            x2={coords[0][hover][0]}
                            y1={pad.top}
                            y2={pad.top + innerH}
                            stroke="var(--muted)"
                            strokeWidth="1"
                            strokeDasharray="3 3"
                            opacity="0.6"
                        />
                    )}
                </svg>
                {hoverPoint && hover !== null && (
                    <div
                        className="pointer-events-none absolute top-2 z-10 -translate-x-1/2 rounded-2xl bg-panel px-3 py-2 shadow-overlay"
                        style={{
                            left: `${Math.max(12, Math.min(88, ((coords[0]?.[hover]?.[0] ?? 0) / width) * 100))}%`,
                        }}
                    >
                        <div className="text-[11px] whitespace-nowrap text-muted">
                            {new Date(hoverPoint.time).toLocaleString()}
                        </div>
                        {series.map((s) => (
                            <div key={s.key} className="flex items-center gap-1.5 text-xs whitespace-nowrap">
                                <span className="size-2 rounded-full" style={{ background: s.color }} aria-hidden />
                                <span className="text-muted">{s.label}</span>
                                <span className="font-medium tabular-nums">
                                    {formatValue(hoverPoint[s.key])}
                                    {unit ?? ''}
                                </span>
                            </div>
                        ))}
                    </div>
                )}
            </div>
        </PanelCard>
    );
}

export default function MetricsIndex({ range, points, current, sampleIntervalSec, retentionDays }: Props) {
    useEffect(() => {
        const seconds = Math.max(10, Math.min(60, sampleIntervalSec || 30));
        const id = setInterval(() => router.reload({ only: ['points', 'current'] }), seconds * 1000);
        return () => clearInterval(id);
    }, [sampleIntervalSec]);

    const stats: { label: string; value: string; sub: string; icon: ReactNode }[] = [
        {
            label: 'Live connections',
            value: current.connections.toLocaleString(),
            sub: 'sockets connected now',
            icon: <Cable className="size-[18px]" />,
        },
        {
            label: 'Active channels',
            value: current.channels.toLocaleString(),
            sub: 'occupied channels',
            icon: <Hash className="size-[18px]" />,
        },
        {
            label: 'Messages in',
            value: current.messages_in.toLocaleString(),
            sub: 'since server start',
            icon: <ArrowDown className="size-[18px]" />,
        },
        {
            label: 'Messages out',
            value: current.messages_out.toLocaleString(),
            sub: 'since server start',
            icon: <ArrowUp className="size-[18px]" />,
        },
        {
            label: 'Webhook failures',
            value: current.webhook_failed.toLocaleString(),
            sub: `${current.webhook_success.toLocaleString()} delivered`,
            icon: <Webhook className="size-[18px]" />,
        },
        {
            label: 'Uptime',
            value: formatUptime(current.uptime_sec),
            sub: 'current process',
            icon: <Clock3 className="size-[18px]" />,
        },
    ];

    return (
        <AppLayout title="Metrics">
            <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
                <p className="text-sm text-muted">
                    Historical samples every {sampleIntervalSec > 0 ? `${sampleIntervalSec}s` : '— (sampler disabled)'},
                    kept for {retentionDays} days. Gauges are bucket averages; message and webhook charts are
                    per-second rates.
                </p>
                <span className="inline-flex items-center gap-2 text-xs text-muted">
                    <LiveDot /> Auto-refresh
                </span>
            </div>

            <div className="mb-6 grid grid-cols-2 gap-3 sm:gap-4 md:grid-cols-3 xl:grid-cols-6">
                {stats.map((stat) => (
                    <Card
                        key={stat.label}
                        className="border border-separator/70 p-4 transition-transform duration-200 hover:-translate-y-0.5"
                    >
                        <span className="inline-flex size-9 items-center justify-center rounded-xl bg-accent-soft text-accent-soft-foreground">
                            {stat.icon}
                        </span>
                        <div className="mt-3 text-[26px] leading-none font-semibold tracking-tight tabular-nums">
                            {stat.value}
                        </div>
                        <div className="mt-1.5 text-[13px] font-medium">{stat.label}</div>
                        <div className="mt-0.5 text-xs text-muted">{stat.sub}</div>
                    </Card>
                ))}
            </div>

            <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
                <h2 className="text-[15px] font-semibold tracking-tight">History</h2>
                <div className="inline-flex rounded-full bg-fill/70 p-1" role="group" aria-label="History range">
                    {RANGES.map((r) => (
                        <button
                            key={r.key}
                            type="button"
                            aria-pressed={range === r.key}
                            onClick={() =>
                                router.get('/metrics/history', { range: r.key }, { preserveScroll: true })
                            }
                            className={`rounded-full px-4 py-1.5 text-sm transition-colors ${
                                range === r.key
                                    ? 'bg-accent font-medium text-accent-foreground shadow-surface'
                                    : 'text-muted hover:text-foreground'
                            }`}
                        >
                            {r.label}
                        </button>
                    ))}
                </div>
            </div>

            {points.length === 0 ? (
                <PanelCard title="No samples yet" flat>
                    <TableEmpty
                        message={
                            sampleIntervalSec > 0
                                ? `The sampler writes its first sample within ${Math.min(15, sampleIntervalSec)}s of startup, then every ${sampleIntervalSec}s. Charts will appear here once samples exist in this range.`
                                : 'Sampling is disabled (METRICS_SAMPLE_INTERVAL_SECONDS=0), so no history is being recorded.'
                        }
                    />
                </PanelCard>
            ) : (
                <div className="grid gap-8 xl:grid-cols-2">
                    <HistoryChart
                        title="Connections"
                        description="Live sockets, averaged per bucket"
                        points={points}
                        range={range}
                        series={[{ key: 'connections', label: 'Connections', color: 'var(--accent)' }]}
                    />
                    <HistoryChart
                        title="Channels"
                        description="Occupied channels, averaged per bucket"
                        points={points}
                        range={range}
                        series={[{ key: 'channels', label: 'Channels', color: 'oklch(0.65 0.13 200)' }]}
                    />
                    <HistoryChart
                        title="Message rate"
                        description="Messages in / out per second"
                        points={points}
                        range={range}
                        unit="/s"
                        series={[
                            { key: 'messages_in_rate', label: 'In', color: 'oklch(0.68 0.16 150)' },
                            { key: 'messages_out_rate', label: 'Out', color: 'var(--accent)' },
                        ]}
                    />
                    <HistoryChart
                        title="Webhook failures"
                        description="Failed webhook deliveries per second"
                        points={points}
                        range={range}
                        unit="/s"
                        series={[{ key: 'webhook_failed_rate', label: 'Failures', color: 'var(--danger)' }]}
                    />
                </div>
            )}
        </AppLayout>
    );
}
