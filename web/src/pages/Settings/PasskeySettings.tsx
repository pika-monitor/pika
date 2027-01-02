import {useState} from 'react';
import {useMutation, useQuery, useQueryClient} from '@tanstack/react-query';
import {Alert, App, Button, Empty, Form, Input, Modal, Popconfirm, Space, Table, Tag} from 'antd';
import type {ColumnsType} from 'antd/es/table';
import dayjs from 'dayjs';
import {KeyRound, Pencil, Plus, Trash2} from 'lucide-react';
import {
    beginPasskeyRegister,
    deletePasskey,
    finishPasskeyRegister,
    listPasskeys,
    renamePasskey,
    type PasskeyItem,
} from '@/api/auth';
import {getPasskeySupport, startPasskeyRegistration} from '@/lib/webauthn';
import {SettingsSection, SettingsStatus} from './SettingsSection';

const transportLabels: Record<string, string> = {
    internal: '本机生物识别',
    hybrid: '跨设备同步',
    usb: 'USB 安全密钥',
    nfc: 'NFC',
    ble: '蓝牙',
};

export default function PasskeySettings() {
    const queryClient = useQueryClient();
    const {message} = App.useApp();
    const support = getPasskeySupport();

    const [createOpen, setCreateOpen] = useState(false);
    const [creating, setCreating] = useState(false);
    const [createForm] = Form.useForm<{name: string}>();

    const [editing, setEditing] = useState<PasskeyItem | null>(null);
    const [renameForm] = Form.useForm<{name: string}>();

    const {data: passkeys, isPending, isError, refetch} = useQuery({
        queryKey: ['admin', 'passkeys'],
        queryFn: async () => (await listPasskeys()).data,
    });

    const renameMutation = useMutation({
        mutationFn: async ({id, name}: {id: string; name: string}) => {
            await renamePasskey(id, name);
        },
        onSuccess: () => {
            message.success('通行密钥名称已更新');
            setEditing(null);
            queryClient.invalidateQueries({queryKey: ['admin', 'passkeys']});
        },
        onError: (error) => {
            message.error(error instanceof Error ? error.message : '重命名失败');
        },
    });

    const deleteMutation = useMutation({
        mutationFn: async (id: string) => {
            await deletePasskey(id);
        },
        onSuccess: () => {
            message.success('通行密钥已删除');
            queryClient.invalidateQueries({queryKey: ['admin', 'passkeys']});
        },
        onError: (error) => {
            message.error(error instanceof Error ? error.message : '删除失败');
        },
    });

    const handleCreate = async () => {
        if (!support.supported) {
            message.warning(support.reason || '当前环境不支持通行密钥');
            return;
        }
        try {
            const values = await createForm.validateFields();
            setCreating(true);
            const {data: beginData} = await beginPasskeyRegister();
            const credential = await startPasskeyRegistration(beginData.options);
            await finishPasskeyRegister(beginData.sessionId, values.name.trim(), credential);
            message.success('通行密钥添加成功');
            setCreateOpen(false);
            createForm.resetFields();
            queryClient.invalidateQueries({queryKey: ['admin', 'passkeys']});
        } catch (error) {
            if (error && typeof error === 'object' && 'errorFields' in error) {
                return;
            }
            message.error(error instanceof Error ? error.message : '通行密钥添加失败');
        } finally {
            setCreating(false);
        }
    };

    const openRename = (item: PasskeyItem) => {
        setEditing(item);
        renameForm.setFieldsValue({name: item.name});
    };

    const handleRename = async () => {
        if (!editing) return;
        const values = await renameForm.validateFields();
        renameMutation.mutate({id: editing.id, name: values.name.trim()});
    };

    const columns: ColumnsType<PasskeyItem> = [
        {
            title: '名称',
            dataIndex: 'name',
            key: 'name',
            render: (name: string) => (
                <div className="flex items-center gap-2 font-medium">
                    <KeyRound size={15}/>
                    <span>{name}</span>
                </div>
            ),
        },
        {
            title: '类型与同步',
            key: 'meta',
            render: (_, record) => (
                <Space size={[4, 4]} wrap>
                    {record.backupState ? (
                        <Tag color="blue">已同步</Tag>
                    ) : record.backupEligible ? (
                        <Tag>可同步</Tag>
                    ) : (
                        <Tag>设备绑定</Tag>
                    )}
                    {record.transports?.map(t => (
                        <Tag key={t}>{transportLabels[t] || t}</Tag>
                    ))}
                </Space>
            ),
        },
        {
            title: '创建时间',
            dataIndex: 'createdAt',
            key: 'createdAt',
            width: 180,
            render: (val: number) => (val ? dayjs(val).format('YYYY-MM-DD HH:mm:ss') : '-'),
        },
        {
            title: '最后使用',
            dataIndex: 'lastUsedAt',
            key: 'lastUsedAt',
            width: 180,
            render: (val: number) => (val ? dayjs(val).format('YYYY-MM-DD HH:mm:ss') : '尚未使用'),
        },
        {
            title: '操作',
            key: 'actions',
            width: 160,
            render: (_, record) => (
                <Space size="small">
                    <Button type="link" size="small" icon={<Pencil size={14}/>} onClick={() => openRename(record)}>
                        重命名
                    </Button>
                    <Popconfirm
                        title="确认删除该通行密钥？"
                        description="删除后将无法再使用该设备通过通行密钥登录。"
                        okText="删除"
                        cancelText="取消"
                        okButtonProps={{danger: true}}
                        onConfirm={() => deleteMutation.mutate(record.id)}
                    >
                        <Button type="link" size="small" danger icon={<Trash2 size={14}/>}>
                            删除
                        </Button>
                    </Popconfirm>
                </Space>
            ),
        },
    ];

    if (isPending || isError) {
        return <SettingsStatus loading={isPending} retry={refetch}/>;
    }

    return (
        <div className="min-w-0">
            <SettingsSection
                divided={false}
                title="通行密钥 (Passkey)"
                description="使用 Touch ID、Windows Hello、Face ID 或硬件安全密钥无密码登录管理后台。每个管理员账户可绑定多个设备。"
                extra={
                    <Button
                        type="primary"
                        icon={<Plus size={16}/>}
                        disabled={!support.supported}
                        onClick={() => {
                            createForm.resetFields();
                            setCreateOpen(true);
                        }}
                    >
                        添加通行密钥
                    </Button>
                }
            >
                {!support.supported && (
                    <div className="mb-4">
                        <Alert
                            type="warning"
                            showIcon
                            title="当前访问环境不可用通行密钥"
                            description={support.reason}
                        />
                    </div>
                )}

                <Table<PasskeyItem>
                    rowKey="id"
                    columns={columns}
                    dataSource={passkeys || []}
                    pagination={false}
                    locale={{
                        emptyText: (
                            <Empty
                                image={Empty.PRESENTED_IMAGE_SIMPLE}
                                description="尚未绑定任何通行密钥"
                            />
                        ),
                    }}
                />
            </SettingsSection>

            <Modal
                title="添加通行密钥"
                open={createOpen}
                okText="开始验证并绑定"
                cancelText="取消"
                confirmLoading={creating}
                onOk={handleCreate}
                onCancel={() => {
                    if (!creating) setCreateOpen(false);
                }}
            >
                <Form form={createForm} layout="vertical">
                    <Form.Item
                        name="name"
                        label="密钥名称"
                        rules={[
                            {required: true, message: '请输入便于识别的名称'},
                            {max: 64, message: '名称最多 64 个字符'},
                        ]}
                    >
                        <Input placeholder="例如：MacBook Touch ID、Windows Hello、YubiKey" autoFocus/>
                    </Form.Item>
                </Form>
            </Modal>

            <Modal
                title="重命名通行密钥"
                open={!!editing}
                okText="保存"
                cancelText="取消"
                confirmLoading={renameMutation.isPending}
                onOk={handleRename}
                onCancel={() => setEditing(null)}
            >
                <Form form={renameForm} layout="vertical">
                    <Form.Item
                        name="name"
                        label="新名称"
                        rules={[
                            {required: true, message: '请输入名称'},
                            {max: 64, message: '名称最多 64 个字符'},
                        ]}
                    >
                        <Input placeholder="输入通行密钥名称" autoFocus/>
                    </Form.Item>
                </Form>
            </Modal>
        </div>
    );
}
