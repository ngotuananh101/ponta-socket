import { createContext, useCallback, useContext, useEffect, useState } from 'react';
import type { ReactNode } from 'react';

type ThemeMode = 'dark' | 'light';

const ThemeModeContext = createContext<{ mode: ThemeMode; toggle: () => void }>({
    mode: 'dark',
    toggle: () => undefined,
});

export function useThemeMode() {
    return useContext(ThemeModeContext);
}

const STORAGE_KEY = 'ponta-socket-theme';

function initialMode(): ThemeMode {
    if (typeof window === 'undefined') return 'dark';
    return window.localStorage.getItem(STORAGE_KEY) === 'light' ? 'light' : 'dark';
}

/**
 * HeroUI v3 theming is CSS-driven — no provider needed. This shell only
 * tracks the mode (dark by default, persisted to localStorage) and mirrors
 * it onto <html> as both the .dark/.light class and data-theme attribute,
 * which is what HeroUI's theme variables respond to.
 */
export default function ThemeShell({ children }: { children: ReactNode }) {
    const [mode, setMode] = useState<ThemeMode>(initialMode);

    useEffect(() => {
        window.localStorage.setItem(STORAGE_KEY, mode);
        const root = document.documentElement;
        root.classList.toggle('dark', mode === 'dark');
        root.classList.toggle('light', mode === 'light');
        root.dataset.theme = mode;
        root.style.colorScheme = mode;
    }, [mode]);

    const toggle = useCallback(() => setMode((m) => (m === 'dark' ? 'light' : 'dark')), []);

    return <ThemeModeContext.Provider value={{ mode, toggle }}>{children}</ThemeModeContext.Provider>;
}
