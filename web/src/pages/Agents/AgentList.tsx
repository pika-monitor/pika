import {createContext, useContext, useMemo, useState} from 'react';
import type {CSSProperties, HTMLAttributes} from 'react';
import {Link, useNavigate} from 'react-router-dom';
import type {MenuProps} from 'antd';
import {Alert, App, Button, Dropdown, Grid, Input, Segmented, Select, Space, Tag, Tooltip} from 'antd';
import type {ColumnsType} from 'antd/es/table';
import {Activity, ChevronDown, Search, Edit, Eye, EyeOff, FileWarning, GripVertical, Lock, MoreVertical, Play, Plus, PowerOff, RefreshCw, Shield, Tags, Trash2} from 'lucide-react';
import {useMutation, useQuery, useQueryClient} from '@tanstack/react-query';
import type {DragEndEvent} from '@dnd-kit/core';
import {DndContext, KeyboardSensor, PointerSensor, useSensor, useSensors} from '@dnd-kit/core';
import {restrictToVerticalAxis} from '@dnd-kit/modifiers';
import {
    arrayMove,
    SortableContext,
    sortableKeyboardCoordinates,
    useSortable,
    verticalListSortingStrategy,
} from '@dnd-kit/sortable';
import {CSS} from '@dnd-kit/utilities';
import dayjs from 'dayjs';
import {deleteAgent, getTags, listAgentsByAdmin, updateAgentEnabled, updateAgentOrder} from '@/api/agent.ts';
import type {Agent} from '@/types';
import {getErrorMessage} from '@/lib/utils';
import {agentStatus, filterAgents, type AgentStatus} from './agentListFilters';
import {PageHeader} from '@/components/PageHeader';
import {AdminDataTable} from '@/components/AdminDataTable';
import AgentEditModal from './AgentEditModal';
import BatchTagsModal from './BatchTagsModal';
import BatchTamperProtectionModal from './BatchTamperProtectionModal';
import BatchSSHLoginConfigModal from './BatchSSHLoginConfigModal';
import BatchVisibilityModal from './BatchVisibilityModal';
import BatchTrafficStatsModal from './BatchTrafficStatsModal';

type SortableRowHook = ReturnType<typeof useSortable>;

interface SortableRowContextValue {
    listeners?: SortableRowHook['listeners'];
    setActivatorNodeRef?: SortableRowHook['setActivatorNodeRef'];
}

interface SortableRowProps extends HTMLAttributes<HTMLTableRowElement> {
    'data-row-key': string;
}

const SortableRowContext = createContext<SortableRowContextValue>({});
const SortingDisabledContext = createContext(false);

const DragHandle = () => {
    const disabled = useContext(SortingDisabledContext);
    const {listeners, setActivatorNodeRef} = useContext(SortableRowContext);

    return (
        <Button
            ref={setActivatorNodeRef}
            type="text"
            size="small"
            icon={<GripVertical size={16}/>}
            disabled={disabled}
            aria-label="拖动调整探针顺序"
            title="拖动调整顺序"
            style={{cursor: disabled ? 'not-allowed' : 'grab', touchAction: 'none'}}
            {...listeners}
        />
    );
};

const SortableRow = (props: SortableRowProps) => {
    const disabled = useContext(SortingDisabledContext);
    const {
        attributes,
        listeners,
        setNodeRef,
        setActivatorNodeRef,
        transform,
        transition,
        isDragging,
    } = useSortable({id: props['data-row-key'], disabled});
    const style: CSSProperties = {
        ...props.style,
        transform: CSS.Translate.toString(transform),
        transition,
        ...(isDragging ? {position: 'relative', zIndex: 2} : {}),
    };
    const contextValue = useMemo(
        () => ({listeners, setActivatorNodeRef}),
        [listeners, setActivatorNodeRef],
    );

    return (
        <SortableRowContext.Provider value={contextValue}>
            <tr {...props} ref={setNodeRef} style={style} {...attributes}/>
        </SortableRowContext.Provider>
    );
};

const batchModals = {
    tags: BatchTagsModal,
    visibility: BatchVisibilityModal,
    traffic: BatchTrafficStatsModal,
    tamper: BatchTamperProtectionModal,
    ssh: BatchSSHLoginConfigModal,
};

const statusLabels = {all: '全部', online: '在线', offline: '离线', disabled: '已禁用'};
const statusColors = {online: 'bg-emerald-500', offline: 'bg-slate-400', disabled: 'bg-amber-500'};
const commonColumns = new Set(['sort', 'name', 'status', 'ip', 'tags', 'expireTime', 'lastSeenAt', 'action']);

const AgentList = () => {
    const navigate = useNavigate();
    const {message: messageApi, modal} = App.useApp();
    const queryClient = useQueryClient();

    const {md} = Grid.useBreakpoint();
    const [allColumns, setAllColumns] = useState(false);
    const [selectedRowKeys, setSelectedRowKeys] = useState<string[]>([]);
    const [batch, setBatch] = useState<keyof typeof batchModals>();
    const BatchModal = batch && batchModals[batch];
    const [editingAgentId, setEditingAgentId] = useState<string | undefined>(undefined);

    // 过滤条件
    const [keyword, setKeyword] = useState('');
    const [status, setStatus] = useState<AgentStatus>('all');
    const [selectedTags, setSelectedTags] = useState<string[]>([]);
    const sensors = useSensors(
        useSensor(PointerSensor, {activationConstraint: {distance: 4}}),
        useSensor(KeyboardSensor, {coordinateGetter: sortableKeyboardCoordinates}),
    );

    const {data: tags = []} = useQuery({
        queryKey: ['admin', 'agents', 'tags'],
        queryFn: async () => {
            const response = await getTags();
            return response.data.tags || [];
        },
    });

    const {
        data: agents = [],
        isLoading,
        isError,
        isFetching,
        refetch,
    } = useQuery({
        queryKey: ['admin', 'agents'],
        queryFn: async () => {
            const response = await listAgentsByAdmin();
            return response.data;
        },
    });

    const deleteMutation = useMutation({
        mutationFn: (agentId: string) => deleteAgent(agentId),
        onSuccess: (_, id) => {
            setSelectedRowKeys(keys => keys.filter(key => key !== id));
            messageApi.success('探针删除成功');
            queryClient.invalidateQueries({queryKey: ['admin', 'agents']});
        },
        onError: (error: unknown) => {
            messageApi.error(getErrorMessage(error, '删除探针失败'));
        },
    });

    const enabledMutation = useMutation({
        mutationFn: ({agentId, enabled}: {agentId: string; enabled: boolean}) => updateAgentEnabled(agentId, enabled),
        onSuccess: (_response, variables) => {
            messageApi.success(variables.enabled ? '主机已启用' : '主机已禁用');
            queryClient.invalidateQueries({queryKey: ['admin', 'agents']});
        },
        onError: (error: unknown, variables) => {
            messageApi.error(getErrorMessage(error, variables.enabled ? '启用主机失败' : '禁用主机失败'));
        },
    });

    const orderMutation = useMutation({
        mutationFn: (agentIds: string[]) => updateAgentOrder(agentIds),
        onMutate: async (agentIds) => {
            await queryClient.cancelQueries({queryKey: ['admin', 'agents'], exact: true});
            const previousAgents = queryClient.getQueryData<Agent[]>(['admin', 'agents']);
            if (previousAgents) {
                const agentsByID = new Map(previousAgents.map(agent => [agent.id, agent]));
                const reorderedAgents = agentIds
                    .map(agentID => agentsByID.get(agentID))
                    .filter((agent): agent is Agent => agent !== undefined);
                if (reorderedAgents.length === previousAgents.length) {
                    queryClient.setQueryData(['admin', 'agents'], reorderedAgents);
                }
            }
            return {previousAgents};
        },
        onSuccess: () => {
            messageApi.success('探针排序已保存');
        },
        onError: (error: unknown, _agentIds, context) => {
            if (context?.previousAgents) {
                queryClient.setQueryData(['admin', 'agents'], context.previousAgents);
            }
            messageApi.error(getErrorMessage(error, '保存探针排序失败'));
        },
        onSettled: () => {
            queryClient.invalidateQueries({queryKey: ['admin', 'agents'], exact: true});
        },
    });

    const handleReset = () => {
        setKeyword('');
        setStatus('all');
        setSelectedTags([]);
    };

    const closeEdit = () => setEditingAgentId(undefined);

    const handleDelete = (agent: Agent) => {
        modal.confirm({
            title: '删除探针',
            content: (
                <div>
                    <p>确定要删除探针「{agent.name || agent.hostname}」吗？</p>
                    <p className="text-red-500 text-sm mt-2">
                        警告：此操作将删除探针及其所有相关数据（指标数据、监控统计、审计结果等），且不可恢复！
                    </p>
                </div>
            ),
            okText: '确认删除',
            cancelText: '取消',
            okButtonProps: {danger: true},
            centered: true,
            onOk: async () => {
                try {
                    await deleteMutation.mutateAsync(agent.id);
                } catch {
                    // 错误提示已在 mutation 中处理
                }
            },
        });
    };

    const handleEnabledChange = (agent: Agent) => {
        if (!agent.enabled) {
            enabledMutation.mutate({agentId: agent.id, enabled: true});
            return;
        }

        modal.confirm({
            title: '禁用主机',
            content: `确定要禁用主机「${agent.name || agent.hostname}」吗？禁用期间接收到的数据将被忽略，也不会触发告警。`,
            okText: '确认禁用',
            cancelText: '取消',
            okButtonProps: {danger: true},
            centered: true,
            onOk: () => enabledMutation.mutateAsync({agentId: agent.id, enabled: false}),
        });
    };

    const {rows: filteredAgents, counts} = useMemo(
        () => filterAgents(agents, keyword, selectedTags, status),
        [agents, keyword, selectedTags, status],
    );
    const visibleIds = useMemo(() => new Set(filteredAgents.map(agent => agent.id)), [filteredAgents]);
    const hiddenCount = selectedRowKeys.filter(id => !visibleIds.has(id)).length;
    const filtering = !!keyword || status !== 'all' || selectedTags.length > 0;

    const handleDragEnd = ({active, over}: DragEndEvent) => {
        if (!over || active.id === over.id || orderMutation.isPending) {
            return;
        }

        const activeIndex = filteredAgents.findIndex(agent => agent.id === active.id);
        const overIndex = filteredAgents.findIndex(agent => agent.id === over.id);
        if (activeIndex < 0 || overIndex < 0) {
            return;
        }

        const reorderedVisibleAgents = arrayMove(filteredAgents, activeIndex, overIndex);
        let index = 0;
        const ids = agents.map(agent => visibleIds.has(agent.id) ? reorderedVisibleAgents[index++].id : agent.id);
        orderMutation.mutate(ids);
    };

    const columns: ColumnsType<Agent> = [
        {
            title: '',
            key: 'sort',
            fixed: md ? 'start' : false,
            align: 'center',
            width: 48,
            render: () => <DragHandle/>,
        },
        {
            title: '探针名称',
            key: 'name',
            fixed: md ? 'start' : false,
            width: 184,
            render: (_, agent) => (
                <div className="space-y-1">
                    <Link to={`/admin/agents/${agent.id}`} title={agent.name || agent.hostname}>
                        <span className="block truncate font-semibold text-[#18202c] hover:text-blue-600 dark:text-slate-100 dark:hover:text-blue-400">
                            {agent.name || agent.hostname || agent.id}
                        </span>
                    </Link>
                    <div className="truncate text-xs text-[#626c7b] dark:text-slate-400">
                        {[agent.os, agent.arch].filter(Boolean).join(' · ') || '—'}
                    </div>
                </div>
            ),
        },
        {
            title: '状态',
            key: 'status',
            width: 90,
            render: (_, agent) => {
                const state = agentStatus(agent);
                return (
                    <span className="flex items-center gap-2 whitespace-nowrap">
                        <span className={`size-2 rounded-full ${statusColors[state]}`}/>
                        {statusLabels[state]}
                    </span>
                );
            },
        },
        {
            title: '通信地址',
            dataIndex: 'ip',
            key: 'ip',
            width: 158,
            render: value => <div className="truncate font-mono text-xs" title={value}>{value || '—'}</div>,
        },
        {
            title: '标签',
            key: 'tags',
            width: 148,
            render: (_, {tags}) => tags?.length ? (
                <Tooltip title={tags.join('、')}>
                    <div className="flex min-w-0 items-center gap-1">
                        <span className="truncate rounded bg-[#f1f4f8] px-2 py-0.5 text-xs dark:bg-slate-800">{tags[0]}</span>
                        {tags.length > 1 && <span className="shrink-0 text-xs text-slate-500">+{tags.length - 1}</span>}
                    </div>
                </Tooltip>
            ) : '—',
        },
        {
            title: '可见性',
            dataIndex: 'visibility',
            key: 'visibility',
            width: 100,
            render: (visibility) => (
                <Tag color={visibility === 'public' ? 'green' : 'orange'}>
                    {visibility === 'public' ? '匿名可见' : '登录可见'}
                </Tag>
            ),
        },
        {
            title: '主机名',
            dataIndex: 'hostname',
            key: 'hostname',
            ellipsis: true,
            width: 150,
        },
        {
            title: 'IPv4',
            dataIndex: 'ipv4',
            key: 'ipv4',
            ellipsis: true,
            width: 160,
            render: (value) => (
                <span className="font-mono text-xs">{value || '-'}</span>
            ),
        },
        {
            title: 'IPv6',
            dataIndex: 'ipv6',
            key: 'ipv6',
            ellipsis: true,
            width: 200,
            render: (value) => (
                <span className="font-mono text-xs">{value || '-'}</span>
            ),
        },
        {
            title: '版本',
            dataIndex: 'version',
            key: 'version',
            width: 120,
            render: (value) => (
                <span className="font-mono text-xs whitespace-nowrap">{value || '-'}</span>
            ),
        },
        {
            title: '到期时间',
            dataIndex: 'expireTime',
            key: 'expireTime',
            width: 120,
            render: (val) => {
                if (!val) return '-';
                const expireDate = new Date(val as number);
                const now = new Date();
                const isExpired = expireDate < now;
                const daysLeft = Math.ceil((expireDate.getTime() - now.getTime()) / (1000 * 60 * 60 * 24));

                return (
                    <div className="space-y-1">
                        <div>{expireDate.toLocaleDateString('zh-CN')}</div>
                        {isExpired ? (
                            <Tag color="red" variant={'filled'}>已过期</Tag>
                        ) : daysLeft <= 7 ? (
                            <Tag color="orange" variant={'filled'}>{daysLeft}天后到期</Tag>
                        ) : daysLeft <= 30 ? (
                            <Tag color="gold" variant={'filled'}>{daysLeft}天后到期</Tag>
                        ) : null}
                    </div>
                );
            },
        },
        {
            title: '流量统计',
            key: 'trafficStats',
            width: 120,
            render: (_, record) => {
                const trafficStats = record.trafficStats;
                if (!trafficStats || !trafficStats.enabled) {
                    return <Tag variant={'filled'}>未启用</Tag>;
                }
                return (
                    <div className="space-y-1">
                        <Tag color="green" variant={'filled'}>已启用</Tag>
                        {trafficStats.limit > 0 && (
                            <span className="text-xs text-gray-500">
                                {(trafficStats.used / (1024 * 1024 * 1024)).toFixed(2)}GB / {(trafficStats.limit / (1024 * 1024 * 1024)).toFixed(0)}GB
                            </span>
                        )}
                    </div>
                );
            },
        },
        {
            title: '防篡改保护',
            key: 'tamperProtect',
            width: 120,
            render: (_, record) => {
                const config = record.tamperProtectConfig;
                if (!config || !config.enabled) {
                    return <Tag variant={'filled'}>未启用</Tag>;
                }
                return (
                    <div className="space-y-1">
                        <Tag color="green" variant={'filled'}>已启用</Tag>
                        {config.paths && config.paths.length > 0 && (
                            <span className="text-xs text-gray-500">{config.paths.length} 个路径</span>
                        )}
                    </div>
                );
            },
        },
        {
            title: 'SSH 登录监控',
            key: 'sshLogin',
            width: 120,
            render: (_, record) => {
                const config = record.sshLoginConfig;
                if (!config || !config.enabled) {
                    return <Tag variant={'filled'}>未启用</Tag>;
                }
                return <Tag color="green" variant={'filled'}>已启用</Tag>;
            },
        },
        {
            title: '备注',
            dataIndex: 'remark',
            key: 'remark',
            width: 200,
            ellipsis: true,
            render: (value) => (
                <span className="text-gray-700 dark:text-slate-300">{value || '-'}</span>
            ),
        },
        {
            title: '最后活跃',
            dataIndex: 'lastSeenAt',
            key: 'lastSeenAt',
            width: 160,
            render: (value) => (value ? dayjs(value).format('YYYY-MM-DD HH:mm') : '-'),
        },
        {
            title: '操作',
            key: 'action',
            width: 96,
            fixed: 'end',
            render: (_, record) => {
                const menuItems: MenuProps['items'] = [
                    {
                        key: 'view',
                        label: '查看详情',
                        icon: <Eye size={14}/>,
                        onClick: () => navigate(`/admin/agents/${record.id}`),
                    },
                    {
                        key: 'audit',
                        label: '安全审计',
                        icon: <Shield size={14}/>,
                        onClick: () => navigate(`/admin/agents/${record.id}?tab=audit`),
                    },
                    {
                        key: 'tamper',
                        label: '防篡改保护',
                        icon: <FileWarning size={14}/>,
                        onClick: () => navigate(`/admin/agents/${record.id}?tab=tamper`),
                    },
                    {
                        key: 'ssh-login',
                        label: 'SSH 登录监控',
                        icon: <Lock size={14}/>,
                        onClick: () => navigate(`/admin/agents/${record.id}?tab=ssh-login`),
                    },
                    {
                        key: 'edit',
                        label: '编辑信息',
                        icon: <Edit size={14}/>,
                        onClick: () => setEditingAgentId(record.id),
                    },
                    {
                        type: 'divider',
                    },
                    {
                        key: 'enabled',
                        label: record.enabled ? '禁用主机' : '启用主机',
                        icon: record.enabled ? <PowerOff size={14}/> : <Play size={14}/>,
                        danger: record.enabled,
                        disabled: enabledMutation.isPending,
                        onClick: () => handleEnabledChange(record),
                    },
                    {
                        type: 'divider',
                    },
                    {
                        key: 'delete',
                        label: '删除探针',
                        icon: <Trash2 size={14}/>,
                        danger: true,
                        onClick: () => handleDelete(record),
                    },
                ];

                return (
                    <Space size={2}>
                        <Button type="text" size="small" aria-label="编辑探针" title="编辑探针"
                                icon={<Edit size={15}/>} onClick={() => setEditingAgentId(record.id)}/>
                        <Dropdown menu={{items: menuItems}} trigger={['click']} placement="bottomRight">
                            <Button type="text" size="small" aria-label="更多操作" icon={<MoreVertical size={16}/>}/>
                        </Dropdown>
                    </Space>
                );
            },
        },
    ];

    const displayedColumns = allColumns ? columns : columns.filter(column => commonColumns.has(String(column.key)));
    const selectionWidth = 40;
    const tableWidth = displayedColumns.reduce((width, column) => width + Number(column.width), selectionWidth);

    const batchMenuItems: MenuProps['items'] = [
        {key: 'tags', icon: <Tags size={15}/>, label: '修改标签', onClick: () => setBatch('tags')},
        {key: 'visibility', icon: <EyeOff size={15}/>, label: '修改可见性', onClick: () => setBatch('visibility')},
        {key: 'traffic', icon: <Activity size={15}/>, label: '配置流量统计', onClick: () => setBatch('traffic')},
        {key: 'tamper', icon: <FileWarning size={15}/>, label: '配置防篡改保护', onClick: () => setBatch('tamper')},
        {key: 'ssh', icon: <Lock size={15}/>, label: '配置 SSH 登录监控', onClick: () => setBatch('ssh')},
    ];

    return (
        <div className="space-y-4">
            <PageHeader
                title="探针管理"
                extra={<Segmented aria-label="表格显示列" value={allColumns ? '全部列' : '常用列'}
                                  options={['常用列', '全部列']} onChange={value => setAllColumns(value === '全部列')}/>}
                actions={[
                    {
                        key: 'register',
                        label: '注册探针',
                        icon: <Plus size={16}/>,
                        onClick: () => navigate('/admin/agents-install/one-click'),
                        type: 'primary',
                    },
                    {
                        key: 'refresh',
                        label: '刷新',
                        loading: isFetching,
                        icon: <RefreshCw size={16}/>,
                        onClick: () => refetch(),
                    },
                ]}
            />

            <div className="flex flex-wrap items-center gap-2">
                <div className="max-w-full overflow-x-auto">
                    <Segmented<AgentStatus> aria-label="探针状态" value={status} onChange={setStatus}
                        options={(Object.keys(statusLabels) as AgentStatus[]).map(value => ({
                            value, label: `${statusLabels[value]} ${counts[value]}`,
                        }))}/>
                </div>
                <div className="min-w-0 flex-[1_1_230px] sm:max-w-[320px]">
                    <Input allowClear prefix={<Search size={15}/>} placeholder="名称、主机名、IP 或备注"
                           aria-label="搜索探针" value={keyword} onChange={event => setKeyword(event.target.value)}/>
                </div>
                {(tags.length > 0 || selectedTags.length > 0) && (
                    <div className="w-44 max-w-full">
                        <Select mode="multiple" allowClear placeholder="全部标签" aria-label="筛选标签"
                                style={{width: '100%'}} maxTagCount="responsive" value={selectedTags}
                                options={tags.map(tag => ({value: tag, label: tag}))} onChange={setSelectedTags}/>
                    </div>
                )}
                {filtering && <Button type="text" onClick={handleReset}>重置</Button>}
                <span className="ml-auto text-sm text-[#596273] dark:text-slate-400">共 {filteredAgents.length} 台</span>
            </div>

            {selectedRowKeys.length > 0 && (
                <div className="flex flex-wrap items-center gap-3 rounded-lg bg-[#edf3ff] px-4 py-2 dark:bg-blue-500/10">
                    <span aria-live="polite">
                        已选 {selectedRowKeys.length} 台{hiddenCount > 0 && `（其中 ${hiddenCount} 台不在当前筛选结果中）`}
                    </span>
                    <Dropdown menu={{items: batchMenuItems}} trigger={['click']}>
                        <Button type="primary">批量操作<ChevronDown size={14}/></Button>
                    </Dropdown>
                    <Button type="text" onClick={() => setSelectedRowKeys([])}>取消选择</Button>
                </div>
            )}

            {isError && <Alert type="error" showIcon title="探针列表加载失败"
                               action={<Button onClick={() => refetch()}>重试</Button>}/>}

            <SortingDisabledContext.Provider
                value={isLoading || isFetching || orderMutation.isPending || filteredAgents.length < 2}
            >
                <DndContext
                    sensors={sensors}
                    modifiers={[restrictToVerticalAxis]}
                    onDragEnd={handleDragEnd}
                >
                    <SortableContext
                        items={Array.from(visibleIds)}
                        strategy={verticalListSortingStrategy}
                    >
                        <AdminDataTable<Agent>
                            columns={displayedColumns}
                            locale={{emptyText: isError ? '无法获取探针' : filtering ? '没有符合条件的探针' : '暂无探针'}}
                            dataSource={filteredAgents}
                            loading={isLoading || isFetching}
                            rowKey="id"
                            components={{body: {row: SortableRow}}}
                            scroll={{x: tableWidth}}
                            tableLayout="fixed"
                            rowSelection={{
                                selectedRowKeys,
                                columnWidth: selectionWidth,
                                fixed: !!md,
                                onChange: keys => setSelectedRowKeys(keys.map(String)),
                                preserveSelectedRowKeys: true,
                            }}
                            pagination={false}
                        />
                    </SortableContext>
                </DndContext>
            </SortingDisabledContext.Provider>

            <AgentEditModal
                open={!!editingAgentId}
                agentId={editingAgentId}
                existingTags={tags}
                onCancel={closeEdit}
                onSuccess={closeEdit}
            />

            {BatchModal && (
                <BatchModal
                    open
                    agentIds={selectedRowKeys}
                    existingTags={tags}
                    onCancel={() => setBatch(undefined)}
                    onSuccess={() => {
                        setBatch(undefined);
                        setSelectedRowKeys([]);
                    }}
                />
            )}
        </div>
    );
};

export default AgentList;
