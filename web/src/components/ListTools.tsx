import type {ReactNode} from 'react';
import {Alert, Input} from 'antd';

export function ListSearch({value, placeholder, onSearch}: {
    value: string;
    placeholder: string;
    onSearch: (value: string) => void;
}) {
    return (
        <div className="w-full sm:w-72">
            <Input.Search key={value} allowClear aria-label={placeholder} placeholder={placeholder}
                          defaultValue={value}
                          onChange={event => {
                              if (value && !event.target.value && event.type !== 'click') onSearch('');
                          }}
                          onSearch={onSearch}/>
        </div>
    );
}

export function ListTools({children, total, error}: {children: ReactNode; total?: number; error: boolean}) {
    return (
        <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
                {children}
                {total != null && <span className="text-sm text-[#596273] dark:text-slate-400">共 {total} 条</span>}
            </div>
            {error && <Alert type="error" showIcon title="列表加载失败，请点击刷新重试"/>}
        </div>
    );
}

export function EnabledStatus({enabled}: {enabled: boolean}) {
    return (
        <span className="inline-flex items-center gap-2 whitespace-nowrap">
            <span className={`size-2 rounded-full ${enabled ? 'bg-emerald-500' : 'bg-slate-400'}`}/>
            {enabled ? '已启用' : '已禁用'}
        </span>
    );
}
