import { MagnifyingGlass, X } from '@phosphor-icons/react';
import { usePanel } from '@/context/PanelContext';

export function ListFilter({
  label,
  value,
  change,
  count,
  total,
}: {
  label: string;
  value: string;
  change: (text: string) => void;
  count: number;
  total: number;
}) {
  const { t } = usePanel();
  return (
    <div className="om-filter-row">
      <div className="om-filter-search">
        <MagnifyingGlass size={16} aria-hidden="true" />
        <input
          type="search"
          className="om-input"
          aria-label={label}
          placeholder={label}
          value={value}
          onChange={(e) => change(e.target.value)}
        />
      </div>
      {value && (
        <button
          type="button"
          className="inline-flex items-center gap-1 text-xs text-accent hover:underline"
          onClick={() => change('')}
        >
          <X size={14} />
          {t('ux.clearFilters')}
        </button>
      )}
      {value && (
        <span className="om-filter-count" role="status">
          {count} / {total}
        </span>
      )}
    </div>
  );
}
