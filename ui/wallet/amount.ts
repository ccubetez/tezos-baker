// В форме вводится XTZ, в кошелёк уходит целое число микротезов.
export function mutez(input: string): string {
  const s = input.trim().replace(",", ".");
  if (!/^(?:0|[1-9][0-9]{0,9})(?:[.][0-9]{1,6})?$/.test(s)) return "";
  const [integer, fraction = ""] = s.split(".");
  const n = BigInt(integer) * 1000000n + BigInt(fraction.padEnd(6, "0"));
  return n > 0n && n <= BigInt(Number.MAX_SAFE_INTEGER) ? String(n) : "";
}
export function xtz(amount: string, language = "ru"): string {
  if (!/^[0-9]{1,19}$/.test(amount)) return "—";
  const s = amount.padStart(7, "0");
  const tail = s.slice(-6).replace(/0+$/, "");
  return (
    BigInt(s.slice(0, -6)).toLocaleString(language) +
    (tail ? (language === "en" || language === "ja" ? "." : ",") + tail : "") +
    " XTZ"
  );
}
