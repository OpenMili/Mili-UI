import { SelectAll } from '@/components/routing/SelectAll';

// The desktop checkbox lives in the table head, which is hidden in card view.
export function CardSelection({
  items,
  selected,
  change,
}: {
  items: { id: string }[];
  selected: { id: string }[];
  change: (ids: string[]) => void;
}) {
  // Keep the first row anchored when a filter narrows the list to one result.
  if (!items.length) return null;
  return (
    <div className="om-card-selection">
      <SelectAll
        visible={items.map((item) => item.id)}
        selected={selected.map((item) => item.id)}
        onChange={change}
      />
      <span className="tabular-nums">
        {selected.length} / {items.length}
      </span>
    </div>
  );
}
