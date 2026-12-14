import { useEffect, useState } from 'react';
import { Check, DownloadSimple, FingerprintSimple, LinkSimple } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import { SHORT_NAME } from '@/lib/brand';
import { Select } from '@/components/ui/Select';
import { apiClient, type DownloadList } from '@/lib/apiClient';
import { copyText } from '@/lib/utils';

function publicLink(raw: string) {
  try {
    const url = new URL(raw);
    if (url.protocol === 'https:' && !url.username && !url.password && !url.port) return url;
  } catch {
    /* Incomplete settings should never turn into a clickable link. */
  }
}
function platformName(value: string) {
  const [os, arch] = value.split('-');
  const system: Record<string, string> = { windows: 'Windows', darwin: 'macOS', linux: 'Linux' };
  const cpu: Record<string, string> = { amd64: 'x64', arm64: 'ARM64', armv7: 'ARMv7', '386': 'x86' };
  return (system[os] ?? os) + ' · ' + (cpu[arch] ?? arch);
}

// Mounted on demand. Programs use the saved target. Rule lists open directly
// in the browser, without sending their URLs or credentials to a mirror.
export function DownloadSources({ edition }: { edition?: 'full' | 'lite' }) {
  const { t, ruleSets, pushToast } = usePanel();
  const [list, setList] = useState<DownloadList>();
  const [item, setItem] = useState('');
  const [platform, setPlatform] = useState('');
  const [viaMirror, setViaMirror] = useState(false);
  const [copied, setCopied] = useState('');
  useEffect(() => {
    const ctrl = new AbortController();
    apiClient
      .updateDownloads(ctrl.signal)
      .then((result) => {
        if (!ctrl.signal.aborted) setList(result);
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setList({ files: [], platform: '', problem: 'network' });
      });
    return () => ctrl.abort();
  }, []);
  if (!list)
    return (
      <div className="om-download-loading" role="status">
        {t('update.checking')}
      </div>
    );
  const files = list.files.filter(
    (file) =>
      publicLink(file.url)?.origin === 'https://github.com' &&
      (!file.platform || /^[a-f0-9]{64}$/.test(file.sha256 ?? '')),
  );
  const sources = ruleSets.filter((rule) => rule.enabled && publicLink(rule.url));
  const options = ['core', 'panel'].flatMap((id) => {
    const group = files.filter((f) => f.component === id);
    const name = id === 'core' ? 'sing-box' : edition === 'lite' ? `${SHORT_NAME} Lite` : SHORT_NAME;
    if (!group.length) return [];
    const version = group[0].version;
    return [
      ...(group.some((f) => f.platform)
        ? [{ value: id, label: name + ' ' + version + ' · ' + t('update.package') }]
        : []),
      ...(group.some((f) => !f.platform)
        ? [{ value: id + '-src', label: name + ' ' + version + ' · ' + t('update.sourceZip') }]
        : []),
    ];
  });
  for (const rule of sources)
    options.push({ value: 'rule-' + rule.id, label: t('update.rules') + ' · ' + rule.tag });
  const selected = options.some((o) => o.value === item) ? item : options[0]?.value;
  const rule = sources.find((s) => 'rule-' + s.id === selected);
  const group = files.filter((file) => file.component === selected && file.platform);
  const asset =
    group.find((f) => f.platform === platform) ??
    group.find((f) => f.platform === list.platform) ??
    group[0] ??
    files.find((f) => f.component + '-src' === selected && !f.platform);
  const mirror = publicLink(list.mirror ?? '');
  const mirrorOrigin = mirror && mirror.href === mirror.origin + '/' ? mirror.href : '';
  const url = rule?.url || (asset ? (viaMirror ? mirrorOrigin : '') + asset.url : '');
  const source = publicLink(url);
  const digest = asset?.sha256;
  async function copy(value: string) {
    const ok = await copyText(value);
    setCopied(ok ? value : '');
    pushToast({ tone: ok ? 'success' : 'danger', title: t(ok ? 'common.copied' : 'common.copyFailed') });
  }
  return (
    <div className="om-downloads" id="update-download-list">
      {list.problem && (
        <div className="text-warning" role="status">
          sing-box ·{' '}
          {t(list.problem === 'unpublished' ? 'update.versionUnavailable' : `update.${list.problem}`)}
        </div>
      )}
      {selected && source ? (
        <>
          <Select
            aria-label={t('update.downloads')}
            id="download-artifact"
            value={selected}
            options={options}
            onValueChange={(v) => {
              setItem(v);
              setCopied('');
            }}
          />
          {asset?.platform && (
            <Select
              id="download-platform"
              aria-label={t('update.platform')}
              value={asset.platform}
              options={group.map((f) => ({ value: f.platform!, label: platformName(f.platform!) }))}
              onValueChange={(v) => {
                setPlatform(v);
                setCopied('');
              }}
            />
          )}
          {asset && mirrorOrigin && (
            <Select
              id="download-mirror"
              aria-label={t('update.fileSource')}
              value={viaMirror ? 'mirror' : 'direct'}
              options={[
                { value: 'direct', label: t('update.direct') },
                { value: 'mirror', label: t('update.mirror') + ' · ' + mirror!.host },
              ]}
              onValueChange={(v) => {
                setViaMirror(v === 'mirror');
                setCopied('');
              }}
            />
          )}
          <div className="om-download-actions">
            <span title={source.host}>{source.host}</span>
            {digest && (
              <button
                type="button"
                title={t('update.digest')}
                aria-label={t('update.digest')}
                onClick={() => void copy(digest)}
              >
                {copied === digest ? <Check size={16} /> : <FingerprintSimple size={16} />} SHA-256
              </button>
            )}
            <button
              type="button"
              title={t('update.link')}
              aria-label={t('update.link')}
              onClick={() => void copy(url)}
            >
              {copied === url ? <Check size={16} /> : <LinkSimple size={16} />}
            </button>
            <a
              id="download-file"
              href={url}
              target="_blank"
              rel="noopener noreferrer"
              referrerPolicy="no-referrer"
            >
              <DownloadSimple size={16} />
              {t('update.download')}
            </a>
          </div>
        </>
      ) : (
        !list.problem && <span>{t('update.noFiles')}</span>
      )}
    </div>
  );
}
