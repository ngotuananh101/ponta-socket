import { Alert } from '@heroui/react/alert';
import { AlertDialog } from '@heroui/react/alert-dialog';
import { Button } from '@heroui/react/button';
import { Chip } from '@heroui/react/chip';
import { Description } from '@heroui/react/description';
import { Dropdown } from '@heroui/react/dropdown';
import { FieldError } from '@heroui/react/field-error';
import { Input } from '@heroui/react/input';
import { Label } from '@heroui/react/label';
import { ListBox } from '@heroui/react/list-box';
import { Modal } from '@heroui/react/modal';
import { NumberField } from '@heroui/react/number-field';
import { Select } from '@heroui/react/select';
import { Separator } from '@heroui/react/separator';
import { Spinner } from '@heroui/react/spinner';
import { Switch } from '@heroui/react/switch';
import { Table } from '@heroui/react/table';
import { TextField } from '@heroui/react/textfield';
import { router, useForm, usePage } from '@inertiajs/react';
import { BellRing, CheckCircle2, Ellipsis, Pause, Pencil, Play, Plus, Trash2, XCircle } from 'lucide-react';
import { useEffect, useState } from 'react';
import { PanelCard, ReadOnlyChip, TableEmpty, useIsAdmin } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { AlertEvent, AlertMetric, AlertOperator, AlertRule } from '@/types';

interface Props {
    rules: AlertRule[];
    events: AlertEvent[];
    [key: string]: unknown;
}

const METRICS: { key: AlertMetric; label: string; hint: string }[] = [
    { key: 'connections', label: 'Connections', hint: 'live sockets (gauge)' },
    { key: 'channels', label: 'Channels', hint: 'occupied channels (gauge)' },
    { key: 'messages_in_rate', label: 'Messages in rate', hint: 'per second over the window' },
    { key: 'messages_out_rate', label: 'Messages out rate', hint: 'per second over the window' },
    { key: 'webhook_failures', label: 'Webhook failures', hint: 'failed deliveries in the window' },
];

const OPERATORS: { key: AlertOperator; label: string }[] = [
    { key: 'gt', label: '> greater than' },
    { key: 'gte', label: '≥ at least' },
    { key: 'lt', label: '< less than' },
    { key: 'lte', label: '≤ at most' },
];

function metricLabel(metric: string): string {
    return METRICS.find((m) => m.key === metric)?.label ?? metric;
}

function operatorSymbol(operator: string): string {
    return { gt: '>', gte: '≥', lt: '<', lte: '≤' }[operator] ?? operator;
}

function formatValue(value: number | null): string {
    if (value === null || value === undefined) return '—';
    if (Number.isInteger(value)) return value.toLocaleString();
    return value.toFixed(value < 10 ? 2 : 1).replace(/\.?0+$/, '');
}

function formatDuration(seconds: number): string {
    if (seconds === 0) return 'instant';
    if (seconds < 60) return `${seconds}s`;
    if (seconds < 3600) return `${Math.round(seconds / 60)}m`;
    return `${(seconds / 3600).toFixed(1).replace(/\.0$/, '')}h`;
}

function StateChip({ rule }: { rule: AlertRule }) {
    if (!rule.enabled) {
        return (
            <Chip size="sm" variant="soft">
                <Chip.Label>Paused</Chip.Label>
            </Chip>
        );
    }
    return rule.state === 'firing' ? (
        <Chip color="danger" size="sm" variant="soft">
            <span className="size-1.5 animate-pulse rounded-full bg-danger" aria-hidden />
            <Chip.Label>Firing</Chip.Label>
        </Chip>
    ) : (
        <Chip color="success" size="sm" variant="soft">
            <span className="size-1.5 rounded-full bg-success" aria-hidden />
            <Chip.Label>OK</Chip.Label>
        </Chip>
    );
}

interface RuleFormData {
    name: string;
    metric: AlertMetric;
    operator: AlertOperator;
    threshold: number;
    window_seconds: number;
    cooldown_seconds: number;
    webhook_url: string;
    secret: string;
    clear_secret: boolean;
    enabled: boolean;
    [key: string]: string | number | boolean;
}

const emptyForm: RuleFormData = {
    name: '',
    metric: 'connections',
    operator: 'gt',
    threshold: 100,
    window_seconds: 0,
    cooldown_seconds: 900,
    webhook_url: '',
    secret: '',
    clear_secret: false,
    enabled: true,
};

export default function AlertsIndex({ rules, events }: Props) {
    const page = usePage<Props>();
    const status = page.flash?.status as string | undefined;
    const isAdmin = useIsAdmin();
    const [editing, setEditing] = useState<AlertRule | null>(null);
    const [showForm, setShowForm] = useState(false);
    const [deleting, setDeleting] = useState<AlertRule | null>(null);
    const form = useForm<RuleFormData>({ ...emptyForm });

    useEffect(() => {
        const id = setInterval(() => router.reload({ only: ['rules', 'events'] }), 30000);
        return () => clearInterval(id);
    }, []);

    const firing = rules.filter((rule) => rule.enabled && rule.state === 'firing').length;

    function startCreate() {
        setEditing(null);
        form.clearErrors();
        form.setData({ ...emptyForm });
        setShowForm(true);
    }

    function startEdit(rule: AlertRule) {
        setEditing(rule);
        form.clearErrors();
        form.setData({
            name: rule.name,
            metric: rule.metric,
            operator: rule.operator,
            threshold: rule.threshold,
            window_seconds: rule.window_seconds,
            cooldown_seconds: rule.cooldown_seconds,
            webhook_url: rule.webhook_url,
            secret: '',
            clear_secret: false,
            enabled: rule.enabled,
        });
        setShowForm(true);
    }

    function submit() {
        const done = { onSuccess: () => setShowForm(false) };
        if (editing) {
            form.put(`/alerts/${editing.id}`, done);
        } else {
            form.post('/alerts', done);
        }
    }

    const isGauge = form.data.metric === 'connections' || form.data.metric === 'channels';

    return (
        <AppLayout title="Alerts">
            {status && (
                <Alert status="success" className="mb-5">
                    <Alert.Indicator />
                    <Alert.Content>
                        <Alert.Title>{status}</Alert.Title>
                    </Alert.Content>
                </Alert>
            )}

            <div className="mb-5 flex flex-wrap items-end justify-between gap-3">
                <p className="max-w-2xl text-sm text-muted">
                    Rules are evaluated on every metrics sample. A rule sends one <em>firing</em> webhook when its
                    condition becomes true and one <em>resolved</em> webhook when it clears — no repeats while it stays
                    firing, and the cooldown limits how soon it can fire again.
                </p>
                {firing > 0 && (
                    <Chip color="danger" size="sm" variant="soft">
                        <BellRing className="size-3.5" />
                        <Chip.Label>{firing} firing</Chip.Label>
                    </Chip>
                )}
            </div>

            <PanelCard
                title="Alert rules"
                description="Thresholds over connections, channels, message rate and webhook failures"
                flush
                flat
                actions={
                    isAdmin ? (
                        <Button size="sm" onPress={startCreate}>
                            <Plus className="size-4" />
                            New rule
                        </Button>
                    ) : (
                        <ReadOnlyChip />
                    )
                }
            >
                <Table className="flat-table">
                    <Table.ScrollContainer>
                        <Table.Content aria-label="Alert rules" className="min-w-[860px]">
                            <Table.Header>
                                <Table.Column isRowHeader>Rule</Table.Column>
                                <Table.Column>Condition</Table.Column>
                                <Table.Column className="text-right">Last value</Table.Column>
                                <Table.Column>State</Table.Column>
                                <Table.Column>Webhook</Table.Column>
                                {isAdmin && <Table.Column className="text-right">Actions</Table.Column>}
                            </Table.Header>
                            <Table.Body
                                renderEmptyState={() => (
                                    <TableEmpty
                                        message={
                                            isAdmin
                                                ? 'No alert rules yet. Create one to get a webhook when a threshold is crossed.'
                                                : 'No alert rules yet.'
                                        }
                                    />
                                )}
                            >
                                {rules.map((rule) => (
                                    <Table.Row key={rule.id} id={rule.id}>
                                        <Table.Cell>
                                            <div className="font-medium">{rule.name}</div>
                                            <div className="text-xs text-muted">
                                                window {formatDuration(rule.window_seconds)} · cooldown{' '}
                                                {formatDuration(rule.cooldown_seconds)}
                                                {rule.has_secret ? ' · signed' : ''}
                                            </div>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <span className="whitespace-nowrap">
                                                {metricLabel(rule.metric)}{' '}
                                                <span className="font-medium">
                                                    {operatorSymbol(rule.operator)} {formatValue(rule.threshold)}
                                                </span>
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell className="text-right tabular-nums">
                                            {formatValue(rule.last_value)}
                                        </Table.Cell>
                                        <Table.Cell>
                                            <StateChip rule={rule} />
                                            {rule.state === 'firing' && rule.last_fired_at && (
                                                <span className="mt-1 block text-xs text-muted">
                                                    since {new Date(rule.last_fired_at).toLocaleString()}
                                                </span>
                                            )}
                                        </Table.Cell>
                                        <Table.Cell>
                                            <code className="block max-w-56 truncate font-mono text-xs text-muted">
                                                {rule.webhook_url}
                                            </code>
                                        </Table.Cell>
                                        {isAdmin && (
                                            <Table.Cell className="text-right">
                                                <Dropdown>
                                                    <Button
                                                        isIconOnly
                                                        aria-label={`Actions for ${rule.name}`}
                                                        size="sm"
                                                        variant="ghost"
                                                    >
                                                        <Ellipsis className="size-4" />
                                                    </Button>
                                                    <Dropdown.Popover placement="bottom end">
                                                        <Dropdown.Menu
                                                            onAction={(key) => {
                                                                if (key === 'edit') startEdit(rule);
                                                                if (key === 'toggle')
                                                                    router.post(`/alerts/${rule.id}/toggle`);
                                                                if (key === 'delete') setDeleting(rule);
                                                            }}
                                                        >
                                                            <Dropdown.Item id="edit" textValue="Edit">
                                                                <Pencil className="size-4 shrink-0 text-muted" />
                                                                <Label>Edit</Label>
                                                            </Dropdown.Item>
                                                            <Dropdown.Item
                                                                id="toggle"
                                                                textValue={rule.enabled ? 'Pause' : 'Resume'}
                                                            >
                                                                {rule.enabled ? (
                                                                    <Pause className="size-4 shrink-0 text-muted" />
                                                                ) : (
                                                                    <Play className="size-4 shrink-0 text-muted" />
                                                                )}
                                                                <Label>{rule.enabled ? 'Pause' : 'Resume'}</Label>
                                                            </Dropdown.Item>
                                                            <Separator />
                                                            <Dropdown.Item
                                                                id="delete"
                                                                textValue="Delete"
                                                                variant="danger"
                                                            >
                                                                <Trash2 className="size-4 shrink-0 text-danger" />
                                                                <Label>Delete</Label>
                                                            </Dropdown.Item>
                                                        </Dropdown.Menu>
                                                    </Dropdown.Popover>
                                                </Dropdown>
                                            </Table.Cell>
                                        )}
                                    </Table.Row>
                                ))}
                            </Table.Body>
                        </Table.Content>
                    </Table.ScrollContainer>
                </Table>
            </PanelCard>

            <div className="mt-10">
                <PanelCard
                    title="Alert history"
                    description="Firing and resolved transitions with webhook delivery outcome"
                    flush
                    flat
                >
                    <Table className="flat-table">
                        <Table.ScrollContainer>
                            <Table.Content aria-label="Alert history" className="min-w-[760px]">
                                <Table.Header>
                                    <Table.Column isRowHeader>Rule</Table.Column>
                                    <Table.Column>Status</Table.Column>
                                    <Table.Column className="text-right">Value / threshold</Table.Column>
                                    <Table.Column>Delivery</Table.Column>
                                    <Table.Column>Time</Table.Column>
                                </Table.Header>
                                <Table.Body
                                    renderEmptyState={() => (
                                        <TableEmpty message="No alert events yet. Transitions will appear here." />
                                    )}
                                >
                                    {events.map((event) => (
                                        <Table.Row key={event.id} id={event.id}>
                                            <Table.Cell>
                                                <div className="font-medium">{event.rule_name}</div>
                                                <div className="text-xs text-muted">{metricLabel(event.metric)}</div>
                                            </Table.Cell>
                                            <Table.Cell>
                                                {event.status === 'firing' ? (
                                                    <Chip color="danger" size="sm" variant="soft">
                                                        <BellRing className="size-3.5" />
                                                        <Chip.Label>firing</Chip.Label>
                                                    </Chip>
                                                ) : (
                                                    <Chip color="success" size="sm" variant="soft">
                                                        <CheckCircle2 className="size-3.5" />
                                                        <Chip.Label>resolved</Chip.Label>
                                                    </Chip>
                                                )}
                                            </Table.Cell>
                                            <Table.Cell className="text-right tabular-nums whitespace-nowrap">
                                                {formatValue(event.value)}
                                                <span className="text-muted"> / {formatValue(event.threshold)}</span>
                                            </Table.Cell>
                                            <Table.Cell>
                                                {event.delivery === 'success' ? (
                                                    <span className="inline-flex items-center gap-1.5 text-sm">
                                                        <CheckCircle2 className="size-4 text-success" />
                                                        <span className="tabular-nums">
                                                            HTTP {event.http_status}
                                                            {event.attempts > 1 ? ` · ${event.attempts} attempts` : ''}
                                                        </span>
                                                    </span>
                                                ) : (
                                                    <span className="inline-flex max-w-64 items-center gap-1.5 text-sm">
                                                        <XCircle className="size-4 shrink-0 text-danger" />
                                                        <span className="truncate" title={event.error}>
                                                            {event.error || 'failed'}
                                                        </span>
                                                    </span>
                                                )}
                                            </Table.Cell>
                                            <Table.Cell>
                                                <span className="tabular-nums whitespace-nowrap">
                                                    {new Date(event.created_at).toLocaleString()}
                                                </span>
                                            </Table.Cell>
                                        </Table.Row>
                                    ))}
                                </Table.Body>
                            </Table.Content>
                        </Table.ScrollContainer>
                    </Table>
                </PanelCard>
            </div>

            {/* Create / edit (admin only; the backend enforces it too) */}
            <Modal.Backdrop isOpen={showForm} onOpenChange={setShowForm}>
                <Modal.Container placement="center">
                    <Modal.Dialog className="sm:max-w-[560px]">
                        <Modal.CloseTrigger />
                        <form
                            onSubmit={(event) => {
                                event.preventDefault();
                                submit();
                            }}
                        >
                            <Modal.Header>
                                <Modal.Heading>{editing ? `Edit ${editing.name}` : 'Create alert rule'}</Modal.Heading>
                                <p className="text-sm text-muted">
                                    Sends a JSON webhook on firing and on resolved. With a secret, the body is signed
                                    HMAC-SHA256 in the X-Ponta-Signature header.
                                </p>
                            </Modal.Header>
                            <Modal.Body className="thin-scroll max-h-[74vh] space-y-4 overflow-y-auto">
                                <TextField
                                    fullWidth
                                    isInvalid={Boolean(form.errors.name)}
                                    isRequired
                                    name="name"
                                    value={form.data.name}
                                    onChange={(value) => form.setData('name', value)}
                                >
                                    <Label>Name</Label>
                                    <Input placeholder="High connections" />
                                    {form.errors.name && <FieldError>{form.errors.name}</FieldError>}
                                </TextField>
                                <div className="grid gap-4 sm:grid-cols-3">
                                    <Select
                                        fullWidth
                                        isInvalid={Boolean(form.errors.metric)}
                                        name="metric"
                                        value={form.data.metric}
                                        onChange={(value) =>
                                            form.setData('metric', (value as AlertMetric) ?? 'connections')
                                        }
                                    >
                                        <Label>Metric</Label>
                                        <Select.Trigger>
                                            <Select.Value />
                                            <Select.Indicator />
                                        </Select.Trigger>
                                        {form.errors.metric && <FieldError>{form.errors.metric}</FieldError>}
                                        <Select.Popover>
                                            <ListBox>
                                                {METRICS.map((metric) => (
                                                    <ListBox.Item
                                                        key={metric.key}
                                                        id={metric.key}
                                                        textValue={metric.label}
                                                    >
                                                        <span className="font-medium">{metric.label}</span>
                                                        <span className="ml-2 text-xs text-muted">{metric.hint}</span>
                                                        <ListBox.ItemIndicator />
                                                    </ListBox.Item>
                                                ))}
                                            </ListBox>
                                        </Select.Popover>
                                    </Select>
                                    <Select
                                        fullWidth
                                        isInvalid={Boolean(form.errors.operator)}
                                        name="operator"
                                        value={form.data.operator}
                                        onChange={(value) => form.setData('operator', (value as AlertOperator) ?? 'gt')}
                                    >
                                        <Label>Operator</Label>
                                        <Select.Trigger>
                                            <Select.Value />
                                            <Select.Indicator />
                                        </Select.Trigger>
                                        {form.errors.operator && <FieldError>{form.errors.operator}</FieldError>}
                                        <Select.Popover>
                                            <ListBox>
                                                {OPERATORS.map((operator) => (
                                                    <ListBox.Item
                                                        key={operator.key}
                                                        id={operator.key}
                                                        textValue={operator.label}
                                                    >
                                                        {operator.label}
                                                        <ListBox.ItemIndicator />
                                                    </ListBox.Item>
                                                ))}
                                            </ListBox>
                                        </Select.Popover>
                                    </Select>
                                    <NumberField
                                        fullWidth
                                        minValue={0}
                                        name="threshold"
                                        value={form.data.threshold}
                                        onChange={(value) => form.setData('threshold', value ?? 0)}
                                    >
                                        <Label>Threshold</Label>
                                        <NumberField.Group>
                                            <NumberField.DecrementButton />
                                            <NumberField.Input className="w-full tabular-nums" />
                                            <NumberField.IncrementButton />
                                        </NumberField.Group>
                                        {form.errors.threshold && <FieldError>{form.errors.threshold}</FieldError>}
                                    </NumberField>
                                </div>
                                <div className="grid gap-4 sm:grid-cols-2">
                                    <NumberField
                                        fullWidth
                                        minValue={0}
                                        maxValue={86400}
                                        name="window_seconds"
                                        value={form.data.window_seconds}
                                        onChange={(value) => form.setData('window_seconds', value ?? 0)}
                                    >
                                        <Label>Evaluation window (seconds)</Label>
                                        <NumberField.Group>
                                            <NumberField.DecrementButton />
                                            <NumberField.Input className="w-full tabular-nums" />
                                            <NumberField.IncrementButton />
                                        </NumberField.Group>
                                        <Description>
                                            {isGauge
                                                ? '0 = latest sample; otherwise the condition must hold for the whole window'
                                                : 'Measured over this window (0 becomes 300)'}
                                        </Description>
                                        {form.errors.window_seconds && (
                                            <FieldError>{form.errors.window_seconds}</FieldError>
                                        )}
                                    </NumberField>
                                    <NumberField
                                        fullWidth
                                        minValue={0}
                                        maxValue={604800}
                                        name="cooldown_seconds"
                                        value={form.data.cooldown_seconds}
                                        onChange={(value) => form.setData('cooldown_seconds', value ?? 0)}
                                    >
                                        <Label>Cooldown (seconds)</Label>
                                        <NumberField.Group>
                                            <NumberField.DecrementButton />
                                            <NumberField.Input className="w-full tabular-nums" />
                                            <NumberField.IncrementButton />
                                        </NumberField.Group>
                                        <Description>Minimum time between firing notifications</Description>
                                        {form.errors.cooldown_seconds && (
                                            <FieldError>{form.errors.cooldown_seconds}</FieldError>
                                        )}
                                    </NumberField>
                                </div>
                                <TextField
                                    fullWidth
                                    isInvalid={Boolean(form.errors.webhook_url)}
                                    isRequired
                                    name="webhook_url"
                                    value={form.data.webhook_url}
                                    onChange={(value) => form.setData('webhook_url', value)}
                                >
                                    <Label>Webhook URL</Label>
                                    <Input className="font-mono" placeholder="https://example.com/hooks/alerts" />
                                    <Description>Private/loopback targets are allowed (self-hosted)</Description>
                                    {form.errors.webhook_url && <FieldError>{form.errors.webhook_url}</FieldError>}
                                </TextField>
                                <TextField
                                    fullWidth
                                    isInvalid={Boolean(form.errors.secret)}
                                    name="secret"
                                    type="password"
                                    value={form.data.secret}
                                    onChange={(value) => form.setData('secret', value)}
                                >
                                    <Label>Signing secret (optional)</Label>
                                    <Input
                                        autoComplete="new-password"
                                        placeholder={
                                            editing?.has_secret ? 'Unchanged — type to replace' : 'HMAC signing secret'
                                        }
                                    />
                                    {form.errors.secret && <FieldError>{form.errors.secret}</FieldError>}
                                </TextField>
                                {editing?.has_secret && (
                                    <div className="flex items-center justify-between rounded-xl border border-separator bg-surface-secondary/50 px-4 py-3">
                                        <div>
                                            <div className="text-sm font-medium">Clear signing secret</div>
                                            <div className="text-xs text-muted">Send future webhooks unsigned</div>
                                        </div>
                                        <Switch
                                            aria-label="Clear signing secret"
                                            isSelected={form.data.clear_secret}
                                            onChange={(selected) => form.setData('clear_secret', selected)}
                                        >
                                            <Switch.Content>
                                                <Switch.Control>
                                                    <Switch.Thumb />
                                                </Switch.Control>
                                                {form.data.clear_secret ? 'On' : 'Off'}
                                            </Switch.Content>
                                        </Switch>
                                    </div>
                                )}
                                <div className="flex items-center justify-between rounded-xl border border-separator bg-surface-secondary/50 px-4 py-3">
                                    <div>
                                        <div className="text-sm font-medium">Enabled</div>
                                        <div className="text-xs text-muted">Paused rules are not evaluated</div>
                                    </div>
                                    <Switch
                                        aria-label="Enabled"
                                        isSelected={form.data.enabled}
                                        onChange={(selected) => form.setData('enabled', selected)}
                                    >
                                        <Switch.Content>
                                            <Switch.Control>
                                                <Switch.Thumb />
                                            </Switch.Control>
                                            {form.data.enabled ? 'On' : 'Off'}
                                        </Switch.Content>
                                    </Switch>
                                </div>
                            </Modal.Body>
                            <Modal.Footer>
                                <Button slot="close" variant="tertiary">
                                    Cancel
                                </Button>
                                <Button isPending={form.processing} type="submit">
                                    {({ isPending }) => (
                                        <>
                                            {isPending ? <Spinner color="current" size="sm" /> : null}
                                            {editing ? 'Save changes' : 'Create rule'}
                                        </>
                                    )}
                                </Button>
                            </Modal.Footer>
                        </form>
                    </Modal.Dialog>
                </Modal.Container>
            </Modal.Backdrop>

            {/* Delete confirmation */}
            <AlertDialog.Backdrop isOpen={deleting !== null} onOpenChange={(open) => !open && setDeleting(null)}>
                <AlertDialog.Container>
                    <AlertDialog.Dialog className="sm:max-w-[420px]">
                        <AlertDialog.CloseTrigger />
                        <AlertDialog.Header>
                            <AlertDialog.Icon status="danger" />
                            <AlertDialog.Heading>Delete {deleting?.name}?</AlertDialog.Heading>
                        </AlertDialog.Header>
                        <AlertDialog.Body>
                            <p className="text-sm text-muted">
                                The rule stops being evaluated immediately. Its past events stay in the history. This
                                cannot be undone.
                            </p>
                        </AlertDialog.Body>
                        <AlertDialog.Footer>
                            <Button slot="close" variant="tertiary">
                                Cancel
                            </Button>
                            <Button
                                slot="close"
                                variant="danger"
                                onPress={() => {
                                    if (deleting) router.delete(`/alerts/${deleting.id}`);
                                }}
                            >
                                Delete
                            </Button>
                        </AlertDialog.Footer>
                    </AlertDialog.Dialog>
                </AlertDialog.Container>
            </AlertDialog.Backdrop>
        </AppLayout>
    );
}
