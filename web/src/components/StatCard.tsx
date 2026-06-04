interface Props {
  label: string;
  value: string;
  subValue?: string;
}

export default function StatCard({ label, value, subValue }: Props) {
  return (
    <div className="rounded-xl border border-slate-700 bg-panel p-4">
      <p className="text-xs uppercase tracking-wide text-slate-400">{label}</p>
      <p className="mt-2 text-2xl font-semibold">{value}</p>
      {subValue && <p className="mt-1 text-xs text-slate-500">{subValue}</p>}
    </div>
  );
}
