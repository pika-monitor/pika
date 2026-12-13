import {useState, type ComponentProps} from 'react';
import {useNavigate} from 'react-router-dom';
import {App, Button, Popconfirm, Space, Switch} from 'antd';
import type {ColumnsType} from 'antd/es/table';
import {Copy, Edit, Plus, RefreshCw, Terminal, Trash2} from 'lucide-react';
import {useMutation, useQuery, useQueryClient} from '@tanstack/react-query';
import dayjs from 'dayjs';
import copy from 'copy-to-clipboard';
import type {ApiKey} from '@/types';
import type {listApiKeys, deleteApiKey, getApiKeyRaw} from '@/api/apiKey';
import type ApiKeyModal from './ApiKeyModal';
import ShowApiKeyModal from './ShowApiKeyModal';
import {getErrorMessage} from '@/lib/utils';
import {useListParams} from '@/lib/useListParams';
import {PageHeader, type Action} from '@/components/PageHeader';
import {AdminDataTable} from '@/components/AdminDataTable';
import {EnabledStatus, ListSearch, ListTools} from '@/components/ListTools';

interface KeyListProps {
    statusSwitch?: boolean;
    title: string;
    cacheKey: string;
    list: typeof listApiKeys;
    remove: typeof deleteApiKey;
    enable: (id: string) => Promise<unknown>;
    disable: (id: string) => Promise<unknown>;
    getRaw?: typeof getApiKeyRaw;
    Editor: React.ComponentType<ComponentProps<typeof ApiKeyModal>>;
}

export default function KeyList({statusSwitch, title, cacheKey, list, remove, enable, disable, getRaw, Editor}: KeyListProps) {
    const {message} = App.useApp();
    const client = useQueryClient();
    const navigate = useNavigate();
    const {pageIndex, pageSize, filter, setFilter, handleTableChange} = useListParams('name');
    const [editor, setEditor] = useState<{id?: string} | null>(null);
    const [created, setCreated] = useState<ApiKey | null>(null);
    const {data, isFetching, isError, refetch} = useQuery({
        queryKey: ['admin', cacheKey, pageIndex, pageSize, filter],
        queryFn: async () => (await list(pageIndex, pageSize, filter || undefined)).data,
    });
    const refresh = () => client.invalidateQueries({queryKey: ['admin', cacheKey]});
    const toggle = useMutation({
        mutationFn: (key: ApiKey) => key.enabled ? disable(key.id) : enable(key.id),
        onSuccess: (_, key) => {
            message.success(`${title}已${key.enabled ? '禁用' : '启用'}`);
            return refresh();
        },
        onError: error => message.error(getErrorMessage(error, '操作失败')),
    });
    const deletion = useMutation({
        mutationFn: remove,
        onSuccess: () => {
            message.success('删除成功');
            if (pageIndex > 1 && data?.items.length === 1) handleTableChange({current: pageIndex - 1});
            return refresh();
        },
        onError: error => message.error(getErrorMessage(error, '删除失败')),
    });
    const copyKey = useMutation({
        mutationFn: async (id: string) => {
            const key = (await getRaw?.(id))?.data.key;
            if (!key || !(await copy(key))) throw new Error('复制密钥失败');
        },
        onSuccess: () => { message.success('复制成功'); },
        onError: error => message.error(getErrorMessage(error, '复制密钥失败')),
    });

    const columns: ColumnsType<ApiKey> = [
        {
            title: '名称', dataIndex: 'name', width: 180,
            render: name => <div className="truncate font-semibold" title={name}>{name}</div>,
        },
        {
            title, dataIndex: 'key', width: 242,
            render: (value, record) => (
                <div className="flex items-center gap-2">
                    <code className="truncate rounded bg-[#f1f4f8] px-2 py-1 text-xs dark:bg-slate-800">{value}</code>
                    {getRaw && <Button type="text" size="small" icon={<Copy size={14}/>} title="复制完整密钥"
                                       aria-label="复制完整密钥" loading={copyKey.isPending && copyKey.variables === record.id}
                                       onClick={() => copyKey.mutate(record.id)}/>}
                </div>
            ),
        },
        {
            title: '状态', dataIndex: 'enabled', width: 100,
            render: (enabled, record) => statusSwitch ? (
                <Switch checked={enabled} aria-label={`启用${title}「${record.name}」`}
                        loading={toggle.isPending && toggle.variables.id === record.id}
                        disabled={toggle.isPending} onChange={() => toggle.mutate(record)}/>
            ) : <EnabledStatus enabled={enabled}/>,
        },
        ...(['createdAt', 'updatedAt'] as const).map(field => ({
            title: field === 'createdAt' ? '创建时间' : '更新时间', dataIndex: field, width: 162,
            render: (value: number) => value ? dayjs(value).format('YYYY-MM-DD HH:mm') : '—',
        })),
        {
            title: '操作', key: 'action', fixed: 'end', width: statusSwitch ? 96 : 144,
            render: (_, record) => (
                <Space size={4}>
                    <Button type="text" size="small" title="编辑名称" aria-label="编辑名称"
                            icon={<Edit size={15}/>} onClick={() => setEditor({id: record.id})}/>
                    {!statusSwitch && (
                        <Button type="link" size="small" onClick={() => toggle.mutate(record)}
                                loading={toggle.isPending && toggle.variables.id === record.id}>
                            {record.enabled ? '禁用' : '启用'}
                        </Button>
                    )}
                    <Popconfirm title={`删除${title}「${record.name}」？`}
                                description={getRaw ? '删除后无法恢复，使用该密钥的探针将无法连接。' : '删除后使用该密钥的请求将被拒绝。'}
                                okText="删除" okButtonProps={{danger: true}} cancelText="取消"
                                onConfirm={() => deletion.mutate(record.id)}>
                        <Button type="text" size="small" danger icon={<Trash2 size={15}/>} title="删除" aria-label="删除"/>
                    </Popconfirm>
                </Space>
            ),
        },
    ];
    const actions: Action[] = [
        {key: 'create', label: '生成密钥', icon: <Plus size={16}/>, type: 'primary', onClick: () => setEditor({})},
        {key: 'refresh', label: '刷新', icon: <RefreshCw size={16}/>, loading: isFetching, onClick: () => refetch()},
    ];
    if (getRaw) actions.unshift({
        key: 'deploy', label: '部署指南', icon: <Terminal size={16}/>, onClick: () => navigate('/admin/agents-install/one-click'),
    });

    return (
        <div className="space-y-4">
            <PageHeader title={title} actions={actions}/>
            <ListTools total={data?.total} error={isError}>
                <ListSearch value={filter} placeholder="按密钥名称搜索" onSearch={setFilter}/>
            </ListTools>
            <AdminDataTable<ApiKey> columns={columns} dataSource={data?.items || []} loading={isFetching}
                rowKey="id" scroll={{x: statusSwitch ? 942 : 990}} tableLayout="fixed" onChange={handleTableChange}
                locale={{emptyText: isError ? '无法获取密钥' : filter ? '没有匹配的密钥' : `暂无${title}`}}
                pagination={{current: pageIndex, pageSize, total: data?.total || 0, showSizeChanger: true}}/>
            <Editor open={!!editor} apiKeyId={editor?.id} onCancel={() => setEditor(null)} onSuccess={key => {
                setEditor(null);
                if (key) setCreated(key);
                refresh();
            }}/>
            <ShowApiKeyModal title={title} apiKey={created} onClose={() => setCreated(null)}/>
        </div>
    );
}
