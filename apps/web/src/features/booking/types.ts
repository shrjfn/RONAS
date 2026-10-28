/** Shapes the booking endpoints return. Times are RFC3339 plus epoch milliseconds. */

export type ClientBooking = {
  id: string;
  startsAt: string;
  startsAtMs: number;
  durationMin: number;
  status: string;
  priceCents: number;
  currency: string;
  paymentStatus: string;
  isIntroSession: boolean;
  counterpartName: string;
  counterpartNameFa: string | null;
};

export type TherapistBooking = {
  id: string;
  startsAt: string;
  startsAtMs: number;
  durationMin: number;
  status: string;
  priceCents: number;
  currency: string;
  isIntroSession: boolean;
  counterpartName: string;
};

export type HistoryBooking = {
  id: string;
  startsAt: string;
  startsAtMs: number;
  therapistName: string;
};

export type BookingDetail = {
  id: string;
  clientId: string;
  therapistId: string;
  startsAt: string;
  startsAtMs: number;
  durationMin: number;
  format: string;
  status: string;
  priceCents: number;
  currency: string;
  isIntroSession: boolean;
  videoRoomUrl: string | null;
  paymentStatus: string;
  giftCreditCents: number;
  platformFeeCents: number;
  therapistPayoutCents: number;
  lateCancelled: boolean;
  packageId: string | null;
  subscriptionId: string | null;
};

/** The approved therapist a client is booking with (`GET /therapists/{id}/slots`). */
export type BookableTherapist = {
  id: string;
  name: string;
  nameFa: string | null;
  headline: string | null;
  timezone: string;
  sessionPriceCents: number;
  currency: string;
  cancellationWindowHours: number;
};

export type RecurringOccurrence = { startsAtMs: number; available: boolean };

export type TherapistAvailability = {
  timezone: string;
  cancellationWindowHours: number;
  windows: { weekday: number; startMinute: number; endMinute: number }[];
  timeOff: { id: string; startDate: string; endDate: string; note: string | null }[];
  busyBlocks: {
    id: string;
    date: string;
    startMinute: number;
    endMinute: number;
    reason: "own_client" | "other_clinic" | "other";
    note: string | null;
  }[];
};

export type TherapistEarnings = {
  deliveredCents: number;
  upcomingCents: number;
  currency: string;
};

/** A list item as `BookingList` renders it. */
export function toListItem(b: ClientBooking | TherapistBooking) {
  return {
    id: b.id,
    startsAt: new Date(b.startsAtMs),
    durationMin: b.durationMin,
    status: b.status,
    counterpartName: b.counterpartName,
    counterpartNameFa: "counterpartNameFa" in b ? b.counterpartNameFa : null,
    paymentStatus: "paymentStatus" in b ? b.paymentStatus : undefined,
    isIntroSession: b.isIntroSession,
  };
}
