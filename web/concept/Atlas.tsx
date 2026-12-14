import { useEffect, useRef, useState, type ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import {
  ArrowRight,
  ArrowUpRight,
  BellSimple,
  Broadcast,
  CaretDown,
  CaretRight,
  CaretUpDown,
  CheckCircle,
  GearSix,
  HardDrives,
  Info,
  List,
  MagnifyingGlass,
  Moon,
  PencilSimple,
  Plus,
  Sun,
  X,
} from '@phosphor-icons/react';
import { NetworkMap } from './AtlasMap';
import { Spark, Trend } from './Trend';
import {
  Dialog,
  Flag,
  Mark,
  NodeEditor,
  Search,
  Share,
  ShareButtons,
  SimpleEditor,
  SubEditor,
  Toggle,
} from './Controls';
import {
  pages,
  places,
  seed,
  subSeed,
  exits,
  rules,
  records,
  sampleLink,
  type Line,
  type Subscription,
  type City,
} from './data';
import './atlas.css';

const cities = (Object.keys(places) as City[]).filter((city) => city !== 'hongkong');
type Modal =
  | 'create'
  | 'search'
  | 'share'
  | 'edit'
  | 'node'
  | 'sub'
  | 'outbounds'
  | 'routing'
  | 'server'
  | 'usage'
  | 'restore'
  | 'preview'
  | 'messages'
  | '';
function pathState() {
  const [key, sub] = window.location.hash.slice(1).split('/');
  const section = pages.find((p) => p.id === key) ?? pages[0];
  const tab = Number(sub) || 0;
  return { section, tab: section.tabs[tab] ? tab : 0 };
}
const insert = <T extends { id: string }>(list: T[], row: T) =>
  list.some((x) => x.id === row.id) ? list.map((x) => (x.id === row.id ? row : x)) : [row, ...list];
function Table({ cols, rows }: { cols: string[]; rows: ReactNode[][] }) {
  return (
    <section className="sheet list-sheet">
      <table className="records">
        <thead>
          <tr>
            {cols.map((c) => (
              <th key={c}>{c}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i}>
              {row.map((cell, j) => (
                <td key={j} data-title={cols[j]}>
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {!rows.length && (
        <div className="empty">
          <MagnifyingGlass size={28} />
          <b>没有匹配的记录</b>
        </div>
      )}
      <div className="list-bottom">共 {rows.length} 条记录</div>
    </section>
  );
}
function App() {
  const [{ section, tab }, setRoute] = useState(pathState);
  const [lines, setLines] = useState(seed),
    [subs, setSubs] = useState(subSeed),
    [out, setOut] = useState(exits),
    [policy, setPolicy] = useState(rules);
  const [selectedId, select] = useState(''),
    [editId, setEdit] = useState(''),
    [drawer, setDrawer] = useState(false),
    [modal, setModal] = useState<Modal>('');
  const [dark, setDark] = useState(false),
    [moving, setMoving] = useState(!window.matchMedia('(prefers-reduced-motion: reduce)').matches),
    [focus, expand] = useState(false);
  const [filter, filterBy] = useState(''),
    [msg, tell] = useState(''),
    [copied, setCopied] = useState(''),
    [query, setQuery] = useState(''),
    [test, setTest] = useState('');
  const [admin, setAdmin] = useState('admin'),
    [display, setDisplay] = useState('admin'),
    [unread, setUnread] = useState(true);
  const [savedNetwork, rememberNetwork] = useState({
    stack: '双栈',
    dns: '系统默认',
    endpoint: 'hk-01.example.invalid',
  });
  const [stack, setStack] = useState('双栈'),
    [endpoint, setEndpoint] = useState('hk-01.example.invalid'),
    [dns, setDns] = useState('系统默认');
  const timeout = useRef(0),
    [snapshot, saveSnapshot] = useState<null | {
      lines: Line[];
      subs: Subscription[];
      out: typeof exits;
      policy: typeof rules;
    }>(null);
  const active = lines.filter((n) => n.enabled);
  const on = active.find((n) => n.id === selectedId);
  const target = lines.find((n) => n.id === editId),
    sub = subs.find((s) => s.id === editId);
  const current = section.id,
    route = section.tabs[tab];
  const close = () => {
    setModal('');
    setEdit('');
  };
  function notify(text: string) {
    tell(text);
    window.clearTimeout(timeout.current);
    timeout.current = window.setTimeout(() => {
      tell('');
      setCopied('');
    }, 2300);
  }
  function go(id: string, index = 0) {
    close();
    setDrawer(false);
    expand(false);
    filterBy('');
    setTest('');
    window.location.hash = '#' + id + (index ? '/' + index : '');
  }
  useEffect(() => {
    const changed = () => {
      setRoute(pathState());
      setDrawer(false);
      expand(false);
      close();
      filterBy('');
      window.scrollTo(0, 0);
    };
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setDrawer(false);
        expand(false);
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setDrawer(false);
        setModal('search');
      }
    };
    window.addEventListener('hashchange', changed);
    window.addEventListener('keydown', key);
    return () => {
      window.removeEventListener('hashchange', changed);
      window.removeEventListener('keydown', key);
      window.clearTimeout(timeout.current);
    };
  }, []);
  useEffect(() => {
    document.documentElement.dataset.mode = dark ? 'dark' : 'light';
  }, [dark]);
  useEffect(() => {
    document.body.classList.toggle('fixed', focus || drawer);
    return () => document.body.classList.remove('fixed');
  }, [focus, drawer]);
  function share(id: string) {
    setEdit(id);
    setModal('share');
  }
  function edit(id: string) {
    setEdit(id);
    setModal('edit');
  }
  async function copy(id: string) {
    try {
      await navigator.clipboard.writeText(sampleLink(id));
      setCopied(id);
      notify('已复制示例链接');
    } catch {
      const area = document.createElement('textarea');
      area.value = sampleLink(id);
      (document.querySelector('dialog[open]') ?? document.body).append(area);
      area.select();
      const ok = document.execCommand('copy');
      area.remove();
      if (ok) {
        setCopied(id);
        notify('已复制示例链接');
      } else {
        share(id);
        notify('请长按示例链接复制');
      }
    }
  }
  const shareProps = { copied, copy, share };
  function toggleLine(id: string) {
    const n = lines.find((l) => l.id === id)!;
    setLines(insert(lines, { ...n, enabled: !n.enabled }));
    if (selectedId === id) select('');
    notify(n.name + (n.enabled ? ' 已停用' : ' 已启用'));
  }
  function saveLine(n: Line) {
    setLines(insert(lines, n));
    if (!target) {
      if (current === 'nodes' && tab && route !== n.proto) {
        window.history.replaceState(null, '', '#nodes');
        setRoute(pathState());
      }
      filterBy('');
      share(n.id);
    } else {
      close();
      notify('节点已更新');
    }
  }
  function saveSub(s: Subscription) {
    setSubs(insert(subs, s));
    if (!sub) {
      if (current === 'subscriptions' && tab === 2) {
        window.history.replaceState(null, '', '#subscriptions');
        setRoute(pathState());
      }
      filterBy('');
      share(s.id);
    } else {
      close();
      notify('订阅已更新');
    }
  }
  function showMap(id: string) {
    select(id);
    go('home');
  }
  function create() {
    const items: Record<string, Modal> = {
      nodes: 'node',
      subscriptions: 'sub',
      outbounds: 'outbounds',
      routing: 'routing',
    };
    setModal(items[current] ?? 'create');
  }
  const matches = (text: string) => text.toLowerCase().includes(filter.trim().toLowerCase());
  const nodeCell = (n: Line) => (
    <button className="cell-node" title={n.name} onClick={() => edit(n.id)}>
      <Flag code={places[n.city].country} />
      <strong>{n.name}</strong>
    </button>
  );
  const editBtn = (id: string) => (
    <button className="tool" title="编辑" aria-label="编辑" onClick={() => edit(id)}>
      <PencilSimple />
    </button>
  );
  const renderSidebar = () => (
    <>
      <div className="brand">
        <Mark />
        {drawer && (
          <button aria-label="关闭导航" className="tool" onClick={() => setDrawer(false)}>
            <X />
          </button>
        )}
      </div>
      <button
        className="server"
        onClick={() => {
          setDrawer(false);
          setModal('server');
        }}
      >
        <span className="server-symbol">
          <HardDrives size={19} />
          <i />
        </span>
        <span className="server-label">
          <b>香港主机</b>
          <small>HK · 01</small>
        </span>
        <CaretUpDown size={15} />
      </button>
      <nav aria-label="主导航">
        {pages.map(({ icon: Icon, id, label }, i) => (
          <button
            key={id}
            className={(i === 2 || i === 5 ? 'group ' : '') + (current === id ? 'here' : '')}
            onClick={() => go(id)}
            aria-current={current === id ? 'page' : undefined}
          >
            <Icon size={20} weight={current === id ? 'fill' : 'regular'} />
            <span>{label}</span>
            {i === 2 && <small>{active.length}</small>}
            {i === 1 && <small>{subs.filter((s) => s.enabled).length}</small>}
          </button>
        ))}
      </nav>
      <div className="side-end">
        <div className="host-health">
          <div>
            <b>主机负载</b>
            <button
              className="link"
              aria-label="查看主机状态"
              title="主机状态"
              onClick={() => {
                setDrawer(false);
                setModal('server');
              }}
            >
              <ArrowUpRight />
            </button>
          </div>
          {[
            ['CPU', 24],
            ['内存', 46],
            ['磁盘', 62],
          ].map(([k, val]) => (
            <div className="resource" key={k}>
              <span>{k}</span>
              <div>
                <i style={{ width: val + '%' }} />
              </div>
              <small>{val}%</small>
            </div>
          ))}
        </div>
        <button className="profile" onClick={() => go('settings')}>
          <span className="avatar">{admin[0].toUpperCase()}</span>
          <span>
            <strong>{admin}</strong>
            <small>管理员</small>
          </span>
          <GearSix size={17} />
        </button>
      </div>
    </>
  );
  const editorLabel = sub ? '编辑订阅' : '编辑节点';
  const captions: Record<Modal, string> = {
    usage: '本月流量',
    node: '新建入站节点',
    sub: '新建订阅',
    create: '新建',
    search: '快速查找',
    share: target?.name ?? sub?.name ?? '分享',
    edit: editorLabel,
    outbounds: '添加出站',
    routing: '新建规则',
    preview: '关于这个原型',
    messages: '消息中心',
    server: '香港主机',
    restore: '恢复示例数据',
    '': '',
  };
  function editor() {
    switch (modal) {
      case 'create':
        return (
          <div className="choices">
            {(['node', 'sub', 'outbounds', 'routing'] as Modal[]).map((kind, i) => {
              const Icon = pages[[2, 1, 3, 4][i]].icon;
              return (
                <button key={kind} onClick={() => setModal(kind)}>
                  <Icon />
                  {captions[kind]}
                  <CaretRight />
                </button>
              );
            })}
          </div>
        );
      case 'share':
        return <Share id={editId} copied={copied} copy={copy} />;
      case 'search':
        return <Search lines={lines} subscriptions={subs} go={go} open={share} />;
      case 'outbounds':
      case 'routing':
        return (
          <SimpleEditor
            kind={modal}
            out={out}
            close={close}
            save={(v) => {
              if ('target' in v) {
                setPolicy([v, ...policy]);
                go('routing');
              } else {
                setOut([...out, v]);
                go('outbounds');
              }
              notify('已添加到示例列表');
            }}
          />
        );
      case 'edit':
      case 'node':
      case 'sub':
        return modal === 'sub' || sub ? (
          <SubEditor lines={lines} initial={sub} close={close} save={saveSub} />
        ) : (
          <NodeEditor
            lines={lines}
            cities={cities}
            initial={target}
            out={out}
            protocol={current === 'nodes' && tab ? route : 'VLESS'}
            close={close}
            save={saveLine}
          />
        );
      case 'usage':
        return (
          <div className="info-list">
            {[
              ['已用流量', '368.4 GB'],
              ['每月配额', '1 TB'],
              ['剩余流量', '655.6 GB'],
              ['下次重置', '2027 年 1 月 1 日'],
            ].map(([k, v]) => (
              <div key={k}>
                <span>{k}</span>
                <b>{v}</b>
              </div>
            ))}
          </div>
        );
      case 'server':
        return (
          <div className="info-list">
            {[
              ['主机标识', 'HK · 01'],
              ['地址', savedNetwork.endpoint],
              ['监听协议', savedNetwork.stack],
              ['DNS', savedNetwork.dns],
              ['内核', 'sing-box 1.11.4'],
              ['系统', 'Linux / amd64'],
              ['运行时间', '12 天 6 小时'],
              ['处理器', '24%'],
              ['内存', '3.68 / 8 GB'],
              ['磁盘', '49.6 / 80 GB'],
            ].map(([k, v]) => (
              <div key={k}>
                <span>{k}</span>
                <b>{v}</b>
              </div>
            ))}
            <button className="btn solid" onClick={() => go('settings', 2)}>
              网络设置 <ArrowRight />
            </button>
          </div>
        );
      case 'restore':
        return (
          <>
            <p>本次预览中的修改会被重置，正式面板不受影响。</p>
            <div className="form-actions">
              <button className="btn plain" onClick={close}>
                取消
              </button>
              <button
                className="btn solid"
                onClick={() => {
                  setLines(seed);
                  setSubs(subSeed);
                  setOut(exits);
                  setPolicy(rules);
                  select('');
                  setAdmin('admin');
                  setDisplay('admin');
                  rememberNetwork({ stack: '双栈', dns: '系统默认', endpoint: 'hk-01.example.invalid' });
                  setEndpoint('hk-01.example.invalid');
                  setDns('系统默认');
                  setStack('双栈');
                  saveSnapshot(null);
                  go('home');
                  notify('已恢复示例数据');
                }}
              >
                恢复
              </button>
            </div>
          </>
        );
      case 'messages':
        return (
          <div className="info-list">
            {records.map(([time, , text]) => (
              <div key={time}>
                <span>{time}</span>
                <b>{text}</b>
              </div>
            ))}
            <button className="btn plain" onClick={() => go('home', 2)}>
              查看内核日志 <ArrowRight />
            </button>
          </div>
        );
      case 'preview':
        return (
          <>
            <p>
              这是 OpenMili VPN
              的交互设计稿。地图、流量和设备使用示例数据。修改仅保留到本页刷新，复制的链接和二维码不会连接服务器。
            </p>
            <div className="form-actions">
              <button className="btn plain" onClick={() => setModal('restore')}>
                重置示例
              </button>
              <button className="btn solid" onClick={close}>
                知道了
              </button>
            </div>
          </>
        );
    }
  }
  function summary() {
    return (
      <div className="overview">
        <NetworkMap
          lines={lines}
          selected={on}
          select={select}
          focus={focus}
          expand={() => expand(!focus)}
          moving={moving}
          detail={(id) => (id ? share(id) : go('home', 1))}
          copy={copy}
          copied={copied}
        />
        <div className="twocol">
          <Trend lines={lines} selected={on} />
          <section className="sheet lines">
            <div className="section-heading">
              <h2>
                在线节点 <small>{active.length}</small>
              </h2>
              <button className="link" onClick={() => go('nodes')}>
                管理节点 <ArrowRight />
              </button>
            </div>
            <div className="line-list">
              {active.slice(0, 5).map((n, i) => (
                <div key={n.id} className={'live-row' + (on?.id === n.id ? ' selected' : '')}>
                  <button
                    onClick={() => select(n.id === on?.id ? '' : n.id)}
                    aria-pressed={on?.id === n.id}
                  >
                    <Flag code={places[n.city].country} />
                    <b>{n.name}</b>
                    <span className="proto">{n.proto}</span>
                    <Spark index={i} />
                    <span className="latency">
                      {n.ms || '–'} <small>ms</small>
                    </span>
                  </button>
                  <ShareButtons id={n.id} name={n.name} {...shareProps} />
                </div>
              ))}
              {!active.length && (
                <button className="empty" onClick={() => go('nodes')}>
                  暂无在线节点，前往管理
                </button>
              )}
            </div>
          </section>
        </div>
        <section className="sheet lower">
          <button
            className="bill"
            onClick={() => {
              setModal('usage');
            }}
          >
            <span className="block-title">本月流量</span>
            <b>
              368.4 <small>GB</small>
            </b>
            <em>/ 1 TB</em>
            <span className="bar">
              <i />
            </span>
          </button>
          <button onClick={() => go('subscriptions')}>
            <span className="block-title">启用订阅</span>
            <b>{subs.filter((s) => s.enabled).length}</b>
            <em>/ {subs.length}</em>
            <ArrowUpRight />
          </button>
          <button onClick={() => go('outbounds')}>
            <span className="block-title">出站节点</span>
            <b>{out.length}</b>
            <ArrowUpRight />
          </button>
          <button onClick={() => go('routing')}>
            <span className="block-title">生效规则</span>
            <b>{policy.filter((r) => r.enabled).length}</b>
            <ArrowUpRight />
          </button>
        </section>
      </div>
    );
  }
  function settingsPanel() {
    return (
      <section className="sheet setting">
        <h2>{route}</h2>
        {tab === 0 && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (display.trim()) {
                setAdmin(display.trim());
                notify('示例昵称已更新');
              }
            }}
          >
            <label>
              管理员昵称
              <input value={display} maxLength={18} onChange={(e) => setDisplay(e.target.value)} />
            </label>
            <div className="setting-row">
              <b>登录凭据</b>
              <span>原型不收集真实密码</span>
            </div>
            <button className="btn solid" disabled={!display.trim() || display === admin}>
              保存昵称
            </button>
          </form>
        )}
        {tab === 1 && (
          <>
            <div className="setting-row">
              <b>深色模式</b>
              <Toggle value={dark} label="深色模式" change={() => setDark(!dark)} />
            </div>
            <div className="setting-row">
              <b>线路动画</b>
              <Toggle value={moving} label="线路动画" change={() => setMoving(!moving)} />
            </div>
          </>
        )}
        {tab === 2 && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              rememberNetwork({ stack, dns, endpoint });
              notify('已更新预览配置');
            }}
          >
            <label>
              主机地址
              <input value={endpoint} required onChange={(e) => setEndpoint(e.target.value)} />
            </label>
            <div className="form-row">
              <label>
                监听协议
                <select value={stack} onChange={(e) => setStack(e.target.value)}>
                  <option>双栈</option>
                  <option>IPv4</option>
                  <option>IPv6</option>
                </select>
              </label>
              <label>
                DNS
                <select value={dns} onChange={(e) => setDns(e.target.value)}>
                  <option>系统默认</option>
                  <option>自定义</option>
                </select>
              </label>
            </div>
            <button className="btn solid">保存预览配置</button>
          </form>
        )}
        {tab === 3 && (
          <>
            <div className="setting-row">
              <b>本次预览快照</b>
              <button
                className="btn plain"
                onClick={() => {
                  saveSnapshot({ lines, subs, out, policy });
                  notify('已在本次预览中保存快照');
                }}
              >
                保存快照
              </button>
            </div>
            <div className="setting-row">
              <span>{snapshot ? '已备份 ' + snapshot.lines.length + ' 个节点' : '暂无快照'}</span>
              <button
                className="btn plain"
                disabled={!snapshot}
                onClick={() => {
                  if (snapshot) {
                    setLines(snapshot.lines);
                    setSubs(snapshot.subs);
                    setOut(snapshot.out);
                    setPolicy(snapshot.policy);
                    select('');
                    notify('已恢复快照');
                  }
                }}
              >
                恢复快照
              </button>
            </div>
            <button className="link" onClick={() => setModal('restore')}>
              重置全部示例
            </button>
          </>
        )}
      </section>
    );
  }
  function content() {
    if (current === 'settings') return settingsPanel();
    if (current === 'home' && tab === 0) return summary();
    if (current === 'routing' && tab === 4)
      return (
        <section className="sheet setting">
          <h2>命中测试</h2>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const value = query.trim().toLowerCase();
              const result = policy.find(
                (r) =>
                  r.enabled && (value === r.target || value.endsWith('.' + r.target) || r.target === '*'),
              );
              setTest(
                result ? result.name + ' → ' + out.find((o) => o.id === result.exit)?.name : '无匹配规则',
              );
            }}
          >
            <label>
              目标域名
              <input
                required
                placeholder="media.example"
                value={query}
                onChange={(e) => {
                  setTest('');
                  setQuery(e.target.value);
                }}
              />
            </label>
            <button className="btn solid">测试路由</button>
            {test && <p>{test}</p>}
          </form>
        </section>
      );
    const table = () => {
      if (current === 'home')
        return tab === 2 ? (
          <Table
            cols={['时间', '来源', '内容']}
            rows={records.filter((r) => matches(r.join(' '))).map((r) => [r[0], r[1], r[2]])}
          />
        ) : (
          <Table
            cols={['入站节点', '活跃连接', '下行速率', '上行速率', '出站', '操作']}
            rows={active
              .filter((l) => matches(l.name))
              .map((n) => [
                nodeCell(n),
                n.count,
                n.down + ' Mbps',
                n.up + ' Mbps',
                n.exit,
                <button className="link" onClick={() => showMap(n.id)}>
                  查看线路 <ArrowRight />
                </button>,
              ])}
          />
        );
      if (current === 'nodes')
        return (
          <Table
            cols={['入站节点', '协议', '端口', '出站', '启用', '操作']}
            rows={lines
              .filter((l) => (!tab || l.proto === route) && matches(l.name + l.proto + l.port))
              .map((n) => [
                nodeCell(n),
                <span className="proto">{n.proto}</span>,
                n.port,
                n.exit,
                <Toggle label={n.name} value={n.enabled} change={() => toggleLine(n.id)} />,
                <div className="button-pair">
                  <ShareButtons id={n.id} name={n.name} disabled={!n.enabled} {...shareProps} />
                  {editBtn(n.id)}
                </div>,
              ])}
          />
        );
      if (current === 'subscriptions')
        return (
          <Table
            cols={['订阅名称', '包含节点', '节点数量', '启用', '操作']}
            rows={subs
              .filter((s) => (!tab || s.enabled === (tab === 1)) && matches(s.name))
              .map((s) => [
                <button className="cell-node" onClick={() => edit(s.id)}>
                  <Broadcast size={19} />
                  <strong>{s.name}</strong>
                </button>,
                <div className="flags">
                  {lines
                    .filter((l) => s.members.includes(l.id))
                    .map((l) => (
                      <Flag key={l.id} code={places[l.city].country} />
                    ))}
                </div>,
                s.members.length,
                <Toggle
                  label={s.name}
                  value={s.enabled}
                  change={() => setSubs(insert(subs, { ...s, enabled: !s.enabled }))}
                />,
                <div className="button-pair">
                  <ShareButtons name={s.name} id={s.id} disabled={!s.enabled} {...shareProps} />
                  {editBtn(s.id)}
                </div>,
              ])}
          />
        );
      if (current === 'outbounds')
        return (
          <Table
            cols={['出站名称', '地址', '标签', '延迟', '使用节点']}
            rows={out
              .filter((o) => (!tab || o.type === route) && matches(o.name + o.server + o.tag))
              .map((o) => [
                <strong>{o.name}</strong>,
                o.server,
                <span className="proto">{o.tag}</span>,
                o.ms ? o.ms + ' ms' : '未测速',
                lines.filter((n) => n.exit === o.id).length,
              ])}
          />
        );
      return (
        <Table
          cols={['规则名称', '应用范围', '匹配域名', '目标出站', '启用']}
          rows={policy
            .filter((r) => (!tab || r.scope === route) && matches(r.name + r.target))
            .map((r) => [
              <strong>{r.name}</strong>,
              r.scope,
              r.target,
              out.find((o) => o.id === r.exit)?.name,
              <Toggle
                label={r.name}
                value={r.enabled}
                change={() => setPolicy(insert(policy, { ...r, enabled: !r.enabled }))}
              />,
            ])}
        />
      );
    };
    return (
      <>
        <div className="table-tools">
          <label className="filter">
            <MagnifyingGlass />
            <input
              type="search"
              value={filter}
              onChange={(e) => filterBy(e.target.value)}
              placeholder="筛选当前列表"
            />
          </label>
          {filter && (
            <button className="link" onClick={() => filterBy('')}>
              清除筛选
            </button>
          )}
        </div>
        {table()}
      </>
    );
  }
  const tabRefs = useRef<(HTMLButtonElement | null)[]>([]);
  return (
    <div className="app">
      <aside className="side">{renderSidebar()}</aside>
      {drawer && (
        <div className="curtain" onClick={() => setDrawer(false)}>
          <aside className="side slide" onClick={(e) => e.stopPropagation()}>
            {renderSidebar()}
          </aside>
        </div>
      )}
      <main>
        <header>
          <div className="page-name">
            <button aria-label="打开导航" className="tool hamburger" onClick={() => setDrawer(true)}>
              <List />
            </button>
            <h1>{section.label}</h1>
            <button className="preview" onClick={() => setModal('preview')}>
              <Info />
              设计预览
            </button>
          </div>
          <div className="top-tools">
            <button
              className="tool"
              aria-label="快速搜索"
              title="快速搜索"
              onClick={() => setModal('search')}
            >
              <MagnifyingGlass />
            </button>
            <button
              className="tool theme"
              aria-label={dark ? '浅色模式' : '深色模式'}
              title="切换主题"
              onClick={() => setDark(!dark)}
            >
              {dark ? <Sun /> : <Moon />}
            </button>
            <button
              className="tool bell"
              aria-label="消息中心"
              title="消息中心"
              onClick={() => {
                setModal('messages');
                setUnread(false);
              }}
            >
              <BellSimple />
              {unread && <i />}
            </button>
            {current !== 'settings' && (
              <button
                className="btn solid new"
                aria-label={
                  {
                    nodes: '新建节点',
                    subscriptions: '新建订阅',
                    outbounds: '添加出站',
                    routing: '新建规则',
                  }[current] ?? '新建'
                }
                onClick={create}
              >
                <Plus weight="bold" />
                <span>
                  {{
                    nodes: '新建节点',
                    subscriptions: '新建订阅',
                    outbounds: '添加出站',
                    routing: '新建规则',
                  }[current] ?? '新建'}
                </span>
                {current === 'home' && <CaretDown />}
              </button>
            )}
          </div>
        </header>
        <div className="tabbar" role="tablist" aria-label={section.label}>
          {section.tabs.map((t, i) => (
            <button
              key={t}
              role="tab"
              ref={(el) => {
                tabRefs.current[i] = el;
              }}
              id={'t' + i}
              aria-controls="tabpanel"
              aria-selected={tab === i}
              tabIndex={tab === i ? 0 : -1}
              onClick={() => go(current, i)}
              onKeyDown={(e) => {
                const next = {
                  ArrowRight: (i + 1) % section.tabs.length,
                  ArrowLeft: (i + section.tabs.length - 1) % section.tabs.length,
                  Home: 0,
                  End: section.tabs.length - 1,
                }[e.key];
                if (next !== undefined) {
                  e.preventDefault();
                  go(current, next);
                  tabRefs.current[next]?.focus();
                }
              }}
            >
              {t}
            </button>
          ))}
        </div>
        <div id="tabpanel" role="tabpanel" aria-labelledby={'t' + tab}>
          {content()}
        </div>
      </main>
      {modal && (
        <Dialog key={modal} label={captions[modal]} close={close}>
          {editor()}
        </Dialog>
      )}
      {msg && !modal && (
        <div className="toast" role="status">
          <CheckCircle />
          {msg}
        </div>
      )}
    </div>
  );
}
createRoot(document.getElementById('root')!).render(<App />);
