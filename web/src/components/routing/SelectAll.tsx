import { usePanel } from '@/context/PanelContext';

// Only the visible subset is toggled. Template and source pickers keep other searches.
export function toggleItems(selected: string[], ids: string[], include: boolean) {
  const next = new Set(selected);
  for (const id of ids) {
    if (include) next.add(id);
    else next.delete(id);
  }
  return [...next];
}
export function SelectAll({
  visible,
  selected,
  onChange,
  disabled,
  compact = false,
}: {
  visible: string[];
  selected: string[];
  onChange: (ids: string[]) => void;
  disabled?: boolean;
  compact?: boolean;
}) {
  const { t } = usePanel();
  const ids = new Set(selected);
  const count = visible.filter((id) => ids.has(id)).length;
  return (
    <label className="om-route-check-all" title={t('route.pickVisible')}>
      <input
        type="checkbox"
        aria-label={t('route.pickVisible')}
        checked={visible.length > 0 && count === visible.length}
        disabled={disabled || !visible.length}
        ref={(el) => {
          if (el) el.indeterminate = count > 0 && count < visible.length;
        }}
        onChange={(e) => onChange(toggleItems(selected, visible, e.target.checked))}
      />
      {!compact && <span>{t('subs.selectAll')}</span>}
    </label>
  );
}
