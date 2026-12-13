import {useState} from 'react';
import {useListParams} from '@/lib/useListParams';
import {EnabledStatus, ListSearch, ListTools} from '@/components/ListTools';
import {App, Button, Space, Tag} from 'antd';
import type {ColumnsType} from 'antd/es/table';
import {Edit, Plus, RefreshCw, Trash2} from 'lucide-react';
import dayjs from 'dayjs';
import {useMutation, useQuery, useQueryClient} from '@tanstack/react-query';
import {deleteMonitor, listMonitors} from '@/api/monitor.ts';
import type {MonitorTask} from '@/types';
import {getErrorMessage} from '@/lib/utils';
import {PageHeader} from '@/components/PageHeader';
import {AdminDataTable} from '@/components/AdminDataTable';
import MonitorModal from './MonitorModal';

const MonitorList = () => {
    const {message, modal} = App.useApp();
    const queryClient = useQueryClient();

    const [modalVisible, setModalVisible] = useState(false);
    const [editingMonitorId, setEditingMonitorId] = useState<string>(undefined);
    const {pageIndex, pageSize, filter: keyword, setFilter, handleTableChange} = useListParams('keyword');

    const {
        data: monitorPaging,
        isError,
        isFetching,
        refetch,
    } = useQuery({
        queryKey: ['admin', 'monitors', pageIndex, pageSize, keyword],
        queryFn: async () => {
            const response = await listMonitors(
                pageIndex,
                pageSize,
                keyword || undefined,
            );
            return response.data;
        },
    });

    const deleteMutation = useMutation({
        mutationFn: deleteMonitor,
        onSuccess: () => {
            message.success('删除成功');
            queryClient.invalidateQueries({queryKey: ['admin', 'monitors']});
        },
        onError: (error: unknown) => {
            message.error(getErrorMessage(error, '删除失败'));
        },
    });

    const handleCreate = () => {
        setEditingMonitorId(undefined);
        setModalVisible(true);
    };

    const handleEdit = (monitor: MonitorTask) => {
        setEditingMonitorId(monitor.id);
        setModalVisible(true);
    };

    const handleDelete = (monitor: MonitorTask) => {
        modal.confirm({
            title: '删除监控项',
            content: `确定要删除监控「${monitor.name}」吗？`,
            okButtonProps: {danger: true},
            onOk: async () => {
                try {
                    await deleteMutation.mutateAsync(monitor.id);
                } catch {
                    // 错误提示已在 mutation 中处理
                }
            },
        });
    };

    const columns: ColumnsType<MonitorTask> = [
        {
            title: '名称',
            dataIndex: 'name',
            width: 172,
            render: (_, record) => (
                <div className="flex flex-col">
                    <span className="truncate font-semibold" title={record.name}>{record.name}</span>
                    {record.description ? (
                        <span className="truncate text-xs text-gray-500 dark:text-gray-400" title={record.description}>{record.description}</span>
                    ) : null}
                </div>
            ),
        },
        {
            title: '类型',
            dataIndex: 'type',
            width: 80,
            render: (type) => {
                let color = 'green';
                if (type === 'tcp') color = 'blue';
                else if (type === 'icmp' || type === 'ping') color = 'purple';

                return (
                    <Tag color={color} style={{textTransform: 'uppercase'}}>
                        {type === 'ping' ? 'icmp' : type}
                    </Tag>
                );
            },
        },
        {
            title: '目标',
            dataIndex: 'target',
            width: 216,
            ellipsis: true,
        },
        {
            title: '探针范围',
            dataIndex: 'agentIds',
            width: 174,
            render: (_, record) => {
                const names = record.agentNames?.length ? record.agentNames : record.agentIds;
                if (!names?.length && !record.tags?.length) return '全部探针';
                return (
                    <div className="space-y-1">
                        {!!names?.length && <div className="truncate" title={names.join('、')}>探针 · {names.join('、')}</div>}
                        {!!record.tags?.length && <div className="truncate" title={record.tags.join('、')}>标签 · {record.tags.join('、')}</div>}
                    </div>
                );
            },
        },
        {
            title: '状态',
            dataIndex: 'enabled',
            width: 100,
            render: enabled => <EnabledStatus enabled={enabled}/>,
        },
        {
            title: '可见性',
            dataIndex: 'visibility',
            width: 100,
            render: visibility => visibility === 'public' ? '匿名可见' : '登录可见',
        },
        {
            title: '更新时间',
            dataIndex: 'updatedAt',
            width: 162,
            render: (value: number) => dayjs(value).format('YYYY-MM-DD HH:mm'),
        },
        {
            title: '操作',
            width: 96,
            fixed: 'end',
            render: (_, record) => (
                <Space size={4}>
                    <Button type="text" size="small" title="编辑" aria-label="编辑监控" icon={<Edit size={15}/>}
                            onClick={() => handleEdit(record)}/>
                    <Button type="text" size="small" danger title="删除" aria-label="删除监控" icon={<Trash2 size={15}/>}
                            onClick={() => handleDelete(record)}/>
                </Space>
            ),
        },
    ];

    const dataSource = monitorPaging?.items || [];
    const total = monitorPaging?.total || 0;

    return (
        <div className="space-y-4">
            <PageHeader
                title="服务监控"
                actions={[
                    {
                        key: 'create',
                        label: '新建监控',
                        icon: <Plus size={16}/>,
                        type: 'primary',
                        onClick: handleCreate,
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

            <ListTools total={monitorPaging?.total} error={isError}>
                <ListSearch value={keyword} placeholder="按名称或目标搜索" onSearch={setFilter}/>
            </ListTools>
            <AdminDataTable<MonitorTask>
                locale={{emptyText: isError ? '无法加载数据' : keyword ? '没有匹配的配置' : '暂无配置'}}
                columns={columns}
                dataSource={dataSource}
                loading={isFetching}
                rowKey="id"
                scroll={{x: 1100}}
                tableLayout="fixed"
                pagination={{
                    current: pageIndex,
                    pageSize,
                    total,
                    showSizeChanger: true,
                }}
                onChange={handleTableChange}
            />

            <MonitorModal
                open={modalVisible}
                monitorId={editingMonitorId}
                onCancel={() => {
                    setModalVisible(false);
                    setEditingMonitorId(undefined);
                }}
                onSuccess={() => {
                    setModalVisible(false);
                    setEditingMonitorId(undefined);
                }}
            />
        </div>
    );
};

export default MonitorList;
