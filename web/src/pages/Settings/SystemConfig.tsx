import {useCallback, useEffect, useState} from 'react';
import {App, Button, Form, Input, Radio, Upload} from 'antd';
import {Image as ImageIcon, Upload as UploadIcon} from 'lucide-react';
import {useMutation, useQuery, useQueryClient} from '@tanstack/react-query';
import {getSystemConfig, saveSystemConfig, type SystemConfig} from '@/api/property';
import {getErrorMessage} from '@/lib/utils';
import {SettingsActions, SettingsSection, SettingsStatus} from './SettingsSection';

const names = [
    {name: 'systemNameZh', other: 'systemNameEn', label: '中文名称', example: '皮卡监控'},
    {name: 'systemNameEn', other: 'systemNameZh', label: '英文名称', example: 'Pika Monitor'},
] as const;

export default function SystemConfigComponent() {
    const [form] = Form.useForm<SystemConfig>();
    const {message} = App.useApp();
    const queryClient = useQueryClient();
    const nameZh = Form.useWatch('systemNameZh', form);
    const nameEn = Form.useWatch('systemNameEn', form);
    const [logo, setLogo] = useState('');
    const [uploading, setUploading] = useState(false);
    const {data: config, isLoading, isError, refetch} = useQuery({
        queryKey: ['systemConfig'],
        queryFn: getSystemConfig,
    });

    const save = useMutation({
        mutationFn: saveSystemConfig,
        onSuccess: async () => {
            await Promise.all([
                queryClient.invalidateQueries({queryKey: ['systemConfig']}),
                queryClient.invalidateQueries({queryKey: ['runtime-config']}),
            ]);
            message.success('保存成功，刷新公开页面后生效');
        },
        onError: error => message.error(getErrorMessage(error, '保存失败')),
    });

    const reset = useCallback(() => {
        if (!config) return;
        form.setFieldsValue({...config, defaultView: config.defaultView === 'list' ? 'list' : 'grid'});
        setLogo(config.logoBase64 || '');
    }, [config, form]);

    useEffect(reset, [reset]);

    const previewLogo = (file: File) => {
        if (!file.type.startsWith('image/') || file.size > 500 * 1024) {
            message.error('请选择不超过 500 KB 的图片');
            return false;
        }
        const reader = new FileReader();
        reader.onload = () => setLogo(String(reader.result));
        reader.onerror = () => message.error('无法读取图片，请重新选择');
        reader.onloadend = () => setUploading(false);
        setUploading(true);
        reader.readAsDataURL(file);
        return false;
    };

    if (isLoading || isError) return <SettingsStatus loading={isLoading} retry={refetch}/>;

    return (
        <Form form={form} layout="vertical" scrollToFirstError disabled={save.isPending}
              onFinish={values => save.mutate({...values, logoBase64: logo})}>
            <SettingsSection title="站点信息" divided={false} description="中文名称和英文名称至少填写一项。">
                <div className="mb-5 flex flex-wrap items-center gap-4 rounded-lg bg-[#f6f7f9] p-4 dark:bg-[#1c2028]">
                    <div className="grid size-14 shrink-0 place-items-center rounded-lg border border-[#e7e9ee] bg-white dark:border-[#30343d] dark:bg-[#171a21]">
                        {logo ? <img src={logo} alt="站点 Logo 预览" className="size-10 object-contain"/>
                            : <ImageIcon size={22} color="#8490a2"/>}
                    </div>
                    <div className="min-w-0 flex-1 wrap-anywhere" aria-label="站点名称预览">
                        <div className="text-base font-semibold">{nameZh || nameEn || '站点名称'}</div>
                        {nameZh && nameEn && <div className="text-sm text-[#596273] dark:text-slate-400">{nameEn}</div>}
                    </div>
                    <div className="sm:text-right max-sm:w-full">
                        <Upload accept="image/*" showUploadList={false} beforeUpload={previewLogo} disabled={uploading || save.isPending}>
                            <Button icon={<UploadIcon size={15}/>} loading={uploading}>更换 Logo</Button>
                        </Upload>
                        <p className="mt-2 mb-0 text-xs text-[#596273] dark:text-slate-400">建议使用 256 × 256 像素的方形图片，最大 500 KB</p>
                    </div>
                </div>
                <div className="grid gap-x-6 sm:grid-cols-2">
                    {names.map(({name, other, label, example}) => (
                        <Form.Item key={name} name={name} label={label} dependencies={[other]} rules={[
                            ({getFieldValue}) => ({
                                validator: (_, value) => value?.trim() || getFieldValue(other)?.trim()
                                    ? Promise.resolve() : Promise.reject(new Error('请至少填写一个名称')),
                            }),
                            {max: 50, message: '名称不能超过 50 个字符'},
                        ]}>
                            <Input placeholder={example}/>
                        </Form.Item>
                    ))}
                    <Form.Item label="ICP 备案号" name="icpCode" rules={[{max: 50, message: '备案号不能超过 50 个字符'}]}>
                        <Input placeholder="例如：京ICP备12345678号"/>
                    </Form.Item>
                    <Form.Item label="公开页面默认视图" name="defaultView">
                        <Radio.Group optionType="button" options={[
                            {value: 'grid', label: '网格视图'},
                            {value: 'list', label: '列表视图'},
                        ]}/>
                    </Form.Item>
                </div>
            </SettingsSection>
            <SettingsSection title="自定义代码" description="代码将在公开页面加载，保存后刷新公开页面即可查看效果。">
                <div className="grid gap-x-6 lg:grid-cols-2">
                    {(['customCSS', 'customJS'] as const).map(name => (
                        <Form.Item key={name} label={name === 'customCSS' ? 'CSS 样式' : 'JavaScript 脚本'} name={name}>
                            <Input.TextArea rows={6} spellCheck={false} style={{fontFamily: 'monospace'}}
                                            placeholder={name === 'customCSS' ? 'body { background: #f6f7f9; }' : "console.log('Hello World');"}/>
                        </Form.Item>
                    ))}
                </div>
            </SettingsSection>
            <SettingsActions>
                <Button type="primary" htmlType="submit" loading={save.isPending} disabled={uploading}>保存配置</Button>
                <Button onClick={reset} disabled={uploading || save.isPending}>撤销更改</Button>
            </SettingsActions>
        </Form>
    );
}
