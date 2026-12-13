import {Link, useLocation} from 'react-router-dom';
import {getNavigation, menuGroups} from './menu';
import {cn} from '@/lib/utils';
import {useRuntimeConfig} from '@/api/runtime';

export const AdminBrand = () => {
    const {data: runtime} = useRuntimeConfig();
    const name = runtime?.system.nameZh || runtime?.system.nameEn || 'Pika';

    return (
        <div className="flex min-w-0 items-center gap-2.5 text-base font-bold text-[#18202c] dark:text-[#e6e8ec]">
            <img src="/api/logo" alt="" className="size-5 shrink-0 object-contain"
                 onError={(event) => { event.currentTarget.src = '/logo.png'; }}/>
            <span className="truncate" title={name}>{name}</span>
        </div>
    );
};

export const AdminNavigation = ({onSelect}: {onSelect?: () => void}) => {
    const {pathname} = useLocation();
    const {item: current} = getNavigation(pathname);

    return (
        <nav aria-label="后台导航" className="space-y-2">
            {menuGroups.map(({label, items}) => (
                <div key={label}>
                    <div className="px-4 py-[5px] text-xs leading-5 text-[#626c7b] dark:text-slate-400">{label}</div>
                    {items.map(item => (
                        <Link key={item.key} to={item.path} onClick={onSelect}
                              aria-current={current === item ? 'page' : undefined}
                              className="my-0.5 block rounded-md">
                            <span className={cn(
                                'flex h-9 items-center gap-2.5 rounded-md px-4 text-sm transition-colors',
                                current === item
                                    ? 'bg-[#edf3ff] font-semibold text-[#2454a4] dark:bg-blue-500/15 dark:text-blue-300'
                                    : 'text-[#18202c] hover:bg-[#f6f7f9] dark:text-slate-200 dark:hover:bg-white/5',
                            )}>
                                {item.icon}
                                {item.label}
                            </span>
                        </Link>
                    ))}
                </div>
            ))}
        </nav>
    );
};

export const AdminSider = () => (
    <aside className="hidden w-[232px] shrink-0 flex-col border-r border-[#e7e9ee] lg:flex dark:border-[#272b33]">
        <Link to="/admin" className="flex h-14 shrink-0 items-center px-7">
            <AdminBrand/>
        </Link>
        <div className="thin-scrollbar min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 pb-6">
            <AdminNavigation/>
        </div>
    </aside>
);
