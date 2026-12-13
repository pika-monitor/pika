import {useState} from 'react';
import {Button, Drawer} from 'antd';
import {Menu} from 'lucide-react';
import {AdminBrand, AdminNavigation} from './Sider';

export const AdminMobileNav = () => {
    const [open, setOpen] = useState(false);
    const close = () => setOpen(false);

    return (
        <div className="lg:hidden">
            <Button type="text" aria-label="打开导航" icon={<Menu size={18}/>} onClick={() => setOpen(true)}/>
            <Drawer title={<AdminBrand/>} placement="left" size={256} open={open} onClose={close}
                    destroyOnHidden styles={{body: {padding: '8px 12px'}}}>
                <AdminNavigation onSelect={close}/>
            </Drawer>
        </div>
    );
};
