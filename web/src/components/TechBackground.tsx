import {useEffect, useRef} from 'react';
import {useColorMode} from '@/shared/contexts/ColorModeContext';

interface NodePoint {
    x: number;
    y: number;
    vx: number;
    vy: number;
    r: number;
}

interface Pulse {
    a: NodePoint;
    b: NodePoint;
    t: number;
    speed: number;
}

/**
 * 低功耗科技感动态背景：
 * - CSS 精密坐标网格 + GPU 合成暗红极光呼吸光晕
 * - 30 FPS 节流的 Canvas 拓扑连线与脉冲光点（切至后台标签页自动休眠）
 */
export function TechBackground() {
    const canvasRef = useRef<HTMLCanvasElement>(null);
    const {resolvedColorMode} = useColorMode();
    const darkRef = useRef(resolvedColorMode === 'dark');

    useEffect(() => {
        darkRef.current = resolvedColorMode === 'dark';
    }, [resolvedColorMode]);

    useEffect(() => {
        const canvas = canvasRef.current;
        if (!canvas) return;
        const ctx = canvas.getContext('2d');
        if (!ctx) return;
        if (window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return;

        const dpr = Math.min(window.devicePixelRatio || 1, 2);
        let w = 0;
        let h = 0;
        const nodes: NodePoint[] = [];
        const pulses: Pulse[] = [];
        const mouse = {x: -9999, y: -9999};
        let rafId: number | null = null;
        let lastFrame = 0;

        const resize = () => {
            const rect = canvas.parentElement?.getBoundingClientRect();
            w = rect ? rect.width : window.innerWidth;
            h = rect ? rect.height : window.innerHeight;
            canvas.width = Math.max(1, Math.floor(w * dpr));
            canvas.height = Math.max(1, Math.floor(h * dpr));
            ctx.setTransform(dpr, 0, 0, dpr, 0, 0);

            const target = Math.max(18, Math.min(38, Math.floor((w * h) / 42000)));
            while (nodes.length < target) {
                nodes.push({
                    x: Math.random() * w,
                    y: Math.random() * h,
                    vx: (Math.random() - 0.5) * 0.3,
                    vy: (Math.random() - 0.5) * 0.3,
                    r: 1.3 + Math.random() * 1.3,
                });
            }
            if (nodes.length > target) nodes.length = target;
        };

        const step = (now: number) => {
            rafId = requestAnimationFrame(step);
            if (now - lastFrame < 33) return;
            lastFrame = now;

            const dark = darkRef.current;
            const lineRGB = dark ? '229,62,92' : '166,27,52';
            const dotRGB = dark ? '253,164,175' : '159,18,57';
            const linkDist = 144;

            ctx.clearRect(0, 0, w, h);

            for (let i = 0; i < nodes.length; i++) {
                const n = nodes[i];
                n.x += n.vx;
                n.y += n.vy;
                if (n.x < 0 || n.x > w) n.vx *= -1;
                if (n.y < 0 || n.y > h) n.vy *= -1;

                for (let j = i + 1; j < nodes.length; j++) {
                    const m = nodes[j];
                    const dx = n.x - m.x;
                    const dy = n.y - m.y;
                    const dist = Math.hypot(dx, dy);
                    if (dist < linkDist) {
                        const alpha = (1 - dist / linkDist) * (dark ? 0.22 : 0.13);
                        ctx.strokeStyle = `rgba(${lineRGB},${alpha.toFixed(3)})`;
                        ctx.lineWidth = 0.9;
                        ctx.beginPath();
                        ctx.moveTo(n.x, n.y);
                        ctx.lineTo(m.x, m.y);
                        ctx.stroke();

                        if (pulses.length < 6 && Math.random() < 0.0018) {
                            pulses.push({a: n, b: m, t: 0, speed: 0.025 + Math.random() * 0.02});
                        }
                    }
                }

                const mdist = Math.hypot(n.x - mouse.x, n.y - mouse.y);
                if (mdist < 165) {
                    const malpha = (1 - mdist / 165) * (dark ? 0.34 : 0.2);
                    ctx.strokeStyle = `rgba(${lineRGB},${malpha.toFixed(3)})`;
                    ctx.lineWidth = 1.1;
                    ctx.beginPath();
                    ctx.moveTo(n.x, n.y);
                    ctx.lineTo(mouse.x, mouse.y);
                    ctx.stroke();
                }

                ctx.fillStyle = `rgba(${dotRGB},${dark ? 0.52 : 0.34})`;
                ctx.beginPath();
                ctx.arc(n.x, n.y, n.r, 0, Math.PI * 2);
                ctx.fill();
            }

            for (let k = pulses.length - 1; k >= 0; k--) {
                const p = pulses[k];
                p.t += p.speed;
                if (p.t >= 1) {
                    pulses.splice(k, 1);
                    continue;
                }
                const px = p.a.x + (p.b.x - p.a.x) * p.t;
                const py = p.a.y + (p.b.y - p.a.y) * p.t;
                ctx.fillStyle = `rgba(${dotRGB},${dark ? 0.88 : 0.7})`;
                ctx.beginPath();
                ctx.arc(px, py, 2.1, 0, Math.PI * 2);
                ctx.fill();
            }
        };

        const start = () => {
            if (rafId === null && !document.hidden) rafId = requestAnimationFrame(step);
        };
        const stop = () => {
            if (rafId !== null) {
                cancelAnimationFrame(rafId);
                rafId = null;
            }
        };

        const onMouseMove = (e: MouseEvent) => {
            const rect = canvas.getBoundingClientRect();
            mouse.x = e.clientX - rect.left;
            mouse.y = e.clientY - rect.top;
        };
        const onMouseLeave = () => {
            mouse.x = -9999;
            mouse.y = -9999;
        };
        const onVisibility = () => {
            if (document.hidden) stop();
            else start();
        };

        const ro = new ResizeObserver(resize);
        if (canvas.parentElement) ro.observe(canvas.parentElement);
        window.addEventListener('mousemove', onMouseMove, {passive: true});
        window.addEventListener('mouseleave', onMouseLeave);
        document.addEventListener('visibilitychange', onVisibility);

        resize();
        start();

        return () => {
            stop();
            ro.disconnect();
            window.removeEventListener('mousemove', onMouseMove);
            window.removeEventListener('mouseleave', onMouseLeave);
            document.removeEventListener('visibilitychange', onVisibility);
        };
    }, []);

    return (
        <div className="pointer-events-none absolute inset-0 z-0 overflow-hidden" aria-hidden="true">
            <div className="tech-bg-grid absolute inset-0"/>
            <div className="tech-aurora-a absolute -top-36 -right-20 h-[480px] w-[480px] rounded-full blur-[72px]"/>
            <div className="tech-aurora-b absolute -bottom-40 -left-16 h-[420px] w-[420px] rounded-full blur-[72px]"/>
            <canvas ref={canvasRef} className="absolute inset-0 block size-full"/>
        </div>
    );
}
