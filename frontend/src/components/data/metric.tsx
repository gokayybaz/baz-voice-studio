import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

/**
 * Ölçülmüş bir değer. Değer yoksa (ölçülemediyse) uydurma bir sayı yerine
 * "Ölçülemiyor" gösterilir ve nedeni varsa açıklanır.
 */
export function Metric({
  label,
  value,
  unit,
  hint,
  unavailableReason,
  className,
}: {
  label: string;
  value: number | string | null | undefined;
  unit?: string;
  hint?: ReactNode;
  unavailableReason?: string;
  className?: string;
}) {
  const measured = value !== null && value !== undefined && value !== "";
  return (
    <div className={cn("space-y-1", className)}>
      <p className="text-xs text-muted-foreground">{label}</p>
      {measured ? (
        <p className="font-mono text-xl font-medium tracking-tight">
          {value}
          {unit ? <span className="ml-1 text-sm text-muted-foreground">{unit}</span> : null}
        </p>
      ) : (
        <p className="text-sm text-muted-foreground" title={unavailableReason}>
          Ölçülemiyor
          {unavailableReason ? <span className="sr-only">: {unavailableReason}</span> : null}
        </p>
      )}
      {hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}
    </div>
  );
}
