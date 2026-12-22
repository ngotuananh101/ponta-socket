import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { inputClass, labelClass, primaryBtn } from '@/layouts/AppLayout';

export default function Login() {
    const form = useForm({ email: '', password: '', remember: false });

    function submit(e: FormEvent) {
        e.preventDefault();
        form.post('/login');
    }

    return (
        <div className="flex min-h-screen items-center justify-center bg-zinc-950 px-4 text-zinc-100">
            <div className="w-full max-w-sm rounded-lg border border-zinc-800 bg-zinc-900/60 p-8">
                <h1 className="text-lg font-semibold">Ponta Socket</h1>
                <p className="mb-6 text-sm text-zinc-500">Sign in to the dashboard</p>
                <form onSubmit={submit} className="space-y-4">
                    <div>
                        <label className={labelClass} htmlFor="email">Email</label>
                        <input
                            id="email"
                            type="email"
                            className={inputClass}
                            value={form.data.email}
                            onChange={(e) => form.setData('email', e.target.value)}
                            autoComplete="username"
                            required
                        />
                        {form.errors.email && <p className="mt-1 text-xs text-red-400">{form.errors.email}</p>}
                    </div>
                    <div>
                        <label className={labelClass} htmlFor="password">Password</label>
                        <input
                            id="password"
                            type="password"
                            className={inputClass}
                            value={form.data.password}
                            onChange={(e) => form.setData('password', e.target.value)}
                            autoComplete="current-password"
                            required
                        />
                        {form.errors.password && <p className="mt-1 text-xs text-red-400">{form.errors.password}</p>}
                    </div>
                    <label className="flex items-center gap-2 text-sm text-zinc-400">
                        <input
                            type="checkbox"
                            checked={form.data.remember}
                            onChange={(e) => form.setData('remember', e.target.checked)}
                            className="rounded border-zinc-700 bg-zinc-900"
                        />
                        Remember me
                    </label>
                    <button type="submit" disabled={form.processing} className={`${primaryBtn} w-full`}>
                        Sign in
                    </button>
                </form>
            </div>
        </div>
    );
}
