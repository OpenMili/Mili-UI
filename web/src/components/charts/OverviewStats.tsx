import land from '@/assets/land.json';
import { useId } from 'react';
import { Link } from 'react-router-dom';
import { Pulse, ArrowUpRight, ArrowsDownUp, Cpu, HardDrive, Memory, PlugsConnected, QrCode, Clock } from '@phosphor-icons/react';
import { usePanel, useTelemetry } from '@/context/PanelContext';
import type { HostStatus } from '@/types/panel';
import { formatGB } from '@/lib/utils';

export function OverviewStats() {
  const { settings, nodes, subscriptions, billedTraffic, t } = usePanel();
  const { liveHost: host, stale } = useTelemetry();
  const used = billedTraffic(host.usedUpMonthGB, host.usedDownMonthGB);
  const [usage, unit] = formatGB(used).split(' ');
  const percent = settings.monthlyQuotaGB > 0 ? Math.min(100, used * 100 / settings.monthlyQuotaGB) : null;
  const metrics = [
    { label: t('ui.active'), value: stale ? '—' : host.activeConnections, note: '', icon: Pulse, color: 'violet', url: '/?tab=connections' },
    { label: t('ui.monthly'), value: usage, unit, note: settings.monthlyQuotaGB ? formatGB(settings.monthlyQuotaGB) : t('common.unlimited'), icon: ArrowsDownUp, color: 'mint', url: '/settings?tab=billing' },
    { label: t('nav.nodes'), value: nodes.filter((n) => n.enabled).length, note: nodes.length ? String(nodes.length) : '', icon: PlugsConnected, color: 'sky', url: '/nodes' },
    { label: t('nav.subscriptions'), value: subscriptions.filter((s) => s.enabled).length, note: subscriptions.length ? String(subscriptions.length) : '', icon: QrCode, color: 'apricot', url: '/subscriptions' },
  ];
  return (
    <section className="om-stats" aria-label={t('overview.tabSummary')}>
      {metrics.map(({ label, icon: Icon, color, value, unit, note, url }) => (
        <Link key={url} className="om-stat" to={url}>
          <span className={'om-glyph is-' + color}><Icon size={22} weight="duotone" aria-hidden="true" /></span>
          <span className="min-w-0">
            <span className="om-stat-title">{label}</span>
            <span className="om-stat-value">{value}{unit && <span>{unit}</span>}{note && <small>/ {note}</small>}</span>
            {unit && percent !== null && <span className="om-meter-inline" role="meter" aria-label={label} aria-valuenow={Math.round(percent)} aria-valuemin={0} aria-valuemax={100}>
              <i data-warn={percent >= settings.alertThresholdPct || undefined} style={{width: percent + '%'}} />
            </span>}
          </span>
          <ArrowUpRight size={15} className="om-stat-arrow" aria-hidden="true" />
        </Link>
      ))}
    </section>
  );
}

// Natural Earth via world-atlas. These dots describe land, not customer locations.
// Project the static land mask once. Reuse the path across telemetry updates.
const globeDots = (() => {
  const path: string[] = [];
  const rad = Math.PI / 180;
  const tilt = 18 * rad;
  for (const [row, runs] of land.entries()) {
    const lat = (74 - (row + 0.5) * 4.5 / 378 * 132) * rad;
    for (let k = 0; k < runs.length; k += 2) {
      for (let col = runs[k]; col < runs[k + 1]; col++) {
        const lon = ((col + 0.5) * 4.5 / 960 * 341 - 32 - 110) * rad;
        const depth = Math.cos(lat) * Math.cos(lon);
        if (depth * Math.cos(tilt) + Math.sin(lat) * Math.sin(tilt) < 0.18) continue;
        const x = Math.cos(lat) * Math.sin(lon) * 69;
        const y = (depth * Math.sin(tilt) - Math.sin(lat) * Math.cos(tilt)) * 69;
        path.push('M' + x.toFixed(1) + ' ' + y.toFixed(1) + 'h.01');
      }
    }
  }
  return path.join('');
})();
export function Orbit({ className }: { className?: string }) {
  const id = useId();
  return (
    <svg className={className} aria-hidden="true" viewBox="0 0 240 176" fill="none">
      <defs>
        <radialGradient id={id + '-glow'} cx=".35" cy=".2" r=".8">
          <stop stopColor="#a8b8ff" stopOpacity=".36"/><stop offset="1" stopColor="#5a54cf" stopOpacity=".05"/>
        </radialGradient>
        <linearGradient id={id + '-ring'} x1="0" y1="0" x2="1" y2="1">
          <stop stopColor="#a8aaff" stopOpacity=".08"/><stop offset=".56" stopColor="#8bf6df"/><stop offset="1" stopColor="#b1a8ff" stopOpacity=".3"/>
        </linearGradient>
      </defs>
      <g transform="translate(130 88) rotate(-24)">
        <circle r="70" fill={'url(#' + id + '-glow)'} stroke="#a9baff" strokeOpacity=".46" />
        <path d={globeDots} stroke="#cbf7ff" strokeWidth="1.25" strokeLinecap="round" opacity=".75" />
        <g stroke="#c5cbff" strokeOpacity=".18" strokeWidth=".75">
          {[16, 33, 47, 59, 66].map((rx) => <ellipse key={rx} rx={rx} ry={70} />)}
          {[-60,-48,-32,-16,0,16,32,48,60].map((y) => {
            const w = Math.sqrt(4900 - y * y);
            return <path key={y} d={`M${-w} ${y} Q0 ${y + 15 * w / 70} ${w} ${y}`} />;
          })}
          <path d="M0 -70V70" />
        </g>
        <ellipse rx="105" ry="26" transform="rotate(-8)" stroke={'url(#' + id + '-ring)'} strokeWidth="1.6" />
        <path d="M-68 -17 Q-39 -74 10 -30 T66 -22" stroke="#a6fff2" strokeWidth="1.2" strokeDasharray="3 3" />
        {[[-66,-20],[8,-32],[68,-20],[-24,29],[101,-19]].map(([cx,cy]) => <g key={cx}>
          <circle cx={cx} cy={cy} r="6.5" fill="#94f3e3" opacity=".22" />
          <circle cx={cx} cy={cy} r="2.5" fill="#c1fff5" />
        </g>)}
      </g>
    </svg>
  );
}

export function resourceRows(host: HostStatus, t: ReturnType<typeof usePanel>['t']) {
  const memory = (mb: number) => mb >= 1024 ? (mb / 1024).toFixed(1) + ' GB' : Math.round(mb) + ' MB';
  return [
    { name: t('ui.cpu'), icon: Cpu, pct: host.cpuPercent < 0 ? null : host.cpuPercent, detail: '' },
    { name: t('ui.memory'), icon: Memory, pct: host.memTotalMB ? 100 * host.memUsedMB / host.memTotalMB : null,
      detail: host.memTotalMB ? memory(host.memUsedMB) + ' / ' + memory(host.memTotalMB) : '' },
    { name: t('ui.storage'), icon: HardDrive, pct: host.diskTotalGB ? 100 * host.diskUsedGB / host.diskTotalGB : null,
      detail: host.diskTotalGB ? formatGB(host.diskUsedGB) + ' / ' + formatGB(host.diskTotalGB) : '' },
  ];
}

export function ServerStats() {
  const { liveHost: host, stale } = useTelemetry();
  const { t } = usePanel();
  const resources = resourceRows(host, t);
  return (
    <section className="om-machine">
      <div className="om-orbit"><Orbit /></div>
      <div className="om-machine-intro">
        <h2>{t('ui.server')}</h2>
        <div className="om-machine-name" title={host.hostname}>{host.hostname || host.os}</div>
        <div className="om-uptime"><Clock size={15} />{t('ui.uptime')} <span>{host.uptimeText}</span></div>
      </div>
      <div className="om-resources">
        {resources.map(({ icon: Icon, name, detail, pct }) => <div key={name} className="om-resource">
          <div className="om-resource-line"><Icon size={16} /><span>{name}</span><small>{!stale && detail}</small><strong>{stale || pct === null ? t('ui.unknown') : Number(pct.toFixed(1)) + '%'}</strong></div>
          <div className="om-meter"><span style={{ width: stale ? '0%' : Math.max(0, Math.min(pct ?? 0, 100)) + '%' }} /></div>
        </div>)}
      </div>
    </section>
  );
}
