package sales

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/shopspring/decimal"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
)

const pickupShippingAddress = "Recojo en Tienda"

var (
	// ErrOrderNotFound indicates the requested order does not exist or does not belong to the store.
	ErrOrderNotFound = domain.NewNotFound("order not found")
	// ErrCustomerNotFound indicates the referenced customer does not exist in the store.
	ErrCustomerNotFound = domain.NewNotFound("customer not found")
	// ErrVariantNotFound indicates a referenced product variant does not exist or does not belong to the store.
	ErrVariantNotFound = domain.NewNotFound("variant not found")
	// ErrInvalidStatusTransition occurs when attempting an illegal order status change.
	ErrInvalidStatusTransition = domain.NewValidation("invalid status transition")
	// ErrNoPendingOrder occurs when confirming a payment receipt for a customer without any open order.
	ErrNoPendingOrder = domain.NewNotFound("no pending order found for customer")
)

// VariantReader defines the read-only variant lookup required by the sales domain when hydrating order lines.
type VariantReader interface {
	GetVariantByID(ctx context.Context, variantID int64) (*domain.ProductVariant, error)
}

// CustomerReader defines the read-only customer lookup required by the sales domain to enforce tenant ownership.
type CustomerReader interface {
	GetByID(ctx context.Context, storeID, customerID int64) (*domain.Customer, error)
}

// SaleAlertPublisher emits dashboard and owner notifications when an order payment is confirmed.
type SaleAlertPublisher interface {
	PublishSaleConfirmed(ctx context.Context, order *domain.Order) error
}

// ServiceOption configures optional collaborators on SalesService.
type ServiceOption func(*service)

// WithSaleAlertPublisher attaches a publisher triggered after an order transitions to paid.
func WithSaleAlertPublisher(publisher SaleAlertPublisher) ServiceOption {
	return func(s *service) {
		s.alertPublisher = publisher
	}
}

// SalesService defines business operations for orders and sales.
type SalesService interface {
	ListOrders(ctx context.Context, storeID int64, status string) ([]domain.Order, error)
	CreateOrder(ctx context.Context, storeID int64, order *domain.Order) (*domain.Order, error)
	GetOrder(ctx context.Context, storeID, orderID int64) (*domain.Order, error)
	GetLatestOpenOrderByCustomer(ctx context.Context, storeID, customerID int64) (*domain.Order, error)
	ConfirmPaymentProof(ctx context.Context, storeID, customerID int64, proofURL string) (*domain.Order, error)
	UpdateOrderStatus(ctx context.Context, storeID, orderID int64, newStatus domain.OrderStatus) error
	RecalculateOrderTotal(ctx context.Context, storeID, orderID int64, deliveryCost decimal.Decimal) error
	ApplyOrderShipping(ctx context.Context, storeID, orderID int64, zoneID *int64, deliveryCost decimal.Decimal, shippingAddress *string) error
}

type service struct {
	repo           OrderRepository
	variantReader  VariantReader
	customerReader CustomerReader
	alertPublisher SaleAlertPublisher
}

// NewService creates a new SalesService decoupled via consumer-oriented reader interfaces.
func NewService(
	repo OrderRepository,
	variantReader VariantReader,
	customerReader CustomerReader,
	opts ...ServiceOption,
) SalesService {
	svc := &service{
		repo:           repo,
		variantReader:  variantReader,
		customerReader: customerReader,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return svc
}

// ListOrders retrieves a list of orders.
func (s *service) ListOrders(ctx context.Context, storeID int64, status string) ([]domain.Order, error) {
	return s.repo.ListOrders(ctx, storeID, status)
}

// CreateOrder validates items, calculates totals, handles idempotency, and saves.
func (s *service) CreateOrder(ctx context.Context, storeID int64, order *domain.Order) (*domain.Order, error) {
	if order == nil {
		return nil, domain.NewValidation("order is required")
	}
	order.StoreID = storeID
	order.IdempotencyKey = normalizeIdempotencyKey(order.IdempotencyKey)

	// Validate customer belongs to this store
	customer, err := s.customerReader.GetByID(ctx, storeID, order.CustomerID)
	if err != nil {
		return nil, err
	}
	if customer == nil {
		return nil, domain.Wrapf(ErrCustomerNotFound, "customer %d not found for this store", order.CustomerID)
	}

	if order.IdempotencyKey != nil {
		existing, err := s.repo.FindByIdempotencyKey(ctx, storeID, *order.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return existing, nil
		}
	}

	// Calculate totals and hydrate item info
	subtotal := decimal.NewFromInt(0)
	for i := range order.Items {
		item := &order.Items[i]
		if item.Quantity <= 0 {
			return nil, domain.NewValidation("order item quantity must be positive")
		}

		if item.ProductVariantID != nil {
			variant, err := s.variantReader.GetVariantByID(ctx, *item.ProductVariantID)
			if err != nil {
				return nil, err
			}
			if variant == nil {
				return nil, domain.Wrapf(ErrVariantNotFound, "variant %d not found", *item.ProductVariantID)
			}

			if variant.Product == nil || variant.Product.StoreID != storeID {
				return nil, domain.Wrapf(ErrVariantNotFound, "variant %d does not belong to this store", *item.ProductVariantID)
			}

			// Compute effective unit price
			unitPrice := variant.Product.BasePrice.Add(variant.AdditionalPrice)
			item.UnitPrice = unitPrice
			item.ProductName = &variant.Product.Name

			var variantName string
			if variant.Size != nil {
				variantName += *variant.Size
			}
			if variant.Color != nil {
				if variantName != "" {
					variantName += " - "
				}
				variantName += *variant.Color
			}
			item.VariantName = &variantName
		}

		item.TotalLine = item.UnitPrice.Mul(decimal.NewFromInt(int64(item.Quantity)))
		subtotal = subtotal.Add(item.TotalLine)
	}

	order.Subtotal = subtotal
	order.Total = subtotal.Add(order.DeliveryCost)

	// Delegate transactional creation + stock deduction to repository.
	// If a concurrent request with the same store-scoped IdempotencyKey won a race, return that existing order.
	if err := s.repo.CreateOrder(ctx, order); err != nil {
		if order.IdempotencyKey != nil && !errors.Is(err, inventory.ErrInsufficientStock) {
			if existing, findErr := s.repo.FindByIdempotencyKey(ctx, storeID, *order.IdempotencyKey); findErr == nil && existing != nil {
				return existing, nil
			}
		}
		return nil, err
	}

	return order, nil
}

// GetOrder returns a single order.
func (s *service) GetOrder(ctx context.Context, storeID, orderID int64) (*domain.Order, error) {
	return s.repo.GetByID(ctx, storeID, orderID)
}

// GetLatestOpenOrderByCustomer returns the customer's most recent pending_payment or draft order in the store.
func (s *service) GetLatestOpenOrderByCustomer(ctx context.Context, storeID, customerID int64) (*domain.Order, error) {
	return s.repo.FindLatestOpenByCustomer(ctx, storeID, customerID)
}

// ConfirmPaymentProof verifies and confirms payment for the customer's latest open order
// (pending_payment preferred, with controlled fallback to draft), stores the payment proof URL,
// increments customer LTV, promotes customer status to active, and publishes sale alerts.
func (s *service) ConfirmPaymentProof(ctx context.Context, storeID, customerID int64, proofURL string) (*domain.Order, error) {
	openOrder, err := s.repo.FindLatestOpenByCustomer(ctx, storeID, customerID)
	if err != nil {
		return nil, err
	}
	if openOrder == nil {
		return nil, ErrNoPendingOrder
	}

	if openOrder.Status != domain.OrderStatusPendingPayment && openOrder.Status != domain.OrderStatusDraft {
		return nil, ErrInvalidStatusTransition
	}

	confirmed, err := s.repo.ConfirmPayment(ctx, storeID, openOrder.ID, proofURL)
	if err != nil {
		return nil, err
	}

	s.notifySaleConfirmed(ctx, confirmed)
	return confirmed, nil
}

// RecalculateOrderTotal updates an order's delivery cost and total.
func (s *service) RecalculateOrderTotal(ctx context.Context, storeID, orderID int64, deliveryCost decimal.Decimal) error {
	order, err := s.repo.GetByID(ctx, storeID, orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return ErrOrderNotFound
	}

	order.DeliveryCost = deliveryCost
	order.Total = order.Subtotal.Add(deliveryCost)

	return s.repo.Update(ctx, order)
}

// ApplyOrderShipping updates an order's delivery zone, shipping address, delivery cost, and total.
func (s *service) ApplyOrderShipping(
	ctx context.Context,
	storeID, orderID int64,
	zoneID *int64,
	deliveryCost decimal.Decimal,
	shippingAddress *string,
) error {
	order, err := s.repo.GetByID(ctx, storeID, orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return ErrOrderNotFound
	}

	var explicitAddress string
	if shippingAddress != nil {
		explicitAddress = strings.TrimSpace(*shippingAddress)
	}

	if zoneID == nil {
		order.DeliveryZoneID = nil
		if explicitAddress != "" {
			order.ShippingAddress = &explicitAddress
		} else {
			pickup := pickupShippingAddress
			order.ShippingAddress = &pickup
		}
	} else {
		zid := *zoneID
		order.DeliveryZoneID = &zid
		switch {
		case explicitAddress != "":
			order.ShippingAddress = &explicitAddress
		case order.ShippingAddress == nil ||
			strings.TrimSpace(*order.ShippingAddress) == "" ||
			strings.EqualFold(strings.TrimSpace(*order.ShippingAddress), pickupShippingAddress):
			if order.Customer != nil && order.Customer.Address != nil && strings.TrimSpace(*order.Customer.Address) != "" {
				customerAddr := strings.TrimSpace(*order.Customer.Address)
				order.ShippingAddress = &customerAddr
			} else if order.ShippingAddress != nil && strings.EqualFold(strings.TrimSpace(*order.ShippingAddress), pickupShippingAddress) {
				order.ShippingAddress = nil
			}
		}
	}

	order.DeliveryCost = deliveryCost
	order.Total = order.Subtotal.Add(deliveryCost)

	return s.repo.Update(ctx, order)
}

// UpdateOrderStatus transitions an order to a new status.
func (s *service) UpdateOrderStatus(ctx context.Context, storeID, orderID int64, newStatus domain.OrderStatus) error {
	order, err := s.repo.GetByID(ctx, storeID, orderID)
	if err != nil {
		return err
	}
	if order == nil {
		return ErrOrderNotFound
	}

	if !isValidTransition(order.Status, newStatus) {
		return ErrInvalidStatusTransition
	}

	if newStatus == domain.OrderStatusPaid && order.Status != domain.OrderStatusPaid {
		confirmed, err := s.repo.ConfirmPayment(ctx, storeID, orderID, "")
		if err != nil {
			return err
		}
		s.notifySaleConfirmed(ctx, confirmed)
		return nil
	}

	return s.repo.UpdateStatus(ctx, storeID, orderID, newStatus)
}

func (s *service) notifySaleConfirmed(ctx context.Context, order *domain.Order) {
	if s.alertPublisher == nil || order == nil {
		return
	}
	if err := s.alertPublisher.PublishSaleConfirmed(ctx, order); err != nil {
		slog.Warn("Sale alert publisher returned error after payment confirmation",
			"store_id", order.StoreID,
			"order_id", order.ID,
			"error", err,
		)
	}
}

func isValidTransition(current, next domain.OrderStatus) bool {
	// Status transitions: draft -> pending_payment -> paid -> processing -> shipped -> delivered
	// cancelled only from non-terminal (draft, pending_payment, paid, processing)
	// Terminal states: delivered, cancelled, returned

	if current == next {
		return true // Idempotent updates are fine
	}

	switch current {
	case domain.OrderStatusDraft:
		return next == domain.OrderStatusPendingPayment || next == domain.OrderStatusPaid || next == domain.OrderStatusCancelled
	case domain.OrderStatusPendingPayment:
		return next == domain.OrderStatusPaid || next == domain.OrderStatusCancelled
	case domain.OrderStatusPaid:
		return next == domain.OrderStatusProcessing || next == domain.OrderStatusShipped || next == domain.OrderStatusCancelled
	case domain.OrderStatusProcessing:
		return next == domain.OrderStatusShipped || next == domain.OrderStatusCancelled
	case domain.OrderStatusShipped:
		return next == domain.OrderStatusDelivered || next == domain.OrderStatusReturned
	case domain.OrderStatusDelivered, domain.OrderStatusCancelled, domain.OrderStatusReturned:
		return false // Terminal states
	}

	return false
}
