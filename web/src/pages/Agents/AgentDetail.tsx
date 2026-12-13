import {useState} from 'react';
import {useNavigate, useParams, useSearchParams} from 'react-router-dom';
import {Alert, Button, Segmented, Spin, Tabs, Tag} from 'antd';
import {ArrowLeft, Edit} from 'lucide-react';
import {useQuery} from '@tanstack/react-query';
import {getAgentForAdmin, getTags} from '@/api/agent';
import {formatDateTime} from '@/lib/format';
import {getErrorMessage} from '@/lib/utils';
import {PageHeader} from '@/components/PageHeader';
import {agentStatus} from './agentListFilters';
import AgentBasicInfo from './AgentBasicInfo';
import AgentAudit from './AgentAudit';
import AgentEditModal from './AgentEditModal';
import TamperProtectionConfig from './TamperProtectionConfig';
import TamperProtectionEvents from './TamperProtectionEvents';
import SSHLoginConfig from './SSHLoginConfig';
import SSHLoginEvents from './SSHLoginEvents';
import TrafficStats from './TrafficStats';

const states = {
    online: {color: 'success', label: '在线'},
    offline: {color: 'default', label: '离线'},
    disabled: {color: 'warning', label: '已禁用'},
};

function MonitorPanel({agentId, type}: {agentId: string; type: 'tamper' | 'ssh'}) {
    const [events, setEvents] = useState(false);
    const ssh = type === 'ssh';
    const Config = ssh ? SSHLoginConfig : TamperProtectionConfig;
    const Events = ssh ? SSHLoginEvents : TamperProtectionEvents;
    return (
        <div className="flex min-w-0 flex-col gap-5">
            <div>
                <Segmented value={events ? 'events' : 'config'} onChange={value => setEvents(value === 'events')}
                           options={[
                               {value: 'config', label: ssh ? '监控配置' : '保护配置'},
                               {value: 'events', label: ssh ? '登录事件' : '文件事件'},
                           ]}/>
            </div>
            <div hidden={events}><Config agentId={agentId}/></div>
            {events && <Events agentId={agentId}/>}
        </div>
    );
}

export default function AgentDetail() {
    const {id = ''} = useParams();
    const navigate = useNavigate();
    const [params, setParams] = useSearchParams();
    const [editing, setEditing] = useState(false);
    const {data: agent, isLoading, error, refetch} = useQuery({
        queryKey: ['admin', 'agents', 'detail', id],
        queryFn: async () => (await getAgentForAdmin(id)).data,
        enabled: !!id,
    });
    const {data: tags = []} = useQuery({
        queryKey: ['admin', 'agents', 'tags'],
        queryFn: async () => (await getTags()).data.tags || [],
        enabled: editing,
    });

    const back = (
        <Button type="text" icon={<ArrowLeft size={16}/>} onClick={() => navigate('/admin/agents')}>
            返回列表
        </Button>
    );
    if (isLoading) return <div className="grid place-items-center py-24"><Spin/></div>;
    if (!agent) return (
        <div className="space-y-4">
            {back}
            <Alert type="error" showIcon title="无法加载探针详情" description={getErrorMessage(error, '未找到探针')}
                   action={<Button onClick={() => refetch()}>重试</Button>}/>
        </div>
    );

    const state = states[agentStatus(agent)];
    const linux = agent.os?.toLowerCase().includes('linux');
    const items = [
        {key: 'info', label: '基本信息', children: <AgentBasicInfo agent={agent}/>},
        {key: 'traffic', label: '流量统计', children: <TrafficStats agentId={id}/>},
        {key: 'audit', label: '安全审计', children: <AgentAudit agentId={id}/>},
        {key: 'tamper', label: '防篡改保护', children: <MonitorPanel agentId={id} type="tamper"/>},
        {key: 'ssh-login', label: 'SSH 登录监控', children: <MonitorPanel agentId={id} type="ssh"/>},
    ].map(item => !linux && !['info', 'traffic'].includes(item.key)
        ? {...item, children: <Alert showIcon type="info" title={`${item.label}仅支持 Linux 系统`}/>}
        : item);
    const activeKey = items.find(item => item.key === params.get('tab'))?.key ?? 'info';

    return (
        <div className="min-w-0 space-y-3">
            <PageHeader title={
                <span className="flex flex-wrap items-center gap-3">
                    <span className="wrap-anywhere">{agent.name || agent.hostname || id}</span>
                    <Tag color={state.color}>{state.label}</Tag>
                </span>
            } extra={back} actions={[{
                key: 'edit', label: '编辑探针', type: 'primary', icon: <Edit size={16}/>, onClick: () => setEditing(true),
            }]}/>
            <div className="flex flex-wrap items-center gap-x-5 gap-y-2 text-sm text-[#596273] dark:text-slate-400">
                <span className="wrap-anywhere">{[agent.os, agent.arch, agent.version].filter(Boolean).join(' · ')}</span>
                <span>最后活跃 {formatDateTime(agent.lastSeenAt)}</span>
                <span>{agent.visibility === 'public' ? '匿名可见' : '登录可见'}</span>
                {agent.tags?.map(tag => <span key={tag} className="rounded bg-[#f1f4f8] px-2 py-0.5 text-xs wrap-anywhere dark:bg-slate-800">{tag}</span>)}
            </div>
            <Tabs key={id} activeKey={activeKey} items={items} styles={{header: {marginBottom: 20}}}
                  onChange={tab => {
                      const next = new URLSearchParams(params);
                      next.set('tab', tab);
                      setParams(next);
                  }}/>
            <AgentEditModal open={editing} agentId={id} existingTags={tags}
                            onCancel={() => setEditing(false)} onSuccess={() => setEditing(false)}/>
        </div>
    );
}
