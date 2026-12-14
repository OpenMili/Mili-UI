import { useEffect, useState } from 'react';
import { ArrowsClockwise, CaretDown } from '@phosphor-icons/react';
import { Button } from '@/components/ui/primitives';
import { Select } from '@/components/ui/Select';
import { usePanel } from '@/context/PanelContext';
import { ApiError, apiClient, type CoreVersions, type UpdateReport } from '@/lib/apiClient';

// Only canonical stable version numbers may be included in a terminal command.
function exact(value: string) {
  return value.length <= 80 && /^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.test(value)
    ? value.replace(/^v/, '')
    : '';
}

export function updateCommand(report?: UpdateReport) {
  if (report?.docker) return report.docker === 'managed' && report.panel.state === 'available' ? 'mili-docker update' : '';
  if (!report?.managed) return '';
  const target = report.coreTarget ?? 'latest';
  const version = exact(target);
  const panel = report.panel.state === 'available';
  const core =
    report.bundledCore &&
    (version
      ? version !== exact(report.core.current)
      : target === 'latest' && ['available', 'missing'].includes(report.core.state));
  if (!core) return panel ? 'mili update panel' : '';
  if (version) return 'mili update core ' + version;
  return panel ? 'mili update' : 'mili update core';
}

interface Props {
  report: UpdateReport;
  onSave: (target: string) => void;
  onClose: () => void;
}

export function CoreVersionPicker({ report, onSave, onClose }: Props) {
  const { t, pushToast } = usePanel();
  const saved = report.coreTarget ?? 'latest';
  const [choice, setChoice] = useState(saved);
  const [manual, setManual] = useState('');
  const [catalog, setCatalog] = useState<CoreVersions>();
  const [saving, setSaving] = useState(false);
  const [problem, setProblem] = useState('');
  useEffect(() => {
    const controller = new AbortController();
    apiClient
      .coreVersions(controller.signal)
      .then((result) => {
        if (!controller.signal.aborted) setCatalog(result);
      })
      .catch(() => {
        if (!controller.signal.aborted) setCatalog({ versions: [], arch: '', problem: 'network' });
      });
    return () => controller.abort();
  }, []);

  const current = exact(report.core.current);
  const value = choice === 'custom' ? exact(manual.trim()) : choice;
  const version = exact(value);
  const downgrade = current && version && version.localeCompare(current, 'en', { numeric: true }) < 0;
  const versions = new Set((catalog?.versions ?? []).map(exact).filter(Boolean));
  if (exact(saved)) versions.add(exact(saved));
  const options = [
    { value: 'latest', label: t('update.follow') },
    { value: 'keep', label: t('update.keep') },
    { value: 'custom', label: t('update.custom') },
    ...Array.from(versions, (v) => ({
      value: v,
      label: 'v' + v + (v === current ? ' · ' + t('update.installed') : ''),
    })),
  ];
  const allowed = !!value && value !== saved && !saving;
  async function save() {
    if (!allowed) return;
    setSaving(true);
    setProblem('');
    try {
      const result = await apiClient.saveCoreTarget(value);
      onSave(result.target);
      pushToast({ tone: 'success', title: t('update.saved') });
    } catch (e) {
      const status = e instanceof ApiError ? e.status : 0;
      setProblem(
        t(
          status === 422
            ? 'update.unverified'
            : status === 400
              ? 'update.invalid'
              : status === 429
                ? 'update.limited'
                : 'update.saveFailed',
        ),
      );
    } finally {
      setSaving(false);
    }
  }
  return (
    <div className="om-version-picker">
      <label htmlFor="core-version-select">sing-box · {t('update.target')}</label>
      <Select
        id="core-version-select"
        value={choice}
        options={options}
        disabled={saving}
        onValueChange={(v) => {
          setChoice(v);
          setProblem('');
        }}
      />
      {choice === 'custom' && (
        <input
          id="core-version-input"
          aria-label={t('update.custom')}
          autoComplete="off"
          spellCheck={false}
          className="om-input"
          placeholder="1.14.8"
          maxLength={80}
          value={manual}
          disabled={saving}
          onChange={(e) => {
            setManual(e.target.value);
            setProblem('');
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
              e.preventDefault();
              void save();
            }
          }}
        />
      )}
      <div aria-live="polite" className="om-version-help">
        {!catalog && <div>{t('update.checking')}</div>}
        {catalog?.problem && (
          <div className="text-warning">
            {catalog.versions.length ? t(`update.${catalog.problem}`) : t('update.catalogProblem')}
          </div>
        )}
        {choice === 'custom' && manual && !value && <div className="text-warning">{t('update.exact')}</div>}
        {current && version && current !== version && (
          <strong>
            v{current} → v{version}
          </strong>
        )}
        {downgrade && <div className="text-warning">{t('update.downgrade')}</div>}
        <div>{t(report.bundledCore ? 'update.pinnedNote' : 'update.external')}</div>
        {problem && (
          <div role="alert" className="text-warning">
            {problem}
          </div>
        )}
      </div>
      <div className="om-version-actions">
        <Button size="sm" variant="ghost" disabled={saving} onClick={onClose}>
          {t('common.cancel')}
        </Button>
        <Button
          id="save-core-version"
          size="sm"
          variant="primary"
          disabled={!allowed}
          onClick={() => void save()}
        >
          {saving && <ArrowsClockwise className="animate-spin" size={14} />}
          {t('common.save')}
        </Button>
      </div>
    </div>
  );
}

export function CoreVersionSummary({ target, onClick }: { target: string; onClick: () => void }) {
  const { t } = usePanel();
  return (
    <button className="om-version-summary" type="button" id="choose-core-version" onClick={onClick}>
      <span>
        {target === 'latest'
          ? t('update.follow')
          : target === 'keep'
            ? t('update.keep')
            : t('update.target') + ' · v' + target}
      </span>
      <span>
        {t('update.choose')}
        <CaretDown size={13} weight="bold" />
      </span>
    </button>
  );
}
