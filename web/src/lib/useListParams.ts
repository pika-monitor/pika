import {useSearchParams} from 'react-router-dom';
import type {TablePaginationConfig} from 'antd';

function positiveInt(value: string | null, fallback: number) {
    const n = Number(value);
    return Number.isSafeInteger(n) && n > 0 ? n : fallback;
}

export function useListParams(field: 'name' | 'keyword' | 'agentId', defaultSize = 10) {
    const [params, setParams] = useSearchParams();
    const pageIndex = positiveInt(params.get('pageIndex'), 1);
    const pageSize = positiveInt(params.get('pageSize'), defaultSize);
    const filter = params.get(field) || '';

    const update = (page: number, size: number, value: string) => {
        const next = new URLSearchParams(params);
        next.set('pageIndex', String(page));
        next.set('pageSize', String(size));
        if (value) next.set(field, value);
        else next.delete(field);
        setParams(next);
    };

    const setFilter = (value = '') => update(1, pageSize, value.trim());
    const handleTableChange = ({current, pageSize: size}: TablePaginationConfig) =>
        update(current || 1, size || pageSize, filter);

    return {pageIndex, pageSize, filter, setFilter, handleTableChange};
}
