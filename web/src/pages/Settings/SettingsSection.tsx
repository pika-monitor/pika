import type {PropsWithChildren, ReactNode} from 'react';
import {Alert, Button, Spin} from 'antd';
import {cn} from '@/lib/utils';

interface SettingsSectionProps {
    title: string;
    description?: ReactNode;
    /** 渲染与上一区块的分隔线，首个区块传 false */
    divided?: boolean;
    className?: string;
    /** 标题行右侧内容（如操作按钮） */
    extra?: ReactNode;
    children: ReactNode;
}

/** 设置页内部的平铺分区：标题 + 描述 + 内容，用分隔线取代嵌套卡片。 */
export const SettingsSection = ({title, description, divided = true, className, extra, children}: SettingsSectionProps) => (
    <section className={cn(divided && 'mt-6 border-t border-[#e7e9ee] pt-5 dark:border-[#272b33]', className)}>
        <div className="flex min-w-0 flex-wrap items-center justify-between gap-3">
            <h2 className="m-0 text-base font-semibold text-[#18202c] dark:text-[#e6e8ec]">{title}</h2>
            {extra ? <div className="shrink-0">{extra}</div> : null}
        </div>
        {description ? (
            <p className="mt-1 mb-0 text-sm leading-6 text-[#596273] dark:text-[#9ba1ab]">{description}</p>
        ) : null}
        <div className="mt-4">{children}</div>
    </section>
);

/** 设置页底部的操作按钮行。 */
export const SettingsActions = ({children}: PropsWithChildren) => (
    <div className="sticky bottom-0 z-10 mt-4 flex flex-wrap items-center gap-2 border-t border-[#e7e9ee] bg-white py-4 dark:border-[#272b33] dark:bg-[#0f1115]">
        {children}
    </div>
);

export function SettingsStatus({loading, retry}: {loading: boolean; retry: () => void}) {
    if (loading) return <div className="grid place-items-center py-20"><Spin/></div>;
    return <Alert type="error" showIcon title="设置加载失败" action={<Button onClick={retry}>重试</Button>}/>;
}
