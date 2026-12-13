import type {ReactNode} from 'react';
import {Alert, Button, Progress, Spin, Tag, Typography} from 'antd';
import {RefreshCw} from 'lucide-react';
import {useQuery, useQueryClient} from '@tanstack/react-query';
import dayjs from 'dayjs';
import {getAgentLatestMetricsForAdmin} from '@/api/agent';
import {formatBytes, formatDateTime, formatSpeed, formatUptime} from '@/lib/format';
import type {Agent} from '@/types';

function Field({label, children}: {label: string; children: ReactNode}) {
    return (
        <div className="grid grid-cols-[5.5rem_minmax(0,1fr)] gap-3 py-2">
            <dt className="wrap-anywhere text-[#596273] dark:text-slate-400">{label}</dt>
            <dd className="m-0 wrap-anywhere">{children}</dd>
        </div>
    );
}

function Address({value}: {value?: string}) {
    return value ? (
        <Typography.Text copyable={{text: value}} style={{fontFamily: 'monospace', overflowWrap: 'anywhere'}}>
            {value}
        </Typography.Text>
    ) : <>未获取</>;
}

function Usage({label, percent, detail}: {label: string; percent?: number; detail?: string}) {
    return (
        <div className="min-w-0 p-4">
            <div className="text-sm text-[#596273] dark:text-slate-400">{label}</div>
            <div className="mt-1 text-xl font-semibold">{percent == null ? '—' : `${percent.toFixed(1)}%`}</div>
            {percent != null && <Progress size="small" percent={percent} showInfo={false} strokeColor="#2563eb"/>}
            <div className="mt-1 text-xs text-[#596273] dark:text-slate-400">{detail || '暂无数据'}</div>
        </div>
    );
}

function Expiration({time}: {time?: number}) {
    if (!time) return <>未设置</>;
    const remaining = time - Date.now();
    const days = Math.ceil(remaining / 86400000);
    return (
        <div className="flex flex-wrap items-center gap-2">
            {dayjs(time).format('YYYY-MM-DD')}
            {days <= 30 && <Tag color={days <= 0 ? 'red' : days <= 7 ? 'orange' : 'gold'}>
                {days <= 0 ? '已过期' : `${days} 天后到期`}
            </Tag>}
        </div>
    );
}

export default function AgentBasicInfo({agent}: {agent: Agent}) {
    const client = useQueryClient();
    const {data, isLoading, isFetching, isError, refetch} = useQuery({
        queryKey: ['admin', 'agent', agent.id, 'metrics', 'latest'],
        queryFn: async () => {
            try {
                return (await getAgentLatestMetricsForAdmin(agent.id)).data;
            } catch (error) {
                if ((error as {response?: {status: number}}).response?.status === 404) return null;
                throw error;
            }
        },
    });
    const interfaces = (data?.networkInterfaces ?? []).map(item => ({
        name: item.interface,
        addresses: [...new Set((item.addrs ?? []).map(addr => addr.trim()).filter(Boolean))],
    })).filter(item => item.addresses.length);
    const {cpu, memory, disk, network, host} = data ?? {};
    const sectionTitle = 'm-0 text-base font-semibold';
    const panel = 'min-w-0 rounded-lg border border-[#e7e9ee] p-4 sm:p-5 dark:border-[#272b33]';

    return (
        <div className="space-y-5 tabular-nums">
            <section>
                <div className="mb-3 flex flex-wrap items-center gap-3">
                    <h2 className={sectionTitle}>资源概览</h2>
                    {!!data?.timestamp && <span className="text-xs text-[#596273] dark:text-slate-400">
                        最近接收 {formatDateTime(data.timestamp)}
                    </span>}
                    <div className="ml-auto">
                        <Button size="small" icon={<RefreshCw size={14}/>} loading={isFetching} onClick={() => {
                            refetch();
                            client.invalidateQueries({queryKey: ['admin', 'agents', 'detail', agent.id]});
                        }}>刷新</Button>
                    </div>
                </div>
                {isError && <Alert type="warning" showIcon title="指标刷新失败，请稍后重试"/>}
                {isLoading ? <div className="grid place-items-center py-10"><Spin/></div> : data ? (
                    <div className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-[#e7e9ee] bg-[#e7e9ee] lg:grid-cols-4 dark:border-[#272b33] dark:bg-[#272b33] [&>div]:bg-white dark:[&>div]:bg-[#171a21]">
                        <Usage label="CPU 使用率" percent={cpu?.usagePercent}
                               detail={cpu?.logicalCores ? `${cpu.logicalCores} 个逻辑核心` : cpu?.modelName}/>
                        <Usage label="内存使用率" percent={memory?.usagePercent}
                               detail={memory && `${formatBytes(memory.used, 1)} / ${formatBytes(memory.total, 1)}`}/>
                        <Usage label="磁盘平均使用率" percent={disk?.usagePercent}
                               detail={disk && `${formatBytes(disk.used, 1)} / ${formatBytes(disk.total, 1)}`}/>
                        <div className="min-w-0 p-4">
                            <div className="text-[#596273] dark:text-slate-400">网络速率</div>
                            <div className="mt-2 flex flex-wrap justify-between gap-1">接收 <strong>{network ? formatSpeed(network.totalBytesRecvRate) : '—'}</strong></div>
                            <div className="mt-2 flex flex-wrap justify-between gap-1">发送 <strong>{network ? formatSpeed(network.totalBytesSentRate) : '—'}</strong></div>
                        </div>
                    </div>
                ) : !isError && <Alert type="info" showIcon title="暂无可用的指标数据"/>}
            </section>
            <div className="grid items-start gap-5 lg:grid-cols-2">
                <section className={panel}>
                    <h2 className={sectionTitle}>主机信息</h2>
                    <dl className="mt-3 mb-0">
                        <Field label="主机名">{agent.hostname || '—'}</Field>
                        <Field label="探针 ID"><Address value={agent.id}/></Field>
                        <Field label="处理器">{cpu?.modelName || '—'}</Field>
                        <Field label="运行时间">{formatUptime(host?.uptime)}</Field>
                        <Field label="到期时间"><Expiration time={agent.expireTime}/></Field>
                        <Field label="创建时间">{formatDateTime(agent.createdAt)}</Field>
                        <Field label="更新时间">{formatDateTime(agent.updatedAt)}</Field>
                        <Field label="备注"><span className="whitespace-pre-wrap">{agent.remark || '未填写'}</span></Field>
                    </dl>
                </section>
                <section className={panel}>
                    <h2 className={sectionTitle}>网络地址</h2>
                    <dl className="mt-3 mb-0">
                        <Field label="通信地址"><Address value={agent.ip}/></Field>
                        <Field label="公网 IPv4"><Address value={agent.ipv4}/></Field>
                        <Field label="公网 IPv6"><Address value={agent.ipv6}/></Field>
                    </dl>
                    <h3 className="mt-4 mb-2 border-t border-[#e7e9ee] pt-4 text-sm font-semibold dark:border-[#272b33]">网卡地址</h3>
                    {interfaces.length ? (
                        <dl className="m-0">
                            {interfaces.map(item => (
                                <Field key={item.name} label={item.name}>
                                    {item.addresses.map(address => <div key={address}><Address value={address}/></div>)}
                                </Field>
                            ))}
                        </dl>
                    ) : <span className="text-sm text-slate-500">{isLoading ? '加载中…' : '暂无网卡地址'}</span>}
                </section>
            </div>
        </div>
    );
}
