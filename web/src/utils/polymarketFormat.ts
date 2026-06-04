export function formatPolymarketCents(price?: number | null): string {
  if (typeof price !== "number" || price <= 0) {
    return "-";
  }
  const cents = price * 100;
  const digits = cents < 10 && !Number.isInteger(cents) ? 1 : 0;
  return `${cents.toFixed(digits)}¢`;
}

export function formatCoefficient(price?: number | null): string {
  if (typeof price !== "number" || price <= 0) {
    return "x-";
  }
  return `x${(1 / price).toFixed(2)}`;
}

export function formatPolymarketOutcome(direction: string, price?: number | null): string {
  return `${direction} ${formatPolymarketCents(price)}`;
}

export function formatPaperWinProfit(price?: number | null, amount = 1): string {
  if (typeof price !== "number" || price <= 0 || amount <= 0) {
    return "-";
  }
  const profit = amount / price - amount;
  return profit >= 0 ? `+$${profit.toFixed(2)}` : `-$${Math.abs(profit).toFixed(2)}`;
}
