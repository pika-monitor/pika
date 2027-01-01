import {useLayoutEffect, useRef, useState} from 'react';
import {Navigate, Outlet, useLocation} from 'react-router-dom';
import {TechBackground} from '@/components/TechBackground';
import {readUser} from '@/lib/session';
import {AdminHeader} from './Header';
import {AdminSider} from './Sider';

export default function AdminLayout() {
    const [user] = useState(readUser);
    const {pathname} = useLocation();
    const content = useRef<HTMLElement>(null);

    useLayoutEffect(() => {
        content.current?.scrollTo(0, 0);
    }, [pathname]);

    if (!user) return <Navigate to="/admin/login" replace/>;

    return (
        <div className="admin-layout flex h-dvh overflow-hidden bg-[#f8f5f6] text-[#1d1618] dark:bg-[#0d0a0c] dark:text-[#f3ecee]">
            <AdminSider/>
            <div className="relative flex min-w-0 flex-1 flex-col overflow-hidden">
                <TechBackground/>
                <div className="relative z-10 flex min-h-0 flex-1 flex-col">
                    <AdminHeader userInfo={user}/>
                    <main ref={content} className="thin-scrollbar min-h-0 flex-1 overflow-auto overscroll-contain p-4 pb-10 md:px-6 md:pt-5">
                        <Outlet/>
                    </main>
                </div>
            </div>
        </div>
    );
}
