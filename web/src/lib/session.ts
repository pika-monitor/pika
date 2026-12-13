import type {LoginResponse, User} from '@/types';

export function saveSession({token, user}: LoginResponse) {
    if (!token || !user?.username) throw new Error('登录响应缺少用户信息');
    localStorage.setItem('userInfo', JSON.stringify(user));
    localStorage.setItem('token', token);
}

export function readUser(): User | null {
    if (!localStorage.getItem('token')) return null;
    try {
        const user = JSON.parse(localStorage.getItem('userInfo') || 'null');
        return typeof user?.username === 'string' && user.username ? user : null;
    } catch {
        return null;
    }
}

export function clearSession() {
    localStorage.removeItem('token');
    localStorage.removeItem('userInfo');
}
