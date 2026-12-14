import { useState } from 'react';
import { Link } from 'react-router-dom';
import { usePanel } from '@/context/PanelContext';
import { Select, type SelectOption } from '@/components/ui/Select';
import { SelectAll, toggleItems } from './SelectAll';
import { useRouteLabels } from './labels';

export function useExitChoice(single: string, initial?: string[]) {
  const labels = useRouteLabels();
  const [out, setOut] = useState(single);
  const [members, setMembers] = useState(initial ?? []);
  const [multi, setMulti] = useState(!!initial?.length);
  const invalid = members.filter((tag) => !labels.individual.some((v) => v.value === tag));
  const valid = multi
    ? members.length >= 2 && members.length <= 64 && !invalid.length
    : labels.options.some((o) => o.value === out);
  return {
    out,
    members,
    multi,
    invalid,
    valid,
    setOut,
    setMembers,
    setMulti,
    label: multi ? labels.multiLabel(members) : labels.exit(out),
    payload: { outboundTag: multi ? '' : out, outboundTags: multi ? members : [] },
  };
}

export function ExitPicker({
  id,
  choice,
  options,
  onChange,
  disabled = false,
}: {
  id: string;
  choice: ReturnType<typeof useExitChoice>;
  options: SelectOption[];
  onChange: () => void;
  disabled?: boolean;
}) {
  const { t } = usePanel();
  const labels = useRouteLabels();
  const [search, setSearch] = useState('');
  const { out, members, multi, invalid, setOut, setMembers, setMulti } = choice;
  const candidates = labels.individual.filter((o) =>
    o.label.toLowerCase().includes(search.trim().toLowerCase()),
  );
  const toggle = (next: boolean) => {
    if (next && !members.length && labels.individual.some((o) => o.value === out)) setMembers([out]);
    if (!next && members.length)
      setOut(members.find((tag) => labels.individual.some((i) => i.value === tag)) ?? 'direct');
    setSearch('');
    setMulti(next);
    onChange();
  };
  return (
    <div className="om-exit-picker">
      {!multi && (
        <Select
          id={id}
          value={out}
          options={options}
          disabled={disabled}
          onValueChange={(v) => {
            setOut(v);
            onChange();
          }}
        />
      )}
      <div className="om-source-tools">
        <button
          type="button"
          className="om-exit-mode"
          aria-pressed={multi}
          disabled={disabled}
          onClick={() => toggle(!multi)}
        >
          {t(multi ? 'route.singleExit' : 'route.multiExit')}
        </button>
        {multi && (
          <>
            <span>{t('nodes.batchSelected', { count: members.length })}</span>
            {candidates.length > 1 && candidates.length <= 64 && (
              <SelectAll
                selected={members}
                visible={candidates.map((o) => o.value)}
                disabled={disabled}
                onChange={(ids) => {
                  setMembers(ids);
                  onChange();
                }}
              />
            )}
          </>
        )}
      </div>
      {multi && (
        <>
          {labels.individual.length < 2 ? (
            <Link className="text-accent text-sm" to="/outbounds?action=new">
              {t('route.needExits')}
            </Link>
          ) : (
            <small>{t('plus.groupHelp')}</small>
          )}
          {labels.individual.length > 5 && (
            <input
              aria-label={t('ux.search')}
              placeholder={t('ux.search')}
              type="search"
              className="om-input"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          )}
          {(candidates.length > 0 || invalid.length > 0) && (
            <div className="om-route-choices om-exit-choices" id={id}>
              {[
                ...candidates,
                ...invalid.map((value) => ({ value, label: value + ' · ' + t('detail.unavailable') })),
              ].map((o) => (
                <label key={o.value}>
                  <input
                    type="checkbox"
                    checked={members.includes(o.value)}
                    disabled={disabled || (members.length >= 64 && !members.includes(o.value))}
                    onChange={(e) => {
                      setMembers(toggleItems(members, [o.value], e.target.checked));
                      onChange();
                    }}
                  />
                  <span>{o.label}</span>
                </label>
              ))}
            </div>
          )}
        </>
      )}
    </div>
  );
}
