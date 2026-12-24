package queries

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/pkg/litepay"
)

func TestCart_AddUpdateListAndFetch(t *testing.T) {
	db, ctx := bootstrap(t)

	cart := &models.Cart{
		Core:          models.Core{ID: "cart-1"},
		Email:         "buyer@example.com",
		AmountTotal:   123,
		Currency:      "USD",
		PaymentStatus: litepay.UNPAID,
		PaymentSystem: "dummy",
		Cart: []models.CartProduct{
			{ProductID: "p1", Quantity: 1},
		},
	}
	if err := db.AddCart(ctx, cart); err != nil {
		t.Fatalf("AddCart: %v", err)
	}

	got, err := db.Cart(ctx, "cart-1")
	if err != nil {
		t.Fatalf("Cart: %v", err)
	}
	if got.Email != "buyer@example.com" || got.AmountTotal != 123 {
		t.Errorf("unexpected cart: %+v", got)
	}
	if len(got.Cart) != 1 || got.Cart[0].ProductID != "p1" {
		t.Errorf("cart products not deserialised: %+v", got.Cart)
	}

	carts, total, err := db.Carts(ctx, 10, 0)
	if err != nil {
		t.Fatalf("Carts: %v", err)
	}
	if total == 0 || len(carts) == 0 {
		t.Error("expected at least one cart in list")
	}

	cart.PaymentID = "pay-42"
	cart.PaymentStatus = litepay.PAID
	if err := db.UpdateCart(ctx, cart); err != nil {
		t.Fatalf("UpdateCart: %v", err)
	}

	got, _ = db.Cart(ctx, "cart-1")
	if got.PaymentID != "pay-42" || got.PaymentStatus != litepay.PAID {
		t.Errorf("UpdateCart did not persist: %+v", got)
	}
}

func TestCart_NotFound(t *testing.T) {
	db, ctx := bootstrap(t)
	if _, err := db.Cart(ctx, "unknown-cart"); err == nil {
		t.Error("expected error for unknown cart")
	}
}

func TestCartLetterPayment(t *testing.T) {
	db, ctx := bootstrap(t)

	// The letter template must be a valid Letter JSON or the Unmarshal fails.
	tpl, _ := json.Marshal(models.Letter{
		Subject: "Pay please",
		Text:    "Follow {Payment_URL}",
	})
	if err := db.UpdateSettingByKey(ctx, &models.SettingName{
		Key:   "mail_letter_payment",
		Value: string(tpl),
	}); err != nil {
		t.Fatalf("seed template: %v", err)
	}
	if err := db.UpdateSettingByKey(ctx, &models.SettingName{
		Key:   "site_name",
		Value: "Litecart",
	}); err != nil {
		t.Fatalf("seed site name: %v", err)
	}

	mail, err := db.CartLetterPayment(ctx, "buyer@example.com", "1.00 USD", "https://pay.example/abc")
	if err != nil {
		t.Fatalf("CartLetterPayment: %v", err)
	}
	if mail.To != "buyer@example.com" {
		t.Errorf("unexpected To: %s", mail.To)
	}
	if mail.Data["Payment_URL"] != "https://pay.example/abc" {
		t.Errorf("Payment_URL missing: %+v", mail.Data)
	}
	if mail.Data["Site_Name"] != "Litecart" {
		t.Errorf("Site_Name missing: %+v", mail.Data)
	}
}

func TestCartLetterPurchase_CartNotFound(t *testing.T) {
	db, ctx := bootstrap(t)
	if _, err := db.CartLetterPurchase(ctx, "missing-cart"); err == nil {
		t.Error("expected error for missing cart")
	}
}

func TestCartLetterPurchase_HappyPath_DataType(t *testing.T) {
	db, ctx := bootstrap(t)

	p, err := db.AddProduct(ctx, validProductInput())
	if err != nil {
		t.Fatalf("AddProduct: %v", err)
	}
	if _, err := db.AddDigitalData(ctx, p.ID, "SECRET-1"); err != nil {
		t.Fatalf("AddDigitalData: %v", err)
	}

	cart := &models.Cart{
		Core:          models.Core{ID: "cart-p1"},
		Email:         "buyer@example.com",
		Currency:      "USD",
		AmountTotal:   1000,
		PaymentStatus: litepay.PAID,
		PaymentSystem: "dummy",
		Cart:          []models.CartProduct{{ProductID: p.ID, Quantity: 1}},
	}
	if err := db.AddCart(ctx, cart); err != nil {
		t.Fatalf("AddCart: %v", err)
	}

	tpl, _ := json.Marshal(models.Letter{Subject: "Your order", Text: "{Purchases}"})
	if err := db.UpdateSettingByKey(ctx, &models.SettingName{
		Key:   "mail_letter_purchase",
		Value: string(tpl),
	}); err != nil {
		t.Fatalf("seed template: %v", err)
	}
	if err := db.UpdateSettingByKey(ctx, &models.SettingName{
		Key:   "email",
		Value: "admin@example.com",
	}); err != nil {
		t.Fatalf("seed email: %v", err)
	}

	mail, err := db.CartLetterPurchase(ctx, "cart-p1")
	if err != nil {
		t.Fatalf("CartLetterPurchase: %v", err)
	}
	if mail.To != "buyer@example.com" {
		t.Errorf("unexpected To: %s", mail.To)
	}
	if mail.Data["Admin_Email"] != "admin@example.com" {
		t.Errorf("Admin_Email missing: %+v", mail.Data)
	}
	if mail.Data["Purchases"] == "" {
		t.Errorf("Purchases empty: %+v", mail.Data)
	}
}

func TestCartLetterPurchase_HappyPath_FileType(t *testing.T) {
	db, ctx := bootstrap(t)

	p, err := db.AddProduct(ctx, func() *models.Product {
		in := validProductInput()
		in.Digital = models.Digital{Type: "file"}
		return in
	}())
	if err != nil {
		t.Fatalf("AddProduct: %v", err)
	}
	file1, err := db.AddDigitalFile(ctx, p.ID, "uuid-1", "pdf", "manual.pdf")
	if err != nil {
		t.Fatalf("AddDigitalFile: %v", err)
	}
	if _, err := db.AddDigitalFile(ctx, p.ID, "uuid-2", "zip", "assets.zip"); err != nil {
		t.Fatalf("AddDigitalFile: %v", err)
	}

	cart := &models.Cart{
		Core:          models.Core{ID: "cart-f1"},
		Email:         "buyer@example.com",
		Currency:      "USD",
		AmountTotal:   1000,
		PaymentStatus: litepay.PAID,
		PaymentSystem: "dummy",
		Cart:          []models.CartProduct{{ProductID: p.ID, Quantity: 1}},
	}
	if err := db.AddCart(ctx, cart); err != nil {
		t.Fatalf("AddCart: %v", err)
	}

	tpl, _ := json.Marshal(models.Letter{Subject: "Your order", Text: "{Purchases}"})
	if err := db.UpdateSettingByKey(ctx, &models.SettingName{
		Key:   "mail_letter_purchase",
		Value: string(tpl),
	}); err != nil {
		t.Fatalf("seed template: %v", err)
	}
	if err := db.UpdateSettingByKey(ctx, &models.SettingName{
		Key:   "email",
		Value: "admin@example.com",
	}); err != nil {
		t.Fatalf("seed email: %v", err)
	}

	mail, err := db.CartLetterPurchase(ctx, "cart-f1")
	if err != nil {
		t.Fatalf("CartLetterPurchase: %v", err)
	}

	if len(mail.Files) != 2 {
		t.Fatalf("expected 2 attached files, got %d", len(mail.Files))
	}
	if mail.Files[0].ID != file1.ID || mail.Files[0].OrigName != "manual.pdf" {
		t.Errorf("unexpected first file: %+v", mail.Files[0])
	}
	if !strings.Contains(mail.Data["Purchases"], "manual.pdf") {
		t.Errorf("Purchases should list file names, got: %q", mail.Data["Purchases"])
	}
}

func TestValidateCartItems_Success(t *testing.T) {
	db, ctx := bootstrap(t)

	// Create test product
	//
	// The stock is really stock and the test is about a cart that passes every
	// check, so the product is a licence-key one: an order of five is a check a
	// file product can no longer reach — see orderableQuantity.
	product := &models.Product{
		Core:     models.Core{ID: "test-prod-1"},
		Name:     "Test Product",
		Amount:   2999,
		Quantity: 10,
		Active:   true,
		Slug:     "test-product",
		Digital:  models.Digital{Type: models.DigitalData},
	}
	if _, err := db.AddProduct(ctx, product); err != nil {
		t.Fatalf("AddProduct failed: %v", err)
	}

	// AddProduct stores the stock and the active flag with the row, so there
	// is nothing left to patch in afterwards.

	// Verify product is queryable
	testList, err := db.ListProducts(ctx, false, 0, 0, "", "", nil, "", models.CartProduct{ProductID: product.ID, Quantity: 1})
	if err != nil {
		t.Fatalf("ListProducts verification failed: %v", err)
	}
	if len(testList.Products) == 0 {
		t.Fatalf("Product not found in public listing after activation")
	}

	// Validate with available quantity
	cartProducts := []models.CartProduct{
		{ProductID: product.ID, Quantity: 5},
	}

	result, err := ValidateCartItems(ctx, db, cartProducts, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	if !result.Valid {
		t.Errorf("Expected valid result, got invalid with errors: %v", result.Errors)
	}

	if len(result.Errors) != 0 {
		t.Errorf("Expected 0 errors, got: %d", len(result.Errors))
	}
}

func TestValidateCartItems_QuantityUnavailable(t *testing.T) {
	db, ctx := bootstrap(t)

	// A product whose count is really stock. It is a licence-key product rather
	// than a file because a file has nothing to run out of — see chargesStock —
	// and this test is about the ceiling, not about which products have one.
	product := &models.Product{
		Core:     models.Core{ID: "test-prod-2"},
		Name:     "Limited Product",
		Amount:   1999,
		Quantity: 3,
		Active:   true,
		Slug:     "limited-product",
		Digital:  models.Digital{Type: models.DigitalData},
	}
	if _, err := db.AddProduct(ctx, product); err != nil {
		t.Fatalf("AddProduct failed: %v", err)
	}

	// AddProduct stores the stock and the active flag with the row, so there
	// is nothing left to patch in afterwards.

	// Verify product is queryable
	testList, err := db.ListProducts(ctx, false, 0, 0, "", "", nil, "", models.CartProduct{ProductID: product.ID, Quantity: 1})
	if err != nil {
		t.Fatalf("ListProducts verification failed: %v", err)
	}
	if len(testList.Products) == 0 {
		t.Fatalf("Product not found in public listing after activation")
	}

	// Request more than available
	cartProducts := []models.CartProduct{
		{ProductID: product.ID, Quantity: 10},
	}

	result, err := ValidateCartItems(ctx, db, cartProducts, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	if result.Valid {
		t.Error("Expected invalid result, got valid")
	}

	if len(result.Errors) != 1 {
		t.Fatalf("Expected 1 error, got: %d", len(result.Errors))
	}

	if result.Errors[0].ErrorType != "quantity_unavailable" {
		t.Errorf("Expected error type 'quantity_unavailable', got: %s (details: %+v)", result.Errors[0].ErrorType, result.Errors[0])
	}

	if result.CorrectedItems[0].Available {
		t.Error("Expected item to be marked as unavailable")
	}
}

func TestValidateCartItems_ProductNotFound(t *testing.T) {
	db, ctx := bootstrap(t)

	// Request non-existent product
	cartProducts := []models.CartProduct{
		{ProductID: "nonexistent", Quantity: 1},
	}

	result, err := ValidateCartItems(ctx, db, cartProducts, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	if result.Valid {
		t.Error("Expected invalid result, got valid")
	}

	if len(result.Errors) != 1 {
		t.Fatalf("Expected 1 error, got: %d", len(result.Errors))
	}

	if result.Errors[0].ErrorType != "product_not_found" {
		t.Errorf("Expected error type 'product_not_found', got: %s", result.Errors[0].ErrorType)
	}
}

func TestValidateCartItems_VariantWithInactiveParent(t *testing.T) {
	db, ctx := bootstrap(t)

	variantID1 := "var1-small"
	variantID2 := "var2-medium"
	variantID3 := "var3-large"

	// Create product with variants - parent product INACTIVE, but variants ACTIVE
	product := &models.Product{
		Core:        models.Core{ID: "test-var-prod"},
		Name:        "T-Shirt with Sizes",
		Brief:       "A shirt",
		Description: "A nice shirt with size options",
		Slug:        "t-shirt-sizes",
		Amount:      10000, // Base price: $100.00
		Quantity:    0,     // Parent has no quantity (variants have the stock)
		Active:      false, // PARENT IS INACTIVE
		HasVariants: true,
		// Licence keys, because the count here is stock that a variant can sell
		// two of: a file product is one copy whatever its quantity says.
		Digital: models.Digital{Type: models.DigitalData},
		Options: []models.ProductOption{
			{
				ID:        "opt-size",
				ProductID: "test-var-prod",
				Name:      "Size",
				Position:  0,
				Values: []models.ProductOptionValue{
					{ID: "val-small", Value: "Small", Position: 0},
					{ID: "val-medium", Value: "Medium", Position: 1},
					{ID: "val-large", Value: "Large", Position: 2},
				},
			},
		},
		Variants: []models.ProductVariant{
			{
				ID:             variantID1,
				ProductID:      "test-var-prod",
				SKU:            "SHIRT-S",
				OptionValues:   map[string]string{"Size": "Small"},
				PriceSurcharge: 2000, // +$20
				Quantity:       5,
				Active:         true, // VARIANT IS ACTIVE
			},
			{
				ID:             variantID2,
				ProductID:      "test-var-prod",
				SKU:            "SHIRT-M",
				OptionValues:   map[string]string{"Size": "Medium"},
				PriceSurcharge: 22000, // +$220
				Quantity:       3,
				Active:         true, // VARIANT IS ACTIVE
			},
			{
				ID:             variantID3,
				ProductID:      "test-var-prod",
				SKU:            "SHIRT-L",
				OptionValues:   map[string]string{"Size": "Large"},
				PriceSurcharge: 42000, // +$420
				Quantity:       2,
				Active:         true, // VARIANT IS ACTIVE
			},
		},
	}

	// Add product with variants
	if _, err := db.AddProductWithVariants(ctx, product); err != nil {
		t.Fatalf("AddProductWithVariants failed: %v", err)
	}

	// Validate cart with variant items
	cartProducts := []models.CartProduct{
		{ProductID: "test-var-prod", VariantID: &variantID1, Quantity: 2},
		{ProductID: "test-var-prod", VariantID: &variantID2, Quantity: 1},
		{ProductID: "test-var-prod", VariantID: &variantID3, Quantity: 1},
	}

	result, err := ValidateCartItems(ctx, db, cartProducts, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	// SHOULD BE VALID: Variants are active even though parent is inactive
	if !result.Valid {
		t.Errorf("Expected valid result for active variants with inactive parent, got errors: %v", result.Errors)
	}

	if len(result.Errors) != 0 {
		t.Errorf("Expected 0 errors, got %d: %v", len(result.Errors), result.Errors)
	}

	// Check corrected items have correct prices
	expectedPrices := []int{12000, 32000, 52000} // base + surcharge
	for i, item := range result.CorrectedItems {
		if item.UnitPrice != expectedPrices[i] {
			t.Errorf("Item %d: expected price %d, got %d", i, expectedPrices[i], item.UnitPrice)
		}
		if !item.Available {
			t.Errorf("Item %d: expected available=true, got false", i)
		}
	}
}

func TestValidateCartItems_VariantRequired(t *testing.T) {
	db, ctx := bootstrap(t)

	variantID := "var-small"

	// Create product with variants
	product := &models.Product{
		Core:        models.Core{ID: "test-var-req"},
		Name:        "Product With Variants",
		Brief:       "Test",
		Description: "Test product",
		Slug:        "product-variants",
		Amount:      10000,
		Quantity:    0,
		Active:      true,
		HasVariants: true, // Product HAS variants
		Digital:     models.Digital{Type: "file"},
		Options: []models.ProductOption{
			{
				ID:        "opt-size",
				ProductID: "test-var-req",
				Name:      "Size",
				Position:  0,
				Values: []models.ProductOptionValue{
					{ID: "val-small", Value: "Small", Position: 0},
				},
			},
		},
		Variants: []models.ProductVariant{
			{
				ID:             variantID,
				ProductID:      "test-var-req",
				SKU:            "VAR-S",
				OptionValues:   map[string]string{"Size": "Small"},
				PriceSurcharge: 1000,
				Quantity:       5,
				Active:         true,
			},
		},
	}

	if _, err := db.AddProductWithVariants(ctx, product); err != nil {
		t.Fatalf("AddProductWithVariants failed: %v", err)
	}

	// Try to add product to cart WITHOUT variant_id
	cartProducts := []models.CartProduct{
		{ProductID: "test-var-req", Quantity: 1}, // No variant_id!
	}

	result, err := ValidateCartItems(ctx, db, cartProducts, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	// Should FAIL with variant_required error
	if result.Valid {
		t.Error("Expected invalid result for product requiring variant without variant_id")
	}

	if len(result.Errors) != 1 {
		t.Fatalf("Expected 1 error, got %d", len(result.Errors))
	}

	if result.Errors[0].ErrorType != "variant_required" {
		t.Errorf("Expected error type 'variant_required', got: %s", result.Errors[0].ErrorType)
	}
}

func TestValidateCartItems_PriceChanged(t *testing.T) {
	db, ctx := bootstrap(t)

	// Create product
	product := &models.Product{
		Name:     "Test Product",
		Amount:   5000, // Current price: 5000
		Quantity: 10,
		Active:   true,
		Slug:     "test-price-slug",
		Digital:  models.Digital{Type: "file"},
	}

	createdProduct, err := db.AddProduct(ctx, product)
	if err != nil {
		t.Fatalf("AddProduct failed: %v", err)
	}

	// AddProduct stores the stock and the active flag with the row, so there
	// is nothing left to patch in afterwards.

	// Verify product is queryable
	testList, err := db.ListProducts(ctx, true, 0, 0, "", "", nil, "", models.CartProduct{ProductID: createdProduct.ID, Quantity: 1})
	if err != nil {
		t.Fatalf("ListProducts verification failed: %v", err)
	}
	if len(testList.Products) == 0 {
		t.Fatalf("Product not found in listing after creation")
	}

	// Request with WRONG unit_price (client thinks it's 3000)
	cartProducts := []models.CartProduct{
		{ProductID: createdProduct.ID, Quantity: 2, UnitPrice: 3000}, // Wrong price!
	}

	result, err := ValidateCartItems(ctx, db, cartProducts, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	// Should FAIL with price_changed error
	if result.Valid {
		t.Error("Expected invalid result for price mismatch")
	}

	if len(result.Errors) != 1 {
		t.Fatalf("Expected 1 error, got %d", len(result.Errors))
	}

	if result.Errors[0].ErrorType != "price_changed" {
		t.Errorf("Expected error type 'price_changed', got: %s", result.Errors[0].ErrorType)
	}

	// Check that correct prices are returned
	if result.Errors[0].RequestedUnitPrice != 3000 {
		t.Errorf("Expected requested price 3000, got %d", result.Errors[0].RequestedUnitPrice)
	}

	if result.Errors[0].CurrentUnitPrice != 5000 {
		t.Errorf("Expected current price 5000, got %d", result.Errors[0].CurrentUnitPrice)
	}
}

// addTestProduct seeds one active product and returns it.
func addTestProduct(t *testing.T, db *Base, ctx context.Context, product *models.Product) {
	t.Helper()

	if _, err := db.AddProduct(ctx, product); err != nil {
		t.Fatalf("AddProduct failed: %v", err)
	}
}

// TestValidateCartItems_FileProductIsNotOutOfStock covers the shape a shop
// actually sells: a guide is one file served to every buyer, so it has no
// stock, and the panel's form offers zero as the quantity. Reading that zero as
// stock made every checkout of a guide fail with "quantity unavailable".
func TestValidateCartItems_FileProductIsNotOutOfStock(t *testing.T) {
	db, ctx := bootstrap(t)

	product := &models.Product{
		Core:     models.Core{ID: "guide-zero-stock"},
		Name:     "Amalfi Coast Guide",
		Amount:   2400,
		Quantity: 0,
		Active:   true,
		Slug:     "amalfi-coast-guide",
		Digital:  models.Digital{Type: models.DigitalFile},
	}
	addTestProduct(t, db, ctx, product)

	result, err := ValidateCartItems(ctx, db, []models.CartProduct{
		{ProductID: product.ID, Quantity: 1},
	}, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	if !result.Valid {
		t.Fatalf("a file with no stock was refused: %v", result.Errors)
	}
	if !result.CorrectedItems[0].Available {
		t.Error("a file with no stock came back unavailable")
	}
}

// TestValidateCartItems_FileVariantIsNotOutOfStock is the same rule where the
// stock sits on the variant: a shop that offers a guide per region still has
// nothing to run out of.
func TestValidateCartItems_FileVariantIsNotOutOfStock(t *testing.T) {
	db, ctx := bootstrap(t)

	variantID := "var-north"
	product := &models.Product{
		Core:        models.Core{ID: "guide-variant-zero"},
		Name:        "Regional Guide",
		Slug:        "regional-guide",
		Amount:      1800,
		Quantity:    0,
		Active:      true,
		HasVariants: true,
		Digital:     models.Digital{Type: models.DigitalFile},
		Options: []models.ProductOption{{
			ID:        "opt-region",
			ProductID: "guide-variant-zero",
			Name:      "Region",
			Values: []models.ProductOptionValue{
				{ID: "val-north", Value: "North", Position: 0},
			},
		}},
		Variants: []models.ProductVariant{{
			ID:           variantID,
			ProductID:    "guide-variant-zero",
			SKU:          "GUIDE-N",
			OptionValues: map[string]string{"Region": "North"},
			Quantity:     0,
			Active:       true,
		}},
	}
	if _, err := db.AddProductWithVariants(ctx, product); err != nil {
		t.Fatalf("AddProductWithVariants failed: %v", err)
	}

	result, err := ValidateCartItems(ctx, db, []models.CartProduct{
		{ProductID: product.ID, VariantID: &variantID, Quantity: 1},
	}, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	if !result.Valid {
		t.Fatalf("a file variant with no stock was refused: %v", result.Errors)
	}
}

// TestValidateCartItems_LicenceKeyStillChargesStock is the other side of the
// rule: a licence key is drawn from a finite pile, one per buyer, so its count
// is stock and stays enforced. Without this the widening above would have
// turned "no keys left" into a purchase that the claim later fails to fill.
func TestValidateCartItems_LicenceKeyStillChargesStock(t *testing.T) {
	db, ctx := bootstrap(t)

	product := &models.Product{
		Core:     models.Core{ID: "keys-zero-stock"},
		Name:     "Licence Key Product",
		Amount:   900,
		Quantity: 0,
		Active:   true,
		Slug:     "licence-key-product",
		Digital:  models.Digital{Type: models.DigitalData},
	}
	addTestProduct(t, db, ctx, product)

	result, err := ValidateCartItems(ctx, db, []models.CartProduct{
		{ProductID: product.ID, Quantity: 1},
	}, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	if result.Valid {
		t.Fatal("a licence-key product with no keys was allowed to sell")
	}
	if len(result.Errors) != 1 || result.Errors[0].ErrorType != "quantity_unavailable" {
		t.Errorf("errors = %+v, want one quantity_unavailable", result.Errors)
	}
}

// TestValidateCartItems_FileIsOneCopy is the other half of the rule above.
//
// A download that cannot run out is still one download. The shop stores a
// single file and hands the same bytes to every buyer, so a quantity of two is
// the same file charged twice — the buyer pays for a second copy that does not
// exist and could not be told apart from the first if it did.
func TestValidateCartItems_FileIsOneCopy(t *testing.T) {
	db, ctx := bootstrap(t)

	product := &models.Product{
		Core:     models.Core{ID: "guide-one-copy"},
		Name:     "Coastal Walks",
		Amount:   2400,
		Quantity: 0,
		Active:   true,
		Slug:     "coastal-walks",
		Digital:  models.Digital{Type: models.DigitalFile},
	}
	addTestProduct(t, db, ctx, product)

	result, err := ValidateCartItems(ctx, db, []models.CartProduct{
		{ProductID: product.ID, Quantity: 2},
	}, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	if result.Valid {
		t.Fatal("two copies of a download were allowed")
	}
	if len(result.Errors) != 1 || result.Errors[0].ErrorType != "quantity_unavailable" {
		t.Errorf("errors = %+v, want one quantity_unavailable", result.Errors)
	}
	if len(result.CorrectedItems) != 1 || result.CorrectedItems[0].Available {
		t.Errorf("corrected items = %+v, want one unavailable item", result.CorrectedItems)
	}
}

// TestValidateCartItems_LicenceKeysAreSoldInNumbers is what keeps the rule
// above from being read as "a digital product is one copy": a licence key is
// drawn from a pile the operator counts, and a buyer may take several at once.
func TestValidateCartItems_LicenceKeysAreSoldInNumbers(t *testing.T) {
	db, ctx := bootstrap(t)

	product := &models.Product{
		Core:     models.Core{ID: "keys-plenty"},
		Name:     "Licence Keys, Ten",
		Amount:   900,
		Quantity: 10,
		Active:   true,
		Slug:     "licence-keys-ten",
		Digital:  models.Digital{Type: models.DigitalData},
	}
	addTestProduct(t, db, ctx, product)

	result, err := ValidateCartItems(ctx, db, []models.CartProduct{
		{ProductID: product.ID, Quantity: 3},
	}, "USD")
	if err != nil {
		t.Fatalf("ValidateCartItems error: %v", err)
	}

	if !result.Valid {
		t.Fatalf("three of ten licence keys were refused: %v", result.Errors)
	}
	if result.CorrectedItems[0].Quantity != 3 {
		t.Errorf("corrected quantity = %d, want 3", result.CorrectedItems[0].Quantity)
	}
}
