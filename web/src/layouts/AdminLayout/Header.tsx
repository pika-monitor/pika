import {ThemeToggle} from '@/components/ThemeToggle';
import {clearSession} from '@/lib/session';
import {useLocation, useNavigate} from 'react-router-dom';
import type {MenuProps} from 'antd';
import {App as AntApp, Button, Dropdown} from 'antd';
import {BookOpen, ChevronDown, Eye, KeyRound, LogOut, User as UserIcon} from 'lucide-react';
import {logout} from '@/api/auth';
import {AdminMobileNav} from './MobileNav';
import type {User} from '@/types';
import {getNavigation} from './menu';

export const AdminHeader = ({userInfo}: {userInfo: User}) => {
    const navigate = useNavigate();
    const location = useLocation();
    const {message: messageApi, modal} = AntApp.useApp();
    const {group, item} = getNavigation(location.pathname);
    const currentPageLabel = item?.label ?? '部署指南';

    const handleLogout = () => {
        modal.confirm({
            title: '确认退出',
            content: '确定要退出登录吗？',
            onOk: async () => {
                try {
                    await logout();
                } finally {
                    clearSession();
                    messageApi.success('已退出登录');
                    navigate('/');
                }
            },
        });
    };

    const userMenuItems: MenuProps['items'] = [
        {
            key: 'passkeys',
            icon: <KeyRound size={16} strokeWidth={2}/>,
            label: '通行密钥',
            onClick: () => navigate('/admin/settings?tab=passkeys'),
        },
        {type: 'divider'},
        {key: 'logout', icon: <LogOut size={16} strokeWidth={2}/>, label: '退出登录', onClick: handleLogout},
    ];

    return (
        <header className="flex h-14 shrink-0 items-center justify-between gap-2 border-b border-[#e7e9ee] bg-white px-3 sm:px-4 lg:px-6 dark:border-[#272b33] dark:bg-[#0f1115]">
            <div className="flex min-w-0 items-center gap-2.5 text-sm">
                <AdminMobileNav/>
                <span className="text-[#596273] max-sm:hidden dark:text-slate-400">{group}</span>
                <span className="text-[#626c7b] max-sm:hidden" aria-hidden="true">/</span>
                <strong className="truncate font-semibold">{currentPageLabel}</strong>
            </div>
            <div className="flex shrink-0 items-center gap-1">
                <div className="max-sm:hidden">
                    <Button type="text" icon={<Eye size={16}/>} href="/" target="_blank" rel="noopener">公共页面</Button>
                </div>
                <Button type="text" style={{paddingInline: 8}} aria-label="部署指南" icon={<BookOpen size={16}/>}
                        onClick={() => navigate('/admin/agents-install/one-click')}>
                    <span className="max-sm:hidden">部署指南</span>
                </Button>
                <ThemeToggle/>
                <Dropdown menu={{items: userMenuItems}} placement="bottomRight" trigger={['click']}>
                    <Button type="text" style={{paddingInline: 8}} aria-label="账户菜单" icon={<UserIcon size={16}/>}>
                        <span className="max-w-[120px] truncate max-sm:hidden">{userInfo.username}</span>
                        <ChevronDown size={14}/>
                    </Button>
                </Dropdown>
            </div>
        </header>
    );
};
