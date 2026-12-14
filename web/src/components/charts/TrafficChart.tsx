import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { ArrowDownLeft, ArrowUpRight, ChartLine, Pause, Play, Table } from '@phosphor-icons/react';
import { UsageHistory } from './UsageHistory';
import { usePanel, useTelemetry } from '@/context/PanelContext';
import type { TelemetryPoint } from '@/types/panel';

function seconds(time: string) {
  const [hours, minutes, secs] = time.split(':').map(Number);
  return hours * 3600 + minutes * 60 + secs;
}

const speed = (value: number) => value > 0 && value < 0.1 ? value.toFixed(3) : value.toFixed(1);

// Rounded joins interpolate between adjacent samples without drawing artificial peaks.
function linePath(points: [number, number][]) {
  return points.map(([x, y], i) => {
    if (i === 0) return 'M' + x + ',' + y;
    const [prevX, prevY] = points[i - 1];
    const dx = (x - prevX) / 3;
    return 'C' + (prevX + dx) + ',' + prevY + ' ' + (x - dx) + ',' + y + ' ' + x + ',' + y;
  }).join(' ');
}

export function TrafficChart({ data: stream }: { data: TelemetryPoint[] }) {
  const [paused, setPaused] = useState<TelemetryPoint[] | null>(null);
  const data = paused ?? stream;
  const live = !paused;
  const { t } = usePanel();
  const { stale } = useTelemetry();
  const uid = useId();
  const [showRx, setShowRx] = useState(true);
  const [showTx, setShowTx] = useState(true);
  const [hovered, setHovered] = useState<number | null>(null);
  const [table, setTable] = useState(false);
  const [windowSec, setWindowSec] = useState(0);
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(680);
  useEffect(() => {
    const element = ref.current;
    if (!element) return;
    const observer = new ResizeObserver(([entry]) => setWidth(Math.max(200, Math.round(entry.contentRect.width))));
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  const rows = useMemo(() => {
    if (!windowSec || !data.length) return data;
    const now = seconds(data[data.length - 1].time);
    return data.filter((row) => (now - seconds(row.time) + 86400) % 86400 <= windowSec);
  }, [data, windowSec]);
  const last = Math.max(0, rows.length - 1);
  const active = hovered === null ? last : Math.min(last, hovered);
  const focused = rows[active];
  const peak = rows.reduce((max, row) => Math.max(max, showRx ? row.rxMbps : 0, showTx ? row.txMbps : 0), 0);
  const step = Math.max(0.001, Math.pow(10, Math.floor(Math.log10(peak || 1))) / 2);
  const ceiling = peak ? Math.ceil(peak * 1.08 / step) * step : 1;
  const height = width < 400 ? 155 : 174;
  const left = ceiling < 1 || ceiling > 999 ? 51 : 36, right = width - 10, bottom = height - 29;
  const x = (i: number) => last === 0 ? right : left + i / last * (right - left);
  const y = (value: number) => bottom - value / ceiling * (bottom - 9);
  const ticks = Math.max(1, Math.min(5, last, Math.floor((right - left) / 94)));
  const positions = new Set(Array.from({length: ticks + 1}, (_, i) => Math.round(i * last / ticks)));
  const series = [
    { key: 'rxMbps', label: t('chart.rx'), color: 'var(--plot-rx)', visible: showRx, Icon: ArrowDownLeft,
      toggle: () => { if (showRx && !showTx) setShowTx(true); setShowRx(!showRx); } },
    { key: 'txMbps', label: t('chart.tx'), color: 'var(--plot-tx)', visible: showTx, Icon: ArrowUpRight,
      toggle: () => { if (showTx && !showRx) setShowRx(true); setShowTx(!showTx); } },
  ] as const;
  const tableLabel = t(table ? 'chart.chartView' : 'chart.tableView');
  const liveLabel = t(live ? 'chart.pause' : 'chart.resume');
  return (
    <section className="om-trend">
      <div className="om-section-title">
        <div className="flex items-center gap-1"><h2>{t('ui.trend')}</h2><UsageHistory /></div>
        <div className="om-chart-actions">
          <div role="group" aria-label={t('ui.window')} className="om-seg-group">
            {([30, 60, 0] as const).map((id) => (
              <button key={id} type="button" className="om-seg-btn" aria-pressed={windowSec === id} onClick={() => { setWindowSec(id); setHovered(null); }}>
                {id === 30 ? '30s' : id === 60 ? '1m' : t('common.all')}
              </button>
            ))}
          </div>
          <button type="button" onClick={() => { setTable(!table); setHovered(null); }} aria-label={tableLabel} title={tableLabel} aria-pressed={table}>
            {table ? <ChartLine size={18} /> : <Table size={18} />}
          </button>
          <button type="button" onClick={() => { setPaused(live ? stream : null); setHovered(null); }} aria-label={liveLabel} title={liveLabel} aria-pressed={!live}>
            {live ? <Pause size={16} weight="fill" /> : <Play size={16} weight="fill" />}
          </button>
        </div>
      </div>
      <div className="om-legend">
        {series.map(({key, visible, color, label, Icon, toggle}) => (
          <button key={key} onClick={toggle} type="button" aria-pressed={visible}>
            <Icon size={17} weight="bold" color={color} /><span>{label}</span>
            <strong>{focused && !(stale && live && hovered === null) ? speed(focused[key]) : '–'}</strong> Mbps
          </button>
        ))}
        {rows.length > 0 && <span className="om-sample-time" title={t('detail.last')}>
          <i data-off={!live || stale || undefined} />{rows[last].time}
        </span>}
      </div>
      <div ref={ref} className="om-plot">
        {table ? (
          <div tabIndex={0} role="region" aria-label={t('chart.tableAria')} className="om-table-wrapper" style={{height}}>
            <table className="om-table">
              <thead><tr><th>{t('chart.colTime')}</th><th>{t('chart.colRx')}</th><th>{t('chart.colTx')}</th><th>{t('chart.colConns')}</th></tr></thead>
              <tbody className="caption-5">
                {[...rows].reverse().map((row, i) => <tr key={i}><th>{row.time}</th><td>{speed(row.rxMbps)}</td><td>{speed(row.txMbps)}</td><td>{row.connections}</td></tr>)}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="relative" role="slider" aria-label={t('ui.trend')} tabIndex={0} aria-valuemin={0} aria-valuemax={last} aria-valuenow={active}
            aria-valuetext={focused && [focused.time, t('chart.rx'), speed(focused.rxMbps), t('chart.tx'), speed(focused.txMbps), 'Mbps'].join(' ')}
            onBlur={() => setHovered(null)} onPointerLeave={(event) => { if (event.pointerType !== 'touch') setHovered(null); }}
            onPointerDown={(event) => {
              if (event.pointerType !== 'mouse') {
                const offset = event.clientX - event.currentTarget.getBoundingClientRect().left;
                setHovered(Math.min(last, Math.max(0, Math.round((offset - left) * last / (right - left)))));
              }
            }}
            onPointerMove={(event) => {
              const offset = event.clientX - event.currentTarget.getBoundingClientRect().left;
              setHovered(Math.min(last, Math.max(0, Math.round((offset - left) * last / (right - left)))));
            }}
            onKeyDown={(event) => {
              const index = { ArrowLeft: active - 1, ArrowDown: active - 1, ArrowRight: active + 1, ArrowUp: active + 1, Home: 0, End: last }[event.key];
              if (index !== undefined) { event.preventDefault(); setHovered(Math.min(last, Math.max(0, index))); }
              if (event.key === 'Escape') setHovered(null);
            }}>
            <svg role="img" aria-label={t('ui.trend')} viewBox={`0 0 ${width} ${height}`} height={height} className="block w-full select-none">
              <defs>{series.map(({ key, color }) => (
                <linearGradient key={key} id={uid + key} x1="0" x2="0" y1="0" y2="1">
                  <stop stopColor={color} stopOpacity=".23" /><stop offset="1" stopColor={color} stopOpacity=".015" />
                </linearGradient>
              ))}</defs>
              {[0, 1, 2, 3, 4].map((n) => {
                const value = ceiling * n / 4;
                return <g key={n}>
                  <line x1={left} x2={right} y1={y(value)} y2={y(value)} stroke="var(--border-subtle)" strokeDasharray={n ? '4 4' : undefined} />
                  <text x={left - 9} y={y(value) + 4} textAnchor="end">{Number(value.toFixed(5))}</text>
                </g>;
              })}
              {rows.map((row, i) => positions.has(i) && <text key={i} x={x(i)} y={height - 3} textAnchor={i === last ? 'end' : i === 0 ? 'start' : 'middle'}>{row.time}</text>)}
              {series.map(({key, color, visible}) => {
                if (!visible || !focused) return null;
                const path = linePath(rows.map((row, i) => [x(i), y(row[key])]));
                return <g key={key}>
                  {last > 0 && <path fill={'url(#' + uid + key + ')'} d={path + ' L' + right + ',' + bottom + ' H' + left + ' Z'} />}
                  <path fill="none" d={path} stroke={color} strokeWidth="2.25" strokeDasharray={key === 'txMbps' ? '7 3' : undefined} strokeLinecap="round" />
                  <circle cx={x(active)} cy={y(focused[key])} r="7" fill={color} opacity=".16" />
                  <circle cx={x(active)} cy={y(focused[key])} r="4.5" stroke="var(--bg-surface)" strokeWidth="2" fill={color} />
                </g>;
              })}
              {focused && hovered !== null && <line x1={x(active)} x2={x(active)} y1={6} y2={bottom} stroke="var(--text-muted)" strokeDasharray="2 3" />}
            </svg>
            {hovered !== null && focused ? <div className="om-tip" style={{left: Math.max(0, Math.min(width - 161, x(active) + (x(active) > width / 2 ? -172 : 12)))}}>
              <strong>{focused.time}</strong>
              <span>{t('chart.connections')}<b>{focused.connections}</b></span>
              {series.filter((s) => s.visible).map(({key, label, color}) => <span key={key}><i style={{background: color}} />{label}<b>{speed(focused[key])} Mbps</b></span>)}
            </div> : peak === 0 && <span className="om-idle">{t('ui.idle')}</span>}
          </div>
        )}
      </div>
    </section>
  );
}
