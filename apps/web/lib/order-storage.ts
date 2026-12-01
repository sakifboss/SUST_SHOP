import type { OrderCreated } from "@/types/api";

/** The last order placed on this device (shown on /order/success, survives a reload). */
export interface LastOrder extends OrderCreated {
  customer_name: string;
  created_at: string;
}

export interface RecentOrder {
  order_number: string;
  token: string;
  created_at: string;
}

const LAST_KEY = "bdshop-last-order";
const RECENT_KEY = "bdshop-recent-orders";
const MAX_RECENT = 10;

function read<T>(key: string): T | null {
  try {
    const raw = window.localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : null;
  } catch {
    return null;
  }
}

function write(key: string, value: unknown): void {
  try {
    window.localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Storage full or blocked: the tracking link shown on screen still works.
  }
}

export function saveOrder(order: LastOrder): void {
  write(LAST_KEY, order);
  const recent = getRecentOrders().filter((r) => r.order_number !== order.order_number);
  recent.unshift({ order_number: order.order_number, token: order.tracking_token, created_at: order.created_at });
  write(RECENT_KEY, recent.slice(0, MAX_RECENT));
}

export function getLastOrder(): LastOrder | null {
  return read<LastOrder>(LAST_KEY);
}

export function getRecentOrders(): RecentOrder[] {
  const list = read<RecentOrder[]>(RECENT_KEY);
  return Array.isArray(list) ? list : [];
}

export function trackingPath(token: string): string {
  return `/order/track/${token}`;
}
