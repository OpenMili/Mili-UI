import { memo, useId } from 'react';
import {
  ArrowsOutSimple,
  ArrowsInSimple,
  ArrowDownLeft,
  ArrowUpRight,
  CaretRight,
  X,
  QrCode,
  CopySimple,
  HardDrives,
  Check,
} from '@phosphor-icons/react';
import { places, type City, type Line } from './data';
import runs from './assets/land.json';

// Natural Earth land, sampled at 4.5 units. Each pair describes the start and end of a run of dots.
const landPath = runs
  .map((row, i) =>
    row
      .map((x, k) => (k % 2 ? 'H' + (x * 4.5 - 2.25) : 'M' + (x * 4.5 + 2.25) + ' ' + (i * 4.5 + 2.25)))
      .join(''),
  )
  .join('');
function project(city: City) {
  const { lon, lat } = places[city];
  return { x: (((lon + 392) % 360) / 341) * 960, y: ((74 - lat) / 132) * 378 };
}
const hub = project('hongkong');
const Land = memo(function Land() {
  const id = useId();
  return (
    <svg className="land" viewBox="0 0 960 378" preserveAspectRatio="none" aria-hidden="true">
      <defs>
        <linearGradient id={id} x1="0" x2="1" y1="0" y2=".6">
          <stop stopColor="#659882" stopOpacity=".55" />
          <stop offset=".39" stopColor="#92cdb6" stopOpacity=".72" />
          <stop offset=".85" stopColor="#75ac9c" stopOpacity=".72" />
          <stop offset="1" stopColor="#7fa79e" stopOpacity=".38" />
        </linearGradient>
      </defs>
      <path
        d={landPath}
        fill="none"
        stroke={`url(#${id})`}
        strokeWidth="2.25"
        strokeLinecap="round"
        strokeDasharray="0 4.5"
      />
    </svg>
  );
});
const speed = (lines: Line[], type: 'down' | 'up') => lines.reduce((s, n) => s + n[type], 0).toFixed(2);
export function NetworkMap({
  lines,
  selected,
  select,
  focus,
  expand,
  detail,
  copy,
  copied,
  moving,
}: {
  lines: Line[];
  selected: Line | undefined;
  select: (id: string) => void;
  focus: boolean;
  expand: () => void;
  detail: (id: string) => void;
  copy: (id: string) => void;
  copied: string;
  moving: boolean;
}) {
  const enabled = lines.filter((n) => n.enabled);
  const visible = selected ? [selected] : enabled;
  const chosen = selected?.id ?? '';
  const cities = Array.from(new Set(enabled.map((n) => n.city)));
  const current = (city: City) =>
    selected?.city === city ? selected : enabled.find((n) => n.city === city)!;
  const title = selected ? selected.name : enabled.length ? '全网运行中' : '暂无在线节点';
  const uid = useId();
  return (
    <section className={'network' + (focus ? ' expanded' : '')} aria-label="网络地图">
      <div className="map-field" aria-hidden="true" />
      <button
        className="expand"
        type="button"
        title={focus ? '退出全屏' : '放大地图'}
        aria-label={focus ? '退出全屏' : '放大地图'}
        onClick={expand}
      >
        {focus ? <ArrowsInSimple size={19} /> : <ArrowsOutSimple size={19} />}
      </button>
      <div className="map-stats">
        <div className="signal-state">
          <i className={enabled.length ? 'light' : ''} />
          <span>{title}</span>
          {selected && <em className="selected-ms">{selected.ms ? selected.ms + ' ms' : '未测速'}</em>}
          {selected && (
            <button onClick={() => select('')} title="查看全网" aria-label="查看全网">
              <X size={15} />
            </button>
          )}
        </div>
        <div className="rate-pair">
          <div>
            <span>
              <ArrowDownLeft weight="bold" />
              下行速率
            </span>
            <div>
              <b>{speed(visible, 'down')}</b>
              <small>Mbps</small>
            </div>
          </div>
          <div>
            <span>
              <ArrowUpRight weight="bold" />
              上行速率
            </span>
            <div>
              <b>{speed(visible, 'up')}</b>
              <small>Mbps</small>
            </div>
          </div>
        </div>
        {selected ? (
          <div className="map-share">
            <button onClick={() => copy(chosen)}>
              <CopySimple size={16} />
              {copied === chosen ? '已复制' : '复制链接'}
            </button>
            <button onClick={() => detail(chosen)} title="查看二维码" aria-label="查看二维码">
              <QrCode size={18} />
            </button>
          </div>
        ) : (
          <button className="map-link" onClick={() => detail('')}>
            <strong>{visible.reduce((s, n) => s + n.count, 0)}</strong> 活跃连接{' '}
            <CaretRight size={13} weight="bold" />
          </button>
        )}
      </div>
      <div className="map-scene">
        <Land />
        <svg className="routes" viewBox="0 0 960 378" preserveAspectRatio="none" aria-hidden="true">
          <defs>
            <linearGradient id={uid + '-arc'} x1="0" x2="1" y1="0" y2="0">
              <stop stopColor="#a6ffcf" stopOpacity=".85" />
              <stop offset=".55" stopColor="#4ce7af" />
              <stop offset="1" stopColor="#a2fae1" stopOpacity=".95" />
            </linearGradient>
          </defs>
          {cities.map((city, i) => {
            const point = project(city),
              dx = point.x - hub.x,
              dy = point.y - hub.y;
            const isActive = !selected || selected.city === city;
            const bend =
              city === 'sydney'
                ? 52
                : city === 'singapore'
                  ? -42
                  : city === 'mumbai'
                    ? 44
                    : Math.min(184, Math.hypot(dx, dy) * 0.45 + 22);
            const controlX =
              (point.x + hub.x) / 2 +
              (city === 'sydney' ? 58 : city === 'singapore' ? -42 : city === 'tokyo' ? -4 : 0);
            const controlY = (point.y + hub.y) / 2 - bend;
            const curve = `M ${hub.x} ${hub.y} Q ${controlX} ${controlY} ${point.x} ${point.y}`;
            return (
              <g key={city} opacity={isActive ? 1 : 0.22}>
                <path d={curve} stroke="#10eca3" strokeWidth="5" opacity=".08" fill="none" />
                <path
                  d={curve}
                  fill="none"
                  stroke={`url(#${uid}-arc)`}
                  strokeWidth={selected && isActive ? 2.7 : 1.7}
                />
                {moving && isActive && (
                  <circle r="2.65" fill="#e4fff3">
                    <animateMotion
                      dur={3.8 + i * 0.55 + 's'}
                      begin={-i * 0.91 - 0.65 + 's'}
                      repeatCount="indefinite"
                      path={curve}
                    />
                  </circle>
                )}
              </g>
            );
          })}
        </svg>
        {(['hongkong', ...cities] as City[]).map((city) => {
          const { x, y } = project(city),
            loc = places[city],
            base = city === 'hongkong';
          const active = !base && selected?.city === city;
          return (
            <button
              key={city}
              className={'pin pin-' + city + (active ? ' picked' : '') + (base ? ' base' : '')}
              style={{ left: x / 9.6 + '%', top: y / 3.78 + '%' }}
              aria-label={base ? '香港主机，查看全网' : loc.name + '线路'}
              aria-pressed={base ? !selected : active}
              onClick={() => select(base || active ? '' : current(city).id)}
            >
              <i>
                {base ? (
                  <HardDrives weight="fill" size={15} />
                ) : active ? (
                  <Check size={11} weight="bold" />
                ) : null}
              </i>
              <span
                className={'city' + (loc.dx < 0 ? ' before' : '')}
                style={{ '--x': loc.dx + 'px', '--y': loc.dy + 'px' } as React.CSSProperties}
              >
                {loc.name}
                {base && <b>主机</b>}
                {active && <em>{current(city).ms ? current(city).ms + ' ms' : '未测速'}</em>}
              </span>
            </button>
          );
        })}
      </div>
      <div className="map-key">
        <i /> {enabled.length} 个在线节点 <span /> {cities.length} 个地区
      </div>
    </section>
  );
}
