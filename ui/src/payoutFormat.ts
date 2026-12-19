import { desktopFormat, type Language } from "./ru";
import { formatXTZ, fieldText } from "./policyMath";
import { payoutLabels } from "./payoutLocales";
import type { State } from "./wire";
import type { PayoutState } from "./payoutTypes";

export type PayoutProps = {
  s: State;
  p: PayoutState;
  busy: boolean;
  send: (cmd: string, value?: string) => Promise<boolean>;
};

export function payoutFormat(lang: Language) {
  const { t, locale, count } = desktopFormat(lang);
  const l = payoutLabels(lang);
  function xtz(amount: string | number) {
    if (
      (typeof amount === "number" && !Number.isSafeInteger(amount)) ||
      !/^\d{1,19}$/.test(String(amount))
    )
      return "—";
    return formatXTZ(BigInt(amount), locale);
  }
  function rate(n: number) {
    return fieldText(n, 2, locale) + "%";
  }
  return { t, locale, count, l, xtz, rate };
}
