"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import Link from "next/link";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ErrorAlert } from "@/components/payment/ErrorAlert";
import {
  ApiClientError,
  adminClearTestData,
  adminDeleteTestOrders,
  adminLogin,
  adminLogout,
  fetchAdminOverview,
} from "@/lib/api-client";
import { useLanguage } from "@/lib/i18n";
import { formatTHB, type AdminOverviewResponse } from "@/types/payment";

export function AdminDashboard() {
  const { t } = useLanguage();
  const [authenticated, setAuthenticated] = useState(false);
  const [checkingAuth, setCheckingAuth] = useState(true);
  const [password, setPassword] = useState("");
  const [loginLoading, setLoginLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [overview, setOverview] = useState<AdminOverviewResponse | null>(null);
  const [statusFilter, setStatusFilter] = useState("");
  const [searchQuery, setSearchQuery] = useState("");
  const [loadingData, setLoadingData] = useState(false);

  const [showClearConfirm, setShowClearConfirm] = useState(false);
  const [clearConfirmText, setClearConfirmText] = useState("");
  const [clearing, setClearing] = useState(false);
  const [selectedOrderIds, setSelectedOrderIds] = useState<string[]>([]);
  const [deletingOrders, setDeletingOrders] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const deleteDialog = useRef<HTMLDialogElement>(null);

  const loadOverview = useCallback(async (status = "", q = "") => {
    setLoadingData(true);
    setError(null);
    setSelectedOrderIds([]);
    try {
      const data = await fetchAdminOverview({
        status: status || undefined,
        q: q.trim() || undefined,
        limit: 100,
      });
      setOverview(data);
      setAuthenticated(true);
    } catch (err) {
      if (err instanceof ApiClientError && err.status === 401) {
        setAuthenticated(false);
        setOverview(null);
      } else {
        setError(
          err instanceof ApiClientError
            ? err.message
            : "Unable to load admin overview."
        );
      }
    } finally {
      setLoadingData(false);
      setCheckingAuth(false);
    }
  }, []);

  useEffect(() => {
    void loadOverview();
  }, [loadOverview]);

  const handleLogin = async (e: FormEvent) => {
    e.preventDefault();
    if (!password) {
      setError("Please enter the admin password.");
      return;
    }
    setLoginLoading(true);
    setError(null);
    try {
      await adminLogin(password);
      setPassword("");
      await loadOverview(statusFilter, searchQuery);
    } catch (err) {
      setError(
        err instanceof ApiClientError ? err.message : "Admin login failed."
      );
    } finally {
      setLoginLoading(false);
    }
  };

  const handleLogout = async () => {
    await adminLogout();
    setAuthenticated(false);
    setOverview(null);
    setNotice(null);
    setShowClearConfirm(false);
    setClearConfirmText("");
    setSelectedOrderIds([]);
  };

  const handleClearTestData = async () => {
    if (clearConfirmText !== "CLEAR_TEST_DATA") return;
    setClearing(true);
    setError(null);
    setNotice(null);
    try {
      const res = await adminClearTestData();
      setNotice(
        `Cleared test data: ${res.cleared.orders} orders, ${res.cleared.payments} payments, ${res.cleared.webhookEvents} webhook events (catalog preserved).`
      );
      setShowClearConfirm(false);
      setClearConfirmText("");
      await loadOverview(statusFilter, searchQuery);
    } catch (err) {
      setError(
        err instanceof ApiClientError
          ? err.message
          : "Unable to clear test data."
      );
    } finally {
      setClearing(false);
    }
  };

  const handleDeleteTestOrders = async () => {
    if (selectedOrderIds.length === 0 || deletingOrders) return;
    setDeletingOrders(true);
    setDeleteError(null);
    setNotice(null);
    try {
      const { deleted } = await adminDeleteTestOrders(selectedOrderIds);
      deleteDialog.current?.close();
      setNotice(`Deleted ${deleted.orders} test order${deleted.orders === 1 ? "" : "s"} and ${deleted.payments} related payments.`);
      await loadOverview(statusFilter, searchQuery);
    } catch (err) {
      setDeleteError(
        err instanceof ApiClientError ? err.message : "Unable to delete test orders."
      );
    } finally {
      setDeletingOrders(false);
    }
  };

  return (
    <main className="mx-auto w-full max-w-[1440px] px-4 py-8 sm:px-6 lg:px-10">
      <header className="mb-8 flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-xs font-semibold uppercase tracking-wider text-primary">
            {t.adminKicker}
          </p>
          <h1 className="mt-1 text-2xl font-bold tracking-tight text-foreground">
            {t.adminTitle}
          </h1>
        </div>
        <div className="flex items-center gap-3">
          <LanguageSwitcher />
          <Link
            href="/"
            className="rounded-xl border border-border bg-surface px-3.5 py-2 text-xs font-medium text-muted transition hover:border-primary hover:text-foreground"
          >
            {t.backToCheckout}
          </Link>
          {authenticated && (
            <button
              type="button"
              onClick={handleLogout}
              className="rounded-xl border border-border bg-surface px-3.5 py-2 text-xs font-medium text-foreground transition hover:border-danger hover:text-danger"
            >
              {t.signOut}
            </button>
          )}
        </div>
      </header>

      {error && (
        <div className="mb-5">
          <ErrorAlert message={error} />
        </div>
      )}

      {notice && (
        <div
          role="status"
          className="mb-5 rounded-xl border border-success/40 bg-success-surface px-4 py-3 text-sm font-medium text-success"
        >
          {notice}
        </div>
      )}

      {checkingAuth ? (
        <div className="rounded-2xl border border-border bg-surface p-8 text-center text-sm text-muted">
          {t.checkingSession}
        </div>
      ) : !authenticated ? (
        <section className="mx-auto max-w-md rounded-2xl border border-border bg-surface p-6 shadow-sm">
          <h2 className="text-lg font-semibold text-foreground">
            {t.adminSignInTitle}
          </h2>
          <p className="mt-1 text-sm text-muted">
            {t.adminSignInSubtitle}
          </p>
          <form onSubmit={handleLogin} className="mt-5 space-y-4">
            <div>
              <label
                htmlFor="admin-password"
                className="mb-1.5 block text-sm font-medium text-foreground"
              >
                {t.adminPasswordLabel}
              </label>
              <input
                id="admin-password"
                type="password"
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                className="w-full rounded-xl border border-border bg-background px-3.5 py-2.5 text-sm text-foreground focus:border-primary focus:outline-none focus:ring-2 focus:ring-primary/30"
              />
            </div>
            <button
              type="submit"
              disabled={loginLoading}
              className="w-full rounded-xl bg-primary px-4 py-2.5 text-sm font-semibold text-primary-foreground transition hover:bg-primary-hover disabled:opacity-60"
            >
              {loginLoading ? t.signingIn : t.signIn}
            </button>
          </form>
        </section>
      ) : (
        overview && (
          <div className="space-y-6">
            {/* Summary Cards */}
            <section className="grid grid-cols-2 gap-4 lg:grid-cols-4">
              <div className="rounded-2xl border border-border bg-surface p-4 shadow-sm">
                <p className="text-xs text-muted">{t.totalOrders}</p>
                <p className="mt-1 text-2xl font-bold text-foreground">
                  {overview.summary.totalOrders}
                </p>
              </div>
              <div className="rounded-2xl border border-border bg-surface p-4 shadow-sm">
                <p className="text-xs text-muted">{t.paidOrders}</p>
                <p className="mt-1 text-2xl font-bold text-success">
                  {overview.summary.paidOrders}
                </p>
              </div>
              <div className="rounded-2xl border border-border bg-surface p-4 shadow-sm">
                <p className="text-xs text-muted">{t.unpaidOrders}</p>
                <p className="mt-1 text-2xl font-bold text-foreground">
                  {overview.summary.unpaidOrders}
                </p>
              </div>
              <div className="rounded-2xl border border-border bg-surface p-4 shadow-sm">
                <p className="text-xs text-muted">{t.confirmedRevenue}</p>
                <p className="mt-1 text-2xl font-bold text-foreground">
                  {formatTHB(overview.summary.totalRevenueMinor)}
                </p>
              </div>
            </section>

            {/* Filters & Clear Test Data */}
            <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-border bg-surface p-4 shadow-sm">
              <div className="flex flex-wrap items-center gap-3">
                <input
                  type="search"
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder={t.adminSearchPlaceholder}
                  className="rounded-xl border border-border bg-background px-3.5 py-2 text-sm text-foreground placeholder:text-muted focus:border-primary focus:outline-none"
                />
                <select
                  value={statusFilter}
                  onChange={(e) => setStatusFilter(e.target.value)}
                  className="rounded-xl border border-border bg-background px-3.5 py-2 text-sm text-foreground focus:border-primary focus:outline-none"
                >
                  <option value="">{t.allStatuses}</option>
                  <option value="succeeded">succeeded</option>
                  <option value="requires_payment_method">requires_payment_method</option>
                  <option value="requires_action">requires_action</option>
                  <option value="processing">processing</option>
                  <option value="canceled">canceled</option>
                  <option value="failed">failed</option>
                </select>
                <button
                  type="button"
                  disabled={loadingData}
                  onClick={() => void loadOverview(statusFilter, searchQuery)}
                  className="rounded-xl bg-primary px-4 py-2 text-sm font-semibold text-primary-foreground transition hover:bg-primary-hover disabled:opacity-60"
                >
                  {loadingData ? t.refreshing : t.refresh}
                </button>
              </div>

              {overview.summary.canClearTestData && (
                <button
                  type="button"
                  onClick={() => setShowClearConfirm(true)}
                  className="rounded-xl border border-danger/50 bg-danger-surface px-4 py-2 text-sm font-semibold text-danger transition hover:opacity-90"
                >
                  {t.clearTestData}
                </button>
              )}
            </section>

            {showClearConfirm && overview.summary.canClearTestData && (
              <section
                aria-label="Confirm Clear Test Data"
                className="rounded-2xl border border-danger/40 bg-danger-surface p-5 text-sm text-danger"
              >
                <p className="font-semibold">
                  {t.confirmClearTitle}
                </p>
                <p className="mt-1 text-xs">
                  {t.confirmClearHintPrefix} <span className="font-mono font-bold">CLEAR_TEST_DATA</span>{" "}
                  {t.confirmClearHintSuffix}
                </p>
                <div className="mt-3 flex flex-wrap items-center gap-3">
                  <input
                    type="text"
                    value={clearConfirmText}
                    onChange={(e) => setClearConfirmText(e.target.value)}
                    placeholder="CLEAR_TEST_DATA"
                    className="rounded-xl border border-danger/40 bg-background px-3 py-2 font-mono text-xs text-foreground"
                  />
                  <button
                    type="button"
                    disabled={clearing || clearConfirmText !== "CLEAR_TEST_DATA"}
                    onClick={handleClearTestData}
                    className="rounded-xl bg-danger px-4 py-2 text-xs font-semibold text-white disabled:opacity-50"
                  >
                    {clearing ? t.clearing : t.confirmClearBtn}
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setShowClearConfirm(false);
                      setClearConfirmText("");
                    }}
                    className="rounded-xl border border-border bg-surface px-3 py-2 text-xs text-foreground"
                  >
                    {t.cancel}
                  </button>
                </div>
              </section>
            )}

            {/* Payments Table */}
            <section className="rounded-2xl border border-border bg-surface p-5 shadow-sm">
              <h2 className="mb-3 text-base font-semibold text-foreground">
                {t.paymentsHeading(overview.payments.length)}
              </h2>
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead className="border-b border-border text-muted">
                    <tr>
                      <th className="py-2 pr-3">Transaction ID</th>
                      <th className="py-2 pr-3">Status</th>
                      <th className="py-2 pr-3">Amount</th>
                      <th className="py-2 pr-3">Cardholder</th>
                      <th className="py-2 pr-3">Email</th>
                      <th className="py-2 pr-3">Card</th>
                      <th className="py-2">Failure</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-border">
                    {overview.payments.length === 0 ? (
                      <tr>
                        <td colSpan={7} className="py-4 text-center text-muted">
                          {t.noPaymentsRecorded}
                        </td>
                      </tr>
                    ) : (
                      overview.payments.map((p) => (
                        <tr key={p.transactionId}>
                          <td className="py-2.5 pr-3 font-mono">{p.transactionId}</td>
                          <td className="py-2.5 pr-3 font-medium">{p.status}</td>
                          <td className="py-2.5 pr-3 font-medium">
                            {formatTHB(p.amountMinor)}
                          </td>
                          <td className="py-2.5 pr-3">{p.cardholderName}</td>
                          <td className="py-2.5 pr-3">{p.email}</td>
                          <td className="py-2.5 pr-3">
                            {p.cardBrand && p.cardLast4
                              ? `${p.cardBrand.toUpperCase()} **** ${p.cardLast4}`
                              : "—"}
                          </td>
                          <td className="py-2.5 text-danger">
                            {p.failureCode || "—"}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </section>

            {/* Orders & Webhook Events */}
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
              <section className="rounded-2xl border border-border bg-surface p-5 shadow-sm">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <h2 className="text-base font-semibold text-foreground">
                    {t.ordersHeading(overview.orders.length)}
                  </h2>
                  {overview.summary.canClearTestData && (
                    <button
                      type="button"
                      disabled={selectedOrderIds.length === 0 || clearing || loadingData || deletingOrders}
                      onClick={() => {
                        setDeleteError(null);
                        deleteDialog.current?.showModal();
                      }}
                      className="rounded-xl border border-danger/50 bg-danger-surface px-3 py-2 text-xs font-semibold text-danger disabled:opacity-50"
                    >
                      {t.deleteSelectedBtn(selectedOrderIds.length)}
                    </button>
                  )}
                </div>
                {overview.summary.canClearTestData && (
                  <dialog
                    ref={deleteDialog}
                    aria-labelledby="delete-test-orders-title"
                    aria-describedby="delete-test-orders-description"
                    onCancel={(event) => {
                      if (deletingOrders) event.preventDefault();
                    }}
                    className="m-auto w-[calc(100%-2rem)] max-w-lg rounded-2xl border border-border bg-surface p-6 text-foreground shadow-xl backdrop:bg-black/60"
                  >
                    <h3 id="delete-test-orders-title" className="text-base font-semibold">
                      Delete {selectedOrderIds.length === 1 ? "this test order" : `${selectedOrderIds.length} test orders`}?
                    </h3>
                    {selectedOrderIds.length === 1 && (
                      <p className="mt-2 break-all font-mono text-xs">{selectedOrderIds[0]}</p>
                    )}
                    <p id="delete-test-orders-description" className="mt-2 text-sm text-muted">
                      The selected orders and their related payments and webhook records will be permanently deleted from this app.
                    </p>
                    {deleteError && <div className="mt-3"><ErrorAlert message={deleteError} /></div>}
                    <div className="mt-5 flex flex-wrap justify-end gap-2">
                      <button
                        type="button"
                        autoFocus
                        disabled={deletingOrders}
                        onClick={() => deleteDialog.current?.close()}
                        className="rounded-xl border border-border bg-surface px-4 py-2 text-sm disabled:opacity-50"
                      >
                        Cancel
                      </button>
                      <button
                        type="button"
                        disabled={deletingOrders}
                        onClick={handleDeleteTestOrders}
                        className="rounded-xl bg-danger px-4 py-2 text-sm font-semibold text-white disabled:opacity-50"
                      >
                        {deletingOrders ? "Deleting..." : "Delete Test Data"}
                      </button>
                    </div>
                  </dialog>
                )}
                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead className="border-b border-border text-muted">
                      <tr>
                        {overview.summary.canClearTestData && <th scope="col" className="py-2 pr-3">Select</th>}
                        <th className="py-2 pr-3">Order ID</th>
                        <th className="py-2 pr-3">Item</th>
                        <th className="py-2 pr-3">Amount</th>
                        <th className="py-2">Status</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border">
                      {overview.orders.length === 0 ? (
                        <tr>
                          <td colSpan={overview.summary.canClearTestData ? 5 : 4} className="py-4 text-center text-muted">
                            {t.noOrdersRecorded}
                          </td>
                        </tr>
                      ) : (
                        overview.orders.map((o) => (
                          <tr key={o.orderId}>
                            {overview.summary.canClearTestData && (
                              <td className="py-2 pr-3">
                                <input
                                  type="checkbox"
                                  aria-label={`Select order ${o.orderId}`}
                                  checked={selectedOrderIds.includes(o.orderId)}
                                  disabled={clearing || loadingData || deletingOrders}
                                  onChange={(event) => {
                                    const checked = event.target.checked;
                                    setSelectedOrderIds((ids) => checked
                                      ? [...ids, o.orderId]
                                      : ids.filter((id) => id !== o.orderId));
                                  }}
                                />
                              </td>
                            )}
                            <td className="py-2 pr-3 font-mono">{o.orderId}</td>
                            <td className="py-2 pr-3">
                              {o.items && o.items.length > 0 ? (
                                <ul className="space-y-0.5">
                                  {o.items.map((item) => (
                                    <li key={item.skuId}>
                                      {item.name}{" "}
                                      <span className="text-muted">×{item.quantity}</span>
                                    </li>
                                  ))}
                                </ul>
                              ) : (
                                o.itemName
                              )}
                            </td>
                            <td className="py-2 pr-3">{formatTHB(o.amountMinor)}</td>
                            <td className="py-2 font-medium">{o.status}</td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </section>

              <section className="rounded-2xl border border-border bg-surface p-5 shadow-sm">
                <h2 className="mb-3 text-base font-semibold text-foreground">
                  {t.webhooksHeading(overview.webhookEvents.length)}
                </h2>
                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead className="border-b border-border text-muted">
                      <tr>
                        <th className="py-2 pr-3">Event ID</th>
                        <th className="py-2 pr-3">Type</th>
                        <th className="py-2">Payment ID</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-border">
                      {overview.webhookEvents.length === 0 ? (
                        <tr>
                          <td colSpan={3} className="py-4 text-center text-muted">
                            {t.noWebhooksRecorded}
                          </td>
                        </tr>
                      ) : (
                        overview.webhookEvents.map((ev) => (
                          <tr key={ev.eventId}>
                            <td className="py-2 pr-3 font-mono">{ev.eventId}</td>
                            <td className="py-2 pr-3">{ev.eventType}</td>
                            <td className="py-2 font-mono">{ev.paymentId || "—"}</td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </section>
            </div>
          </div>
        )
      )}
    </main>
  );
}
