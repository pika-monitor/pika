import {useEffect, useRef} from 'react';
import {useNavigate, useSearchParams} from 'react-router-dom';
import {App, Spin} from 'antd';
import {githubLogin, oidcLogin} from '@/api/auth';
import {saveSession} from '@/lib/session';

const providers = {GitHub: githubLogin, OIDC: oidcLogin};

async function authenticate(provider: keyof typeof providers, params: URLSearchParams) {
    if (params.get('error')) {
        throw new Error(params.get('error_description') || `${provider} 认证失败`);
    }
    const code = params.get('code');
    const state = params.get('state');
    if (!code || !state) throw new Error('缺少认证参数');
    return (await providers[provider](code, state)).data;
}

export default function AuthCallback({provider}: {provider: keyof typeof providers}) {
    const navigate = useNavigate();
    const [params] = useSearchParams();
    const {message} = App.useApp();
    const pending = useRef<{key: string; result: ReturnType<typeof authenticate>} | null>(null);

    useEffect(() => {
        // StrictMode 会重放 effect，同一授权码只兑换一次。
        const key = provider + params.toString();
        if (pending.current?.key !== key) {
            pending.current = {key, result: authenticate(provider, params)};
        }
        let active = true;
        pending.current.result.then(data => {
            if (!active) return;
            saveSession(data);
            message.success('登录成功');
            navigate('/admin/agents', {replace: true});
        }).catch(error => {
            if (!active) return;
            message.error(error instanceof Error ? error.message : `${provider} 认证失败`);
            navigate('/admin/login', {replace: true});
        });
        return () => { active = false; };
    }, [message, navigate, params, provider]);

    return (
        <div className="flex min-h-dvh items-center justify-center gap-3 bg-white dark:bg-[#0f1115]" role="status">
            <Spin/> 正在处理 {provider} 认证…
        </div>
    );
}
