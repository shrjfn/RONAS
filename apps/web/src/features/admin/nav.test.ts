import { describe, expect, it } from "vitest";
import { isActive } from "./nav-match";

describe("admin navigation matching", () => {
  it("keeps the cockpit root active only on its own path", () => {
    const cockpit = { href: "/admin", exact: true };
    expect(isActive(cockpit, "/admin")).toBe(true);
    expect(isActive(cockpit, "/admin/vetting")).toBe(false);
  });

  it("keeps a module active on its nested pages, but not on a sibling that shares a prefix", () => {
    const inbox = { href: "/admin/inbox" };
    expect(isActive(inbox, "/admin/inbox")).toBe(true);
    expect(isActive(inbox, "/admin/inbox/9f1c")).toBe(true);
    expect(isActive(inbox, "/admin/inbox-archive")).toBe(false);
  });

  it("never marks a public-site link active inside the admin area", () => {
    const landing = { href: "/", external: true };
    expect(isActive(landing, "/admin")).toBe(false);
    expect(isActive(landing, "/")).toBe(true);
  });
});
