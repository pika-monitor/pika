import {Table, type TableProps} from 'antd';

export const AdminDataTable = <RecordType extends object>(props: TableProps<RecordType>) => (
    <div className="min-w-0 tabular-nums">
        <Table<RecordType> size="small" {...props}/>
    </div>
);
