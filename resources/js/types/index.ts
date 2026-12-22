export interface SocketApp {
    id: number;
    app_id: string;
    key: string;
    name: string;
    allowed_origins: string[];
    enabled: boolean;
    max_connections: number;
    max_channels_per_connection: number;
    max_message_size: number;
    webhook_url: string;
    webhook_events: string[];
    created_at: string;
    updated_at: string;
}

export interface AppStat extends SocketApp {
    connections: number;
    channels: number;
    messages_in: number;
    messages_out: number;
}

export interface Overview {
    apps: number;
    connections: number;
    channels: number;
    messages_in: number;
    messages_out: number;
    uptime_sec: number;
}

/** One downsampled bucket of the Metrics history series. */
export interface MetricPoint {
    time: string;
    connections: number;
    channels: number;
    apps: number;
    messages_in_rate: number;
    messages_out_rate: number;
    webhook_failed_rate: number;
}

/** Live counters shown at the top of the Metrics page. */
export interface MetricsCurrent {
    connections: number;
    channels: number;
    messages_in: number;
    messages_out: number;
    webhook_success: number;
    webhook_failed: number;
    uptime_sec: number;
}

export type AlertMetric = 'connections' | 'channels' | 'messages_in_rate' | 'messages_out_rate' | 'webhook_failures';

export type AlertOperator = 'gt' | 'gte' | 'lt' | 'lte';

/** One alert rule row (the signing secret itself is never sent). */
export interface AlertRule {
    id: number;
    name: string;
    metric: AlertMetric;
    operator: AlertOperator;
    threshold: number;
    window_seconds: number;
    cooldown_seconds: number;
    webhook_url: string;
    has_secret: boolean;
    enabled: boolean;
    state: 'ok' | 'firing';
    last_value: number | null;
    last_fired_at: string | null;
    last_resolved_at: string | null;
    created_at: string;
    updated_at: string;
}

/** One firing/resolved transition with its webhook delivery outcome. */
export interface AlertEvent {
    id: number;
    alert_rule_id: number | null;
    rule_name: string;
    metric: AlertMetric;
    status: 'firing' | 'resolved';
    value: number;
    threshold: number;
    webhook_url: string;
    delivery: 'success' | 'failed';
    http_status: number;
    attempts: number;
    error: string;
    created_at: string;
}

export interface ConnectionInfo {
    socket_id: string;
    app_id: string;
    user_id?: string;
    ip: string;
    user_agent: string;
    connected_at: string;
    channels: string[];
}

export interface ChannelInfo {
    app_id: string;
    name: string;
    type: string;
    subscription_count: number;
    user_count?: number;
    users?: string[];
}

export interface EventRecord {
    time: string;
    app_id: string;
    channel: string;
    event: string;
    source: string;
    data: string;
}

export const WEBHOOK_EVENTS = [
    'channel_occupied',
    'channel_vacated',
    'member_added',
    'member_removed',
    'client_event',
    'cache_miss',
] as const;

export interface WebhookDelivery {
    id: number;
    socket_app_id: number | null;
    app_id: string;
    app_name: string;
    url: string;
    events: string[];
    payload: string;
    status: 'success' | 'failed';
    http_status: number;
    attempts: number;
    error: string;
    created_at: string;
    updated_at: string;
}

export interface CreatedApp {
    name: string;
    app_id: string;
    key: string;
    secret: string;
}

export type Role = 'admin' | 'viewer';

/** The signed-in dashboard user, shared on every Inertia page. */
export interface AuthUser {
    id: number;
    name: string;
    email: string;
    role: Role;
    is_admin: boolean;
}

/** One row of the admin Users page. */
export interface DashboardUser {
    id: number;
    name: string;
    email: string;
    role: Role;
    created_at: string;
}
