import {createBrowserRouter, Navigate} from 'react-router-dom';
import {lazy, type ReactNode, Suspense} from 'react';

const LoginPage = lazy(() => import('@/pages/Login'));
const AuthCallback = lazy(() => import('@/pages/Login/AuthCallback'));
const AdminLayout = lazy(() => import('@/layouts/AdminLayout'));
const AgentListPage = lazy(() => import('@/pages/Agents/AgentList'));
const AgentDetailPage = lazy(() => import('@/pages/Agents/AgentDetail'));
const AgentInstallOneClickPage = lazy(() => import('@/pages/Agents/AgentInstallOneClick'));
const AgentInstallManualPage = lazy(() => import('@/pages/Agents/AgentInstallManual'));
const ApiKeyListPage = lazy(() => import('@/pages/ApiKeys/ApiKeyList'));
const ManageApiKeyListPage = lazy(() => import('@/pages/ManageApiKeys/ManageApiKeyList'));
const SettingsPage = lazy(() => import('@/pages/Settings'));
const MonitorListPage = lazy(() => import('@/pages/Monitors/MonitorList'));
const DDNSPage = lazy(() => import('@/pages/DDNS'));
const AlertRecordListPage = lazy(() => import('@/pages/AlertRecords'));

const lazyLoad = (page: ReactNode) => (
    <Suspense fallback={
        <div className="flex min-h-[60vh] items-center justify-center gap-2.5 text-[13px] text-slate-500" role="status" aria-live="polite">
            <span className="size-[18px] animate-spin rounded-full border-2 border-[#dbe4ee] border-t-[#1677ff]"/>
            <span>页面加载中</span>
        </div>
    }>
        {page}
    </Suspense>
);

export default createBrowserRouter([
    {path: '/admin/login', element: lazyLoad(<LoginPage/>)},
    {path: '/admin/github/callback', element: lazyLoad(<AuthCallback provider="GitHub"/>)},
    {path: '/admin/oidc/callback', element: lazyLoad(<AuthCallback provider="OIDC"/>)},
    {
        path: '/admin',
        element: lazyLoad(<AdminLayout/>),
        children: [
            {index: true, element: <Navigate to="/admin/agents" replace/>},
            {path: 'agents', element: lazyLoad(<AgentListPage/>)},
            {path: 'agents/:id', element: lazyLoad(<AgentDetailPage/>)},
            {path: 'agents-install', element: <Navigate to="/admin/agents-install/one-click" replace/>},
            {path: 'agents-install/one-click', element: lazyLoad(<AgentInstallOneClickPage/>)},
            {path: 'agents-install/manual', element: lazyLoad(<AgentInstallManualPage/>)},
            {path: 'api-keys', element: lazyLoad(<ApiKeyListPage/>)},
            {path: 'manage-api-keys', element: lazyLoad(<ManageApiKeyListPage/>)},
            {path: 'monitors', element: lazyLoad(<MonitorListPage/>)},
            {path: 'ddns', element: lazyLoad(<DDNSPage/>)},
            {path: 'alert-records', element: lazyLoad(<AlertRecordListPage/>)},
            {path: 'settings', element: lazyLoad(<SettingsPage/>)},
        ],
    },
    {path: '*', element: <Navigate to="/admin" replace/>},
]);
