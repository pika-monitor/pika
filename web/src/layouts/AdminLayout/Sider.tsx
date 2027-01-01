import {Link, useLocation} from 'react-router-dom';
import {getNavigation, menuGroups} from './menu';
import {cn} from '@/lib/utils';
import {useRuntimeConfig} from '@/api/runtime';

export const AdminBrand = () => {
    const {data: runtime} = useRuntimeConfig();
    const name = runtime?.system.nameZh || runtime?.system.nameEn || 'Pika';

    return (
        <div className="flex min-w-0 items-center gap-2.5 text-base font-bold text-[#fff5f6]">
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
                    <div className="px-4 py-[5px] text-xs leading-5 text-[#e2b6bf] dark:text-[#d29ea8]">{label}</div>
                    {items.map(item => (
                        <Link key={item.key} to={item.path} onClick={onSelect}
                              aria-current={current === item ? 'page' : undefined}
                              className="my-0.5 block rounded-md">
                            <span className={cn(
                                'flex h-9 items-center gap-2.5 rounded-md px-4 text-sm transition-colors',
                                current === item
                                    ? 'bg-white/18 font-semibold text-white ring-1 ring-white/15 dark:bg-[#e11d48]/28 dark:ring-white/12'
                                    : 'text-[#f8ebee]/90 hover:bg-white/10 hover:text-white dark:text-[#f9e6ea]/85 dark:hover:bg-white/8',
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
    <aside className="hidden w-[232px] shrink-0 flex-col border-r border-[#681020] bg-gradient-to-b from-[#781224] to-[#560c19] text-[#f8ebee] lg:flex dark:border-[#5c1422] dark:from-[#4a0c18] dark:to-[#2e070f]">
        <Link to="/admin" className="flex h-14 shrink-0 items-center border-b border-white/12 px-7">
            <AdminBrand/>
        </Link>
        <div className="thin-scrollbar min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 pt-2 pb-6">
            <AdminNavigation/>
        </div>
    </aside>
);
