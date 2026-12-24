import { apiFetch } from "@/lib/api/client";
import type { ApiSuccessEnvelope } from "@/lib/api/types";

export interface PublicPaymentConfig {
  midtrans_enabled: boolean;
  midtrans_env: "sandbox" | "production" | string;
  snap_js_url: string;
  client_key: string;
}

export interface MidtransCheckoutResult {
  payment_id: string;
  provider_order_id: string;
  amount: number;
  currency: string;
  snap_token: string;
  snap_redirect_url: string;
  client_key: string;
  snap_js_url: string;
  expires_at: string;
}

export interface MidtransSyncResult {
  status: string;
  provider_status: string;
  payment_type?: string;
  order_id?: string;
}

export async function getPublicPaymentConfig(): Promise<PublicPaymentConfig> {
  const res = await apiFetch<ApiSuccessEnvelope<PublicPaymentConfig>>(
    "/api/v1/public/payments/config",
  );
  return res.data.data;
}

export async function createMidtransCheckout(
  registrationId: string,
): Promise<MidtransCheckoutResult> {
  const res = await apiFetch<ApiSuccessEnvelope<MidtransCheckoutResult>>(
    `/api/v1/registrations/${registrationId}/midtrans/checkout`,
    { method: "POST" },
  );
  return res.data.data;
}

export async function syncMidtransPayment(
  registrationId: string,
): Promise<MidtransSyncResult> {
  const res = await apiFetch<ApiSuccessEnvelope<MidtransSyncResult>>(
    `/api/v1/registrations/${registrationId}/midtrans/sync`,
    { method: "POST" },
  );
  return res.data.data;
}

export async function refundTournamentPayment(
  orgId: string,
  tournamentId: string,
  paymentId: string,
  input: { amount?: number; reason: string },
): Promise<Record<string, unknown>> {
  const res = await apiFetch<ApiSuccessEnvelope<Record<string, unknown>>>(
    `/api/v1/organizations/${orgId}/tournaments/${tournamentId}/payments/${paymentId}/refund`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
  return res.data.data;
}

export function isMidtransOnlineRefundable(paymentType?: string): boolean {
  if (!paymentType) return false;
  return [
    "credit_card",
    "gopay",
    "shopeepay",
    "dana",
    "ovo",
    "qris",
    "kredivo",
    "akulaku",
  ].includes(paymentType.toLowerCase());
}
