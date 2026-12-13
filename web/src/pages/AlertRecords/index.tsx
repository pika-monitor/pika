import {App, Select, Tag} from 'antd';
import type {ColumnsType} from 'antd/es/table';
import {RefreshCw, Trash2} from 'lucide-react';
import {ListTools} from '@/components/ListTools';
import {useListParams} from '@/lib/useListParams';
import {clearAlertRecords, getAlertRecords} from '@/api/alert.ts';
import type {AlertRecord} from '@/types';
import dayjs from 'dayjs';
import {getErrorMessage} from '@/lib/utils';
import {PageHeader} from '@/components/PageHeader';
import {AdminDataTable} from '@/components/AdminDataTable';
import {useQuery, useQueryClient} from '@tanstack/react-query';
import {listAgentsByAdmin} from "@/api/agent.ts";

const AlertRecordList = () => {
    const {message: messageApi, modal} = App.useApp();
    const queryClient = useQueryClient();
    const {pageIndex, pageSize, filter: selectedAgentId, setFilter, handleTableChange} = useListParams('agentId', 20);

    // 使用 react-query 获取探针列表
    const {data: agentsData} = useQuery({
        queryKey: ['admin', 'agents'],
        queryFn: async () => {
            const response = await listAgentsByAdmin();
            return response.data;
        },
    });

    // 告警类型中文映射
    const alertTypeMap: Record<string, string> = {
        cpu: 'CPU使用率',
        memory: '内存使用率',
        disk: '磁盘使用率',
        network: '网速',
        traffic: '流量',
        cert: 'HTTPS证书',
        service: '服务下线',
        agent_offline: '探针离线',
        agent_expire: '机器到期',
    };

    // 告警级别映射
    const getLevelTag = (level: string) => {
        const config = {
            info: {color: 'blue', text: '信息'},
            warning: {color: 'orange', text: '警告'},
            critical: {color: 'red', text: '严重'},
        };
        const levelConfig = config[level as keyof typeof config] || {color: 'default', text: level};
        return <Tag color={levelConfig.color}>{levelConfig.text}</Tag>;
    };

    // 状态映射
    const getStatusTag = (status: string) => {
        const config = {
            firing: {color: 'red', text: '告警中'},
            resolved: {color: 'green', text: '已恢复'},
            notice: {color: 'blue', text: '通知'},
        };
        const statusConfig = config[status as keyof typeof config] || {color: 'default', text: status};
        return <Tag color={statusConfig.color}>{statusConfig.text}</Tag>;
    };

    // 格式化持续时间
    const formatDuration = (firedAt: number, resolvedAt: number | null, status: string) => {
        // 如果告警还在进行中，返回 "-"
        if (status === 'firing' || !resolvedAt || resolvedAt <= firedAt) {
            return '-';
        }

        const durationMs = resolvedAt - firedAt;
        const durationSec = Math.floor(durationMs / 1000);

        if (durationSec < 60) {
            return `${durationSec}秒`;
        }

        if (durationSec < 3600) {
            const minutes = Math.floor(durationSec / 60);
            const seconds = durationSec % 60;
            return `${minutes}分${seconds}秒`;
        }

        const hours = Math.floor(durationSec / 3600);
        const minutes = Math.floor((durationSec % 3600) / 60);
        const seconds = durationSec % 60;
        return `${hours}时${minutes}分${seconds}秒`;
    };

    // 计算探针选项
    const agentOptions = agentsData?.map((agent) => ({
        label: agent.name || agent.hostname || agent.id,
        value: agent.id,
    })) || [];

    const {
        data: alertPaging,
        isError,
        refetch,
        isFetching,
    } = useQuery({
        queryKey: ['admin', 'alert-records', pageIndex, pageSize, selectedAgentId],
        queryFn: () => getAlertRecords(pageIndex, pageSize, selectedAgentId || undefined),
    });

    // 清空记录
    const handleClear = () => {
        modal.confirm({
            title: '确认清空',
            content: selectedAgentId
                ? `确定清空探针「${agentOptions.find(item => item.value === selectedAgentId)?.label || selectedAgentId}」的所有告警记录并重置告警状态吗？此操作不可恢复。`
                : '确定清空所有探针的告警记录并重置告警状态吗？此操作不可恢复。',
            okText: '确定',
            okButtonProps: {danger: true},
            cancelText: '取消',
            onOk: async () => {
                try {
                    await clearAlertRecords(selectedAgentId || undefined);
                    messageApi.success('清空成功');
                    if (pageIndex !== 1) setFilter(selectedAgentId);
                    queryClient.invalidateQueries({queryKey: ['admin', 'alert-records']});
                } catch (error: unknown) {
                    messageApi.error(getErrorMessage(error, '清空失败'));
                }
            },
        });
    };

    const columns: ColumnsType<AlertRecord> = [
        {title: '状态', dataIndex: 'status', width: 100, render: getStatusTag},
        {
            title: '探针 / 规则', key: 'agent', width: 185,
            render: (_, record) => {
                const name = record.agentName || record.agentId || '—';
                const rule = record.configName || (record.configId && record.configId !== 'global' ? record.configId : '默认规则');
                return (
                    <div className="space-y-1">
                        <div className="truncate font-semibold" title={name}>{name}</div>
                        <div className="truncate text-xs text-[#596273] dark:text-slate-400" title={rule}>{rule}</div>
                    </div>
                );
            },
        },
        {title: '级别', dataIndex: 'level', width: 86, render: getLevelTag},
        {
            title: '告警内容', key: 'message', width: 300,
            render: (_, record) => (
                <div className="space-y-1">
                    <div className="font-medium">{alertTypeMap[record.alertType] || record.alertType}</div>
                    <div className="truncate text-xs text-[#596273] dark:text-slate-400" title={record.message}>{record.message}</div>
                </div>
            ),
        },
        {title: '触发时间', dataIndex: 'firedAt', width: 186, render: value => dayjs(value).format('YYYY-MM-DD HH:mm:ss')},
        {
            title: '持续时间', key: 'duration', width: 130,
            render: (_, record) => formatDuration(record.firedAt, record.resolvedAt, record.status),
        },
    ];

    return (
        <div className="space-y-4">
            <PageHeader title="告警记录" actions={[
                {key: 'refresh', label: '刷新', icon: <RefreshCw size={16}/>, loading: isFetching, onClick: () => refetch()},
                {
                    key: 'clear', label: selectedAgentId ? '清空该探针记录' : '清空全部记录',
                    icon: <Trash2 size={16}/>, danger: true, onClick: handleClear,
                    disabled: isFetching || isError || !alertPaging?.total,
                },
            ]}/>
            <ListTools total={alertPaging?.total} error={isError}>
                <div className="w-full sm:w-72">
                    <Select placeholder="全部探针" aria-label="按探针筛选" allowClear showSearch={{optionFilterProp: 'label'}}
                            style={{width: '100%'}} value={selectedAgentId || undefined}
                            onChange={value => setFilter(value || '')} options={agentOptions}/>
                </div>
            </ListTools>
            <AdminDataTable<AlertRecord>
                columns={columns}
                dataSource={alertPaging?.items || []}
                loading={isFetching}
                rowKey="id"
                scroll={{x: 1035}}
                tableLayout="fixed"
                locale={{emptyText: isError ? '无法获取告警记录' : '暂无告警记录'}}
                expandable={{expandedRowRender: record => <AlertDetails record={record}/>, columnWidth: 48}}
                pagination={{
                    current: pageIndex, pageSize, total: alertPaging?.total || 0,
                    showSizeChanger: true, showQuickJumper: true, pageSizeOptions: [10, 20, 50, 100],
                }}
                onChange={handleTableChange}
            />
        </div>
    );
};

function formatValue(type: string, value?: number, resolved = false) {
    if (value == null) return '—';
    if (type === 'network') return `${value.toFixed(2)} MB/s`;
    if (type === 'cert' || type === 'agent_expire') return `${value.toFixed(0)} 天`;
    if (type === 'service' || type === 'agent_offline') {
        return resolved && value === 0 ? '已在线' : `${value.toFixed(0)} 秒`;
    }
    return `${value.toFixed(2)}%`;
}

function AlertDetails({record}: {record: AlertRecord}) {
    const fields = [
        ['记录 ID', record.id],
        ['阈值', formatValue(record.alertType, record.threshold)],
        ['告警值', formatValue(record.alertType, record.actualValue)],
        ['恢复值', record.status === 'resolved' ? formatValue(record.alertType, record.resolvedValue, true) : '—'],
        ['恢复时间', record.resolvedAt ? dayjs(record.resolvedAt).format('YYYY-MM-DD HH:mm:ss') : '—'],
    ];
    return (
        <div className="sticky left-0 w-fit max-w-[calc(100vw-64px)] space-y-3 px-2 py-1 lg:max-w-[calc(100vw-340px)]">
            <div className="whitespace-pre-wrap wrap-anywhere">{record.message}</div>
            <dl className="m-0 flex flex-wrap gap-x-10 gap-y-3">
                {fields.map(([label, value]) => (
                    <div key={label}>
                        <dt className="text-xs text-[#596273] dark:text-slate-400">{label}</dt>
                        <dd className="m-0 mt-1">{value}</dd>
                    </div>
                ))}
            </dl>
        </div>
    );
}

export default AlertRecordList;
