import { Alert } from '@heroui/react/alert';
import { Button } from '@heroui/react/button';
import { Card } from '@heroui/react/card';
import { Checkbox } from '@heroui/react/checkbox';
import { FieldError } from '@heroui/react/field-error';
import { InputGroup } from '@heroui/react/input-group';
import { Label } from '@heroui/react/label';
import { Spinner } from '@heroui/react/spinner';
import { TextField } from '@heroui/react/textfield';
import { useForm } from '@inertiajs/react';
import { ArrowRight, Lock, Mail, Moon, Sun } from 'lucide-react';
import { LiveDot, LogoMark } from '@/components/ui';
import ThemeShell, { useThemeMode } from '@/layouts/ThemeShell';

function LoginForm() {
    const form = useForm({ email: '', password: '', remember: false });
    const { mode, toggle } = useThemeMode();
    const generalError = form.errors.email && form.errors.password ? form.errors.email : undefined;

    return (
        <div className="app-canvas relative flex min-h-screen items-center justify-center overflow-hidden bg-background px-4 py-10 text-foreground">
            {/* Decorative socket rings */}
            <div aria-hidden className="pointer-events-none absolute inset-0 flex items-center justify-center">
                <div className="size-[560px] rounded-full border border-accent/10" />
                <div className="absolute size-[820px] rounded-full border border-accent/[0.06]" />
                <div className="absolute size-[380px] rounded-full bg-accent/10 blur-3xl" />
            </div>

            <Button
                isIconOnly
                aria-label={mode === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
                className="absolute top-4 right-4 z-10"
                size="sm"
                variant="ghost"
                onPress={toggle}
            >
                {mode === 'dark' ? <Sun className="size-[18px]" /> : <Moon className="size-[18px]" />}
            </Button>

            <div className="page-enter relative w-full max-w-[408px]">
                <div className="mb-6 flex flex-col items-center text-center">
                    <LogoMark size={52} />
                    <h1 className="mt-4 text-2xl font-semibold tracking-tight">Ponta Socket</h1>
                    <p className="mt-1 text-sm text-muted">Sign in to the dashboard</p>
                    <span className="mt-3 inline-flex items-center gap-2 rounded-full border border-separator bg-surface/70 px-3 py-1 text-[11px] font-medium text-muted backdrop-blur">
                        <LiveDot /> Pusher-compatible realtime server
                    </span>
                </div>

                <Card className="border border-border bg-surface/85 p-6 shadow-surface backdrop-blur-xl sm:p-7">
                    {generalError && (
                        <Alert status="danger" className="mb-5">
                            <Alert.Indicator />
                            <Alert.Content>
                                <Alert.Title>{generalError}</Alert.Title>
                            </Alert.Content>
                        </Alert>
                    )}
                    <form
                        className="flex flex-col gap-4"
                        onSubmit={(event) => {
                            event.preventDefault();
                            form.post('/login');
                        }}
                    >
                        <TextField
                            fullWidth
                            isInvalid={Boolean(form.errors.email) && !generalError}
                            isRequired
                            name="email"
                            type="email"
                            value={form.data.email}
                            onChange={(value) => form.setData('email', value)}
                        >
                            <Label>Email</Label>
                            <InputGroup>
                                <InputGroup.Prefix>
                                    <Mail className="size-4 text-muted" />
                                </InputGroup.Prefix>
                                <InputGroup.Input autoComplete="username" placeholder="you@example.com" />
                            </InputGroup>
                            {form.errors.email && !generalError && <FieldError>{form.errors.email}</FieldError>}
                        </TextField>

                        <TextField
                            fullWidth
                            isInvalid={Boolean(form.errors.password) && !generalError}
                            isRequired
                            name="password"
                            type="password"
                            value={form.data.password}
                            onChange={(value) => form.setData('password', value)}
                        >
                            <Label>Password</Label>
                            <InputGroup>
                                <InputGroup.Prefix>
                                    <Lock className="size-4 text-muted" />
                                </InputGroup.Prefix>
                                <InputGroup.Input autoComplete="current-password" placeholder="Your password" />
                            </InputGroup>
                            {form.errors.password && !generalError && <FieldError>{form.errors.password}</FieldError>}
                        </TextField>

                        <Checkbox
                            isSelected={form.data.remember}
                            name="remember"
                            onChange={(selected) => form.setData('remember', selected)}
                        >
                            <Checkbox.Content>
                                <Checkbox.Control>
                                    <Checkbox.Indicator />
                                </Checkbox.Control>
                                Remember me
                            </Checkbox.Content>
                        </Checkbox>

                        <Button className="mt-1 w-full" isPending={form.processing} size="lg" type="submit">
                            {({ isPending }) => (
                                <>
                                    {isPending ? <Spinner color="current" size="sm" /> : null}
                                    Sign in
                                    {!isPending && <ArrowRight className="size-4" />}
                                </>
                            )}
                        </Button>
                    </form>
                </Card>

                <p className="mt-5 text-center text-xs text-muted">Authorized operators only.</p>
            </div>
        </div>
    );
}

export default function Login() {
    return (
        <ThemeShell>
            <LoginForm />
        </ThemeShell>
    );
}
