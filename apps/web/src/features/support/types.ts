import type { ReportCategory, ReportStatus } from "./constants";

export type ClientReport = {
  id: string;
  category: ReportCategory;
  subject: string;
  body: string;
  status: ReportStatus;
  crisisFlagged: boolean;
  createdAt: Date;
};

/** A report as `GET /api/v1/reports` returns it (RFC3339 time). */
export type ReportRow = Omit<ClientReport, "createdAt"> & { createdAt: string };
