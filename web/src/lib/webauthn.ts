export interface PasskeySupportStatus {
    supported: boolean;
    reason?: string;
}

export function getPasskeySupport(): PasskeySupportStatus {
    if (typeof window === 'undefined') {
        return {supported: false, reason: '当前环境不支持通行密钥'};
    }
    if (!window.isSecureContext) {
        return {
            supported: false,
            reason: '浏览器要求在 HTTPS 或 localhost 安全上下文中才能使用通行密钥（当前为非安全 HTTP 连接）',
        };
    }
    if (!window.PublicKeyCredential || !navigator.credentials) {
        return {
            supported: false,
            reason: '当前浏览器不支持 WebAuthn / 通行密钥',
        };
    }
    return {supported: true};
}

export function base64URLToBuffer(base64url: string): ArrayBuffer {
    const padding = '='.repeat((4 - (base64url.length % 4)) % 4);
    const base64 = (base64url + padding).replace(/-/g, '+').replace(/_/g, '/');
    const binary = window.atob(base64);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) {
        bytes[i] = binary.charCodeAt(i);
    }
    return bytes.buffer;
}

export function bufferToBase64URL(buffer: ArrayBuffer): string {
    const bytes = new Uint8Array(buffer);
    let binary = '';
    for (let i = 0; i < bytes.byteLength; i++) {
        binary += String.fromCharCode(bytes[i]);
    }
    return window.btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

interface RawCredentialDescriptor {
    id: string;
    type: PublicKeyCredentialType;
    transports?: AuthenticatorTransport[];
}

export interface PasskeyCreationOptionsJSON {
    rp: PublicKeyCredentialRpEntity;
    user: {
        id: string;
        name: string;
        displayName: string;
    };
    challenge: string;
    pubKeyCredParams: PublicKeyCredentialParameters[];
    timeout?: number;
    excludeCredentials?: RawCredentialDescriptor[];
    authenticatorSelection?: AuthenticatorSelectionCriteria;
    attestation?: AttestationConveyancePreference;
}

export interface PasskeyRequestOptionsJSON {
    challenge: string;
    timeout?: number;
    rpId?: string;
    allowCredentials?: RawCredentialDescriptor[];
    userVerification?: UserVerificationRequirement;
}

export async function startPasskeyRegistration(options: PasskeyCreationOptionsJSON) {
    const support = getPasskeySupport();
    if (!support.supported) {
        throw new Error(support.reason);
    }

    const publicKey: PublicKeyCredentialCreationOptions = {
        ...options,
        challenge: base64URLToBuffer(options.challenge),
        user: {
            ...options.user,
            id: base64URLToBuffer(options.user.id),
        },
        excludeCredentials: options.excludeCredentials?.map(cred => ({
            ...cred,
            id: base64URLToBuffer(cred.id),
        })),
    };

    try {
        const credential = (await navigator.credentials.create({publicKey})) as PublicKeyCredential | null;
        if (!credential) {
            throw new Error('未能创建通行密钥');
        }
        const response = credential.response as AuthenticatorAttestationResponse;
        const transports = typeof response.getTransports === 'function' ? response.getTransports() : undefined;

        return {
            id: credential.id,
            rawId: bufferToBase64URL(credential.rawId),
            type: credential.type,
            authenticatorAttachment: credential.authenticatorAttachment ?? undefined,
            response: {
                attestationObject: bufferToBase64URL(response.attestationObject),
                clientDataJSON: bufferToBase64URL(response.clientDataJSON),
                transports,
            },
            clientExtensionResults: credential.getClientExtensionResults(),
        };
    } catch (error) {
        throw new Error(formatWebAuthnError(error));
    }
}

export async function startPasskeyAuthentication(options: PasskeyRequestOptionsJSON) {
    const support = getPasskeySupport();
    if (!support.supported) {
        throw new Error(support.reason);
    }

    const publicKey: PublicKeyCredentialRequestOptions = {
        ...options,
        challenge: base64URLToBuffer(options.challenge),
        allowCredentials: options.allowCredentials?.map(cred => ({
            ...cred,
            id: base64URLToBuffer(cred.id),
        })),
    };

    try {
        const credential = (await navigator.credentials.get({publicKey})) as PublicKeyCredential | null;
        if (!credential) {
            throw new Error('未获取到通行密钥凭据');
        }
        const response = credential.response as AuthenticatorAssertionResponse;

        return {
            id: credential.id,
            rawId: bufferToBase64URL(credential.rawId),
            type: credential.type,
            authenticatorAttachment: credential.authenticatorAttachment ?? undefined,
            response: {
                authenticatorData: bufferToBase64URL(response.authenticatorData),
                clientDataJSON: bufferToBase64URL(response.clientDataJSON),
                signature: bufferToBase64URL(response.signature),
                userHandle: response.userHandle ? bufferToBase64URL(response.userHandle) : undefined,
            },
            clientExtensionResults: credential.getClientExtensionResults(),
        };
    } catch (error) {
        throw new Error(formatWebAuthnError(error));
    }
}

function formatWebAuthnError(error: unknown): string {
    if (error instanceof DOMException) {
        switch (error.name) {
            case 'NotAllowedError':
                return '已取消通行密钥验证或操作超时';
            case 'InvalidStateError':
                return '该设备已注册过此通行密钥';
            case 'SecurityError':
                return '当前访问域名不符合 WebAuthn 安全要求（请使用 HTTPS 或 localhost）';
            case 'NotSupportedError':
                return '当前设备或浏览器不支持此通行密钥算法';
            default:
                return error.message || '通行密钥操作失败';
        }
    }
    if (error instanceof Error) {
        return error.message;
    }
    return '通行密钥操作失败';
}
