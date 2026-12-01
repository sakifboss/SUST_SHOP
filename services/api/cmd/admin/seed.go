package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"strings"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/catalog"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/config"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/database"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
	"github.com/sakifboss/SUST_SHOP/services/api/internal/settings"
)

type seedCategory struct {
	Name, Description string
	Children          []string
}

// The 9 example categories from the original brief (+ a few sub-categories).
var seedCategories = []seedCategory{
	{"Food & Restaurant", "Ready meals, snacks and sweets", nil},
	{"Grocery", "Rice, oil, lentils, spices and more", []string{"Rice & Grains", "Oil & Spices"}},
	{"Fruits & Vegetables", "Fresh from local farms", []string{"Fresh Fruits", "Vegetables"}},
	{"Fashion", "Clothing for men and women", []string{"Men", "Women"}},
	{"Electronics", "Phones, accessories and gadgets", nil},
	{"Beauty & Cosmetics", "Skin care, hair care and makeup", nil},
	{"Home & Lifestyle", "Kitchen, decor and household", nil},
	{"Daily Essentials", "Soap, detergent, tissue and more", nil},
	{"Other Products", "Everything else", nil},
}

type seedProduct struct {
	Category, Name, Label, Short string
	Regular                      int64 // taka
	Sale                         int64 // taka, 0 = none
	Stock                        int
	Featured                     bool
}

var seedProducts = []seedProduct{
	{"Food & Restaurant", "Chicken Biryani (Full)", "BIRYANI", "Old Dhaka style kacchi with potato and egg", 350, 320, 25, true},
	{"Food & Restaurant", "Mishti Doi 500g", "DOI", "Bogura style sweet yoghurt", 180, 0, 3, false},
	{"Food & Restaurant", "চানাচুর ৩০০ গ্রাম", "CHANACHUR", "Crunchy spicy snack mix", 90, 0, 40, false},
	{"Rice & Grains", "Miniket Rice 5kg", "RICE", "Premium polished miniket rice", 450, 420, 60, true},
	{"Rice & Grains", "Chinigura Aromatic Rice 1kg", "CHINIGURA", "Fragrant rice for polao", 160, 0, 30, false},
	{"Rice & Grains", "মসুর ডাল ১ কেজি", "DAL", "Deshi red lentils", 140, 125, 0, false},
	{"Oil & Spices", "Soybean Oil 5L", "OIL 5L", "Fortified soybean oil", 850, 0, 4, true},
	{"Oil & Spices", "Mustard Oil 1L", "MUSTARD", "Cold pressed mustard oil", 280, 260, 18, false},
	{"Oil & Spices", "Turmeric Powder 200g", "HOLUD", "Pure turmeric powder", 75, 0, 50, false},
	{"Fresh Fruits", "Himsagar Mango 1kg", "MANGO", "Seasonal mangoes from Rajshahi", 160, 140, 35, true},
	{"Fresh Fruits", "Sagor Banana (12 pcs)", "BANANA", "Ripe sagor kola", 120, 0, 2, false},
	{"Fresh Fruits", "Green Apple 1kg", "APPLE", "Imported green apples", 320, 0, 0, false},
	{"Vegetables", "Potato 2kg", "POTATO", "Fresh deshi potatoes", 90, 0, 80, false},
	{"Vegetables", "পেঁয়াজ ১ কেজি", "ONION", "Local red onion", 110, 95, 45, false},
	{"Men", "Cotton Panjabi", "PANJABI", "Eid collection, breathable cotton", 1800, 1450, 12, true},
	{"Men", "Formal Shirt Slim Fit", "SHIRT", "Wrinkle free office shirt", 1200, 0, 5, false},
	{"Women", "Jamdani Saree", "SAREE", "Handwoven Dhakai jamdani", 6500, 5900, 3, true},
	{"Women", "Three Piece (Lawn)", "3 PIECE", "Printed lawn three piece", 2200, 0, 20, false},
	{"Electronics", "Wireless Earbuds", "EARBUDS", "Bluetooth 5.3, 24h battery", 2500, 1990, 15, true},
	{"Electronics", "20W Fast Charger", "CHARGER", "USB-C PD fast charger", 950, 0, 25, false},
	{"Electronics", "Power Bank 10000mAh", "POWERBANK", "Slim power bank with 2 ports", 1600, 1400, 0, false},
	{"Beauty & Cosmetics", "Aloe Vera Face Wash", "FACEWASH", "Gentle daily face wash", 380, 340, 30, false},
	{"Beauty & Cosmetics", "Coconut Hair Oil 200ml", "HAIR OIL", "Pure coconut oil", 210, 0, 4, false},
	{"Home & Lifestyle", "Non-stick Fry Pan 24cm", "FRY PAN", "Induction friendly", 1350, 1150, 10, true},
	{"Home & Lifestyle", "Bed Sheet Set (King)", "BEDSHEET", "Cotton bed sheet with 2 pillow covers", 1900, 0, 8, false},
	{"Daily Essentials", "Detergent Powder 1kg", "DETERGENT", "Bright wash detergent", 160, 0, 70, false},
	{"Daily Essentials", "Toilet Tissue (6 rolls)", "TISSUE", "Soft 2-ply tissue", 220, 199, 50, false},
	{"Daily Essentials", "সাবান (৪টি)", "SOAP", "Beauty soap pack of four", 240, 0, 1, false},
	{"Other Products", "Notebook Pack (5 pcs)", "NOTEBOOK", "Ruled notebooks, 120 pages", 300, 0, 40, false},
	{"Other Products", "Umbrella (Large)", "UMBRELLA", "Windproof monsoon umbrella", 650, 590, 14, false},
}

// placeholderPNG draws a soft coloured square with a big label (ASCII only).
func placeholderPNG(label string) ([]byte, error) {
	h := fnv.New32a()
	h.Write([]byte(label))
	sum := h.Sum32()
	palette := []color.RGBA{
		{0xFD, 0xE6, 0xD8, 0xFF}, {0xDF, 0xF1, 0xE4, 0xFF}, {0xDD, 0xEA, 0xFB, 0xFF}, {0xF6, 0xE3, 0xF5, 0xFF},
		{0xFF, 0xF4, 0xCC, 0xFF}, {0xE3, 0xF4, 0xF4, 0xFF}, {0xEC, 0xE6, 0xFA, 0xFF}, {0xF3, 0xEC, 0xE0, 0xFF},
	}
	bg := palette[sum%uint32(len(palette))]
	ink := color.RGBA{bg.R / 3, bg.G / 3, bg.B / 3, 0xFF}

	const size = 600
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	// Render the label small with the built-in bitmap font, then scale it up.
	face := basicfont.Face7x13
	label = strings.ToUpper(label)
	w := font.MeasureString(face, label).Ceil() + 4
	small := image.NewRGBA(image.Rect(0, 0, w, 16))
	d := &font.Drawer{Dst: small, Src: &image.Uniform{ink}, Face: face, Dot: fixed.P(2, 12)}
	d.DrawString(label)
	scale := (size - 80) / w
	if scale > 8 {
		scale = 8
	}
	if scale < 1 {
		scale = 1
	}
	dw, dh := w*scale, 16*scale
	dst := image.Rect((size-dw)/2, (size-dh)/2, (size+dw)/2, (size+dh)/2)
	draw.NearestNeighbor.Scale(img, dst, small, small.Bounds(), draw.Over, nil)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func ptr[T any](v T) *T { return &v }

func runSeed(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.IsProduction() {
		return errors.New("seed refuses to run when APP_ENV=production")
	}
	pool, err := database.Connect(ctx, cfg.DatabaseURL, nil)
	if err != nil {
		return err
	}
	defer pool.Close()

	var existing int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM categories`).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return errors.New("the catalog is not empty; seed only runs on a fresh database (make clean && make up)")
	}

	store, err := storage.NewLocal(cfg.StorageDir)
	if err != nil {
		return err
	}
	cat := catalog.NewService(pool, store)
	st := settings.NewService(pool, store)

	_, err = st.Update(ctx, settings.UpdateRequest{
		BusinessName:                    "BD Shop",
		ContactPhone:                    ptr("01712345678"),
		WhatsAppNumber:                  ptr("01712345678"),
		Address:                         ptr("House 12, Road 5, Dhanmondi, Dhaka 1205"),
		DeliveryChargeInsideDhakaPaisa:  ptr(int64(6000)),
		DeliveryChargeOutsideDhakaPaisa: ptr(int64(12000)),
		BkashEnabled:                    true,
		BkashNumber:                     ptr("01812345678"),
		BkashAccountType:                ptr("PERSONAL"),
		NagadEnabled:                    true,
		NagadNumber:                     ptr("01912345678"),
		NagadAccountType:                ptr("MERCHANT"),
		PaymentInstructions:             ptr("Send the exact total. Use your order number as the reference. We confirm your order after checking the payment."),
		PaymentWindowHours:              24,
		StoreOpen:                       true,
	})
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	ids := map[string]int64{}
	for i, c := range seedCategories {
		created, err := cat.CreateCategory(ctx, catalog.CategoryRequest{Name: c.Name, Description: ptr(c.Description), SortOrder: i})
		if err != nil {
			return fmt.Errorf("category %s: %w", c.Name, err)
		}
		ids[c.Name] = created.ID
		if err := seedImage(c.Name, func(img *storage.ValidatedImage) error {
			_, err := cat.SetCategoryImage(ctx, created.ID, img)
			return err
		}); err != nil {
			return err
		}
		for j, child := range c.Children {
			ch, err := cat.CreateCategory(ctx, catalog.CategoryRequest{Name: child, ParentID: &created.ID, SortOrder: j})
			if err != nil {
				return fmt.Errorf("category %s: %w", child, err)
			}
			ids[child] = ch.ID
		}
	}

	for _, p := range seedProducts {
		req := catalog.ProductRequest{
			CategoryID: ids[p.Category], Name: p.Name, ShortDescription: ptr(p.Short),
			Description:       ptr(p.Short + ".\n\nDelivered across Bangladesh. Pay with bKash or Nagad."),
			RegularPricePaisa: p.Regular * 100, StockQuantity: ptr(p.Stock), IsFeatured: ptr(p.Featured),
		}
		if p.Sale > 0 {
			req.SalePricePaisa = ptr(p.Sale * 100)
		}
		created, err := cat.CreateProduct(ctx, req)
		if err != nil {
			return fmt.Errorf("product %s: %w", p.Name, err)
		}
		if err := seedImage(p.Label, func(img *storage.ValidatedImage) error {
			_, err := cat.AddImages(ctx, created.ID, []*storage.ValidatedImage{img}, ptr(p.Name))
			return err
		}); err != nil {
			return err
		}
	}
	fmt.Printf("seeded %d categories and %d products\n", len(ids), len(seedProducts))
	return nil
}

func seedImage(label string, save func(*storage.ValidatedImage) error) error {
	data, err := placeholderPNG(label)
	if err != nil {
		return err
	}
	img, err := storage.ValidateImage(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("placeholder %s: %w", label, err)
	}
	if err := save(img); err != nil {
		return fmt.Errorf("image %s: %w", label, err)
	}
	return nil
}
