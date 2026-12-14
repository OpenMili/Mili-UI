import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { QRCodeCanvas } from 'qrcode.react';
import {
  Check,
  Code,
  Copy,
  DownloadSimple,
  Eye,
  EyeSlash,
  LinkSimple,
  WarningCircle,
} from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { SHORT_NAME } from '@/lib/brand';
import { Button, NativeModal } from './primitives';
import { copyText } from '@/lib/utils';
import type { ProxyNode, ShareAddressMode, Subscription } from '@/types/panel';

type Address = Exclude<ShareAddressMode, 'dual'>;
type ShareProps = { item: ProxyNode | Subscription; manual?: boolean; onClose: () => void };

function shareAddress(node: ProxyNode | null, preferred: ShareAddressMode, ipv6Ready: boolean): Address {
  if (node?.ipStack === 'v6') return ipv6Ready ? 'ipv6' : 'domain';
  if (preferred === 'ipv6' && (!ipv6Ready || node?.ipStack === 'v4')) return 'ipv4';
  return preferred === 'dual' ? 'ipv4' : preferred;
}

export function ShareDialog({ item, manual = false, onClose }: ShareProps) {
  const { host, settings, ipv6Ready, nodes, nodeShareUri, subscriptionUrl, t } = usePanel();
  const node = 'protocol' in item ? item : null;
  const sub = 'token' in item ? item : null;
  const [address, setAddress] = useState<Address>(() =>
    shareAddress(node, settings.defaultShareAddress, ipv6Ready),
  );
  const [format, setFormat] = useState('auto');
  const [ip, setIp] = useState('auto');
  const nodeMode = shareAddress(node, address, ipv6Ready);
  const ipMode = !ipv6Ready && (ip === 'ipv6' || ip === 'dual') ? 'auto' : ip;
  const value = 'protocol' in item ? nodeShareUri(item, nodeMode) : subscriptionUrl(item, format, ipMode);
  const name = 'remark' in item ? item.remark : item.name;
  const members = sub ? nodes.filter((n) => sub.nodeIds.includes(n.id) && n.enabled) : [];
  const names = new Set(members.map((member) => member.remark));
  const duplicateNames = names.size < members.length;
  const subtitle = node
    ? node.protocol.toUpperCase() + ' · ' + node.port
    : t('subs.qrContains', { count: members.length }) + (sub?.includeIpv6Nodes ? t('subs.qrSupportsV6') : '');
  const isPrivate =
    host.ipv4IsPrivate &&
    !settings.customShareHost?.trim() &&
    (node ? nodeMode === 'ipv4' : ipMode !== 'ipv6');
  const formats = [
    ['auto', t('subs.fmtAdaptive')],
    ['clash', 'Clash'],
    ['singbox', 'sing-box'],
    ['v2ray', t('subs.fmtBase64')],
  ];
  const modes = [
    ['auto', t('subs.addrAuto')],
    ['ipv4', 'IPv4'],
    ['ipv6', 'IPv6'],
    ['dual', t('subs.addrDual')],
  ];
  const addresses = [
    { id: 'ipv4', label: 'IPv4', disabled: node?.ipStack === 'v6' },
    { id: 'ipv6', label: 'IPv6', disabled: !ipv6Ready || node?.ipStack === 'v4' },
    { id: 'domain', label: t('nodes.qrDomain'), disabled: false },
  ] as const;
  const [preview, setPreview] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const controller = useRef<AbortController | null>(null);
  const [copied, setCopied] = useState(false);
  const [revealed, setRevealed] = useState(manual);
  const initial = useRef(value);
  const [error, setError] = useState('');
  const timer = useRef(0);
  const canvas = useRef<HTMLCanvasElement>(null);
  const text = useRef<HTMLTextAreaElement>(null);
  const previewPanel = useRef<HTMLPreElement>(null);
  useEffect(() => {
    if (preview !== null) previewPanel.current?.scrollIntoView({ block: 'nearest' });
  }, [preview]);
  const current = useRef(value);
  const canEncode = new TextEncoder().encode(value).length <= 2300;
  useEffect(() => {
    current.current = value;
    const fallback = manual && initial.current === value;
    setCopied(false);
    setError(fallback ? t('detail.manual') : '');
    setRevealed(fallback);
    setPreview(null);
    setLoading(false);
    if (fallback)
      requestAnimationFrame(() => {
        text.current?.focus();
        text.current?.select();
      });
    return () => {
      controller.current?.abort();
      clearTimeout(timer.current);
      current.current = '';
    };
  }, [value, manual, t]);

  async function copy() {
    const ok = await copyText(value);
    if (current.current !== value) return;
    setCopied(ok);
    setError(ok ? '' : t('detail.manual'));
    if (ok) {
      clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setCopied(false), 1600);
    } else {
      setRevealed(true);
      requestAnimationFrame(() => {
        text.current?.focus();
        text.current?.select();
      });
    }
  }

  function download() {
    if (!canvas.current) return;
    try {
      const link = document.createElement('a');
      link.href = canvas.current.toDataURL('image/png');
      link.download = SHORT_NAME + '-' + name.replace(/[^\p{L}\p{N} _-]/gu, '_').slice(0, 48) + '.png';
      link.click();
      setError('');
    } catch {
      setError(t('detail.downloadError'));
    }
  }

  async function togglePreview() {
    if (preview !== null) {
      setPreview(null);
      return;
    }
    const request = new AbortController();
    controller.current?.abort();
    controller.current = request;
    setLoading(true);
    try {
      const url = new URL(value);
      const res = await fetch(url.pathname + url.search, {
        signal: request.signal,
        credentials: 'same-origin',
        cache: 'no-store',
      });
      if (!res.ok) throw new Error();
      const content = await res.text();
      if (!request.signal.aborted) setPreview(content);
    } catch {
      if (!request.signal.aborted) setPreview(t('ux.previewFailed'));
    } finally {
      if (!request.signal.aborted) setLoading(false);
    }
  }

  return (
    <NativeModal
      open
      onClose={onClose}
      title={name}
      subtitle={subtitle}
      size="sm"
      closeLabel={t('modal.close')}
      footer={
        <div className="om-share-actions">
          {canEncode && (
            <Button
              variant="secondary"
              title={t('detail.download')}
              aria-label={t('detail.download')}
              onClick={download}
            >
              <DownloadSimple size={18} />
              <span>{t('detail.download')}</span>
            </Button>
          )}
          <Button variant="primary" onClick={copy}>
            <span aria-live="polite">
              {copied ? t('common.copied') : t(node ? 'nodes.copyLink' : 'subs.copyUrl')}
            </span>
            {copied ? <Check size={17} /> : <Copy size={17} />}
          </Button>
        </div>
      }
    >
      <div className="om-share">
        {sub?.enabled && <a className="text-sm text-accent font-medium hover:underline" href={subscriptionUrl(sub) + '?view=page'} target="_blank" rel="noreferrer">{t('plus.page')} ↗</a>}
        {!item.enabled && (
          <div className="om-share-notice" role="status">
            <WarningCircle size={16} />
            {t('common.disabled')}
          </div>
        )}
        {node && (
          <div className="om-seg-group" role="group" aria-label={t('nodes.qrAddrMode')}>
            {addresses.map((mode) => (
              <button
                type="button"
                className="om-seg-btn"
                key={mode.id}
                disabled={mode.disabled}
                aria-pressed={nodeMode === mode.id}
                onClick={() => setAddress(mode.id)}
              >
                {mode.label}
              </button>
            ))}
          </div>
        )}
        {sub && (
          <details className="om-share-format">
            <summary>
              {formats.find(([k]) => k === format)?.[1]} · {modes.find(([k]) => k === ipMode)?.[1]}
            </summary>
            <div className="om-seg-group" role="group" aria-label={t('detail.format')}>
              {formats.map(([k, label]) => (
                <button
                  type="button"
                  key={k}
                  aria-pressed={format === k}
                  onClick={() => setFormat(k)}
                  className="om-seg-btn"
                >
                  {label}
                </button>
              ))}
            </div>
            <div className="om-seg-group" role="group" aria-label={t('subs.addrType')}>
              {modes.map(([k, label]) => (
                <button
                  type="button"
                  key={k}
                  disabled={!ipv6Ready && (k === 'ipv6' || k === 'dual')}
                  aria-pressed={ipMode === k}
                  onClick={() => setIp(k)}
                  className="om-seg-btn"
                >
                  {label}
                </button>
              ))}
            </div>
          </details>
        )}
        {canEncode ? (
          <div className="om-qr-paper">
            <QRCodeCanvas
              ref={canvas}
              value={value}
              size={640}
              marginSize={4}
              level="M"
              fgColor="#111832"
              title={t('nodes.shareBtn') + ' ' + name}
            />
          </div>
        ) : (
          <p className="text-sm text-warning">{t('detail.qrLong')}</p>
        )}
        {sub && (
          <div className="om-share-members">
            {members.length ? (
              members.map((n) => (
                <span key={n.id} title={n.remark}>
                  {n.remark}
                  {duplicateNames && ' · ' + n.port}
                </span>
              ))
            ) : (
              <span>{t('ux.needNode')}</span>
            )}
          </div>
        )}
        {isPrivate && (
          <div className="om-share-notice">
            <span>{t('host.privateIpHint', { ip: host.publicIPv4 })}</span>
            <Link className="underline" to="/settings?tab=network" onClick={onClose}>
              {t('host.configureOverride')}
            </Link>
          </div>
        )}
        {error && (
          <p className="text-sm text-danger" role="alert">
            {error}
          </p>
        )}
        <div className="om-private-link">
          <LinkSimple size={16} />
          <span>{t('detail.link')}</span>
          <button
            type="button"
            aria-expanded={revealed}
            onClick={() => {
              setRevealed(!revealed);
              if (!revealed) requestAnimationFrame(() => text.current?.focus());
              else setError('');
            }}
          >
            {revealed ? <EyeSlash size={16} /> : <Eye size={16} />}
            {t(revealed ? 'detail.hide' : 'detail.show')}
          </button>
        </div>
        {revealed && (
          <textarea
            ref={text}
            className="om-input om-link-text"
            aria-label={t('detail.link')}
            value={value}
            readOnly
            onFocus={(e) => e.target.select()}
            rows={3}
          />
        )}
        {sub && (
          <button
            className="om-preview-toggle"
            type="button"
            disabled={loading}
            aria-expanded={preview !== null}
            onClick={togglePreview}
          >
            <Code size={16} />
            {loading ? '…' : t(preview !== null ? 'common.close' : 'subs.previewBtn')}
          </button>
        )}
        {preview !== null && (
          <pre className="om-preview-data" ref={previewPanel}>
            <code>{preview}</code>
          </pre>
        )}
      </div>
    </NativeModal>
  );
}
