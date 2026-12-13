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
            colorPrimary: '#2563eb',
            colorInfo: '#2563eb',
            colorBgLayout: appliedTheme === 'dark' ? '#0f1115' : '#ffffff',
            colorBgContainer: appliedTheme === 'dark' ? '#171a21' : '#ffffff',
            colorBgElevated: appliedTheme === 'dark' ? '#1c2028' : '#ffffff',
            colorBorder: appliedTheme === 'dark' ? '#30343d' : '#d5dae2',
            colorBorderSecondary: appliedTheme === 'dark' ? '#272b33' : '#e7e9ee',
            colorText: appliedTheme === 'dark' ? '#e6e8ec' : '#18202c',
            colorTextSecondary: appliedTheme === 'dark' ? '#9ba1ab' : '#596273',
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
