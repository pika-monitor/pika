import {Alert, App, Modal} from 'antd';
import {Copy} from 'lucide-react';
import copy from 'copy-to-clipboard';
import type {ApiKey} from '@/types';

interface Props {
    title: string;
    apiKey: ApiKey | null;
    onClose: () => void;
}

export default function ShowApiKeyModal({title, apiKey, onClose}: Props) {
    const {message} = App.useApp();

    const handleCopy = async () => {
        try {
            if (apiKey?.key && await copy(apiKey.key)) {
                message.success('复制成功');
                return;
            }
        } catch {
            // 浏览器可能拒绝剪贴板写入，保留弹窗供手动复制。
        }
        message.error('复制失败，请手动复制密钥');
    };

    return (
        <Modal title={`${title}已生成`} open={!!apiKey} onCancel={onClose} onOk={handleCopy}
               okText="复制密钥" okButtonProps={{icon: <Copy size={15}/>}} cancelText="关闭" destroyOnHidden>
            <div className="space-y-4">
                <Alert showIcon type="warning" title="请妥善保存密钥，避免泄露。"
                       description={apiKey?.type === 'admin' ? '关闭后将无法再次查看完整密钥。' : undefined}/>
                <div className="font-semibold wrap-anywhere">{apiKey?.name}</div>
                <code className="block select-all rounded-lg bg-[#f6f7f9] p-3 font-mono text-sm break-all dark:bg-slate-800">
                    {apiKey?.key}
                </code>
            </div>
        </Modal>
    );
}
