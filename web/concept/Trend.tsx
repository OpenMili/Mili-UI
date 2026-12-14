import { useId, useState, useRef } from 'react';
import { ArrowDownLeft, ArrowUpRight } from '@phosphor-icons/react';
import type { Line } from './data';

// Fixed illustrative series for the design preview. No traffic is generated.
const activity = [
  16, 18, 17, 22, 24, 22, 25, 36, 31, 29, 32, 31, 30, 25, 22, 21, 25, 27, 25, 32, 41, 46, 43, 54, 64, 57,
  53, 45, 47, 40, 38, 35, 32, 27, 29, 32, 33, 29, 31, 28, 33, 34, 37, 43, 51, 53, 50, 46, 58, 65, 61, 66,
  76, 82, 78, 69, 71, 62, 57, 64, 61, 48, 45, 42, 46, 52, 54, 51, 55, 65, 74, 79, 72, 73, 65, 61, 58, 63,
  68, 78, 81, 92, 95, 89, 91, 87, 79, 78, 69, 71, 76, 73, 81, 89, 84, 87, 86,
];
const windows = ['1 小时', '24 小时', '7 天'];
const labels = [
  ['17:42', '17:54', '18:06', '18:18', '18:30', '18:42'],
  ['昨天 18:42', '00:42', '06:42', '12:42', '18:42'],
  ['12/07', '12/08', '12/09', '12/10', '12/11', '12/12', '12/13'],
];
const seriesFor = (slot: number, seed: number, ratio: number, up = false) =>
  activity.map((_, i) => {
    const pos = i * (slot === 0 ? 1.4 : 1) + seed * 11 + (slot - 1) * 15 + (up ? 10 : 0);
    const k =
      activity.length -
      1 -
      Math.abs((Math.abs(Math.round(pos)) % ((activity.length - 1) * 2)) - (activity.length - 1));
    const raw = activity[k] + (up ? Math.sin(i * 0.25 + 4) * 6 : Math.sin(i * 0.16) * 4);
    return Math.max(0, raw * ratio * (up ? 0.245 : 1));
  });
function smooth(data: number[], max: number) {
  const x = (i: number) => (i * 600) / (data.length - 1),
    y = (i: number) => 160 - (159 * data[i]) / max;
  let d = 'M0 ' + y(0);
  for (let i = 1; i < data.length; i++) {
    const mid = (x(i - 1) + x(i)) / 2;
    d += ' C' + mid + ' ' + y(i - 1) + ' ' + mid + ' ' + y(i) + ' ' + x(i) + ' ' + y(i);
  }
  return d;
}
export function Spark({ index }: { index: number }) {
  const uid = useId();
  const data = Array.from(
    { length: 25 },
    (_, j) =>
      12 +
      Math.sin(j * 0.55 + index) * 4 +
      Math.sin(j * 1.32 - index * 0.3) * 3 +
      Math.sin(index * 40 + j * j) * 4 +
      ((j + 3 * index) % 9 === 1 ? 8 : 0),
  );
  const path = smooth(data, 30);
  return (
    <svg className="spark" viewBox="0 0 600 160" preserveAspectRatio="none" aria-hidden="true">
      <defs>
        <linearGradient x1="0" y1="0" x2="0" y2="1" id={uid}>
          <stop stopColor="currentColor" stopOpacity=".2" />
          <stop offset="1" stopColor="currentColor" stopOpacity="0" />
        </linearGradient>
      </defs>
      <path d={path + ' L600 160H0Z'} fill={`url(#${uid})`} />
      <path
        d={path}
        stroke="currentColor"
        strokeWidth="1.5"
        vectorEffect="non-scaling-stroke"
        fill="none"
      />
    </svg>
  );
}
export function Trend({ lines, selected }: { lines: Line[]; selected?: Line }) {
  const [slot, setSlot] = useState(1),
    [hover, setHover] = useState<number | null>(null);
  const [show, setShow] = useState([true, true]);
  const ref = useRef<HTMLDivElement>(null),
    uid = useId();
  const active = lines.filter((n) => n.enabled);
  const ratio = (selected ? selected.down : active.reduce((v, n) => v + n.down, 0)) / 86.42;
  const seed = selected ? lines.indexOf(selected) + 1 : 0;
  const down = seriesFor(slot, seed, ratio),
    up = seriesFor(slot, seed, ratio, true);
  down[down.length - 1] = selected ? selected.down : active.reduce((total, n) => total + n.down, 0);
  up[up.length - 1] = selected ? selected.up : active.reduce((total, n) => total + n.up, 0);
  const max = Math.max(4, Math.ceil(Math.max(...down, ...up) / 20) * 20);
  const last = down.length - 1;
  const times = labels[slot];
  const duration = [60, 1440, 8640][slot];
  const time = new Date(Date.UTC(2026, 11, 13, 18, 42 - ((last - (hover ?? last)) * duration) / last));
  const timeLabel = slot === 2 ? time.toISOString().slice(5, 10) : time.toISOString().slice(11, 16);
  return (
    <section className="sheet chart">
      <div className="section-heading">
        <h2>流量趋势</h2>
        <div className="range" role="group" aria-label="时间范围">
          {windows.map((label, i) => (
            <button
              key={i}
              aria-pressed={slot === i}
              onClick={() => {
                setSlot(i);
                setHover(null);
              }}
            >
              {label}
            </button>
          ))}
        </div>
      </div>
      <div className="legend">
        {['下行', '上行'].map((name, i) => (
          <button
            key={name}
            className={'metric' + i}
            aria-pressed={show[i]}
            onClick={() => {
              const next = [...show];
              next[i] = !next[i];
              if (!next.some(Boolean)) next[1 - i] = true;
              setShow(next);
            }}
          >
            {i === 0 ? <ArrowDownLeft weight="bold" /> : <ArrowUpRight weight="bold" />}
            {name}
          </button>
        ))}
        <span>Mbps</span>
      </div>
      <div className="plot-wrap">
        <div
          className="plot"
          ref={ref}
          role="slider"
          aria-label="历史速率"
          tabIndex={0}
          aria-valuemin={0}
          aria-valuemax={last}
          aria-valuenow={hover ?? last}
          aria-valuetext={
            timeLabel +
            ' 下行 ' +
            down[hover ?? last].toFixed(1) +
            ' 上行 ' +
            up[hover ?? last].toFixed(1) +
            ' Mbps'
          }
          onKeyDown={(event) => {
            const i = {
              ArrowLeft: (hover ?? last) - 1,
              ArrowRight: (hover ?? last) + 1,
              Home: 0,
              End: last,
            }[event.key];
            if (i !== undefined) {
              event.preventDefault();
              setHover(Math.min(last, Math.max(0, i)));
            }
            if (event.key === 'Escape') setHover(null);
          }}
          onPointerMove={(e) => {
            const rect = e.currentTarget.getBoundingClientRect();
            setHover(
              Math.min(last, Math.max(0, Math.round(((e.clientX - rect.left) / rect.width) * last))),
            );
          }}
          onPointerLeave={() => setHover(null)}
          onBlur={() => setHover(null)}
        >
          {[0, 1, 2, 3, 4].map((i) => (
            <div key={i} className="gridline" style={{ top: i * 25 + '%' }}>
              <span>{(max * (4 - i)) / 4}</span>
            </div>
          ))}
          <svg viewBox="0 0 600 160" preserveAspectRatio="none" aria-label="示例流量曲线">
            {[down, up].map((data, i) => {
              const d = smooth(data, max);
              return (
                show[i] && (
                  <g key={i} className={'metric' + i}>
                    <defs>
                      <linearGradient x1="0" x2="0" y1="0" y2="1" id={uid + i}>
                        <stop stopColor="currentColor" stopOpacity=".22" />
                        <stop offset="1" stopColor="currentColor" stopOpacity=".015" />
                      </linearGradient>
                    </defs>
                    <path d={d + ' L600 160 L0 160Z'} fill={`url(#${uid + i})`} />
                    <path
                      d={d}
                      fill="none"
                      stroke="currentColor"
                      strokeWidth={i === 0 ? 2.15 : 1.8}
                      vectorEffect="non-scaling-stroke"
                      strokeLinejoin="round"
                    />
                  </g>
                )
              );
            })}
          </svg>
          {times.map((time, i) => (
            <small
              key={i}
              className={
                'xtick' +
                (i !== 0 && i !== times.length - 1 && i !== Math.floor(times.length / 2)
                  ? ' secondary'
                  : '')
              }
              style={{
                left: (i * 100) / (times.length - 1) + '%',
                transform: 'translateX(' + (i === 0 ? 0 : i === times.length - 1 ? -100 : -50) + '%)',
              }}
            >
              {time}
            </small>
          ))}
          {hover !== null && (
            <div className="cursor" style={{ left: (hover * 100) / last + '%' }}>
              {[down, up].map(
                (data, i) =>
                  show[i] && (
                    <i
                      key={i}
                      className={'metric' + i}
                      style={{ top: 100 - (data[hover] * 100) / max + '%' }}
                    />
                  ),
              )}
              <div className={'tip' + (hover > last / 2 ? ' before' : '')}>
                <b>{timeLabel}</b>
                <span>下行　{down[hover].toFixed(1)} Mbps</span>
                <span>上行　{up[hover].toFixed(1)} Mbps</span>
              </div>
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
