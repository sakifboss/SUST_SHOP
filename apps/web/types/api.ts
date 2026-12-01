/** API response types (mirror services/api JSON, PLAN §7). Money is integer paisa. */

export interface ProductCard {
  id: number;
  slug: string;
  name: string;
  primary_image_url: string | null;
  regular_price_paisa: number;
  sale_price_paisa: number | null;
  discount_percent: number;
  in_stock: boolean;
  /** Only present when stock is at or below the low-stock threshold. */
  stock_quantity?: number;
}

export interface ProductImage {
  url: string;
  alt_text: string | null;
}

export interface CategoryRef {
  name: string;
  slug: string;
}

export interface ProductDetail extends ProductCard {
  sku: string | null;
  short_description: string | null;
  description: string | null;
  category: CategoryRef;
  images: ProductImage[];
  related: ProductCard[];
}

export interface Category {
  name: string;
  slug: string;
  description: string | null;
  image_url: string | null;
  children: Category[];
}

export interface CategoryDetail extends Category {
  parent: CategoryRef | null;
}

export type PaymentMethod = "BKASH" | "NAGAD";
export type AccountType = "PERSONAL" | "MERCHANT" | "AGENT";

export interface PaymentAccount {
  method: PaymentMethod;
  number: string;
  account_type: AccountType;
  instructions: string | null;
}

export interface Store {
  business_name: string;
  logo_url: string | null;
  contact_phone: string | null;
  whatsapp_number: string | null;
  address: string | null;
  delivery_charge_inside_dhaka_paisa: number;
  delivery_charge_outside_dhaka_paisa: number;
  payment_methods: PaymentAccount[];
  payment_window_hours: number;
  store_open: boolean;
  store_closed_message: string | null;
}

export type QuoteProblem = "UNAVAILABLE" | "OUT_OF_STOCK" | "INSUFFICIENT_STOCK";

export interface QuoteItem {
  product_id: number;
  slug: string | null;
  name: string | null;
  image_url: string | null;
  unit_price_paisa: number | null;
  regular_unit_price_paisa: number | null;
  quantity: number;
  line_total_paisa: number;
  problem: QuoteProblem | null;
  available_quantity?: number;
}

export interface Quote {
  items: QuoteItem[];
  subtotal_paisa: number;
  district: string | null;
  delivery_charge_paisa: number | null;
  total_paisa: number | null;
  has_problems: boolean;
  store_open: boolean;
}

export type ProductSort = "newest" | "price_asc" | "price_desc" | "best_selling";

export type OrderStatus =
  | "PENDING_PAYMENT"
  | "PAYMENT_SUBMITTED"
  | "PAYMENT_VERIFIED"
  | "CONFIRMED"
  | "PROCESSING"
  | "SHIPPED"
  | "DELIVERED"
  | "CANCELLED"
  | "PAYMENT_REJECTED";

export type PaymentStatus = "PENDING_VERIFICATION" | "VERIFIED" | "REJECTED";

export interface OrderItem {
  product_id: number;
  name: string;
  slug: string;
  image_url: string | null;
  unit_price_paisa: number;
  quantity: number;
  line_total_paisa: number;
}

/** POST /orders 201 response. tracking_token is only ever returned here. */
export interface OrderCreated {
  order_number: string;
  tracking_token: string;
  status: OrderStatus;
  subtotal_paisa: number;
  delivery_charge_paisa: number;
  total_paisa: number;
  payment_method: PaymentMethod;
  payment_account: PaymentAccount;
  payment_due_at: string;
  items: OrderItem[];
}

export interface PaymentSubmitted {
  order_number: string;
  order_status: OrderStatus;
  payment_status: PaymentStatus;
  transaction_id: string;
  amount_paisa: number;
  submitted_at: string;
}

export interface TrackingPayment {
  status: PaymentStatus;
  transaction_id: string;
  amount_paisa: number;
  submitted_at: string;
  rejection_reason: string | null;
}

/** GET /orders/track/{token} response (public view: masked phone, no notes or ids). */
export interface Tracking {
  order_number: string;
  status: OrderStatus;
  created_at: string;
  timeline: { status: OrderStatus; created_at: string }[];
  items: OrderItem[];
  subtotal_paisa: number;
  delivery_charge_paisa: number;
  total_paisa: number;
  customer_phone_masked: string;
  district: string;
  payment_method: PaymentMethod;
  payment: TrackingPayment | null;
  payment_account: PaymentAccount | null;
  payment_due_at: string;
}
