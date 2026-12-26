package notifications

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"kallpa-api/internal/domain"
)

// StoreReader provides read-only store configuration needed to dispatch owner alerts.
type StoreReader interface {
	GetStoreInfo(ctx context.Context, storeID int64) (*domain.Store, error)
}

// CustomerReader provides read-only customer lookup when an order does not have Customer preloaded.
type CustomerReader interface {
	GetCustomer(ctx context.Context, storeID, id int64) (*domain.Customer, error)
}

// TelegramSender sends direct messages via the Telegram Bot API.
type TelegramSender interface {
	SendMessage(ctx context.Context, botToken string, chatID int64, text string) error
}

// SaleAlertDispatcher coordinates internal dashboard notifications and owner Telegram alerts
// whenever an order payment is confirmed.
type SaleAlertDispatcher struct {
	notifSvc    Service
	storeReader StoreReader
	custReader  CustomerReader
	tgSender    TelegramSender
}

// NewSaleAlertDispatcher constructs a multi-tenant sale alert publisher.
func NewSaleAlertDispatcher(
	notifSvc Service,
	storeReader StoreReader,
	custReader CustomerReader,
	tgSender TelegramSender,
) *SaleAlertDispatcher {
	return &SaleAlertDispatcher{
		notifSvc:    notifSvc,
		storeReader: storeReader,
		custReader:  custReader,
		tgSender:    tgSender,
	}
}

// PublishSaleConfirmed creates a sale notification in DB and sends a Telegram alert to the store owner
// if OwnerTelegramID and BotToken are configured on the store.
func (d *SaleAlertDispatcher) PublishSaleConfirmed(ctx context.Context, order *domain.Order) error {
	if order == nil {
		return nil
	}

	var store *domain.Store
	if d.storeReader != nil {
		st, err := d.storeReader.GetStoreInfo(ctx, order.StoreID)
		if err != nil {
			slog.Warn("Failed to fetch store info for sale alert", "store_id", order.StoreID, "error", err)
		} else {
			store = st
		}
	}

	customerName := d.resolveCustomerName(ctx, order)
	currencyLabel := formatCurrencyLabel(store)

	var errs []error

	if d.notifSvc != nil {
		dashboardMsg := fmt.Sprintf(
			"Nueva Venta #%d: %s pagó %s %s",
			order.ID,
			customerName,
			order.Total.String(),
			currencyLabel,
		)
		orderID := order.ID
		if err := d.notifSvc.EmitNotification(ctx, order.StoreID, domain.NotificationTypeSale, dashboardMsg, &orderID); err != nil {
			slog.Error("Failed to create dashboard sale notification", "store_id", order.StoreID, "order_id", order.ID, "error", err)
			errs = append(errs, err)
		}
	}

	if d.tgSender != nil &&
		store != nil &&
		store.OwnerTelegramID != nil &&
		*store.OwnerTelegramID != 0 &&
		store.BotToken != nil &&
		strings.TrimSpace(*store.BotToken) != "" {
		ownerMsg := fmt.Sprintf(
			"💰 *¡NUEVA VENTA CONFIRMADA!*\n\n"+
				"🔢 Pedido: #%d\n"+
				"👤 Cliente: %s\n"+
				"💵 Monto: %s %s\n"+
				"✅ Estado: PAGADO (Verificado por IA)",
			order.ID,
			customerName,
			order.Total.String(),
			currencyLabel,
		)
		if err := d.tgSender.SendMessage(ctx, strings.TrimSpace(*store.BotToken), *store.OwnerTelegramID, ownerMsg); err != nil {
			slog.Error("Failed to send Telegram sale alert to store owner",
				"store_id", order.StoreID,
				"order_id", order.ID,
				"owner_telegram_id", *store.OwnerTelegramID,
				"error", err,
			)
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func (d *SaleAlertDispatcher) resolveCustomerName(ctx context.Context, order *domain.Order) string {
	if order.Customer != nil && order.Customer.FullName != nil && strings.TrimSpace(*order.Customer.FullName) != "" {
		return strings.TrimSpace(*order.Customer.FullName)
	}
	if d.custReader != nil && order.CustomerID != 0 {
		cust, err := d.custReader.GetCustomer(ctx, order.StoreID, order.CustomerID)
		if err == nil && cust != nil && cust.FullName != nil && strings.TrimSpace(*cust.FullName) != "" {
			return strings.TrimSpace(*cust.FullName)
		}
	}
	return "Cliente"
}

func formatCurrencyLabel(store *domain.Store) string {
	if store == nil {
		return "Bs."
	}
	c := strings.ToUpper(strings.TrimSpace(store.Currency))
	if c == "" || c == "BOB" {
		return "Bs."
	}
	return c
}
