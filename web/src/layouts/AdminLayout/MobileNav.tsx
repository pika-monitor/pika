import {useState} from 'react';
import {Button, Drawer} from 'antd';
import {Menu} from 'lucide-react';
import {useColorMode} from '@/shared/contexts/ColorModeContext';
import {AdminBrand, AdminNavigation} from './Sider';

export const AdminMobileNav = () => {
    const [open, setOpen] = useState(false);
    const {resolvedColorMode} = useColorMode();
    const close = () => setOpen(false);
    const isDark = resolvedColorMode === 'dark';

    return (
        <div className="lg:hidden">
            <Button type="text" aria-label="打开导航" icon={<Menu size={18}/>} onClick={() => setOpen(true)}/>
            <Drawer title={<AdminBrand/>} placement="left" size={256} open={open} onClose={close}
                    destroyOnHidden
                    styles={{
                        header: {
                            background: isDark ? '#4a0c18' : '#781224',
                            borderBottomColor: 'rgba(255,255,255,0.12)',
                            color: '#fff5f6',
                        },
                        body: {
                            padding: '8px 12px',
                            background: isDark
                                ? 'linear-gradient(180deg, #4a0c18 0%, #2e070f 100%)'
                                : 'linear-gradient(180deg, #781224 0%, #560c19 100%)',
                        },
                    }}>
                <AdminNavigation onSelect={close}/>
            </Drawer>
        </div>
    );
};
