"use client";

import { AlertCircleIcon, RefreshCwIcon } from "lucide-react";

import { AppShell } from "@/components/layout/AppShell";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <AppShell
      breadcrumbs={[{ label: "Platform" }, { label: "Error" }]}
      title="Unexpected application error"
      subtitle="An unhandled error occurred while rendering this view."
    >
      <Alert variant="destructive">
        <AlertCircleIcon aria-hidden="true" />
        <AlertTitle>Rendering failed</AlertTitle>
        <AlertDescription>
          {error.message || "Please retry or inspect application logs."}
        </AlertDescription>
      </Alert>
      <div>
        <Button onClick={reset}>
          <RefreshCwIcon data-icon="inline-start" aria-hidden="true" />
          Try again
        </Button>
      </div>
    </AppShell>
  );
}
