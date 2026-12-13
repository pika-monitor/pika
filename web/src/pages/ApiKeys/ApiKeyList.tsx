import {deleteApiKey, disableApiKey, enableApiKey, getApiKeyRaw, listApiKeys} from '@/api/apiKey';
import KeyList from './KeyList';
import ApiKeyModal from './ApiKeyModal';

export default function ApiKeyList() {
    return (
        <KeyList statusSwitch title="通信密钥" cacheKey="api-keys" list={listApiKeys} remove={deleteApiKey}
                 enable={enableApiKey} disable={disableApiKey} getRaw={getApiKeyRaw}
                 Editor={ApiKeyModal}/>
    );
}
