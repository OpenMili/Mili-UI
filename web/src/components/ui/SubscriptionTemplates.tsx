import { useState } from 'react';
import { Trash } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';
import type { SubscriptionTemplate } from '@/types/panel';
import { Button, CollapsiblePanel, Field } from './primitives';
import { Select } from './Select';

export function TemplatePicker({ apply }: { apply: (template: SubscriptionTemplate) => void }) {
  const { settings, t } = usePanel();
  const templates = settings.subscriptionTemplates ?? [];
  const [selected, setSelected] = useState('');
  const presets = [
    { days: 7, quota: 5 },
    { days: 30, quota: 100 },
    { days: 90, quota: 300 },
  ];
  const choices = [
    ...presets.map(({ days, quota }, i) => ({
      value: 'preset' + i,
      label: days + ' ' + t('common.days') + ' · ' + quota + ' GB',
    })),
    ...templates.map((v) => ({ value: 'custom:' + v.name, label: v.name })),
  ];
  return (
    <Field id="sub-template" label={t('plus.templates')}>
      <Select
        id="sub-template"
        allowReselect
        value={choices.some((c) => c.value === selected) ? selected : ''}
        options={[{ value: '', label: t('plus.templateSelect'), disabled: true }, ...choices]}
        onValueChange={(id) => {
          if (!id) return;
          setSelected(id);
          if (id.startsWith('preset')) {
            const preset = presets[Number(id.slice(6))];
            apply({
              ...preset,
              name: '',
              group: '',
              nodeIds: [],
              cycleDays: 0,
              maxCycles: 0,
              resetTraffic: true,
            });
          } else {
            const item = templates.find((v) => 'custom:' + v.name === id);
            if (item) apply(item);
          }
        }}
      />
    </Field>
  );
}

export function TemplateManager({
  draft,
  disabled,
}: {
  draft: Omit<SubscriptionTemplate, 'name'>;
  disabled: boolean;
}) {
  const { t, settings, updateSettings } = usePanel();
  const templates = settings.subscriptionTemplates ?? [];
  const [name, setName] = useState('');
  const [removing, setRemoving] = useState('');
  const [busy, setBusy] = useState(false);
  const duplicate = templates.some((x) => x.name === name.trim());
  const save = async (next: SubscriptionTemplate[]) => {
    if (busy) return;
    setBusy(true);
    try {
      if (await updateSettings({ subscriptionTemplates: next })) {
        setName('');
        setRemoving('');
      }
    } finally {
      setBusy(false);
    }
  };
  const canSave =
    !disabled &&
    !busy &&
    name.trim() &&
    !duplicate &&
    templates.length < 32 &&
    draft.days >= 0 &&
    draft.days <= 36500;
  const create = () => {
    if (canSave) void save([...templates, { ...draft, name: name.trim() }]);
  };
  return (
    <CollapsiblePanel title={t('plus.templateSave')} summaryMeta={String(templates.length)}>
      <p className="text-sm text-ink-secondary">{t('plus.templateHint')}</p>
      <div className="flex gap-2 items-center">
        <input
          className="om-input min-w-0"
          id="template-name"
          aria-label={t('plus.templateName')}
          placeholder={t('plus.templateName')}
          maxLength={48}
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              create();
            }
          }}
        />
        <Button size="sm" id="template-save" disabled={!canSave} onClick={create}>
          {t('common.save')}
        </Button>
      </div>
      {duplicate && <p className="text-warning text-sm">{t('plus.templateTaken')}</p>}
      {(draft.days < 0 || draft.days > 36500) && (
        <p className="text-warning text-sm">{t('plus.templateDays')}</p>
      )}
      {templates.length >= 32 && <p className="text-warning text-sm">{t('plus.templateLimit')}</p>}
      {templates.map((x) => (
        <div key={x.name} className="flex items-center gap-2 text-sm">
          <span className="truncate mr-auto">{x.name}</span>
          {removing === x.name ? (
            <>
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => setRemoving('')}>
                {t('common.cancel')}
              </Button>
              <Button
                size="sm"
                variant="danger"
                disabled={busy}
                onClick={() => void save(templates.filter((v) => v.name !== x.name))}
              >
                {t('common.confirmDelete')}
              </Button>
            </>
          ) : (
            <Button
              size="icon"
              variant="ghost"
              aria-label={t('common.delete') + ' ' + x.name}
              onClick={() => setRemoving(x.name)}
            >
              <Trash size={15} />
            </Button>
          )}
        </div>
      ))}
    </CollapsiblePanel>
  );
}
