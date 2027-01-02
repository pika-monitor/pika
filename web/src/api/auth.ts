import { del, get, post, put } from './request';
import type { LoginRequest, LoginResponse } from '../types';
import type { PasskeyCreationOptionsJSON, PasskeyRequestOptionsJSON } from '@/lib/webauthn';

// 认证配置
export interface AuthConfig {
    oidcEnabled: boolean;
    githubEnabled: boolean;
    passwordEnabled: boolean;
    passkeyEnabled: boolean;
    passkeyLoginAvailable: boolean;
}

export interface PasskeyItem {
    id: string;
    name: string;
    authSource?: string;
    transports: string[];
    backupEligible: boolean;
    backupState: boolean;
    lastUsedAt: number;
    createdAt: number;
}

export interface PasskeyBeginResponse<T> {
    sessionId: string;
    options: T;
}

// OIDC 认证 URL
export interface OIDCAuthURL {
    authUrl: string;
    state: string;
}

// GitHub 认证 URL
export interface GitHubAuthURL {
    authUrl: string;
    state: string;
}

// 获取认证配置
export const getAuthConfig = () => {
    return get<AuthConfig>('/auth/config');
};

// 获取 OIDC 认证 URL
export const getOIDCAuthURL = () => {
    return get<OIDCAuthURL>('/auth/oidc/url');
};

// OIDC 登录回调
export const oidcLogin = (code: string, state: string) => {
    return post<LoginResponse>('/auth/oidc/callback', { code, state });
};

// 获取 GitHub 认证 URL
export const getGitHubAuthURL = () => {
    return get<GitHubAuthURL>('/auth/github/url');
};

// GitHub 登录回调
export const githubLogin = (code: string, state: string) => {
    return post<LoginResponse>('/auth/github/callback', { code, state });
};

// Basic Auth 登录
export const login = (data: LoginRequest) => {
    return post<LoginResponse>('/login', data);
};

// 登出
export const logout = () => {
    return post('/admin/logout');
};

// 获取当前用户信息
export interface CurrentUser {
    userId: string;
    username: string;
}

export const getCurrentUser = () => {
    return get<CurrentUser>('/admin/account/info');
};

// Passkey 登录
export const beginPasskeyLogin = () => {
    return post<PasskeyBeginResponse<PasskeyRequestOptionsJSON>>('/auth/passkey/login/begin');
};

export const finishPasskeyLogin = (sessionId: string, credential: unknown) => {
    return post<LoginResponse>('/auth/passkey/login/finish', { sessionId, credential });
};

// Passkey 管理
export const listPasskeys = () => {
    return get<PasskeyItem[]>('/admin/passkeys');
};

export const beginPasskeyRegister = () => {
    return post<PasskeyBeginResponse<PasskeyCreationOptionsJSON>>('/admin/passkeys/register/begin');
};

export const finishPasskeyRegister = (sessionId: string, name: string, credential: unknown) => {
    return post<PasskeyItem>('/admin/passkeys/register/finish', { sessionId, name, credential });
};

export const renamePasskey = (id: string, name: string) => {
    return put(`/admin/passkeys/${id}`, { name });
};

export const deletePasskey = (id: string) => {
    return del(`/admin/passkeys/${id}`);
};

