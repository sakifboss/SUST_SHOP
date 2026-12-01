import type { AccountType, OrderItem, OrderStatus, PaymentMethod, PaymentStatus } from "./api";

export interface AdminUser {
  id: number;
  email: string;
  username: string;
  full_name: string;
  role: "OWNER" | "STAFF";
}

export interface AdminSession {
  admin: AdminUser;
  csrf_token: string;
}

export interface DashboardStats {
  total_orders: number;
  total_sales_paisa: number;
  revenue_paisa: number;
  pending_orders: number;
  pending_payment_verifications: number;
  completed_orders: number;
  total_products: number;
  low_stock_products: number;
}

export interface AdminCategory {
  id: number;
  parent_id: number | null;
  name: string;
  slug: string;
  description: string | null;
  image_url: string | null;
  sort_order: number;
  is_active: boolean;
  product_count: number;
  children_count: number;
  created_at: string;
  updated_at: string;
}

export interface AdminProduct {
  id: number;
  name: string;
  slug: string;
  sku: string | null;
  category: { id: number; name: string };
  regular_price_paisa: number;
  sale_price_paisa: number | null;
  stock_quantity: number;
  low_stock_threshold: number;
  is_low_stock: boolean;
  is_active: boolean;
  is_featured: boolean;
  is_archived: boolean;
  primary_image_url: string | null;
  created_at: string;
  updated_at: string;
}

export interface AdminImage {
  id: number;
  url: string;
  alt_text: string | null;
  sort_order: number;
}

export interface AdminProductDetail extends AdminProduct {
  short_description: string | null;
  description: string | null;
  images: AdminImage[];
}

export interface StockMovement {
  id: number;
  movement_type: "INITIAL_STOCK" | "MANUAL_ADJUSTMENT" | "ORDER_RESERVED" | "ORDER_RELEASED";
  quantity_change: number;
  stock_after: number;
  note: string | null;
  order_number: string | null;
  admin_name: string | null;
  created_at: string;
}

export interface AdminOrderRow {
  id: number;
  order_number: string;
  status: OrderStatus;
  customer_name: string;
  customer_phone: string;
  district: string;
  total_paisa: number;
  payment_method: PaymentMethod;
  payment_status: PaymentStatus | null;
  item_count: number;
  created_at: string;
}

export interface AdminOrderPayment {
  id: number;
  method: PaymentMethod;
  status: PaymentStatus;
  transaction_id: string;
  sender_phone: string;
  amount_paisa: number;
  has_screenshot: boolean;
  rejection_reason: string | null;
  reviewed_at: string | null;
  reviewer_name: string | null;
  created_at: string;
}

export interface AdminOrderEvent {
  from_status: OrderStatus | null;
  to_status: OrderStatus;
  actor_type: "CUSTOMER" | "ADMIN" | "SYSTEM";
  admin_name: string | null;
  note: string | null;
  created_at: string;
}

export interface AdminOrder {
  id: number;
  order_number: string;
  status: OrderStatus;
  payment_method: PaymentMethod;
  customer_name: string;
  customer_phone: string;
  shipping_address: string;
  district: string;
  area: string | null;
  customer_note: string | null;
  subtotal_paisa: number;
  delivery_charge_paisa: number;
  total_paisa: number;
  payment_due_at: string;
  stock_released: boolean;
  cancelled_at: string | null;
  cancellation_reason: string | null;
  created_at: string;
  updated_at: string;
  items: OrderItem[];
  payments: AdminOrderPayment[];
  timeline: AdminOrderEvent[];
  next_statuses: OrderStatus[];
}

export interface AdminPayment {
  id: number;
  order_id: number;
  order_number: string;
  order_status: OrderStatus;
  order_total_paisa: number;
  customer_name: string;
  customer_phone: string;
  method: PaymentMethod;
  transaction_id: string;
  sender_phone: string;
  amount_paisa: number;
  amount_matches: boolean;
  status: PaymentStatus;
  has_screenshot: boolean;
  screenshot_url: string | null;
  rejection_reason: string | null;
  admin_note: string | null;
  reviewed_at: string | null;
  reviewer_name: string | null;
  created_at: string;
}

export interface AdminSettings {
  business_name: string;
  logo_url: string | null;
  contact_phone: string | null;
  whatsapp_number: string | null;
  address: string | null;
  delivery_charge_inside_dhaka_paisa: number;
  delivery_charge_outside_dhaka_paisa: number;
  bkash_enabled: boolean;
  bkash_number: string | null;
  bkash_account_type: AccountType | null;
  nagad_enabled: boolean;
  nagad_number: string | null;
  nagad_account_type: AccountType | null;
  payment_instructions: string | null;
  payment_window_hours: number;
  store_open: boolean;
  store_closed_message: string | null;
  updated_at: string;
}

export interface SalesBucket {
  period_start: string;
  orders: number;
  sales_paisa: number;
  revenue_paisa: number;
}

export interface SalesReport {
  period: "day" | "week" | "month";
  from: string;
  to: string;
  buckets: SalesBucket[];
  total_orders: number;
  total_sales_paisa: number;
  total_revenue_paisa: number;
}

export interface TopProduct {
  product_id: number;
  name: string;
  quantity_sold: number;
  sales_paisa: number;
  orders: number;
}
