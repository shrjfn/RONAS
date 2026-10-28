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
  const src = isPersian ? "/logo-fa.svg" : "/logo-en.svg";
  const width = 1672;
  const height = 833;

  if (tone === "default") {
    // The source SVGs are multi-color, so tint them via a mask — the fill
    // tracks the theme's --brand token instead of a baked-in color.
    return (
      <span
        role="img"
        aria-label={alt}
        className={`inline-block bg-brand ${className}`.trim()}
        style={{
          aspectRatio: `${width} / ${height}`,
          maskImage: `url(${src})`,
          maskSize: "contain",
          maskRepeat: "no-repeat",
          maskPosition: "center",
          WebkitMaskImage: `url(${src})`,
          WebkitMaskSize: "contain",
          WebkitMaskRepeat: "no-repeat",
          WebkitMaskPosition: "center",
        }}
      />
    );
  }

  return (
    <Image
      src={src}
      alt={alt}
      width={width}
      height={height}
      priority={priority}
      unoptimized
      className={`brightness-0 invert ${className}`.trim()}
    />
  );
}
