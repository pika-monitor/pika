import type {JSX} from 'react';
import {Activity, AlertTriangle, Globe, Key, Server, Settings, ShieldKeyhole} from 'lucide-react';

export interface NavItem {
    key: string;
    label: string;
    path: string;
    icon: JSX.Element;
}

export const menuGroups: {label: string; items: NavItem[]}[] = [
    {label: '监控管理', items: [
        {key: 'agents', label: '探针管理', path: '/admin/agents', icon: <Server size={17} strokeWidth={2}/>},
        {key: 'monitors', label: '服务监控', path: '/admin/monitors', icon: <Activity size={17} strokeWidth={2}/>},
        {key: 'alert-records', label: '告警记录', path: '/admin/alert-records', icon: <AlertTriangle size={17} strokeWidth={2}/>},
        {key: 'ddns', label: 'DDNS', path: '/admin/ddns', icon: <Globe size={17} strokeWidth={2}/>},
    ]},
    {label: '密钥管理', items: [
        {key: 'comm-keys', label: '通信密钥', path: '/admin/api-keys', icon: <ShieldKeyhole size={17} strokeWidth={2}/>},
        {key: 'api-keys', label: 'API 密钥', path: '/admin/manage-api-keys', icon: <Key size={17} strokeWidth={2}/>},
    ]},
    {label: '系统', items: [
        {key: 'settings', label: '系统设置', path: '/admin/settings', icon: <Settings size={17} strokeWidth={2}/>},
    ]},
];

export function getNavigation(pathname: string) {
    for (const group of menuGroups) {
        const item = group.items.find(({path}) => pathname === path || pathname.startsWith(path + '/'));
        if (item) return {group: group.label, item};
    }
    return {group: '监控管理', item: undefined};
}
