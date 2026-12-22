import { Link } from '@inertiajs/react';
import { Button, Flex, Result, theme } from 'antd';
import ThemeShell from '@/layouts/ThemeShell';

interface Props {
    error: {
        status: number;
        message: string;
    };
}

function ErrorView({ error }: Props) {
    const { token } = theme.useToken();
    const status = error.status === 404 ? '404' : error.status === 403 ? '403' : '500';

    return (
        <Flex align="center" justify="center" style={{ minHeight: '100vh', background: token.colorBgLayout }}>
            <Result
                status={status}
                title={error.status}
                subTitle={error.message}
                extra={
                    <Link href="/">
                        <Button type="primary">Back to dashboard</Button>
                    </Link>
                }
            />
        </Flex>
    );
}

export default function Error({ error }: Props) {
    return (
        <ThemeShell>
            <ErrorView error={error} />
        </ThemeShell>
    );
}
