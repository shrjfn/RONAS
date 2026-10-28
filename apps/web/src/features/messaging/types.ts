/** Shapes the messaging endpoints return. Timestamps are RFC3339 strings. */
export type ThreadMessage = {
  id: string;
  senderRole: "client" | "care_team";
  body: string;
  crisisFlagged: boolean;
  createdAt: string;
};

/** One row of `GET /api/v1/admin/threads`. */
export type CareThread = {
  id: string;
  lastMessageAt: string | null;
  clientName: string;
};
