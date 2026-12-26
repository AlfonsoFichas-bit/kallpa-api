package shipping

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"

	"kallpa-api/internal/domain"
)

var (
	// ErrZoneNotFound indicates the delivery zone is not available for this store.
	ErrZoneNotFound = domain.NewNotFound("delivery zone not found or inactive")
)

// OrderShippingUpdater defines the order shipping update contract consumed by ShippingService.
type OrderShippingUpdater interface {
	ApplyOrderShipping(ctx context.Context, storeID, orderID int64, zoneID *int64, deliveryCost decimal.Decimal, shippingAddress *string) error
}

// ShippingService defines business operations for shipping and delivery zones.
type ShippingService interface {
	ListStoreZones(ctx context.Context, storeID int64) ([]domain.DeliveryZone, error)
	AssignZoneToOrder(ctx context.Context, storeID, orderID, zoneID int64) error
	AssignZoneToOrderWithAddress(ctx context.Context, storeID, orderID, zoneID int64, shippingAddress *string) error
	CreateZone(ctx context.Context, storeID int64, name string, price decimal.Decimal, estimatedTime *string) (*domain.DeliveryZone, error)
	DeleteZone(ctx context.Context, storeID, zoneID int64) error
}

type service struct {
	repo         DeliveryZoneRepository
	salesService OrderShippingUpdater
}

// NewService creates a new ShippingService.
func NewService(repo DeliveryZoneRepository, salesService OrderShippingUpdater) ShippingService {
	return &service{
		repo:         repo,
		salesService: salesService,
	}
}

// ListStoreZones returns available zones and always includes a virtual "pickup" option.
func (s *service) ListStoreZones(ctx context.Context, storeID int64) ([]domain.DeliveryZone, error) {
	zones, err := s.repo.ListZones(ctx, storeID)
	if err != nil {
		return nil, err
	}

	// Add virtual pickup option with EstimatedTime "Inmediato" (1:1 parity with delivery_service.py)
	immediate := "Inmediato"
	pickup := domain.DeliveryZone{
		ID:            -1,
		StoreID:       storeID,
		Name:          "Recojo en tienda",
		Price:         decimal.NewFromInt(0),
		EstimatedTime: &immediate,
		IsActive:      true,
	}

	return append([]domain.DeliveryZone{pickup}, zones...), nil
}

// AssignZoneToOrder validates the zone and delegates to sales service to persist zone, address, and totals.
func (s *service) AssignZoneToOrder(ctx context.Context, storeID, orderID, zoneID int64) error {
	return s.AssignZoneToOrderWithAddress(ctx, storeID, orderID, zoneID, nil)
}

// AssignZoneToOrderWithAddress validates the zone and updates delivery_zone_id, shipping_address, delivery_cost, and total.
func (s *service) AssignZoneToOrderWithAddress(ctx context.Context, storeID, orderID, zoneID int64, shippingAddress *string) error {
	var (
		deliveryCost decimal.Decimal
		zoneIDPtr    *int64
	)

	if zoneID == -1 {
		deliveryCost = decimal.NewFromInt(0)
		zoneIDPtr = nil
	} else {
		zone, err := s.repo.GetByID(ctx, storeID, zoneID)
		if err != nil {
			return err
		}
		if zone == nil || !zone.IsActive {
			return ErrZoneNotFound
		}
		deliveryCost = zone.Price
		resolvedZoneID := zone.ID
		zoneIDPtr = &resolvedZoneID
	}

	return s.salesService.ApplyOrderShipping(ctx, storeID, orderID, zoneIDPtr, deliveryCost, shippingAddress)
}

// CreateZone adds a new delivery zone for a store.
func (s *service) CreateZone(ctx context.Context, storeID int64, name string, price decimal.Decimal, estimatedTime *string) (*domain.DeliveryZone, error) {
	var normalizedETA *string
	if estimatedTime != nil {
		if trimmed := strings.TrimSpace(*estimatedTime); trimmed != "" {
			normalizedETA = &trimmed
		}
	}

	zone := &domain.DeliveryZone{
		StoreID:       storeID,
		Name:          strings.TrimSpace(name),
		Price:         price,
		EstimatedTime: normalizedETA,
		IsActive:      true,
	}
	if err := s.repo.CreateZone(ctx, zone); err != nil {
		return nil, err
	}
	return zone, nil
}

// DeleteZone removes a delivery zone.
func (s *service) DeleteZone(ctx context.Context, storeID, zoneID int64) error {
	return s.repo.DeleteZone(ctx, storeID, zoneID)
}
