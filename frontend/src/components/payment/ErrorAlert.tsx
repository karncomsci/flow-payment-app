"use client";

interface ErrorAlertProps {
  message: string | null;
  variant?: "danger" | "warning";
}

export function ErrorAlert({ message, variant = "danger" }: ErrorAlertProps) {
  if (!message) return null;

  const styles =
    variant === "warning"
      ? "border-warning/40 bg-warning-surface text-warning"
      : "border-danger/40 bg-danger-surface text-danger";

  return (
    <div
      role="alert"
      aria-live="polite"
      data-testid="error-alert"
      className={`rounded-xl border px-4 py-3 text-sm font-medium ${styles}`}
    >
      {message}
    </div>
  );
}
