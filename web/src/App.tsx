import {useMemo} from 'react';
import {RouterProvider} from 'react-router-dom';
import {App as AntdApp, ConfigProvider, theme, type ThemeConfig} from 'antd';
import zhCN from 'antd/locale/zh_CN';
import adminRouter from '@/router/admin';
import {ColorModeProvider, useColorMode} from '@/shared/contexts/ColorModeContext';

function AdminRoutes() {
    const {resolvedColorMode: appliedTheme} = useColorMode();
    const themeConfig = useMemo<ThemeConfig>(() => ({
        algorithm: appliedTheme === 'dark' ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: {
            colorPrimary: appliedTheme === 'dark' ? '#e53e5c' : '#a61b34',
            colorInfo: appliedTheme === 'dark' ? '#e53e5c' : '#a61b34',
            colorBgLayout: appliedTheme === 'dark' ? '#111011' : '#faf8f8',
            colorBgContainer: appliedTheme === 'dark' ? '#191618' : '#ffffff',
            colorBgElevated: appliedTheme === 'dark' ? '#211d20' : '#ffffff',
            colorBorder: appliedTheme === 'dark' ? '#362d31' : '#e2d8db',
            colorBorderSecondary: appliedTheme === 'dark' ? '#2d2629' : '#ede6e8',
            colorText: appliedTheme === 'dark' ? '#f3ecee' : '#1d1618',
            colorTextSecondary: appliedTheme === 'dark' ? '#a6969b' : '#6c5d62',
            borderRadius: 6,
            borderRadiusLG: 8,
            controlHeight: 36,
            boxShadowSecondary: appliedTheme === 'dark'
                ? '0 16px 40px rgba(0, 0, 0, 0.28)'
                : '0 16px 40px rgba(15, 23, 42, 0.10)',
        },
        components: {
            Button: {primaryShadow: 'none', fontWeight: 500},
            Card: {
                headerBg: 'transparent',
                headerFontSize: 13,
                headerHeight: 46,
                headerPadding: 18,
                bodyPadding: 18,
            },
            Table: {
                headerBg: appliedTheme === 'dark' ? '#1c2028' : '#f6f7f9',
                headerColor: appliedTheme === 'dark' ? '#aeb4be' : '#596273',
                headerSplitColor: 'transparent',
                borderColor: appliedTheme === 'dark' ? '#272b33' : '#e7e9ee',
                rowHoverBg: appliedTheme === 'dark' ? '#1b2028' : '#ffffff',
                fixedHeaderSortActiveBg: appliedTheme === 'dark' ? '#20242c' : '#f1f4f8',
                headerSortActiveBg: appliedTheme === 'dark' ? '#20242c' : '#f1f4f8',
                headerBorderRadius: 6,
                cellPaddingBlockSM: 12,
                cellPaddingInlineSM: 12,
            },
            Tabs: {horizontalItemGutter: 24},
        },
    }), [appliedTheme]);

    return (
        <ConfigProvider locale={zhCN} theme={themeConfig}>
            <AntdApp><RouterProvider router={adminRouter}/></AntdApp>
        </ConfigProvider>
    );
}

export default function AdminApp() {
    return <ColorModeProvider><AdminRoutes/></ColorModeProvider>;
}
