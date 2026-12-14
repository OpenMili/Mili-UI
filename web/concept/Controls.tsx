import { useEffect, useRef, useState, type ReactNode } from 'react';
import {
  CopySimple,
  QrCode,
  Check,
  ArrowRight,
  X,
  MagnifyingGlass,
  ArrowSquareOut,
  PlugsConnected,
  Broadcast,
} from '@phosphor-icons/react';
import { QRCodeSVG } from 'qrcode.react';
import {
  pages,
  places,
  sampleLink,
  type City,
  type Line,
  type Subscription,
  type RouteRule,
  type exits,
} from './data';

export function Mark() {
  return (
    <span className="logo">
      <svg viewBox="0 0 42 38" fill="none" aria-hidden="true">
        <path
          d="M4 29 13 8Q14 5.7 15.5 8.4L24.5 29"
          stroke="var(--mark)"
          strokeWidth="7"
          strokeLinecap="round"
        />
        <path
          d="M16 29 25 8Q26 5.7 27.5 8.4L37 29"
          stroke="#34c594"
          strokeWidth="7"
          strokeLinecap="round"
        />
      </svg>
      <span>OpenMili</span>
      <small>VPN</small>
    </span>
  );
}
export function Flag({ code }: { code: string }) {
  const uk = (
    <g stroke="white">
      <path d="M0 0L32 22M32 0L0 22" strokeWidth="5" />
      <path d="M0 0L32 22M32 0L0 22" stroke="#e04051" strokeWidth="2" />
      <path d="M0 11H32M16 0V22" strokeWidth="7" />
      <path d="M0 11H32M16 0V22" stroke="#dd3046" strokeWidth="4" />
    </g>
  );
  return (
    <svg viewBox="0 0 32 22" className="flag" aria-hidden="true">
      <rect width="32" height="22" fill="#fff" />
      {code === 'JP' && <circle fill="#ca1946" cx="16" cy="11" r="6.2" />}
      {code === 'SG' && (
        <>
          <rect width="32" height="11" fill="#eb3849" />
          <circle cx="7" cy="5.5" r="4.1" fill="white" />
          <circle cx="8.8" cy="5.5" r="3.5" fill="#eb3849" />
          {[0, 1, 2, 3, 4].map((i) => (
            <circle
              key={i}
              cx={9 + Math.cos(i * 1.256) * 2.1}
              cy={5.5 + Math.sin(i * 1.256) * 2.1}
              fill="white"
              r=".7"
            />
          ))}
        </>
      )}
      {code === 'US' && (
        <>
          {Array.from({ length: 7 }, (_, i) => (
            <rect key={i} y={(i * 44) / 13} width="32" height={22 / 13} fill="#d7404b" />
          ))}
          <rect width="14.5" height="11.9" fill="#34447d" />
          {Array.from({ length: 20 }, (_, i) => (
            <circle
              key={i}
              cx={1.7 + (i % 5) * 2.75}
              cy={1.7 + Math.floor(i / 5) * 2.7}
              r=".68"
              fill="white"
            />
          ))}
        </>
      )}
      {code === 'DE' && (
        <>
          <rect width="32" height="7.4" fill="#232527" />
          <rect y="7.3" width="32" height="7.4" fill="#df3343" />
          <rect y="14.65" width="32" height="7.35" fill="#ffcc34" />
        </>
      )}
      {code === 'AU' && (
        <>
          <rect width="32" height="22" fill="#223875" />
          <g transform="scale(.5)">{uk}</g>
          {[
            [8, 16, 2],
            [25, 5, 1.3],
            [20, 10, 1.3],
            [28.5, 10, 1.3],
            [25, 17, 1.4],
            [26, 12, 0.7],
          ].map(([x, y, r], i) => (
            <circle key={i} cx={x} cy={y} r={r} fill="white" />
          ))}
        </>
      )}
      {code === 'IN' && (
        <>
          <rect width="32" height="7.4" fill="#ef8a3e" />
          <rect y="14.65" width="32" height="7.35" fill="#269950" />
          <circle cx="16" cy="11" r="3" stroke="#193b88" fill="none" />
        </>
      )}
    </svg>
  );
}
export function Dialog({
  label,
  close,
  children,
}: {
  label: string;
  close: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const el = ref.current!;
    el.showModal();
    el.querySelector<HTMLInputElement>('input:not([readonly])')?.focus();
    return () => el.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={label}
      onCancel={(e) => {
        e.preventDefault();
        close();
      }}
      onClick={(e) => {
        if (e.target === ref.current) close();
      }}
    >
      <div className="dialog-inner">
        <div className="dialog-heading">
          <h2>{label}</h2>
          <button className="tool" aria-label="关闭" onClick={close}>
            <X />
          </button>
        </div>
        {children}
      </div>
    </dialog>
  );
}
export function Share({ id, copied, copy }: { id: string; copied: string; copy: (id: string) => void }) {
  return (
    <div className="share-content">
      <div className="qr">
        <QRCodeSVG value={sampleLink(id)} size={176} marginSize={2} fgColor="#103932" level="M" />
      </div>
      <p>示例二维码仅用于预览，无法连接真实服务器。</p>
      <input readOnly value={sampleLink(id)} aria-label="示例链接" onFocus={(e) => e.target.select()} />
      <button className="btn solid" onClick={() => copy(id)}>
        {copied === id ? <Check /> : <CopySimple />}
        {copied === id ? '已复制' : '复制示例链接'}
      </button>
    </div>
  );
}
export function ShareButtons({
  id,
  name,
  copied,
  copy,
  share,
  disabled = false,
}: {
  id: string;
  name: string;
  copied: string;
  copy: (id: string) => void;
  share: (id: string) => void;
  disabled?: boolean;
}) {
  return (
    <div className="button-pair">
      <button
        disabled={disabled}
        className="tool"
        title="复制链接"
        aria-label={'复制 ' + name}
        onClick={() => copy(id)}
      >
        {copied === id ? <Check weight="bold" /> : <CopySimple />}
      </button>
      <button
        disabled={disabled}
        className="tool"
        title="二维码"
        aria-label={'二维码 ' + name}
        onClick={() => share(id)}
      >
        <QrCode />
      </button>
    </div>
  );
}
export function Toggle({ value, label, change }: { value: boolean; label: string; change: () => void }) {
  return (
    <button
      type="button"
      role="switch"
      aria-label={label}
      aria-checked={value}
      onClick={change}
      className="toggle"
    >
      <span />
    </button>
  );
}
export function Search({
  lines,
  subscriptions,
  go,
  open,
}: {
  lines: Line[];
  subscriptions: Subscription[];
  go: (page: string) => void;
  open: (id: string) => void;
}) {
  const [query, setQuery] = useState('');
  const results = [
    ...pages.map((p) => ({ name: p.label, key: p.id, icon: p.icon, detail: '页面', run: () => go(p.id) })),
    ...lines.map((l) => ({
      name: l.name,
      key: l.id,
      icon: PlugsConnected,
      detail: l.proto + ' · ' + l.port,
      run: () => (l.enabled ? open(l.id) : go('nodes')),
    })),
    ...subscriptions.map((s) => ({
      name: s.name,
      key: s.id,
      icon: Broadcast,
      detail: '订阅',
      run: () => (s.enabled ? open(s.id) : go('subscriptions')),
    })),
  ].filter((r) => (r.name + r.detail).toLowerCase().includes(query.trim().toLowerCase()));
  return (
    <div className="search-dialog">
      <label className="filter">
        <MagnifyingGlass />
        <input
          autoFocus
          placeholder="搜索页面、节点或订阅"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
              e.preventDefault();
              results[0]?.run();
            }
          }}
        />
      </label>
      <div className="search-results">
        {results.map(({ key, icon: Icon, name, detail, run }) => (
          <button key={key} onClick={run}>
            <Icon />
            {name}
            <small>{detail}</small>
            <ArrowSquareOut />
          </button>
        ))}
        {!results.length && <p>没有匹配项</p>}
      </div>
    </div>
  );
}
const uid = () => Math.random().toString(36).slice(2, 10);
export function NodeEditor({
  lines,
  initial,
  cities,
  out,
  protocol,
  close,
  save,
}: {
  lines: Line[];
  initial?: Line;
  cities: City[];
  out: typeof exits;
  protocol: string;
  close: () => void;
  save: (n: Line) => void;
}) {
  const [city, setCity] = useState<City>(initial?.city ?? 'tokyo');
  const [name, setName] = useState(initial?.name ?? '');
  const [port, setPort] = useState(() => {
    if (initial) return initial.port;
    let free = 8443;
    while (lines.some((l) => l.port === free)) free++;
    return free;
  });
  const conflict = lines.some((l) => l.id !== initial?.id && l.port === port);
  let index = 1;
  const suggest = () => places[city].name + ' ' + String(index).padStart(2, '0');
  while (lines.some((n) => n.name === suggest())) index++;
  const placeholder = suggest();
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        if (conflict) return;
        save({
          ...(initial ?? { id: uid(), enabled: true, ms: 0, down: 0, up: 0, count: 0 }),
          name: name.trim() || placeholder,
          city,
          port,
          proto: String(data.get('proto')),
          exit: String(data.get('exit')),
        });
      }}
    >
      <label>
        节点名称
        <input
          autoFocus
          maxLength={32}
          placeholder={placeholder}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <div className="form-row">
        <label>
          地区
          <select value={city} onChange={(e) => setCity(e.target.value as City)}>
            {cities.map((c) => (
              <option key={c} value={c}>
                {places[c].name}
              </option>
            ))}
          </select>
        </label>
        <label>
          协议
          <select name="proto" defaultValue={initial?.proto ?? protocol}>
            {pages[2].tabs.slice(1).map((p) => (
              <option key={p}>{p}</option>
            ))}
          </select>
        </label>
      </div>
      <details>
        <summary>高级设置</summary>
        <div className="form-row">
          <label>
            端口
            <input
              type="number"
              required
              min={1}
              max={65535}
              value={port || ''}
              onChange={(e) => setPort(Number(e.target.value))}
            />
          </label>
          <label>
            出站节点
            <select name="exit" defaultValue={initial?.exit ?? 'direct'}>
              {out.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name}
                </option>
              ))}
            </select>
          </label>
        </div>
      </details>
      {conflict && <p role="alert">这个端口已有节点在使用，请换一个。</p>}
      <div className="form-actions">
        <button type="button" className="btn plain" onClick={close}>
          取消
        </button>
        <button className="btn solid" disabled={conflict || port > 65535}>
          {initial ? '保存修改' : '创建并分享'} <ArrowRight />
        </button>
      </div>
    </form>
  );
}
export function SubEditor({
  lines,
  initial,
  close,
  save,
}: {
  lines: Line[];
  initial?: Subscription;
  close: () => void;
  save: (v: Subscription) => void;
}) {
  const [members, setMembers] = useState(
    initial?.members ?? lines.filter((n) => n.enabled).map((n) => n.id),
  );
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        save({
          id: initial?.id ?? uid(),
          enabled: initial?.enabled ?? true,
          name: String(data.get('name')).trim() || '我的订阅',
          members,
        });
      }}
    >
      <label>
        订阅名称
        <input autoFocus name="name" placeholder="我的订阅" maxLength={32} defaultValue={initial?.name} />
      </label>
      <div className="choose">
        <b>选择节点 · {members.length}</b>
        <div>
          {lines.map((n) => (
            <label key={n.id}>
              <input
                type="checkbox"
                checked={members.includes(n.id)}
                onChange={(e) =>
                  setMembers(e.target.checked ? [...members, n.id] : members.filter((x) => x !== n.id))
                }
              />
              <Flag code={places[n.city].country} />
              {n.name}
              <small>{n.enabled ? n.proto : '已停用'}</small>
            </label>
          ))}
        </div>
      </div>
      <div className="form-actions">
        <button type="button" className="btn plain" onClick={close}>
          取消
        </button>
        <button className="btn solid" disabled={!lines.some((l) => l.enabled && members.includes(l.id))}>
          {initial ? '保存修改' : '创建并分享'} <ArrowRight />
        </button>
      </div>
    </form>
  );
}
export function SimpleEditor({
  kind,
  out,
  close,
  save,
}: {
  kind: 'routing' | 'outbounds';
  out: typeof exits;
  close: () => void;
  save: (row: RouteRule | (typeof exits)[number]) => void;
}) {
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        const name = String(data.get('name')).trim(),
          address = String(data.get('address')).trim(),
          id = uid();
        if (!name || !address) return;
        save(
          kind === 'routing'
            ? {
                id,
                name,
                scope: String(data.get('scope')),
                target: address,
                exit: String(data.get('exit')),
                enabled: true,
              }
            : { id, name, server: address, tag: 'exit-' + id.slice(0, 4), ms: 0, type: '自定义' },
        );
      }}
    >
      <label>
        名称
        <input
          autoFocus
          required
          maxLength={32}
          name="name"
          placeholder={kind === 'routing' ? '工作网络' : '自定义出站'}
        />
      </label>
      <label>
        {kind === 'routing' ? '匹配域名' : '服务器地址'}
        <input name="address" required maxLength={96} placeholder="example.invalid" />
      </label>
      {kind === 'routing' && (
        <div className="form-row">
          <label>
            规则范围
            <select name="scope">
              {pages[4].tabs.slice(1, 4).map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
          </label>
          <label>
            出站节点
            <select name="exit">
              {out.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.name}
                </option>
              ))}
            </select>
          </label>
        </div>
      )}
      <div className="form-actions">
        <button type="button" className="btn plain" onClick={close}>
          取消
        </button>
        <button className="btn solid">创建</button>
      </div>
    </form>
  );
}
