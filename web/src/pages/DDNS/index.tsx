import {useState} from 'react';
import {useListParams} from '@/lib/useListParams';
import {EnabledStatus, ListSearch, ListTools} from '@/components/ListTools';
import {App, Button, Dropdown, Space, Tag, Tooltip} from 'antd';
import type {ColumnsType} from 'antd/es/table';
import type {MenuProps} from 'antd';
import {PageHeader} from '@/components/PageHeader';
import {AdminDataTable} from '@/components/AdminDataTable';
import {Globe, MoreVertical, Plus, RefreshCw, Settings} from 'lucide-react';
import dayjs from 'dayjs';
import type {DDNSConfig} from '@/types';
import {deleteDDNSConfig, disableDDNSConfig, enableDDNSConfig, getDDNSConfigs, triggerDDNSUpdate,} from '@/api/ddns';
import {getErrorMessage} from '@/lib/utils';
import DDNSModal from './DDNSModal.tsx';
import RecordsDrawer from './RecordsDrawer.tsx';
import DNSProviderModal from './DNSProviderModal.tsx';
import {useQuery, useQueryClient} from '@tanstack/react-query';

const DDNSPage = () => {
    const {message, modal} = App.useApp();
    const queryClient = useQueryClient();
    const {pageIndex, pageSize, filter: keyword, setFilter, handleTableChange} = useListParams('keyword');
    const [modalOpen, setModalOpen] = useState(false);
    const [recordsDrawerOpen, setRecordsDrawerOpen] = useState(false);
    const [providerModalOpen, setProviderModalOpen] = useState(false);
    const [selectedConfig, setSelectedConfig] = useState<DDNSConfig | null>(null);

    const providerNames: Record<string, string> = {
        aliyun: '阿里云',
        tencentcloud: '腾讯云',
        cloudflare: 'Cloudflare',
        huaweicloud: '华为云',
    };

    const {
        data: ddnsPaging,
        isError,
        isFetching,
        refetch,
    } = useQuery({
        queryKey: ['admin', 'ddns', pageIndex, pageSize, keyword],
        queryFn: async () => {
            const response = await getDDNSConfigs(pageIndex, pageSize, keyword || undefined);
            return response.data;
        },
    });

    const handleCreate = () => {
        setSelectedConfig(null);
        setModalOpen(true);
    };

    const handleUpdate = (config: DDNSConfig) => {
        setSelectedConfig(config);
        setModalOpen(true);
    };

    const handleViewRecords = (config: DDNSConfig) => {
        setSelectedConfig(config);
        setRecordsDrawerOpen(true);
    };

    const handleToggleStatus = async (config: DDNSConfig) => {
        try {
            if (config.enabled) {
                await disableDDNSConfig(config.id);
                message.success('已禁用');
            } else {
                await enableDDNSConfig(config.id);
                message.success('已启用');
            }
            queryClient.invalidateQueries({queryKey: ['admin', 'ddns']});
        } catch (error: unknown) {
            message.error(getErrorMessage(error, '操作失败'));
        }
    };

    const handleDelete = (config: DDNSConfig) => {
        modal.confirm({
            title: '删除 DDNS 配置',
            content: `确定要删除 DDNS 配置"${config.name}"吗？删除后将无法恢复。`,
            okButtonProps: {danger: true},
            onOk: async () => {
                try {
                    await deleteDDNSConfig(config.id);
                    message.success('删除成功');
                    queryClient.invalidateQueries({queryKey: ['admin', 'ddns']});
                } catch (error: unknown) {
                    message.error(getErrorMessage(error, '删除失败'));
                }
            },
        });
    };

    const handleTrigger = async (config: DDNSConfig) => {
        try {
            await triggerDDNSUpdate(config.id);
            message.success('DDNS 更新触发成功，探针将在几秒内上报 IP 并更新记录');
        } catch (error: unknown) {
            message.error(getErrorMessage(error, '触发失败'));
        }
    };

    const columns: ColumnsType<DDNSConfig> = [
        {
            title: '配置名称',
            dataIndex: 'name',
            width: 170,
            render: (_, record) => (
                <div className="flex items-center gap-2">
                    <Globe className="size-4 shrink-0 text-blue-500"/>
                    <span className="truncate font-semibold" title={record.name}>{record.name}</span>
                </div>
            ),
        },
        {
            title: 'DNS 服务商',
            dataIndex: 'provider',
            width: 120,
            render: (provider: string) => (
                providerNames[provider] || provider
            ),
        },
        {
            title: '域名',
            key: 'domains',
            width: 260,
            render: (_, record) => {
                const domains = [
                    ...[record.domainsIpv4 || []].flat().map(domain => `IPv4 · ${domain}`),
                    ...[record.domainsIpv6 || []].flat().map(domain => `IPv6 · ${domain}`),
                ];
                if (!domains.length) return '—';
                return (
                    <Tooltip title={domains.map((domain, index) => <div key={index}>{domain}</div>)}>
                        <div className="flex items-center gap-2">
                            <div className="min-w-0 font-mono text-xs leading-5">
                                {domains.slice(0, 2).map((domain, index) => <div className="truncate" key={index}>{domain}</div>)}
                            </div>
                            {domains.length > 2 && <span className="shrink-0">+{domains.length - 2}</span>}
                        </div>
                    </Tooltip>
                );
            },
        },
        {
            title: 'IP 配置',
            key: 'ipConfig',
            width: 136,
            render: (_, record) => (
                <Space size={4}>
                    {record.enableIpv4 && <Tag color="green">IPv4</Tag>}
                    {record.enableIpv6 && <Tag color="cyan">IPv6</Tag>}
                </Space>
            ),
        },
        {
            title: '状态',
            dataIndex: 'enabled',
            width: 100,
            render: enabled => <EnabledStatus enabled={enabled}/>,
        },
        {
            title: '更新时间',
            dataIndex: 'updatedAt',
            width: 180,
            render: (timestamp: number) =>
                dayjs(timestamp).format('YYYY-MM-DD HH:mm:ss'),
        },
        {
            title: '操作',
            key: 'action',
            width: 104,
            fixed: 'end',
            render: (_, record) => {
                const menuItems: MenuProps['items'] = [
                    {
                        key: 'records',
                        label: '查看记录',
                        onClick: () => handleViewRecords(record),
                    },
                    {
                        key: 'trigger',
                        label: '触发更新',
                        onClick: () => handleTrigger(record),
                        disabled: !record.enabled,
                    },
                    {
                        key: 'toggle',
                        label: record.enabled ? '禁用' : '启用',
                        onClick: () => handleToggleStatus(record),
                    },
                    {
                        key: 'edit',
                        label: '编辑',
                        onClick: () => handleUpdate(record),
                    },
                    {
                        type: 'divider',
                    },
                    {
                        key: 'delete',
                        label: '删除',
                        danger: true,
                        onClick: () => handleDelete(record),
                    },
                ];

                return (
                    <Space size="small">
                        <Button
                            type="link"
                            onClick={() => handleViewRecords(record)}
                            style={{padding: 0}}
                        >
                            记录
                        </Button>
                        <Dropdown menu={{items: menuItems}} trigger={['click']} placement="bottomRight">
                            <Button
                                type="text"
                                size="small"
                                aria-label="更多操作"
                                icon={<MoreVertical size={14}/>}
                                style={{padding: 0}}
                            />
                        </Dropdown>
                    </Space>
                );
            },
        },
    ];

    return (
        <div className="space-y-4">
            <PageHeader
                title="DDNS 配置"
                actions={[
                    {
                        key: 'provider',
                        label: 'DNS 服务商',
                        icon: <Settings size={16}/>,
                        onClick: () => setProviderModalOpen(true),
                    },
                    {
                        key: 'create',
                        label: '新建配置',
                        icon: <Plus size={16}/>,
                        type: 'primary',
                        onClick: handleCreate,
                    },
                    {
                        key: 'refresh',
                        label: '刷新',
                        icon: <RefreshCw size={16}/>,
                        onClick: () => refetch(),
                        loading: isFetching,
                    },
                ]}
            />

            <ListTools total={ddnsPaging?.total} error={isError}>
                <ListSearch value={keyword} placeholder="按配置名称搜索" onSearch={setFilter}/>
            </ListTools>
            <AdminDataTable<DDNSConfig>
                locale={{emptyText: isError ? '无法加载数据' : keyword ? '没有匹配的配置' : '暂无配置'}}
                columns={columns}
                dataSource={ddnsPaging?.items || []}
                loading={isFetching}
                rowKey="id"
                scroll={{x: 1070}}
                tableLayout="fixed"
                pagination={{
                    current: pageIndex,
                    pageSize,
                    total: ddnsPaging?.total || 0,
                    showSizeChanger: true,
                }}
                onChange={handleTableChange}
            />

            <DDNSModal
                open={modalOpen}
                id={selectedConfig?.id}
                onCancel={() => {
                    setModalOpen(false);
                    setSelectedConfig(null);
                }}
                onSuccess={() => {
                    setModalOpen(false);
                    setSelectedConfig(null);
                    queryClient.invalidateQueries({queryKey: ['admin', 'ddns']});
                }}
            />

            {selectedConfig && (
                <RecordsDrawer
                    open={recordsDrawerOpen}
                    config={selectedConfig}
                    onClose={() => {
                        setRecordsDrawerOpen(false);
                        setSelectedConfig(null);
                    }}
                />
            )}

            <DNSProviderModal
                open={providerModalOpen}
                onCancel={() => setProviderModalOpen(false)}
                onSuccess={() => {
                    queryClient.invalidateQueries({queryKey: ['admin', 'ddns']});
                }}
            />
        </div>
    );
};

export default DDNSPage;
