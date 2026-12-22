import { Button } from '@heroui/react/button';
import { Card } from '@heroui/react/card';
import { Link } from '@inertiajs/react';
import { ArrowLeft } from 'lucide-react';
import { LogoMark } from '@/components/ui';
import ThemeShell from '@/layouts/ThemeShell';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

function ErrorView({ error }: Props) {
    return (
        <div className="app-canvas flex min-h-screen items-center justify-center bg-background px-4 text-foreground">
            <Card className="page-enter w-full max-w-md border border-border p-8 text-center shadow-surface">
                <div className="flex justify-center">
                    <LogoMark size={44} />
                </div>
                <div className="mt-5 text-5xl font-semibold tracking-tight tabular-nums">{error.status}</div>
                <p className="mt-2 text-sm text-muted">{error.message}</p>
                <div className="mt-6 flex justify-center">
                    <Link href="/">
                        <Button>
                            <ArrowLeft className="size-4" />
                            Back to dashboard
                        </Button>
                    </Link>
                </div>
            </Card>
        </div>
    );
}

export default function Error({ error }: Props) {
    return (
        <ThemeShell>
            <ErrorView error={error} />
        </ThemeShell>
    );
}
