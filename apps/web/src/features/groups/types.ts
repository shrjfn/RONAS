/** Shapes the group endpoints return. Times are RFC3339 plus epoch milliseconds. */

export type CurriculumItem = { title: string; titleFa: string | null };

/** A row of `open` on `GET /api/v1/groups`. */
export type OpenGroup = {
  id: string;
  track: string;
  title: string;
  titleFa: string | null;
  description: string | null;
  descriptionFa: string | null;
  capacity: number;
  priceCents: number;
  currency: string;
  curriculum: CurriculumItem[];
  memberCount: number;
  facilitatorName: string;
  facilitatorNameFa: string | null;
  isMember: boolean;
  nextSessionAt: string | null;
};

/** A group as the facilitator or a member sees it. */
export type GroupView = {
  id: string;
  track: string;
  title: string;
  titleFa: string | null;
  description: string | null;
  descriptionFa: string | null;
  capacity: number;
  priceCents: number;
  currency: string;
  isOpen: boolean;
  curriculum: CurriculumItem[];
  createdAt: string;
};

export type GroupSession = {
  id: string;
  startsAt: string;
  startsAtMs: number;
  durationMin: number;
  status: string;
  videoRoomUrl: string | null;
};
