import { App as AntApp, ConfigProvider, theme } from 'antd';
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
 * Ant Design theme shell shared by the dashboard layout, login and error
 * pages. Dark by default (the dashboard's original look), persisted to
 * localStorage when toggled.
 */
export default function ThemeShell({ children }: { children: ReactNode }) {
    const [mode, setMode] = useState<ThemeMode>(initialMode);

    useEffect(() => {
        window.localStorage.setItem(STORAGE_KEY, mode);
        document.documentElement.style.colorScheme = mode;
    }, [mode]);

    const toggle = useCallback(() => setMode((m) => (m === 'dark' ? 'light' : 'dark')), []);

    return (
        <ThemeModeContext.Provider value={{ mode, toggle }}>
            <ConfigProvider
                theme={{
                    algorithm: mode === 'dark' ? theme.darkAlgorithm : theme.defaultAlgorithm,
                    token: {
                        colorPrimary: '#059669',
                        colorInfo: '#059669',
                        colorSuccess: '#10b981',
                        borderRadius: 8,
                        fontFamily:
                            "'Instrument Sans', ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif",
                        fontFamilyCode:
                            "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, 'Liberation Mono', monospace",
                    },
                    components: {
                        Layout: {
                            siderBg: mode === 'dark' ? '#101418' : '#ffffff',
                            headerBg: mode === 'dark' ? '#101418' : '#ffffff',
                            bodyBg: mode === 'dark' ? '#0b0e11' : '#f3f5f4',
                        },
                        Menu: {
                            darkItemBg: 'transparent',
                            darkSubMenuItemBg: 'transparent',
                        },
                    },
                }}
            >
                <AntApp>{children}</AntApp>
            </ConfigProvider>
        </ThemeModeContext.Provider>
    );
}
