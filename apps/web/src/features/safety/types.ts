export type SafetyOutcome =
  | "contacted_safe"
  | "referred_emergency"
  | "no_risk_found"
  | "unreachable"
  | "duplicate";

/** One row of `GET /api/v1/admin/safety`. It never carries the flagged text. */
export type SafetyFollowUp = {
  id: string;
  reference: string;
  source: "intake" | "message" | "report";
  status: "open" | "closed";
  clientName: string;
  clientEmail: string;
  ownerName: string | null;
  outcome: SafetyOutcome | null;
  dueAt: string;
  overdue: boolean;
  createdAt: string;
  closedAt: string | null;
};
