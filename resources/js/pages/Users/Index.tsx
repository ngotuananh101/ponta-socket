import { Alert } from '@heroui/react/alert';
import { AlertDialog } from '@heroui/react/alert-dialog';
import { Avatar } from '@heroui/react/avatar';
import { Button } from '@heroui/react/button';
import { Chip } from '@heroui/react/chip';
import { Description } from '@heroui/react/description';
import { Dropdown } from '@heroui/react/dropdown';
import { FieldError } from '@heroui/react/field-error';
import { Input } from '@heroui/react/input';
import { Label } from '@heroui/react/label';
import { ListBox } from '@heroui/react/list-box';
import { Modal } from '@heroui/react/modal';
import { Select } from '@heroui/react/select';
import { Separator } from '@heroui/react/separator';
import { Spinner } from '@heroui/react/spinner';
import { Table } from '@heroui/react/table';
import { TextField } from '@heroui/react/textfield';
import { router, useForm, usePage } from '@inertiajs/react';
import { Ellipsis, KeyRound, Pencil, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { PanelCard, RoleChip, TableEmpty, useAuthUser } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { DashboardUser, Role } from '@/types';

interface Props {
    users: DashboardUser[];
    adminCount: number;
    errors?: Record<string, string>;
    [key: string]: unknown;
}

interface UserFormData {
    name: string;
    email: string;
    password: string;
    role: Role;
    [key: string]: string;
}

const emptyForm: UserFormData = { name: '', email: '', password: '', role: 'viewer' };

function initials(name: string): string {
    return name
        .split(/\s+/)
        .slice(0, 2)
        .map((part) => part.slice(0, 1).toUpperCase())
        .join('');
}

export default function UsersIndex({ users, adminCount }: Props) {
    const page = usePage<Props>();
    const status = page.flash?.status as string | undefined;
    const pageError = page.props.errors?.user;
    const me = useAuthUser();
    const [editing, setEditing] = useState<DashboardUser | null>(null);
    const [showForm, setShowForm] = useState(false);
    const [resetting, setResetting] = useState<DashboardUser | null>(null);
    const [deleting, setDeleting] = useState<DashboardUser | null>(null);
    const form = useForm<UserFormData>({ ...emptyForm });
    const resetForm = useForm({ password: '' });

    const isLastAdmin = (user: DashboardUser) => user.role === 'admin' && adminCount <= 1;

    function startCreate() {
        setEditing(null);
        form.clearErrors();
        form.setData({ ...emptyForm });
        setShowForm(true);
    }

    function startEdit(user: DashboardUser) {
        setEditing(user);
        form.clearErrors();
        form.setData({ name: user.name, email: user.email, password: '', role: user.role });
        setShowForm(true);
    }

    function submit() {
        const done = { onSuccess: () => setShowForm(false) };
        if (editing) {
            form.put(`/users/${editing.id}`, done);
        } else {
            form.post('/users', done);
        }
    }

    function startReset(user: DashboardUser) {
        resetForm.clearErrors();
        resetForm.setData('password', '');
        setResetting(user);
    }

    return (
        <AppLayout title="Users">
            {status && (
                <Alert status="success" className="mb-5">
                    <Alert.Indicator />
                    <Alert.Content>
                        <Alert.Title>{status}</Alert.Title>
                    </Alert.Content>
                </Alert>
            )}
            {pageError && (
                <Alert status="danger" className="mb-5">
                    <Alert.Indicator />
                    <Alert.Content>
                        <Alert.Title>{pageError}</Alert.Title>
                    </Alert.Content>
                </Alert>
            )}

            <PanelCard
                title="Dashboard users"
                description="Admins manage everything; viewers are read-only across the dashboard"
                flush
                flat
                actions={
                    <Button size="sm" onPress={startCreate}>
                        <Plus className="size-4" />
                        New user
                    </Button>
                }
            >
                <Table className="flat-table">
                    <Table.ScrollContainer>
                        <Table.Content aria-label="Dashboard users" className="min-w-[760px]">
                            <Table.Header>
                                <Table.Column isRowHeader>User</Table.Column>
                                <Table.Column>Role</Table.Column>
                                <Table.Column>Created</Table.Column>
                                <Table.Column className="text-right">Actions</Table.Column>
                            </Table.Header>
                            <Table.Body renderEmptyState={() => <TableEmpty message="No users yet." />}>
                                {users.map((user) => (
                                    <Table.Row key={user.id} id={user.id}>
                                        <Table.Cell>
                                            <span className="flex items-center gap-3">
                                                <Avatar color="accent" size="sm">
                                                    <Avatar.Fallback>{initials(user.name)}</Avatar.Fallback>
                                                </Avatar>
                                                <span className="min-w-0">
                                                    <span className="flex items-center gap-2 font-medium">
                                                        {user.name}
                                                        {me?.id === user.id && (
                                                            <Chip size="sm" variant="soft">
                                                                <Chip.Label>You</Chip.Label>
                                                            </Chip>
                                                        )}
                                                    </span>
                                                    <span className="block truncate text-xs text-muted">
                                                        {user.email}
                                                    </span>
                                                </span>
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell>
                                            <RoleChip role={user.role} />
                                            {isLastAdmin(user) && (
                                                <span className="mt-1 block text-xs text-muted">Last admin</span>
                                            )}
                                        </Table.Cell>
                                        <Table.Cell>
                                            <span className="tabular-nums whitespace-nowrap">
                                                {new Date(user.created_at).toLocaleString()}
                                            </span>
                                        </Table.Cell>
                                        <Table.Cell className="text-right">
                                            <Dropdown>
                                                <Button
                                                    isIconOnly
                                                    aria-label={`Actions for ${user.email}`}
                                                    size="sm"
                                                    variant="ghost"
                                                >
                                                    <Ellipsis className="size-4" />
                                                </Button>
                                                <Dropdown.Popover placement="bottom end">
                                                    <Dropdown.Menu
                                                        onAction={(key) => {
                                                            if (key === 'edit') startEdit(user);
                                                            if (key === 'reset') startReset(user);
                                                            if (key === 'delete') setDeleting(user);
                                                        }}
                                                    >
                                                        <Dropdown.Item id="edit" textValue="Edit">
                                                            <Pencil className="size-4 shrink-0 text-muted" />
                                                            <Label>Edit</Label>
                                                        </Dropdown.Item>
                                                        <Dropdown.Item id="reset" textValue="Reset password">
                                                            <KeyRound className="size-4 shrink-0 text-muted" />
                                                            <Label>Reset password</Label>
                                                        </Dropdown.Item>
                                                        <Separator />
                                                        <Dropdown.Item
                                                            id="delete"
                                                            textValue="Delete"
                                                            variant="danger"
                                                            isDisabled={isLastAdmin(user)}
                                                        >
                                                            <Trash2 className="size-4 shrink-0 text-danger" />
                                                            <Label>Delete</Label>
                                                        </Dropdown.Item>
                                                    </Dropdown.Menu>
                                                </Dropdown.Popover>
                                            </Dropdown>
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
                <Modal.Container placement="center">
                    <Modal.Dialog className="sm:max-w-[480px]">
                        <Modal.CloseTrigger />
                        <form
                            onSubmit={(event) => {
                                event.preventDefault();
                                submit();
                            }}
                        >
                            <Modal.Header>
                                <Modal.Heading>{editing ? `Edit ${editing.name}` : 'Create user'}</Modal.Heading>
                                <p className="text-sm text-muted">
                                    {editing
                                        ? 'Role changes apply on the user’s next request.'
                                        : 'The new user signs in with the email and password you set.'}
                                </p>
                            </Modal.Header>
                            <Modal.Body className="space-y-4">
                                <TextField
                                    fullWidth
                                    isInvalid={Boolean(form.errors.name)}
                                    isRequired
                                    name="name"
                                    value={form.data.name}
                                    onChange={(value) => form.setData('name', value)}
                                >
                                    <Label>Name</Label>
                                    <Input placeholder="Jane Operator" />
                                    {form.errors.name && <FieldError>{form.errors.name}</FieldError>}
                                </TextField>
                                <TextField
                                    fullWidth
                                    isDisabled={editing !== null}
                                    isInvalid={Boolean(form.errors.email)}
                                    isRequired
                                    name="email"
                                    type="email"
                                    value={form.data.email}
                                    onChange={(value) => form.setData('email', value)}
                                >
                                    <Label>Email</Label>
                                    <Input autoComplete="off" placeholder="jane@example.com" />
                                    {form.errors.email && <FieldError>{form.errors.email}</FieldError>}
                                </TextField>
                                {!editing && (
                                    <TextField
                                        fullWidth
                                        isInvalid={Boolean(form.errors.password)}
                                        isRequired
                                        name="password"
                                        type="password"
                                        value={form.data.password}
                                        onChange={(value) => form.setData('password', value)}
                                    >
                                        <Label>Password</Label>
                                        <Input autoComplete="new-password" placeholder="At least 8 characters" />
                                        {form.errors.password && <FieldError>{form.errors.password}</FieldError>}
                                    </TextField>
                                )}
                                <Select
                                    fullWidth
                                    isInvalid={Boolean(form.errors.role)}
                                    name="role"
                                    value={form.data.role}
                                    onChange={(value) => form.setData('role', (value as Role) ?? 'viewer')}
                                >
                                    <Label>Role</Label>
                                    <Select.Trigger>
                                        <Select.Value />
                                        <Select.Indicator />
                                    </Select.Trigger>
                                    <Description>
                                        {form.data.role === 'admin'
                                            ? 'Full access, including user management.'
                                            : 'Read-only: can view, cannot change anything.'}
                                    </Description>
                                    {form.errors.role && <FieldError>{form.errors.role}</FieldError>}
                                    <Select.Popover>
                                        <ListBox>
                                            <ListBox.Item id="admin" textValue="Admin">
                                                <span className="font-medium">Admin</span>
                                                <span className="ml-2 text-xs text-muted">full access</span>
                                                <ListBox.ItemIndicator />
                                            </ListBox.Item>
                                            <ListBox.Item id="viewer" textValue="Viewer">
                                                <span className="font-medium">Viewer</span>
                                                <span className="ml-2 text-xs text-muted">read-only</span>
                                                <ListBox.ItemIndicator />
                                            </ListBox.Item>
                                        </ListBox>
                                    </Select.Popover>
                                </Select>
                                {editing && isLastAdmin(editing) && (
                                    <p className="text-xs text-muted">
                                        This is the last admin — promote another user before demoting or deleting this
                                        account.
                                    </p>
                                )}
                            </Modal.Body>
                            <Modal.Footer>
                                <Button slot="close" variant="tertiary">
                                    Cancel
                                </Button>
                                <Button isPending={form.processing} type="submit">
                                    {({ isPending }) => (
                                        <>
                                            {isPending ? <Spinner color="current" size="sm" /> : null}
                                            {editing ? 'Save changes' : 'Create user'}
                                        </>
                                    )}
                                </Button>
                            </Modal.Footer>
                        </form>
                    </Modal.Dialog>
                </Modal.Container>
            </Modal.Backdrop>

            {/* Reset password */}
            <Modal.Backdrop isOpen={resetting !== null} onOpenChange={(open) => !open && setResetting(null)}>
                <Modal.Container placement="center">
                    <Modal.Dialog className="sm:max-w-[420px]">
                        <Modal.CloseTrigger />
                        <form
                            onSubmit={(event) => {
                                event.preventDefault();
                                if (resetting) {
                                    resetForm.post(`/users/${resetting.id}/reset-password`, {
                                        onSuccess: () => setResetting(null),
                                    });
                                }
                            }}
                        >
                            <Modal.Header>
                                <Modal.Heading>Reset password</Modal.Heading>
                                <p className="text-sm text-muted">
                                    Set a new password for {resetting?.email}. Share it with them securely.
                                </p>
                            </Modal.Header>
                            <Modal.Body>
                                <TextField
                                    fullWidth
                                    isInvalid={Boolean(resetForm.errors.password)}
                                    isRequired
                                    name="password"
                                    type="password"
                                    value={resetForm.data.password}
                                    onChange={(value) => resetForm.setData('password', value)}
                                >
                                    <Label>New password</Label>
                                    <Input autoComplete="new-password" placeholder="At least 8 characters" />
                                    {resetForm.errors.password && <FieldError>{resetForm.errors.password}</FieldError>}
                                </TextField>
                            </Modal.Body>
                            <Modal.Footer>
                                <Button slot="close" variant="tertiary">
                                    Cancel
                                </Button>
                                <Button isPending={resetForm.processing} type="submit">
                                    {({ isPending }) => (
                                        <>
                                            {isPending ? <Spinner color="current" size="sm" /> : null}
                                            Reset password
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
                                {deleting?.email} will no longer be able to sign in. This cannot be undone.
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
                                    if (deleting) router.delete(`/users/${deleting.id}`);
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
