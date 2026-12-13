"use client";

import { RotateCwIcon, TriangleAlertIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/**
 * Bir işlem başarısız olduğunda: Türkçe açıklama, varsa istek kimliği (destek
 * için) ve tekrar deneme düğmesi. Ekran okuyuculara `role="alert"` ile duyurulur.
 */
export function ErrorState({
  title = "Bir sorun oluştu",
  message,
  requestId,
  onRetry,
  retrying = false,
  className,
}: {
  title?: string;
  message: string;
  requestId?: string;
  onRetry?: () => void;
  retrying?: boolean;
  className?: string;
}) {
  return (
    <div
      role="alert"
      className={cn(
        "flex flex-col items-start gap-3 rounded-lg border border-destructive/40 bg-card p-4 sm:flex-row sm:items-center",
        className,
      )}
    >
      <TriangleAlertIcon aria-hidden="true" className="size-5 shrink-0 text-destructive" />
      <div className="min-w-0 flex-1 space-y-0.5">
        <p className="font-semibold">{title}</p>
        <p className="text-muted-foreground">{message}</p>
        {requestId ? (
          <p className="text-xs text-muted-foreground">
            İstek kimliği: <code className="select-all">{requestId}</code>
          </p>
        ) : null}
      </div>
      {onRetry ? (
        <Button variant="outline" size="sm" onClick={onRetry} disabled={retrying}>
          <RotateCwIcon aria-hidden="true" className={cn(retrying && "animate-spin")} />
          {retrying ? "Deneniyor…" : "Tekrar dene"}
        </Button>
      ) : null}
    </div>
  );
}
