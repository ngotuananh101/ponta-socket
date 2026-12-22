import { AlertDialog } from '@heroui/react/alert-dialog';
import { Button } from '@heroui/react/button';
import { Card } from '@heroui/react/card';
import { Chip } from '@heroui/react/chip';
import { EmptyState } from '@heroui/react/empty-state';
import { Tooltip } from '@heroui/react/tooltip';
import { usePage } from '@inertiajs/react';
import { Check, Copy, Eye, ShieldCheck } from 'lucide-react';
import { useState } from 'react';
import type { ReactNode } from 'react';
import type { AuthUser, Role } from '@/types';

/** Hand-drawn logo mark: a socket node with radiating arcs. */
export function LogoMark({ size = 34 }: { size?: number }) {
    return (
        <span
            aria-hidden
            className="inline-flex shrink-0 items-center justify-center rounded-[10px] text-white shadow-[0_6px_16px_-6px_var(--accent)]"
            style={{
                width: size,
                height: size,
                background: 'linear-gradient(135deg, #ff5a3c, #ff2d20 55%, #d92315)',
            }}
        >
            <svg
                width={size * 0.62}
                height={size * 0.62}
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
            >
                <circle cx="12" cy="12" r="2.4" fill="currentColor" stroke="none" />
                <path d="M8.6 8.6a4.8 4.8 0 0 0 0 6.8" />
                <path d="M15.4 8.6a4.8 4.8 0 0 1 0 6.8" />
                <path d="M6 6a8.5 8.5 0 0 0 0 12" opacity="0.55" />
                <path d="M18 6a8.5 8.5 0 0 1 0 12" opacity="0.55" />
            </svg>
        </span>
    );
}

export function LiveDot({ label }: { label?: string }) {
    return (
        <span className="inline-flex items-center gap-2">
            <span className="live-dot" aria-hidden />
            {label && <span className="text-xs font-medium text-muted">{label}</span>}
        </span>
    );
}

/** Mono value with a copy button that flips to a check for a moment. */
export function CopyText({ text, className = '' }: { text: string; className?: string }) {
    const [copied, setCopied] = useState(false);

    async function copy() {
        try {
            await navigator.clipboard.writeText(text);
            setCopied(true);
            setTimeout(() => setCopied(false), 1600);
        } catch {
            // Clipboard unavailable (non-secure context) — leave the value selectable.
        }
    }

    return (
        <span className={`group/copy inline-flex max-w-full items-center gap-1 ${className}`}>
            <code className="truncate font-mono text-xs">{text}</code>
            <Tooltip delay={300}>
                <Button
                    isIconOnly
                    aria-label={copied ? 'Copied' : `Copy ${text}`}
                    className="size-6 min-w-6 shrink-0 opacity-60 transition-opacity group-hover/copy:opacity-100"
                    size="sm"
                    variant="ghost"
                    onPress={copy}
                >
                    {copied ? <Check className="size-3.5 text-success" /> : <Copy className="size-3.5" />}
                </Button>
                <Tooltip.Content>{copied ? 'Copied' : 'Copy'}</Tooltip.Content>
            </Tooltip>
        </span>
    );
}

/** Section card with a slim header row; body flush for tables. */
export function PanelCard({
    title,
    description,
    actions,
    flush = false,
    flat = false,
    children,
}: {
    title: string;
    description?: string;
    actions?: ReactNode;
    flush?: boolean;
    /** Drive-style flat section: no card surface, content sits on the panel. */
    flat?: boolean;
    children: ReactNode;
}) {
    if (flat) {
        return (
            <section>
                <div className="flex flex-row flex-wrap items-center gap-3 pb-2">
                    <div className="min-w-0 flex-1">
                        <h2 className="text-[15px] font-semibold tracking-tight">{title}</h2>
                        {description && <p className="mt-0.5 text-[13px] text-muted">{description}</p>}
                    </div>
                    {actions}
                </div>
                {children}
            </section>
        );
    }
    return (
        <Card className="overflow-hidden border border-separator/70 p-0">
            <Card.Header className="flex flex-row flex-wrap items-center gap-3 px-5 pt-4 pb-3">
                <div className="min-w-0 flex-1">
                    <Card.Title className="text-[15px] font-semibold tracking-tight">{title}</Card.Title>
                    {description && <Card.Description className="mt-0.5 text-[13px]">{description}</Card.Description>}
                </div>
                {actions}
            </Card.Header>
            <Card.Content className={flush ? 'p-0' : 'px-5 pb-5'}>{children}</Card.Content>
        </Card>
    );
}

export function TableEmpty({ message }: { message: string }) {
    return (
        <EmptyState className="flex w-full flex-col items-center justify-center gap-2 px-6 py-12 text-center">
            <span className="live-dot opacity-40" aria-hidden />
            <span className="text-sm text-muted">{message}</span>
        </EmptyState>
    );
}

/** Destructive/confirm action behind an AlertDialog (replaces Popconfirm). */
export function ConfirmAction({
    trigger,
    title,
    description,
    confirmLabel,
    danger = false,
    onConfirm,
}: {
    trigger: ReactNode;
    title: string;
    description?: string;
    confirmLabel: string;
    danger?: boolean;
    onConfirm: () => void;
}) {
    return (
        <AlertDialog>
            {trigger}
            <AlertDialog.Backdrop>
                <AlertDialog.Container>
                    <AlertDialog.Dialog className="sm:max-w-[420px]">
                        <AlertDialog.CloseTrigger />
                        <AlertDialog.Header>
                            <AlertDialog.Icon status={danger ? 'danger' : 'warning'} />
                            <AlertDialog.Heading>{title}</AlertDialog.Heading>
                        </AlertDialog.Header>
                        {description && (
                            <AlertDialog.Body>
                                <p className="text-sm text-muted">{description}</p>
                            </AlertDialog.Body>
                        )}
                        <AlertDialog.Footer>
                            <Button slot="close" variant="tertiary">
                                Cancel
                            </Button>
                            <Button slot="close" variant={danger ? 'danger' : 'primary'} onPress={onConfirm}>
                                {confirmLabel}
                            </Button>
                        </AlertDialog.Footer>
                    </AlertDialog.Dialog>
                </AlertDialog.Container>
            </AlertDialog.Backdrop>
        </AlertDialog>
    );
}

export function EnabledChip({ enabled }: { enabled: boolean }) {
    return enabled ? (
        <Chip color="success" size="sm" variant="soft">
            <span className="size-1.5 rounded-full bg-success" aria-hidden />
            <Chip.Label>Enabled</Chip.Label>
        </Chip>
    ) : (
        <Chip color="danger" size="sm" variant="soft">
            <Chip.Label>Disabled</Chip.Label>
        </Chip>
    );
}

type ChipColor = 'accent' | 'success' | 'warning' | 'danger' | 'default';

/** Channel type chip: public/private/presence/cache each get their own hue. */
export function ChannelTypeChip({ type }: { type: string }) {
    const color: ChipColor = type.includes('presence')
        ? 'accent'
        : type.includes('private')
          ? 'warning'
          : type.includes('cache')
            ? 'success'
            : 'default';
    return (
        <Chip color={color} size="sm" variant="soft">
            <Chip.Label className="font-mono text-[11px]">{type}</Chip.Label>
        </Chip>
    );
}

/** Channel name chip, tinted by its prefix. */
export function ChannelChip({ name }: { name: string }) {
    const color: ChipColor = name.startsWith('presence-')
        ? 'accent'
        : name.startsWith('private-')
          ? 'warning'
          : name.startsWith('cache-')
            ? 'success'
            : 'default';
    return (
        <Chip color={color} size="sm" variant="soft">
            <Chip.Label className="font-mono text-[11px]">{name}</Chip.Label>
        </Chip>
    );
}

const JSON_TOKEN = /("(?:\\.|[^"\\])*")(\s*:)?|\b(true|false)\b|\bnull\b|-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/g;

/** Pretty-printed JSON with light hand-rolled syntax coloring. */
export function JsonView({ value, className = '' }: { value: string; className?: string }) {
    let pretty = value;
    try {
        let parsed: unknown = JSON.parse(value);
        // Event payloads sometimes arrive double-encoded as a JSON string.
        if (typeof parsed === 'string') {
            try {
                parsed = JSON.parse(parsed);
            } catch {
                // Plain string payload — keep it.
            }
        }
        pretty = JSON.stringify(parsed, null, 2);
    } catch {
        // Not JSON — show as-is.
    }

    const parts: ReactNode[] = [];
    let last = 0;
    let key = 0;
    for (const match of pretty.matchAll(JSON_TOKEN)) {
        const index = match.index ?? 0;
        if (index > last) parts.push(pretty.slice(last, index));
        const [token, string, colon, bool] = match;
        if (string !== undefined) {
            parts.push(
                <span key={key++} className={colon ? 'tok-key' : 'tok-string'}>
                    {string}
                </span>,
            );
            if (colon) parts.push(colon);
        } else if (bool !== undefined) {
            parts.push(
                <span key={key++} className="tok-bool">
                    {token}
                </span>,
            );
        } else if (token === 'null') {
            parts.push(
                <span key={key++} className="tok-null">
                    {token}
                </span>,
            );
        } else {
            parts.push(
                <span key={key++} className="tok-number">
                    {token}
                </span>,
            );
        }
        last = index + token.length;
    }
    if (last < pretty.length) parts.push(pretty.slice(last));

    return (
        <pre
            className={`json-view thin-scroll overflow-x-auto rounded-xl border border-separator bg-surface-secondary/70 p-3.5 font-mono text-xs leading-relaxed whitespace-pre-wrap break-words ${className}`}
        >
            {parts}
        </pre>
    );
}

/** Shared auth props: role/is_admin come from the server on every page. */
export function useAuthUser(): AuthUser | undefined {
    const page = usePage<{ auth?: { user: AuthUser }; [key: string]: unknown }>();
    return page.props.auth?.user;
}

/** True for admins; viewers are read-only (backend enforces it too). */
export function useIsAdmin(): boolean {
    return useAuthUser()?.is_admin ?? false;
}

export function RoleChip({ role }: { role: Role }) {
    return role === 'admin' ? (
        <Chip color="accent" size="sm" variant="soft">
            <ShieldCheck className="size-3.5" />
            <Chip.Label>Admin</Chip.Label>
        </Chip>
    ) : (
        <Chip size="sm" variant="soft">
            <Eye className="size-3.5" />
            <Chip.Label>Viewer</Chip.Label>
        </Chip>
    );
}

/** Shown to viewers where mutation controls would otherwise be. */
export function ReadOnlyChip() {
    return (
        <Chip size="sm" variant="soft">
            <Eye className="size-3.5" />
            <Chip.Label>Read-only</Chip.Label>
        </Chip>
    );
}
