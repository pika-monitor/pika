(function () {
  'use strict';

  var POLL_MS = 5000;
  var state = {
    route: location.pathname || '/',
    tag: '',
    query: '',
    view: localStorage.getItem('la_view') || 'table',
    range: '1h',
    agents: [],
    monitors: [],
    sparklines: {},
    timer: null,
    aborter: null,
  };

  var $ = function (id) { return document.getElementById(id); };
  var esc = function (s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;')
      .replace(/>/g, '&gt;').replace(/"/g, '&quot;');
  };

  function fmtBytes(n) {
    n = Number(n) || 0;
    if (n < 1024) return n.toFixed(0) + ' B';
    var units = ['KB', 'MB', 'GB', 'TB'];
    var i = -1;
    while (n >= 1024 && i < units.length - 1) { n /= 1024; i++; }
    return n.toFixed(n >= 100 ? 0 : 1) + ' ' + units[i];
  }

  function fmtRate(n) { return fmtBytes(n) + '/s'; }

  function fmtUptime(sec) {
    sec = Number(sec) || 0;
    if (!sec) return '-';
    var d = Math.floor(sec / 86400);
    var h = Math.floor((sec % 86400) / 3600);
    var m = Math.floor((sec % 3600) / 60);
    if (d > 0) return d + '天 ' + h + '时';
    if (h > 0) return h + '时 ' + m + '分';
    return m + '分';
  }

  function pctClass(v) {
    if (v >= 85) return 'bad';
    if (v >= 65) return 'warn';
    return 'ok';
  }

  function barHTML(pct, rightText) {
    var p = Math.max(0, Math.min(100, Number(pct) || 0));
    return '<div class="la-bar-cell">'
      + '<div class="la-bar-top"><span>' + p.toFixed(1) + '%</span><span class="la-muted">' + esc(rightText || '') + '</span></div>'
      + '<div class="la-bar"><i class="' + pctClass(p) + '" style="width:' + p.toFixed(1) + '%"></i></div>'
      + '</div>';
  }

  function apiFetch(path) {
    var headers = {};
    var tok = localStorage.getItem('token');
    if (tok) headers.Authorization = 'Bearer ' + tok;
    var signal = state.aborter ? state.aborter.signal : undefined;
    return fetch('/api' + path, { headers: headers, signal: signal }).then(function (r) {
      if (!r.ok) throw new Error('HTTP ' + r.status);
      return r.json();
    });
  }

  /* 主题深浅色切换 */
  function getColorMode() {
    var saved = localStorage.getItem('colorMode');
    if (saved === 'light' || saved === 'dark') return saved;
    return document.documentElement.classList.contains('dark') ? 'dark' : 'light';
  }

  function applyColorMode(mode) {
    localStorage.setItem('colorMode', mode);
    document.documentElement.dataset.colorMode = mode;
    document.documentElement.classList.toggle('dark', mode === 'dark');
    $('la-theme-label').textContent = mode === 'dark' ? '浅色模式' : '深色模式';
    $('la-theme-icon').textContent = mode === 'dark' ? '☀' : '☾';
  }

  /* 轻量 SVG 折线图 */
  function renderSVGLine(points, color, unit, valueKey) {
    if (!points || !points.length) {
      return '<div class="la-empty" style="padding:36px 0">暂无历史数据</div>';
    }
    var vals = points.map(function (p) { return Number(p[valueKey] != null ? p[valueKey] : (p.value || p.avg || 0)) || 0; });
    var max = Math.max.apply(null, vals);
    var min = Math.min.apply(null, vals);
    if (max === min) { max = max + 1; min = Math.max(0, min - 1); }
    var W = 420, H = 140, pad = 10;
    var coords = vals.map(function (v, idx) {
      var x = pad + (vals.length === 1 ? (W - pad * 2) / 2 : idx * (W - pad * 2) / (vals.length - 1));
      var y = H - pad - ((v - min) / (max - min)) * (H - pad * 2);
      return x.toFixed(1) + ',' + y.toFixed(1);
    });
    var area = pad + ',' + (H - pad) + ' ' + coords.join(' ') + ' ' + (W - pad) + ',' + (H - pad);
    var lastVal = vals[vals.length - 1];
    var fmt = unit === 'rate' ? fmtRate : function (v) { return v.toFixed(1) + (unit || ''); };
    return '<div class="la-muted" style="margin-bottom:4px">最新: <b>' + esc(fmt(lastVal)) + '</b> · 峰值: ' + esc(fmt(max)) + '</div>'
      + '<svg class="la-svg" viewBox="0 0 ' + W + ' ' + H + '" preserveAspectRatio="none">'
      + '<polygon points="' + area + '" fill="' + color + '" opacity="0.14"/>'
      + '<polyline points="' + coords.join(' ') + '" fill="none" stroke="' + color + '" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/>'
      + '</svg>';
  }

  function renderSparkline(points) {
    if (!points || points.length < 2) return '<span class="la-muted">-</span>';
    var vals = points.map(function (p) { return Number(p.avg) || 0; });
    var max = Math.max.apply(null, vals) || 1;
    var W = 120, H = 26, pad = 2;
    var pts = vals.map(function (v, i) {
      var x = pad + i * (W - pad * 2) / (vals.length - 1);
      var y = H - pad - (v / max) * (H - pad * 2);
      return x.toFixed(1) + ',' + y.toFixed(1);
    }).join(' ');
    return '<svg class="la-spark" viewBox="0 0 ' + W + ' ' + H + '"><polyline points="' + pts + '" fill="none" stroke="var(--la-accent)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  }

  /* 侧栏标签渲染 */
  function renderTags(agents) {
    var counts = {};
    agents.forEach(function (a) {
      (a.tags || []).forEach(function (t) { counts[t] = (counts[t] || 0) + 1; });
    });
    var keys = Object.keys(counts).sort();
    var html = '<button type="button" class="la-nav-item ' + (!state.tag ? 'active' : '') + '" data-tag="">'
      + '<span class="la-icon">#</span><span>全部节点</span><span class="la-pill">' + agents.length + '</span></button>';
    keys.forEach(function (t) {
      html += '<button type="button" class="la-nav-item ' + (state.tag === t ? 'active' : '') + '" data-tag="' + esc(t) + '">'
        + '<span class="la-icon">▸</span><span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">' + esc(t) + '</span>'
        + '<span class="la-pill">' + counts[t] + '</span></button>';
    });
    $('la-tag-list').innerHTML = html;
  }

  /* 1. 节点列表视图 */
  function renderServerList() {
    $('la-page-title').textContent = state.tag ? ('节点监控 · ' + state.tag) : '节点监控';
    $('la-search').style.display = '';
    $('la-view-switch').style.display = '';

    var q = state.query.trim().toLowerCase();
    var list = state.agents.filter(function (a) {
      if (state.tag && !(a.tags || []).includes(state.tag)) return false;
      if (!q) return true;
      var hay = [a.name, a.os, a.arch, (a.tags || []).join(' ')].join(' ').toLowerCase();
      return hay.indexOf(q) !== -1;
    });

    var online = 0, upRate = 0, downRate = 0, cpuSum = 0, cpuCnt = 0, memSum = 0, memCnt = 0;
    list.forEach(function (a) {
      if (a.status === 1) {
        online++;
        var m = a.metrics || {};
        if (m.cpu) { cpuSum += Number(m.cpu.usagePercent) || 0; cpuCnt++; }
        if (m.memory) { memSum += Number(m.memory.usagePercent) || 0; memCnt++; }
        if (m.network) {
          upRate += Number(m.network.totalBytesSentRate) || 0;
          downRate += Number(m.network.totalBytesRecvRate) || 0;
        }
      }
    });

    var kpis = '<section class="la-kpis">'
      + '<div class="la-kpi"><div class="la-kpi-label">节点在线</div><div class="la-kpi-val">' + online + ' / ' + list.length + '</div><div class="la-kpi-sub">离线 ' + (list.length - online) + ' 台</div></div>'
      + '<div class="la-kpi"><div class="la-kpi-label">平均 CPU</div><div class="la-kpi-val">' + (cpuCnt ? (cpuSum / cpuCnt).toFixed(1) + '%' : '-') + '</div><div class="la-kpi-sub">在线节点实时均值</div></div>'
      + '<div class="la-kpi"><div class="la-kpi-label">平均内存</div><div class="la-kpi-val">' + (memCnt ? (memSum / memCnt).toFixed(1) + '%' : '-') + '</div><div class="la-kpi-sub">在线节点实时均值</div></div>'
      + '<div class="la-kpi"><div class="la-kpi-label">实时总带宽</div><div class="la-kpi-val la-mono" style="font-size:16px">↑ ' + fmtRate(upRate) + '</div><div class="la-kpi-sub la-mono">↓ ' + fmtRate(downRate) + '</div></div>'
      + '</section>';

    if (!list.length) {
      $('la-content').innerHTML = kpis + '<div class="la-panel"><div class="la-empty">暂无匹配的监控节点</div></div>';
      return;
    }

    if (state.view === 'cards') {
      var cards = list.map(function (a) {
        var m = a.metrics || {};
        var isUp = a.status === 1;
        var tags = (a.tags || []).map(function (t) { return '<span class="la-tag">' + esc(t) + '</span>'; }).join('');
        return '<article class="la-card" data-open-server="' + esc(a.id) + '">'
          + '<div class="la-card-head">'
          + '<div class="la-card-title"><span class="la-dot ' + (isUp ? 'up' : 'down') + '"></span><span>' + esc(a.name) + '</span></div>'
          + '<span class="la-muted">' + esc(a.os || '') + '/' + esc(a.arch || '') + '</span>'
          + '</div>'
          + (tags ? '<div style="margin-bottom:8px">' + tags + '</div>' : '')
          + '<div style="display:grid;gap:8px">'
          + barHTML(m.cpu && m.cpu.usagePercent, m.cpu ? (m.cpu.logicalCores + 'C') : 'CPU')
          + barHTML(m.memory && m.memory.usagePercent, m.memory ? fmtBytes(m.memory.total) : 'MEM')
          + barHTML(m.disk && m.disk.usagePercent, m.disk ? fmtBytes(m.disk.total) : 'DISK')
          + '</div>'
          + '<div style="display:flex;justify-content:space-between;margin-top:10px;padding-top:8px;border-top:1px solid var(--la-border)" class="la-mono la-muted">'
          + '<span>↑ ' + fmtRate(m.network && m.network.totalBytesSentRate) + ' · ↓ ' + fmtRate(m.network && m.network.totalBytesRecvRate) + '</span>'
          + '<span>' + (isUp ? fmtUptime(m.host && m.host.uptime) : '离线') + '</span>'
          + '</div>'
          + '</article>';
      }).join('');
      $('la-content').innerHTML = kpis + '<section class="la-grid">' + cards + '</section>';
      return;
    }

    var rows = list.map(function (a) {
      var m = a.metrics || {};
      var isUp = a.status === 1;
      var tags = (a.tags || []).map(function (t) { return '<span class="la-tag">' + esc(t) + '</span>'; }).join('');
      return '<tr data-open-server="' + esc(a.id) + '">'
        + '<td><div style="display:flex;align-items:center;gap:8px"><span class="la-dot ' + (isUp ? 'up' : 'down') + '"></span>'
        + '<div><div style="font-weight:600">' + esc(a.name) + '</div><div class="la-muted">' + esc(a.os || '-') + ' · ' + esc(a.arch || '-') + ' ' + tags + '</div></div></div></td>'
        + '<td>' + (isUp ? barHTML(m.cpu && m.cpu.usagePercent, m.cpu ? (m.cpu.logicalCores + 'C') : '') : '<span class="la-muted">-</span>') + '</td>'
        + '<td>' + (isUp ? barHTML(m.memory && m.memory.usagePercent, m.memory ? fmtBytes(m.memory.total) : '') : '<span class="la-muted">-</span>') + '</td>'
        + '<td>' + (isUp ? barHTML(m.disk && m.disk.usagePercent, m.disk ? fmtBytes(m.disk.total) : '') : '<span class="la-muted">-</span>') + '</td>'
        + '<td class="la-mono">' + (isUp && m.network ? ('↑ ' + fmtRate(m.network.totalBytesSentRate) + '<br><span class="la-muted">↓ ' + fmtRate(m.network.totalBytesRecvRate) + '</span>') : '<span class="la-muted">-</span>') + '</td>'
        + '<td class="la-mono">' + (isUp && m.host ? (Number(m.host.load1 || 0).toFixed(2) + ' / ' + fmtUptime(m.host.uptime)) : '<span class="la-status-pill down">离线</span>') + '</td>'
        + '</tr>';
    }).join('');

    $('la-content').innerHTML = kpis
      + '<section class="la-panel"><div class="la-table-wrap"><table class="la-table">'
      + '<thead><tr><th>节点</th><th>CPU</th><th>内存</th><th>磁盘</th><th>实时网络</th><th>负载 / 运行时长</th></tr></thead>'
      + '<tbody>' + rows + '</tbody></table></div></section>';
  }

  /* 2. 节点详情视图 */
  function loadServerDetail(id) {
    $('la-search').style.display = 'none';
    $('la-view-switch').style.display = 'none';
    $('la-page-title').textContent = '节点详情';
    var ranges = ['15m', '1h', '6h', '24h', '7d'];

    Promise.all([
      apiFetch('/agents/' + encodeURIComponent(id)),
      apiFetch('/agents/' + encodeURIComponent(id) + '/metrics/latest').catch(function () { return null; }),
      apiFetch('/agents/' + encodeURIComponent(id) + '/metrics?type=cpu&range=' + state.range).catch(function () { return null; }),
      apiFetch('/agents/' + encodeURIComponent(id) + '/metrics?type=memory&range=' + state.range).catch(function () { return null; }),
      apiFetch('/agents/' + encodeURIComponent(id) + '/metrics?type=network&range=' + state.range).catch(function () { return null; }),
      apiFetch('/agents/' + encodeURIComponent(id) + '/metrics?type=disk_io&range=' + state.range).catch(function () { return null; }),
    ]).then(function (res) {
      var agent = res[0] || {};
      var latest = res[1] || {};
      var cpuSeries = extractSeries(res[2]);
      var memSeries = extractSeries(res[3]);
      var netSeries = extractSeries(res[4]);
      var ioSeries = extractSeries(res[5]);

      $('la-page-title').textContent = agent.name || '节点详情';
      var rangeBtns = ranges.map(function (r) {
        return '<button type="button" class="la-seg ' + (state.range === r ? 'active' : '') + '" data-range="' + r + '">' + r + '</button>';
      }).join('');

      var isUp = agent.status === 1;
      var host = latest.host || {};
      var html = '<div class="la-detail-head">'
        + '<div style="display:flex;align-items:center;gap:10px">'
        + '<button type="button" class="la-back-btn" data-route="/">← 返回列表</button>'
        + '<span class="la-status-pill ' + (isUp ? 'up' : 'down') + '">' + (isUp ? '在线' : '离线') + '</span>'
        + '<span class="la-muted">' + esc(host.platform || agent.os || '') + ' ' + esc(host.platformVersion || '') + ' · ' + esc(agent.arch || '') + '</span>'
        + '</div>'
        + '<div class="la-view-switch">' + rangeBtns + '</div>'
        + '</div>';

      html += '<section class="la-kpis">'
        + '<div class="la-kpi"><div class="la-kpi-label">CPU 使用率</div><div class="la-kpi-val">' + (latest.cpu ? Number(latest.cpu.usagePercent).toFixed(1) + '%' : '-') + '</div><div class="la-kpi-sub">' + esc(latest.cpu ? (latest.cpu.logicalCores + ' 核 · ' + (latest.cpu.modelName || '')) : '-') + '</div></div>'
        + '<div class="la-kpi"><div class="la-kpi-label">内存占用</div><div class="la-kpi-val">' + (latest.memory ? Number(latest.memory.usagePercent).toFixed(1) + '%' : '-') + '</div><div class="la-kpi-sub">' + (latest.memory ? (fmtBytes(latest.memory.used) + ' / ' + fmtBytes(latest.memory.total)) : '-') + '</div></div>'
        + '<div class="la-kpi"><div class="la-kpi-label">磁盘空间</div><div class="la-kpi-val">' + (latest.disk ? Number(latest.disk.usagePercent).toFixed(1) + '%' : '-') + '</div><div class="la-kpi-sub">' + (latest.disk ? (fmtBytes(latest.disk.used) + ' / ' + fmtBytes(latest.disk.total)) : '-') + '</div></div>'
        + '<div class="la-kpi"><div class="la-kpi-label">系统负载 / 运行时长</div><div class="la-kpi-val" style="font-size:18px">' + (host.load1 != null ? (host.load1.toFixed(2) + ' ' + (host.load5 || 0).toFixed(2) + ' ' + (host.load15 || 0).toFixed(2)) : '-') + '</div><div class="la-kpi-sub">已运行 ' + fmtUptime(host.uptime) + '</div></div>'
        + '</section>';

      html += '<section class="la-charts">'
        + '<div class="la-chart-box"><div class="la-chart-head"><strong>CPU 趋势</strong><span class="la-muted">' + state.range + '</span></div>' + renderSVGLine(cpuSeries, 'var(--la-accent)', '%', 'value') + '</div>'
        + '<div class="la-chart-box"><div class="la-chart-head"><strong>内存趋势</strong><span class="la-muted">' + state.range + '</span></div>' + renderSVGLine(memSeries, '#b45309', '%', 'value') + '</div>'
        + '<div class="la-chart-box"><div class="la-chart-head"><strong>网络下行速率</strong><span class="la-muted">' + state.range + '</span></div>' + renderSVGLine(netSeries, '#15803d', 'rate', 'value') + '</div>'
        + '<div class="la-chart-box"><div class="la-chart-head"><strong>磁盘读取速率</strong><span class="la-muted">' + state.range + '</span></div>' + renderSVGLine(ioSeries, '#7c3aed', 'rate', 'value') + '</div>'
        + '</section>';

      $('la-content').innerHTML = html;
    }).catch(function (err) {
      if (err && err.name === 'AbortError') return;
      $('la-content').innerHTML = '<div class="la-panel"><div class="la-empty">加载节点详情失败：' + esc(err.message) + '</div></div>';
    });
  }

  function extractSeries(resp) {
    if (!resp) return [];
    if (Array.isArray(resp.metrics)) {
      return resp.metrics.map(function (p) {
        return {
          timestamp: p.timestamp,
          value: p.usagePercent != null ? p.usagePercent
            : (p.avgUsage != null ? p.avgUsage
            : (p.bytesRecvRate != null ? p.bytesRecvRate
            : (p.readBytesRate != null ? p.readBytesRate
            : (p.value != null ? p.value : 0)))),
        };
      });
    }
    if (Array.isArray(resp.series) && resp.series[0] && Array.isArray(resp.series[0].data)) {
      return resp.series[0].data.map(function (p) { return { timestamp: p.timestamp, value: p.value }; });
    }
    return [];
  }

  /* 3. 服务监控列表 */
  function renderMonitorList() {
    $('la-page-title').textContent = '服务监控';
    $('la-search').style.display = '';
    $('la-view-switch').style.display = '';

    var q = state.query.trim().toLowerCase();
    var list = state.monitors.filter(function (m) {
      if (!q) return true;
      return [m.name, m.type, m.showTargetPublic ? m.target : ''].join(' ').toLowerCase().indexOf(q) !== -1;
    });

    var up = 0, down = 0, rtSum = 0, rtCnt = 0;
    list.forEach(function (m) {
      if (m.status === 'up') up++; else if (m.status === 'down') down++;
      if (m.responseTime > 0) { rtSum += m.responseTime; rtCnt++; }
    });

    var kpis = '<section class="la-kpis">'
      + '<div class="la-kpi"><div class="la-kpi-label">监控服务数</div><div class="la-kpi-val">' + list.length + '</div><div class="la-kpi-sub">正常 ' + up + ' · 异常 ' + down + '</div></div>'
      + '<div class="la-kpi"><div class="la-kpi-label">健康率</div><div class="la-kpi-val">' + (list.length ? ((up / list.length) * 100).toFixed(1) + '%' : '-') + '</div><div class="la-kpi-sub">实时探活状态</div></div>'
      + '<div class="la-kpi"><div class="la-kpi-label">平均延迟</div><div class="la-kpi-val">' + (rtCnt ? Math.round(rtSum / rtCnt) + ' ms' : '-') + '</div><div class="la-kpi-sub">全服务响应均值</div></div>'
      + '<div class="la-kpi"><div class="la-kpi-label">异常项</div><div class="la-kpi-val" style="color:' + (down ? 'var(--la-bad)' : 'var(--la-ok)') + '">' + down + '</div><div class="la-kpi-sub">' + (down ? '请关注异常服务' : '全部服务运行正常') + '</div></div>'
      + '</section>';

    if (!list.length) {
      $('la-content').innerHTML = kpis + '<div class="la-panel"><div class="la-empty">暂无公开的服务监控项</div></div>';
      return;
    }

    if (state.view === 'cards') {
      var cards = list.map(function (m) {
        var st = m.status === 'up' ? 'up' : (m.status === 'down' ? 'down' : 'unknown');
        var stText = st === 'up' ? '正常' : (st === 'down' ? '异常' : '未知');
        var cert = m.certDaysLeft > 0 ? (m.certDaysLeft + ' 天') : '-';
        var pts = state.sparklines[m.id] || [];
        var nodeText = m.agentStats ? (m.agentStats.up + '/' + m.agentCount) : String(m.agentCount || 0);
        return '<article class="la-card" data-open-monitor="' + esc(m.id) + '">'
          + '<div class="la-card-head">'
          + '<div class="la-card-title"><span class="la-dot ' + st + '"></span><span>' + esc(m.name) + '</span></div>'
          + '<span class="la-status-pill ' + st + '">' + stText + '</span>'
          + '</div>'
          + '<div class="la-muted la-mono" style="margin-bottom:10px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">'
          + esc((m.type || '').toUpperCase()) + (m.showTargetPublic && m.target ? ' · ' + esc(m.target) : '')
          + '</div>'
          + '<div style="display:flex;align-items:center;justify-content:space-between;gap:10px;margin-bottom:10px">'
          + '<div><div class="la-muted">平均延迟</div><div class="la-mono" style="font-size:17px;font-weight:700">' + (m.responseTime ? m.responseTime + ' ms' : '-') + '</div></div>'
          + '<div>' + renderSparkline(pts) + '</div>'
          + '</div>'
          + '<div style="display:flex;justify-content:space-between;padding-top:8px;border-top:1px solid var(--la-border)" class="la-mono la-muted">'
          + '<span>节点 ' + esc(nodeText) + '</span>'
          + '<span>证书 ' + esc(cert) + '</span>'
          + '</div>'
          + '</article>';
      }).join('');
      $('la-content').innerHTML = kpis + '<section class="la-grid">' + cards + '</section>';
      return;
    }

    var rows = list.map(function (m) {
      var st = m.status === 'up' ? 'up' : (m.status === 'down' ? 'down' : 'unknown');
      var stText = st === 'up' ? '正常' : (st === 'down' ? '异常' : '未知');
      var cert = m.certDaysLeft > 0 ? (m.certDaysLeft + ' 天') : '-';
      var pts = state.sparklines[m.id] || [];
      return '<tr data-open-monitor="' + esc(m.id) + '">'
        + '<td><div style="font-weight:600">' + esc(m.name) + '</div><div class="la-muted la-mono">' + esc((m.type || '').toUpperCase()) + (m.showTargetPublic && m.target ? ' · ' + esc(m.target) : '') + '</div></td>'
        + '<td><span class="la-status-pill ' + st + '">' + stText + '</span></td>'
        + '<td class="la-mono">' + (m.responseTime ? m.responseTime + ' ms' : '-') + '</td>'
        + '<td>' + renderSparkline(pts) + '</td>'
        + '<td class="la-mono">' + (m.agentStats ? (m.agentStats.up + '/' + m.agentCount) : (m.agentCount || 0)) + '</td>'
        + '<td class="la-mono">' + esc(cert) + '</td>'
        + '</tr>';
    }).join('');

    $('la-content').innerHTML = kpis
      + '<section class="la-panel"><div class="la-table-wrap"><table class="la-table">'
      + '<thead><tr><th>服务名称</th><th>状态</th><th>平均延迟</th><th>1小时趋势</th><th>正常节点</th><th>证书剩余</th></tr></thead>'
      + '<tbody>' + rows + '</tbody></table></div></section>';
  }

  /* 4. 服务监控详情 */
  function loadMonitorDetail(id) {
    $('la-search').style.display = 'none';
    $('la-view-switch').style.display = 'none';
    $('la-page-title').textContent = '监控详情';

    Promise.all([
      apiFetch('/monitors/' + encodeURIComponent(id) + '/stats'),
      apiFetch('/monitors/' + encodeURIComponent(id) + '/agents').catch(function () { return []; }),
    ]).then(function (res) {
      var detail = res[0] || {};
      var agents = Array.isArray(res[1]) ? res[1] : (detail.agents || []);
      var stats = detail.stats || detail;
      $('la-page-title').textContent = detail.name || '监控详情';
      var st = stats.status === 'up' ? 'up' : (stats.status === 'down' ? 'down' : 'unknown');

      var html = '<div class="la-detail-head">'
        + '<div style="display:flex;align-items:center;gap:10px">'
        + '<button type="button" class="la-back-btn" data-route="/monitors">← 返回服务列表</button>'
        + '<span class="la-status-pill ' + st + '">' + (st === 'up' ? '正常' : (st === 'down' ? '异常' : '未知')) + '</span>'
        + '<span class="la-muted la-mono">' + esc((detail.type || '').toUpperCase()) + (detail.showTargetPublic && detail.target ? ' · ' + esc(detail.target) : '') + '</span>'
        + '</div></div>';

      html += '<section class="la-kpis">'
        + '<div class="la-kpi"><div class="la-kpi-label">平均延迟</div><div class="la-kpi-val">' + (stats.responseTime || 0) + ' ms</div><div class="la-kpi-sub">最快 ' + (stats.responseTimeMin || 0) + ' ms · 最慢 ' + (stats.responseTimeMax || 0) + ' ms</div></div>'
        + '<div class="la-kpi"><div class="la-kpi-label">检测节点</div><div class="la-kpi-val">' + (stats.agentStats ? stats.agentStats.up : 0) + ' / ' + (stats.agentCount || agents.length) + '</div><div class="la-kpi-sub">正常节点占比</div></div>'
        + '<div class="la-kpi"><div class="la-kpi-label">证书剩余</div><div class="la-kpi-val">' + (stats.certDaysLeft > 0 ? stats.certDaysLeft + ' 天' : '-') + '</div><div class="la-kpi-sub">TLS 证书状态</div></div>'
        + '<div class="la-kpi"><div class="la-kpi-label">检测周期</div><div class="la-kpi-val">' + (detail.interval || 60) + ' s</div><div class="la-kpi-sub">探针实时上报</div></div>'
        + '</section>';

      var rows = agents.map(function (a) {
        var ast = a.status === 'up' ? 'up' : (a.status === 'down' ? 'down' : 'unknown');
        return '<tr>'
          + '<td><strong>' + esc(a.agentName || a.agentId || '-') + '</strong></td>'
          + '<td><span class="la-status-pill ' + ast + '">' + (ast === 'up' ? '正常' : (ast === 'down' ? '异常' : '未知')) + '</span></td>'
          + '<td class="la-mono">' + (a.responseTime != null ? a.responseTime + ' ms' : '-') + '</td>'
          + '<td class="la-mono">' + (a.statusCode || '-') + '</td>'
          + '<td class="la-muted">' + esc(a.message || '-') + '</td>'
          + '</tr>';
      }).join('');

      html += '<section class="la-panel"><div class="la-table-wrap"><table class="la-table">'
        + '<thead><tr><th>探针节点</th><th>状态</th><th>响应延迟</th><th>状态码</th><th>信息</th></tr></thead>'
        + '<tbody>' + (rows || '<tr><td colspan="5" class="la-empty">暂无节点检测记录</td></tr>') + '</tbody></table></div></section>';

      $('la-content').innerHTML = html;
    }).catch(function (err) {
      if (err && err.name === 'AbortError') return;
      $('la-content').innerHTML = '<div class="la-panel"><div class="la-empty">加载监控详情失败：' + esc(err.message) + '</div></div>';
    });
  }

  /* 数据拉取与路由调度 */
  function refresh() {
    if (state.aborter) state.aborter.abort();
    state.aborter = new AbortController();

    var path = state.route;
    $('nav-servers').classList.toggle('active', path === '/' || path.indexOf('/servers/') === 0);
    $('nav-monitors').classList.toggle('active', path === '/monitors' || path.indexOf('/monitors/') === 0);

    if (path.indexOf('/servers/') === 0) {
      loadServerDetail(decodeURIComponent(path.slice('/servers/'.length)));
      return;
    }
    if (path.indexOf('/monitors/') === 0) {
      loadMonitorDetail(decodeURIComponent(path.slice('/monitors/'.length)));
      return;
    }
    if (path === '/monitors') {
      Promise.all([
        apiFetch('/monitors'),
        apiFetch('/monitors/sparklines').catch(function () { return { items: {} }; }),
      ]).then(function (res) {
        state.monitors = Array.isArray(res[0]) ? res[0] : [];
        state.sparklines = (res[1] && res[1].items) || {};
        $('nav-monitors-count').textContent = state.monitors.length;
        renderMonitorList();
      }).catch(function (err) {
        if (err && err.name === 'AbortError') return;
        $('la-content').innerHTML = '<div class="la-panel"><div class="la-empty">加载服务监控失败</div></div>';
      });
      return;
    }

    Promise.all([
      apiFetch('/agents'),
      apiFetch('/monitors').catch(function () { return []; }),
    ]).then(function (res) {
      state.agents = Array.isArray(res[0]) ? res[0] : [];
      state.monitors = Array.isArray(res[1]) ? res[1] : [];
      $('nav-servers-count').textContent = state.agents.length;
      $('nav-monitors-count').textContent = state.monitors.length;
      renderTags(state.agents);
      renderServerList();
    }).catch(function (err) {
      if (err && err.name === 'AbortError') return;
      $('la-content').innerHTML = '<div class="la-panel"><div class="la-empty">加载节点列表失败</div></div>';
    });
  }

  function navigate(path) {
    if (state.route !== path) {
      history.pushState(null, '', path);
      state.route = path;
    }
    closeMobileNav();
    refresh();
  }

  function startPoll() {
    stopPoll();
    if (document.hidden) {
      $('la-live-dot').classList.add('paused');
      $('la-live-dot').textContent = '● 已暂停';
      return;
    }
    $('la-live-dot').classList.remove('paused');
    $('la-live-dot').textContent = '● 实时';
    state.timer = setInterval(refresh, POLL_MS);
  }

  function stopPoll() {
    if (state.timer) { clearInterval(state.timer); state.timer = null; }
  }

  function closeMobileNav() {
    $('la-sider').classList.remove('open');
    $('la-backdrop').hidden = true;
  }

  /* 初始化 */
  function init() {
    var rt = window.PikaRuntime || {};
    var sys = rt.system || {};
    var title = sys.nameZh || sys.nameEn || 'LiteAudit';
    $('la-title').textContent = title;
    var footParts = [title, 'LiteAudit Fast Theme'];
    if (sys.icpCode) footParts.push(sys.icpCode);
    $('la-footer').textContent = footParts.join(' · ');

    applyColorMode(getColorMode());

    // 视图切换初始化
    Array.prototype.forEach.call($('la-view-switch').querySelectorAll('.la-seg'), function (btn) {
      btn.classList.toggle('active', btn.dataset.view === state.view);
    });

    $('la-theme-btn').addEventListener('click', function () {
      applyColorMode(getColorMode() === 'dark' ? 'light' : 'dark');
    });

    $('la-refresh-btn').addEventListener('click', refresh);

    $('la-menu-btn').addEventListener('click', function () {
      $('la-sider').classList.add('open');
      $('la-backdrop').hidden = false;
    });
    $('la-backdrop').addEventListener('click', closeMobileNav);

    var searchTimer = null;
    $('la-search').addEventListener('input', function (e) {
      state.query = e.target.value || '';
      clearTimeout(searchTimer);
      searchTimer = setTimeout(function () {
        if (state.route === '/monitors') renderMonitorList();
        else if (state.route === '/') renderServerList();
      }, 120);
    });

    document.addEventListener('click', function (e) {
      var routeEl = e.target.closest('[data-route]');
      if (routeEl) {
        e.preventDefault();
        navigate(routeEl.getAttribute('data-route'));
        return;
      }
      var tagEl = e.target.closest('[data-tag]');
      if (tagEl) {
        state.tag = tagEl.getAttribute('data-tag') || '';
        navigate('/');
        return;
      }
      var viewEl = e.target.closest('[data-view]');
      if (viewEl) {
        state.view = viewEl.getAttribute('data-view');
        localStorage.setItem('la_view', state.view);
        Array.prototype.forEach.call($('la-view-switch').querySelectorAll('.la-seg'), function (b) {
          b.classList.toggle('active', b.dataset.view === state.view);
        });
        if (state.route === '/monitors') renderMonitorList();
        else renderServerList();
        return;
      }
      var rangeEl = e.target.closest('[data-range]');
      if (rangeEl) {
        state.range = rangeEl.getAttribute('data-range');
        refresh();
        return;
      }
      var srvEl = e.target.closest('[data-open-server]');
      if (srvEl) {
        navigate('/servers/' + encodeURIComponent(srvEl.getAttribute('data-open-server')));
        return;
      }
      var monEl = e.target.closest('[data-open-monitor]');
      if (monEl) {
        navigate('/monitors/' + encodeURIComponent(monEl.getAttribute('data-open-monitor')));
      }
    });

    window.addEventListener('popstate', function () {
      state.route = location.pathname || '/';
      refresh();
    });

    document.addEventListener('visibilitychange', function () {
      if (document.hidden) {
        stopPoll();
        $('la-live-dot').classList.add('paused');
        $('la-live-dot').textContent = '● 已暂停';
      } else {
        refresh();
        startPoll();
      }
    });

    initTechCanvas();
    refresh();
    startPoll();
  }

  /* 超轻量科技拓扑粒子脉冲背景（30 FPS 节流 + 后台自动休眠 + 支持 prefers-reduced-motion） */
  function initTechCanvas() {
    var canvas = $('la-bg-canvas');
    if (!canvas || !canvas.getContext) return;
    if (window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;

    var ctx = canvas.getContext('2d');
    var dpr = Math.min(window.devicePixelRatio || 1, 2);
    var w = 0, h = 0;
    var nodes = [];
    var pulses = [];
    var mouse = { x: -9999, y: -9999 };
    var rafId = null;
    var lastFrame = 0;

    function resize() {
      w = window.innerWidth;
      h = window.innerHeight;
      canvas.width = Math.floor(w * dpr);
      canvas.height = Math.floor(h * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      var target = Math.max(20, Math.min(40, Math.floor((w * h) / 42000)));
      while (nodes.length < target) {
        nodes.push({
          x: Math.random() * w,
          y: Math.random() * h,
          vx: (Math.random() - 0.5) * 0.32,
          vy: (Math.random() - 0.5) * 0.32,
          r: 1.4 + Math.random() * 1.4,
        });
      }
      if (nodes.length > target) nodes.length = target;
    }

    function step(now) {
      rafId = requestAnimationFrame(step);
      if (now - lastFrame < 33) return; // 30 FPS 节流
      lastFrame = now;

      var dark = document.documentElement.classList.contains('dark');
      var lineRGB = dark ? '229,62,92' : '166,27,52';
      var dotRGB = dark ? '253,164,175' : '159,18,57';
      var linkDist = 148;

      ctx.clearRect(0, 0, w, h);

      for (var i = 0; i < nodes.length; i++) {
        var n = nodes[i];
        n.x += n.vx;
        n.y += n.vy;
        if (n.x < 0 || n.x > w) n.vx *= -1;
        if (n.y < 0 || n.y > h) n.vy *= -1;

        for (var j = i + 1; j < nodes.length; j++) {
          var m = nodes[j];
          var dx = n.x - m.x, dy = n.y - m.y;
          var dist = Math.sqrt(dx * dx + dy * dy);
          if (dist < linkDist) {
            var alpha = (1 - dist / linkDist) * (dark ? 0.24 : 0.14);
            ctx.strokeStyle = 'rgba(' + lineRGB + ',' + alpha.toFixed(3) + ')';
            ctx.lineWidth = 0.9;
            ctx.beginPath();
            ctx.moveTo(n.x, n.y);
            ctx.lineTo(m.x, m.y);
            ctx.stroke();

            if (pulses.length < 7 && Math.random() < 0.0018) {
              pulses.push({ a: n, b: m, t: 0, speed: 0.025 + Math.random() * 0.02 });
            }
          }
        }

        // 鼠标柔和磁吸连线
        var mdx = n.x - mouse.x, mdy = n.y - mouse.y;
        var mdist = Math.sqrt(mdx * mdx + mdy * mdy);
        if (mdist < 170) {
          var malpha = (1 - mdist / 170) * (dark ? 0.36 : 0.22);
          ctx.strokeStyle = 'rgba(' + lineRGB + ',' + malpha.toFixed(3) + ')';
          ctx.lineWidth = 1.1;
          ctx.beginPath();
          ctx.moveTo(n.x, n.y);
          ctx.lineTo(mouse.x, mouse.y);
          ctx.stroke();
        }

        ctx.fillStyle = 'rgba(' + dotRGB + ',' + (dark ? 0.55 : 0.38) + ')';
        ctx.beginPath();
        ctx.arc(n.x, n.y, n.r, 0, Math.PI * 2);
        ctx.fill();
      }

      // 绘制沿连线传输的数据脉冲光点
      for (var k = pulses.length - 1; k >= 0; k--) {
        var p = pulses[k];
        p.t += p.speed;
        if (p.t >= 1) { pulses.splice(k, 1); continue; }
        var px = p.a.x + (p.b.x - p.a.x) * p.t;
        var py = p.a.y + (p.b.y - p.a.y) * p.t;
        ctx.fillStyle = 'rgba(' + dotRGB + ',' + (dark ? 0.9 : 0.72) + ')';
        ctx.beginPath();
        ctx.arc(px, py, 2.2, 0, Math.PI * 2);
        ctx.fill();
      }
    }

    function startAnim() {
      if (!rafId && !document.hidden) rafId = requestAnimationFrame(step);
    }
    function stopAnim() {
      if (rafId) { cancelAnimationFrame(rafId); rafId = null; }
    }

    window.addEventListener('resize', resize);
    window.addEventListener('mousemove', function (e) { mouse.x = e.clientX; mouse.y = e.clientY; }, { passive: true });
    window.addEventListener('mouseleave', function () { mouse.x = -9999; mouse.y = -9999; });
    document.addEventListener('visibilitychange', function () {
      if (document.hidden) stopAnim();
      else startAnim();
    });

    resize();
    startAnim();
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
