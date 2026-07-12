import Image from "next/image";

type BrandLogoProps = {
  locale: string;
  alt: string;
  className?: string;
  priority?: boolean;
  tone?: "default" | "onDark";
};

export function BrandLogo({
  locale,
  alt,
  className = "",
  priority = false,
  tone = "default",
}: BrandLogoProps) {
  const isPersian = locale === "fa";
  const toneClass = tone === "onDark" ? "brightness-0 invert" : "";

  return (
    <Image
      src={isPersian ? "/logo-fa.svg" : "/logo-en.svg"}
      alt={alt}
      width={isPersian ? 539 : 612}
      height={isPersian ? 262 : 218}
      priority={priority}
      unoptimized
      className={`${toneClass} ${className}`.trim()}
    />
  );
}
