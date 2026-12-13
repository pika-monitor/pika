import {useCallback, useEffect, useMemo} from 'react';
import {App, Button, Form, Input, InputNumber, Radio, Select, Switch} from 'antd';
import {useMutation, useQuery, useQueryClient} from '@tanstack/react-query';
import type {PublicIPConfig} from '@/api/property';
import {getPublicIPConfig, savePublicIPConfig} from '@/api/property';
import {listAgentsByAdmin, getTags} from '@/api/agent.ts';
import {getErrorMessage} from '@/lib/utils';
import type {Agent} from '@/types';
import {SettingsActions, SettingsSection, SettingsStatus} from './SettingsSection';

// 默认 IPv4 API 列表
const defaultIPv4APIs = [
    'https://myip.ipip.net',
    'https://ddns.oray.com/checkip',
    'https://ip.3322.net',
    'https://4.ipw.cn',
    'https://v4.yinghualuo.cn/bejson',
];

// 默认 IPv6 API 列表
const defaultIPv6APIs = [
    'https://speed.neu6.edu.cn/getIP.php',
    'https://v6.ident.me',
    'https://6.ipw.cn',
    'https://v6.yinghualuo.cn/bejson',
];

// 历史取值 custom 等同按探针
const normalizeScope = (scope: string | undefined): string =>
    scope === 'tags' ? 'tags' : scope === 'agents' || scope === 'custom' ? 'agents' : 'all';

const formatApiList = (apis: string[] | undefined, defaults: string[]) => {
    const list = apis && apis.length > 0 ? apis : defaults;
    return list.join('\n');
};

const parseApiList = (text: string, defaults: string[]) => {
    const items = text
        .split('\n')
        .map((item) => item.trim())
        .filter(Boolean);
    return items.length > 0 ? items : defaults;
};

const formatAgentLabel = (agent: Agent) => {
    if (agent.name && agent.hostname) {
        return `${agent.name} (${agent.hostname})`;
    }
    return agent.name || agent.hostname || agent.id;
};

const PublicIPConfigComponent = () => {
    const [form] = Form.useForm();
    const {message: messageApi} = App.useApp();
    const queryClient = useQueryClient();

    const {data: config, isLoading, isError, refetch} = useQuery({
        queryKey: ['publicIPConfig'],
        queryFn: getPublicIPConfig,
    });

    const {data: agentsResponse} = useQuery({
        queryKey: ['admin', 'agents', 'public-ip'],
        queryFn: () => listAgentsByAdmin(),
    });

    const {data: tagsData} = useQuery({
        queryKey: ['agents', 'tags'],
        queryFn: getTags,
    });

    const agentOptions = (agentsResponse?.data || []).map((agent) => ({
        label: formatAgentLabel(agent),
        value: agent.id,
    }));

    const tagOptions = useMemo(
        () => (tagsData?.data?.tags || []).map((tag: string) => ({label: tag, value: tag})),
        [tagsData],
    );

    const saveMutation = useMutation({
        mutationFn: savePublicIPConfig,
        onSuccess: () => {
            messageApi.success('保存成功');
            queryClient.invalidateQueries({queryKey: ['publicIPConfig']});
        },
        onError: (error: unknown) => {
            messageApi.error(getErrorMessage(error, '保存失败'));
        },
    });

    const handleReset = useCallback(() => {
        if (config) {
            form.setFieldsValue({
                enabled: config.enabled ?? false,
                intervalSeconds: config.intervalSeconds ?? 300,
                ipv4Scope: normalizeScope(config.ipv4Scope),
                ipv4AgentIds: config.ipv4AgentIds ?? [],
                ipv4Tags: config.ipv4Tags ?? [],
                ipv6Scope: normalizeScope(config.ipv6Scope),
                ipv6AgentIds: config.ipv6AgentIds ?? [],
                ipv6Tags: config.ipv6Tags ?? [],
                ipv4Enabled: config.ipv4Enabled ?? true,
                ipv6Enabled: config.ipv6Enabled ?? true,
                ipv4ApisText: formatApiList(config.ipv4Apis, defaultIPv4APIs),
                ipv6ApisText: formatApiList(config.ipv6Apis, defaultIPv6APIs),
            });
        }
    }, [config, form]);

    useEffect(handleReset, [handleReset]);

    const handleSave = (values: PublicIPConfig & {ipv4ApisText: string; ipv6ApisText: string}) => {
        saveMutation.mutate({
            enabled: values.enabled ?? false,
            intervalSeconds: values.intervalSeconds ?? 300,
            ipv4Scope: values.ipv4Scope ?? 'all',
            ipv4AgentIds: values.ipv4Scope === 'agents' ? values.ipv4AgentIds || [] : [],
            ipv4Tags: values.ipv4Scope === 'tags' ? values.ipv4Tags || [] : [],
            ipv6Scope: values.ipv6Scope ?? 'all',
            ipv6AgentIds: values.ipv6Scope === 'agents' ? values.ipv6AgentIds || [] : [],
            ipv6Tags: values.ipv6Scope === 'tags' ? values.ipv6Tags || [] : [],
            ipv4Enabled: values.ipv4Enabled ?? true,
            ipv6Enabled: values.ipv6Enabled ?? true,
            ipv4Apis: parseApiList(values.ipv4ApisText || '', defaultIPv4APIs),
            ipv6Apis: parseApiList(values.ipv6ApisText || '', defaultIPv6APIs),
        });
    };

    const handleUseDefaults = () => {
        form.setFieldsValue({
            ipv4ApisText: defaultIPv4APIs.join('\n'),
            ipv6ApisText: defaultIPv6APIs.join('\n'),
        });
    };

    if (isLoading || isError) return <SettingsStatus loading={isLoading} retry={refetch}/>;

    return (
        <Form form={form} layout="vertical" onFinish={handleSave} disabled={saveMutation.isPending} scrollToFirstError>
            <SettingsSection title="采集设置" divided={false} description="通过探针定期获取公网出口 IP 地址。">
                <div className="flex flex-wrap items-center gap-x-8 gap-y-2">
                    <Form.Item label="启用采集" name="enabled" valuePropName="checked">
                        <Switch/>
                    </Form.Item>
                    <Form.Item label="采集间隔（秒）" name="intervalSeconds"
                               rules={[{type: 'number', min: 30, max: 86400, message: '请输入 30 至 86400 秒'}]}>
                        <InputNumber min={30} max={86400} style={{width: 150}}/>
                    </Form.Item>
                </div>
            </SettingsSection>
            <div className="grid gap-5 lg:grid-cols-2">
                {(['ipv4', 'ipv6'] as const).map(protocol => {
                    const label = protocol === 'ipv4' ? 'IPv4' : 'IPv6';
                    return (
                        <div key={protocol} className="min-w-0 rounded-lg border border-[#e7e9ee] p-3 sm:p-4 dark:border-[#272b33]">
                            <SettingsSection title={label} divided={false} extra={
                                <Form.Item noStyle name={`${protocol}Enabled`} valuePropName="checked">
                                    <Switch aria-label={`启用 ${label}`}/>
                                </Form.Item>
                            }>
                                <Form.Item label="采集范围" name={`${protocol}Scope`}>
                                    <Radio.Group optionType="button" options={[
                                        {label: '全部探针', value: 'all'},
                                        {label: '按探针', value: 'agents'},
                                        {label: '按标签', value: 'tags'},
                                    ]}/>
                                </Form.Item>
                                <Form.Item noStyle shouldUpdate>
                                    {({getFieldValue}) => {
                                        const scope = getFieldValue(`${protocol}Scope`);
                                        if (!getFieldValue(`${protocol}Enabled`) || !['agents', 'tags'].includes(scope)) return null;
                                        const tags = scope === 'tags';
                                        const target = tags ? '标签' : '探针';
                                        return (
                                            <Form.Item label={`选择${target}`} name={`${protocol}${tags ? 'Tags' : 'AgentIds'}`}
                                                       rules={[{required: true, message: `请选择至少一个${target}`}]}>
                                                <Select mode="multiple" allowClear showSearch={{optionFilterProp: 'label'}}
                                                        placeholder={`选择${target}（可多选）`} options={tags ? tagOptions : agentOptions}/>
                                            </Form.Item>
                                        );
                                    }}
                                </Form.Item>
                                <Form.Item label="API 地址" name={`${protocol}ApisText`} style={{marginBottom: 0}}
                                           extra="每行一个 HTTP 或 HTTPS 地址，留空使用默认列表">
                                    <Input.TextArea rows={6} spellCheck={false} style={{fontFamily: 'monospace'}}/>
                                </Form.Item>
                            </SettingsSection>
                        </div>
                    );
                })}
            </div>
            <SettingsActions>
                <Button type="primary" htmlType="submit" loading={saveMutation.isPending}>
                    保存配置
                </Button>
                <Button onClick={handleReset}>
                    撤销更改
                </Button>
                <Button onClick={handleUseDefaults}>
                    使用默认 API
                </Button>
            </SettingsActions>
        </Form>
    );
};

export default PublicIPConfigComponent;
