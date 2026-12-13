import {deleteManageApiKey, disableManageApiKey, enableManageApiKey, listManageApiKeys} from '@/api/manageApiKey';
import KeyList from '../ApiKeys/KeyList';
import ManageApiKeyModal from './ManageApiKeyModal';

export default function ManageApiKeyList() {
    return (
        <KeyList title="API 密钥" cacheKey="manage-api-keys" list={listManageApiKeys} remove={deleteManageApiKey}
                 enable={enableManageApiKey} disable={disableManageApiKey}
                 Editor={ManageApiKeyModal}/>
    );
}
