"use client";

import { useMemo } from "react";
import { useLocale } from "next-intl";
import { countryOptions } from "../countries";

/**
 * A licence country picker (audit F-40). Options are the ISO codes the API
 * accepts, named in the active locale and sorted for it. Works controlled
 * (`value` + `onChange`) or uncontrolled (`defaultValue`, read from the form).
 */
export function CountrySelect({
  name,
  placeholder,
  value,
  defaultValue,
  onChange,
  required,
  className,
  id,
}: Readonly<{
  name: string;
  placeholder: string;
  value?: string;
  defaultValue?: string;
  onChange?: (code: string) => void;
  required?: boolean;
  className?: string;
  id?: string;
}>) {
  const locale = useLocale();
  const options = useMemo(() => countryOptions(locale), [locale]);
  const controlled = value !== undefined;
  return (
    <select
      id={id}
      name={name}
      required={required}
      className={className}
      {...(controlled
        ? { value: value.toUpperCase(), onChange: (e) => onChange?.(e.target.value) }
        : { defaultValue: defaultValue?.toUpperCase() ?? "" })}
    >
      <option value="">{placeholder}</option>
      {options.map((o) => (
        <option key={o.code} value={o.code}>
          {o.name}
        </option>
      ))}
    </select>
  );
}
