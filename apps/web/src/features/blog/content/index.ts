import type { Post } from "./types";

import { post as homesickness } from "./posts/homesickness-without-translation";
import { post as familyTherapy } from "./posts/talking-to-your-family-about-therapy";
import { post as firstSession } from "./posts/what-happens-in-a-first-session";
import { post as twoCalendars } from "./posts/two-calendars-one-year";
import { post as newsHabit } from "./posts/the-3am-news-habit";
import { post as matching } from "./posts/how-matching-actually-works";

/**
 * Every published post. Order here is irrelevant — `listPosts` sorts by date —
 * so new posts can be appended without thinking about position.
 */
export const POSTS: Post[] = [
  homesickness,
  familyTherapy,
  firstSession,
  twoCalendars,
  newsHabit,
  matching,
];

export * from "./types";
