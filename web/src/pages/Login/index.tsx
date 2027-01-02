import {useState} from 'react';
import {useNavigate} from 'react-router-dom';
import {useQuery} from '@tanstack/react-query';
import {App, Button, Divider, Form, Input, Spin} from 'antd';
import {GithubOutlined} from '@ant-design/icons';
import {Globe, KeyRound, LockKeyhole, UserRound} from 'lucide-react';
import {
    beginPasskeyLogin,
    finishPasskeyLogin,
    getAuthConfig,
    getGitHubAuthURL,
    getOIDCAuthURL,
    login,
} from '@/api/auth';
import {useRuntimeConfig} from '@/api/runtime';
import {ThemeToggle} from '@/components/ThemeToggle';
import {saveSession} from '@/lib/session';
import {getPasskeySupport, startPasskeyAuthentication} from '@/lib/webauthn';
import type {LoginRequest} from '@/types';

const providers = [
    {name: 'GitHub', enabled: 'githubEnabled', getUrl: getGitHubAuthURL, icon: <GithubOutlined/>},
    {name: 'OIDC', enabled: 'oidcEnabled', getUrl: getOIDCAuthURL, icon: <Globe size={17}/>},
] as const;
type Provider = typeof providers[number];

export default function Login() {
    const {data: runtime} = useRuntimeConfig();
    const {data: config, isPending, refetch, isFetching} = useQuery({
        queryKey: ['auth', 'config'],
        queryFn: async () => (await getAuthConfig()).data,
    });
    const [pending, setPending] = useState<'password' | 'passkey' | Provider['name'] | null>(null);
    const navigate = useNavigate();
    const {message} = App.useApp();
    const enabled = providers.filter(provider => config?.[provider.enabled]);
    const canLoginWithPasskey = !!(config?.passkeyEnabled && config?.passkeyLoginAvailable);
    const hasOtherMethods = enabled.length > 0 || canLoginWithPasskey;

    const onFinish = async (values: LoginRequest) => {
        if (pending) return;
        setPending('password');
        try {
            saveSession((await login(values)).data);
            message.success('欢迎回来');
            navigate('/admin/agents', {replace: true});
        } catch (error) {
            message.error(error instanceof Error ? error.message : '登录失败，请稍后重试');
            setPending(null);
        }
    };

    const redirect = async (provider: Provider) => {
        if (pending) return;
        setPending(provider.name);
        try {
            const {data} = await provider.getUrl();
            window.location.assign(data.authUrl);
        } catch {
            message.error(`${provider.name} 跳转失败`);
            setPending(null);
        }
    };

    const loginWithPasskey = async () => {
        if (pending) return;
        const support = getPasskeySupport();
        if (!support.supported) {
            message.warning(support.reason || '当前环境不支持通行密钥');
            return;
        }
        setPending('passkey');
        try {
            const {data: beginData} = await beginPasskeyLogin();
            const credential = await startPasskeyAuthentication(beginData.options);
            const {data: loginData} = await finishPasskeyLogin(beginData.sessionId, credential);
            saveSession(loginData);
            message.success('欢迎回来');
            navigate('/admin/agents', {replace: true});
        } catch (error) {
            message.error(error instanceof Error ? error.message : '通行密钥登录失败，请稍后重试');
            setPending(null);
        }
    };

    return (
        <div className="relative grid min-h-dvh place-items-center bg-[#f6f7f9] px-4 py-20 dark:bg-[#0f1115]">
            <div className="absolute right-4 top-4"><ThemeToggle/></div>
            <main className="w-full max-w-[400px] rounded-xl border border-[#e7e9ee] bg-white p-6 sm:p-9 dark:border-[#272b33] dark:bg-[#171a21]">
                <header className="mb-7 text-center">
                    <img className="mx-auto mb-4 size-12 object-contain" src="/api/logo" alt=""
                         onError={event => { event.currentTarget.hidden = true; }}/>
                    <h1 className="m-0 text-2xl font-bold tracking-tight wrap-anywhere">
                        {runtime?.system.nameZh || runtime?.system.nameEn || '皮卡监控'}
                    </h1>
                    <p className="mt-2 mb-0 text-sm text-[#596273] dark:text-slate-400">登录管理后台</p>
                </header>

                {isPending ? (
                    <div role="status" className="flex justify-center gap-2"><Spin/>正在加载登录方式…</div>
                ) : !config || (!config.passwordEnabled && !hasOtherMethods) ? (
                    <div role="alert" className="space-y-4 text-center">
                        <div>{config ? '暂无可用的登录方式，请联系管理员' : '无法加载登录方式'}</div>
                        <Button loading={isFetching} onClick={() => refetch()}>重新加载</Button>
                    </div>
                ) : null}

                {config?.passwordEnabled && (
                    <Form<LoginRequest> name="login" layout="vertical" requiredMark={false} onFinish={onFinish}>
                        <Form.Item name="username" label="用户名" rules={[{required: true, message: '请输入用户名'}]}
                                   style={{marginBottom: 16}}>
                            <Input size="large" autoComplete="username" prefix={<UserRound size={16}/>}/>
                        </Form.Item>
                        <Form.Item name="password" label="密码" rules={[{required: true, message: '请输入密码'}]}>
                            <Input.Password size="large" autoComplete="current-password" prefix={<LockKeyhole size={16}/>}/>
                        </Form.Item>
                        <Button type="primary" htmlType="submit" block size="large"
                                loading={pending === 'password'} disabled={!!pending && pending !== 'password'}>
                            登录
                        </Button>
                    </Form>
                )}
                {hasOtherMethods && (
                    <>
                        {config?.passwordEnabled && <Divider plain>其他登录方式</Divider>}
                        <div className="space-y-3">
                            {canLoginWithPasskey && (
                                <Button block size="large" icon={<KeyRound size={17}/>}
                                        loading={pending === 'passkey'} disabled={!!pending && pending !== 'passkey'}
                                        onClick={loginWithPasskey}>
                                    使用通行密钥 (Passkey) 登录
                                </Button>
                            )}
                            {enabled.length > 0 && (
                                <div className="grid auto-cols-fr grid-flow-col gap-3">
                                    {enabled.map(provider => (
                                        <Button key={provider.name} block size="large" icon={provider.icon}
                                                loading={pending === provider.name} disabled={!!pending && pending !== provider.name}
                                                onClick={() => redirect(provider)}>
                                            {provider.name}
                                        </Button>
                                    ))}
                                </div>
                            )}
                        </div>
                    </>
                )}
            </main>
        </div>
    );
}
