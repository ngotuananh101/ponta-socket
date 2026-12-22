import { Alert } from '@heroui/react/alert';
import { AlertDialog } from '@heroui/react/alert-dialog';
import { Button } from '@heroui/react/button';
import { Checkbox } from '@heroui/react/checkbox';
import { CheckboxGroup } from '@heroui/react/checkbox-group';
import { Chip } from '@heroui/react/chip';
import { Description } from '@heroui/react/description';
import { Dropdown } from '@heroui/react/dropdown';
import { FieldError } from '@heroui/react/field-error';
import { Input } from '@heroui/react/input';
import { Label } from '@heroui/react/label';
import { Modal } from '@heroui/react/modal';
import { NumberField } from '@heroui/react/number-field';
import { Separator } from '@heroui/react/separator';
import { Spinner } from '@heroui/react/spinner';
import { Switch } from '@heroui/react/switch';
import { Table } from '@heroui/react/table';
import { TextField } from '@heroui/react/textfield';
import { router, useForm, usePage } from '@inertiajs/react';
import { Ellipsis, KeyRound, Pencil, Plus, ShieldAlert, Trash2, Webhook } from 'lucide-react';
import { useState } from 'react';
import { CopyText, EnabledChip, LiveDot, PanelCard, ReadOnlyChip, TableEmpty, useIsAdmin } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { WEBHOOK_EVENTS } from '@/types';
import type { AppStat, CreatedApp } from '@/types';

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

type ConfirmState = { kind: 'rotate' | 'delete'; app: AppStat } | null;

function SectionTitle({ children, hint }: { children: string; hint?: string }) {
    return (
        <div className="mb-3">
            <h3 className="text-[13px] font-semibold tracking-[0.06em] uppercase">{children}</h3>
            {hint && <p className="mt-0.5 text-xs text-muted">{hint}</p>}
        </div>
    );
}

export default function AppsIndex({ apps }: Props) {
    const page = usePage<Props>();
    const created = page.flash?.createdApp as CreatedApp | undefined;
    const [editing, setEditing] = useState<AppStat | null>(null);
    const [showForm, setShowForm] = useState(false);
    const [confirm, setConfirm] = useState<ConfirmState>(null);
    const form = useForm<AppFormData>({ ...emptyForm });
    const isAdmin = useIsAdmin();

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

    return (
        <AppLayout title="Apps">
            {created && (
                <Alert status="success" className="mb-5 border border-success/30">
                    <Alert.Indicator />
                    <Alert.Content className="min-w-0 flex-1">
                        <Alert.Title>Credentials for “{created.name}”</Alert.Title>
                        <Alert.Description>
                            <span className="inline-flex items-center gap-1.5 font-medium">
                                <ShieldAlert className="size-4" />
                                Copy the secret now — it will not be shown again.
                            </span>
                        </Alert.Description>
                        <dl className="mt-3 grid gap-2 rounded-xl border border-separator bg-surface/70 p-3.5 sm:grid-cols-[auto_1fr] sm:items-center sm:gap-x-4">
                            <dt className="font-mono text-xs text-muted">app_id</dt>
                            <dd className="min-w-0">
                                <CopyText text={created.app_id} />
                            </dd>
                            <dt className="font-mono text-xs text-muted">key</dt>
                            <dd className="min-w-0">
                                <CopyText text={created.key} />
                            </dd>
                            <dt className="font-mono text-xs text-muted">secret</dt>
                            <dd className="min-w-0">
                                <CopyText text={created.secret} />
                            </dd>
                        </dl>
                    </Alert.Content>
                </Alert>
            )}

            <PanelCard
                title="Socket apps"
                description="Credentials, limits and webhooks per app — changes apply without a restart"
                flush
                flat
                actions={
                    isAdmin ? (
                        <Button size="sm" onPress={startCreate}>
                            <Plus className="size-4" />
                            New app
                        </Button>
                    ) : (
                        <ReadOnlyChip />
                    )
                }
            >
                <Table className="flat-table">
                    <Table.ScrollContainer>
                        <Table.Content aria-label="Socket apps" className="min-w-[980px]">
                            <Table.Header>
                                <Table.Column isRowHeader>App</Table.Column>
                                <Table.Column>Key</Table.Column>
                                <Table.Column>Origins</Table.Column>
                                <Table.Column>Live</Table.Column>
                                <Table.Column>Webhook</Table.Column>
                                <Table.Column>Status</Table.Column>
                                <Table.Column className="text-right">Actions</Table.Column>
                            </Table.Header>
                            <Table.Body renderEmptyState={() => <TableEmpty message="No apps yet." />}>
                                {apps.map((app) => (
                                    <Table.Row key={app.id} id={app.id}>
                                        <Table.Cell>
                                            <div className="font-medium">{app.name}</div>
                                            <code className="font-mono text-xs text-muted">{app.app_id}</code>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <CopyText text={app.key} />
                                        </Table.Cell>
                                        <Table.Cell>
                                            <span className="font-mono text-xs">
                                                {app.allowed_origins.join(', ') || '—'}
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <span className="inline-flex items-center gap-2 whitespace-nowrap tabular-nums">
                                                {app.connections > 0 && <LiveDot />}
                                                {app.connections} conn · {app.channels} ch
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell>
                                            {app.webhook_url ? (
                                                <div className="max-w-56">
                                                    <div className="flex items-center gap-1.5">
                                                        <Webhook className="size-3.5 shrink-0 text-accent" />
                                                        <code
                                                            className="truncate font-mono text-xs"
                                                            title={app.webhook_url}
                                                        >
                                                            {app.webhook_url}
                                                        </code>
                                                    </div>
                                                    <span className="text-xs text-muted tabular-nums">
                                                        {app.webhook_events.length} event(s)
                                                    </span>
                                                </div>
                                            ) : (
                                                <span className="text-muted">—</span>
                                            )}
                                        </Table.Cell>
                                        <Table.Cell>
                                            <EnabledChip enabled={app.enabled} />
                                        </Table.Cell>
                                        <Table.Cell className="text-right">
                                            {!isAdmin ? (
                                                <span className="text-muted">—</span>
                                            ) : (
                                                <Dropdown>
                                                    <Button
                                                        isIconOnly
                                                        aria-label={`Actions for ${app.name}`}
                                                        size="sm"
                                                        variant="ghost"
                                                    >
                                                        <Ellipsis className="size-4" />
                                                    </Button>
                                                    <Dropdown.Popover placement="bottom end">
                                                        <Dropdown.Menu
                                                            onAction={(key) => {
                                                                if (key === 'edit') startEdit(app);
                                                                if (key === 'rotate')
                                                                    setConfirm({ kind: 'rotate', app });
                                                                if (key === 'delete')
                                                                    setConfirm({ kind: 'delete', app });
                                                            }}
                                                        >
                                                            <Dropdown.Item id="edit" textValue="Edit">
                                                                <Pencil className="size-4 shrink-0 text-muted" />
                                                                <Label>Edit</Label>
                                                            </Dropdown.Item>
                                                            <Dropdown.Item id="rotate" textValue="Rotate secret">
                                                                <KeyRound className="size-4 shrink-0 text-muted" />
                                                                <Label>Rotate secret</Label>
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
                                            )}
                                        </Table.Cell>
                                    </Table.Row>
                                ))}
                            </Table.Body>
                        </Table.Content>
                    </Table.ScrollContainer>
                </Table>
            </PanelCard>

            {/* Create / edit */}
            <Modal.Backdrop isOpen={showForm} onOpenChange={setShowForm}>
                <Modal.Container size="lg" placement="center">
                    <Modal.Dialog className="sm:max-w-[760px]">
                        <Modal.CloseTrigger />
                        <form
                            onSubmit={(event) => {
                                event.preventDefault();
                                submit();
                            }}
                        >
                            <Modal.Header>
                                <Modal.Heading>{editing ? `Edit ${editing.name}` : 'Create app'}</Modal.Heading>
                                <p className="text-sm text-muted">
                                    {editing
                                        ? 'Limits and webhook changes take effect immediately.'
                                        : 'A key and secret are generated for the new app.'}
                                </p>
                            </Modal.Header>
                            <Modal.Body className="thin-scroll max-h-[74vh] space-y-5 overflow-y-auto">
                                <section>
                                    <SectionTitle>General</SectionTitle>
                                    <div className="grid gap-4 sm:grid-cols-2">
                                        <TextField
                                            fullWidth
                                            isInvalid={Boolean(form.errors.name)}
                                            isRequired
                                            name="name"
                                            value={form.data.name}
                                            onChange={(value) => form.setData('name', value)}
                                        >
                                            <Label>Name</Label>
                                            <Input placeholder="My realtime app" />
                                            {form.errors.name && <FieldError>{form.errors.name}</FieldError>}
                                        </TextField>
                                        <TextField
                                            fullWidth
                                            isInvalid={Boolean(form.errors.allowed_origins)}
                                            name="allowed_origins"
                                            value={form.data.allowed_origins}
                                            onChange={(value) => form.setData('allowed_origins', value)}
                                        >
                                            <Label>Allowed origins</Label>
                                            <Input className="font-mono" placeholder="example.com, *.example.com" />
                                            <Description>Comma separated, * for all</Description>
                                            {form.errors.allowed_origins && (
                                                <FieldError>{form.errors.allowed_origins}</FieldError>
                                            )}
                                        </TextField>
                                    </div>
                                    <div className="mt-4 flex items-center justify-between rounded-xl border border-separator bg-surface-secondary/50 px-4 py-3">
                                        <div>
                                            <div className="text-sm font-medium">Enabled</div>
                                            <div className="text-xs text-muted">
                                                Disabled apps reject new connections
                                            </div>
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
                                </section>

                                <Separator />

                                <section>
                                    <SectionTitle hint="Per-app guardrails for connections and payloads">
                                        Limits
                                    </SectionTitle>
                                    <div className="grid gap-4 sm:grid-cols-3">
                                        <NumberField
                                            fullWidth
                                            minValue={0}
                                            name="max_connections"
                                            value={form.data.max_connections}
                                            onChange={(value) => form.setData('max_connections', value ?? 0)}
                                        >
                                            <Label>Max connections</Label>
                                            <NumberField.Group>
                                                <NumberField.DecrementButton />
                                                <NumberField.Input className="w-full tabular-nums" />
                                                <NumberField.IncrementButton />
                                            </NumberField.Group>
                                            <Description>0 = unlimited</Description>
                                        </NumberField>
                                        <NumberField
                                            fullWidth
                                            minValue={1}
                                            name="max_channels_per_connection"
                                            value={form.data.max_channels_per_connection}
                                            onChange={(value) =>
                                                form.setData('max_channels_per_connection', value ?? 1)
                                            }
                                        >
                                            <Label>Max channels / connection</Label>
                                            <NumberField.Group>
                                                <NumberField.DecrementButton />
                                                <NumberField.Input className="w-full tabular-nums" />
                                                <NumberField.IncrementButton />
                                            </NumberField.Group>
                                        </NumberField>
                                        <NumberField
                                            fullWidth
                                            minValue={256}
                                            name="max_message_size"
                                            value={form.data.max_message_size}
                                            onChange={(value) => form.setData('max_message_size', value ?? 256)}
                                        >
                                            <Label>Max message size</Label>
                                            <NumberField.Group>
                                                <NumberField.DecrementButton />
                                                <NumberField.Input className="w-full tabular-nums" />
                                                <NumberField.IncrementButton />
                                            </NumberField.Group>
                                            <Description>Bytes</Description>
                                        </NumberField>
                                    </div>
                                </section>

                                <Separator />

                                <section>
                                    <SectionTitle hint="Signed POST deliveries for channel and presence activity">
                                        Webhook
                                    </SectionTitle>
                                    <TextField
                                        fullWidth
                                        isInvalid={Boolean(form.errors.webhook_url)}
                                        name="webhook_url"
                                        value={form.data.webhook_url}
                                        onChange={(value) => form.setData('webhook_url', value)}
                                    >
                                        <Label>Webhook URL</Label>
                                        <Input className="font-mono" placeholder="https://example.com/pusher/webhook" />
                                        <Description>Empty = webhooks off</Description>
                                        {form.errors.webhook_url && <FieldError>{form.errors.webhook_url}</FieldError>}
                                    </TextField>
                                    <CheckboxGroup
                                        className="mt-4"
                                        name="webhook_events"
                                        value={form.data.webhook_events}
                                        onChange={(values) => form.setData('webhook_events', values)}
                                    >
                                        <Label>Webhook events</Label>
                                        <div className="mt-1 flex flex-wrap gap-x-5 gap-y-2.5">
                                            {WEBHOOK_EVENTS.map((event) => (
                                                <Checkbox key={event} value={event}>
                                                    <Checkbox.Content>
                                                        <Checkbox.Control>
                                                            <Checkbox.Indicator />
                                                        </Checkbox.Control>
                                                        <code className="font-mono text-xs">{event}</code>
                                                    </Checkbox.Content>
                                                </Checkbox>
                                            ))}
                                        </div>
                                    </CheckboxGroup>
                                    {form.data.webhook_url && (
                                        <div className="mt-3">
                                            <Chip color="accent" size="sm" variant="soft">
                                                <Webhook className="size-3.5" />
                                                <Chip.Label>
                                                    {form.data.webhook_events.length} event(s) will be delivered
                                                </Chip.Label>
                                            </Chip>
                                        </div>
                                    )}
                                </section>
                            </Modal.Body>
                            <Modal.Footer>
                                <Button slot="close" variant="tertiary">
                                    Cancel
                                </Button>
                                <Button isPending={form.processing} type="submit">
                                    {({ isPending }) => (
                                        <>
                                            {isPending ? <Spinner color="current" size="sm" /> : null}
                                            {editing ? 'Save changes' : 'Create app'}
                                        </>
                                    )}
                                </Button>
                            </Modal.Footer>
                        </form>
                    </Modal.Dialog>
                </Modal.Container>
            </Modal.Backdrop>

            {/* Rotate / delete confirmation */}
            <AlertDialog.Backdrop isOpen={confirm !== null} onOpenChange={(open) => !open && setConfirm(null)}>
                <AlertDialog.Container>
                    <AlertDialog.Dialog className="sm:max-w-[420px]">
                        <AlertDialog.CloseTrigger />
                        <AlertDialog.Header>
                            <AlertDialog.Icon status={confirm?.kind === 'delete' ? 'danger' : 'warning'} />
                            <AlertDialog.Heading>
                                {confirm?.kind === 'delete'
                                    ? `Delete ${confirm.app.name}?`
                                    : `Rotate secret for ${confirm?.app.name}?`}
                            </AlertDialog.Heading>
                        </AlertDialog.Header>
                        <AlertDialog.Body>
                            <p className="text-sm text-muted">
                                {confirm?.kind === 'delete'
                                    ? 'Live connections will be dropped.'
                                    : 'Existing backends must be updated immediately.'}
                            </p>
                        </AlertDialog.Body>
                        <AlertDialog.Footer>
                            <Button slot="close" variant="tertiary">
                                Cancel
                            </Button>
                            <Button
                                slot="close"
                                variant={confirm?.kind === 'delete' ? 'danger' : 'primary'}
                                onPress={() => {
                                    if (!confirm) return;
                                    if (confirm.kind === 'delete') router.delete(`/apps/${confirm.app.id}`);
                                    else router.post(`/apps/${confirm.app.id}/rotate-secret`);
                                }}
                            >
                                {confirm?.kind === 'delete' ? 'Delete' : 'Rotate'}
                            </Button>
                        </AlertDialog.Footer>
                    </AlertDialog.Dialog>
                </AlertDialog.Container>
            </AlertDialog.Backdrop>
        </AppLayout>
    );
}
