"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { useRouter } from "@/i18n/navigation";
import DailyIframe, { type DailyCall } from "@daily-co/daily-js";

export function VideoCall({ roomUrl, token }: { roomUrl: string; token: string }) {
  const t = useTranslations("Sessions");
  const router = useRouter();
  const containerRef = useRef<HTMLDivElement>(null);
  const callRef = useRef<DailyCall | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!containerRef.current || callRef.current) return;
    const frame = DailyIframe.createFrame(containerRef.current, {
      showLeaveButton: true,
      iframeStyle: { width: "100%", height: "100%", border: "0", borderRadius: "24px" },
    });
    callRef.current = frame;
    frame.on("left-meeting", () => router.push("/dashboard"));
    frame.on("error", () => setFailed(true));
    frame.join({ url: roomUrl, token }).catch(() => setFailed(true));
    return () => {
      frame.destroy();
      callRef.current = null;
    };
  }, [roomUrl, token, router]);

  return (
    <div className="h-[70dvh] w-full">
      {failed ? (
        <p role="alert" className="text-sm font-medium text-red-700">
          {t("joinError")}
        </p>
      ) : (
        <div ref={containerRef} className="h-full w-full overflow-hidden rounded-3xl bg-surface ring-1 ring-line" />
      )}
    </div>
  );
}
