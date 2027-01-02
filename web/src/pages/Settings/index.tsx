import {useLayoutEffect, useRef} from 'react';
import {Tabs} from 'antd';
import {Bell, KeyRound, MessageSquare, Palette, Settings2, Wifi} from 'lucide-react';
import {useSearchParams} from 'react-router-dom';
import {PageHeader} from '@/components/PageHeader';
import AlertSettings from './AlertSettings';
import NotificationChannels from './NotificationChannels';
import PasskeySettings from './PasskeySettings';
import SystemConfig from './SystemConfig';
import PublicIPConfig from './PublicIPConfig';
import ThemeSettings from './ThemeSettings';

const iconStyle = {display: 'inline', verticalAlign: 'middle'};
const tabs = [
    {key: 'system', label: '系统配置', icon: <Settings2 size={16} style={iconStyle}/>, children: <SystemConfig/>},
    {key: 'passkeys', label: '通行密钥', icon: <KeyRound size={16} style={iconStyle}/>, children: <PasskeySettings/>},
    {key: 'themes', label: '主题管理', icon: <Palette size={16} style={iconStyle}/>, children: <ThemeSettings/>},
    {key: 'public-ip', label: '公网 IP 采集', icon: <Wifi size={16} style={iconStyle}/>, children: <PublicIPConfig/>},
    {key: 'channels', label: '通知渠道', icon: <MessageSquare size={16} style={iconStyle}/>, children: <NotificationChannels/>},
    {key: 'alert', label: '告警规则', icon: <Bell size={16} style={iconStyle}/>, children: <AlertSettings/>},
];

export default function Settings() {
    const [params, setParams] = useSearchParams();
    const activeKey = tabs.find(tab => tab.key === params.get('tab'))?.key ?? 'system';
    const page = useRef<HTMLDivElement>(null);

    useLayoutEffect(() => {
        page.current?.closest('main')?.scrollTo(0, 0);
    }, [activeKey]);

    return (
        <div ref={page} className="min-w-0 space-y-2">
            <PageHeader title="系统设置"/>
            <Tabs items={tabs} activeKey={activeKey} onChange={tab => setParams({tab})}
                  styles={{header: {marginBottom: 24}}}/>
        </div>
    );
}
