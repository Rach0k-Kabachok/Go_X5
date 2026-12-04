package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
	statusMu   sync.Mutex
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	if len(input.Items) == 0 {
		return order.Order{}, fmt.Errorf("%w: at least one item is required", order.ErrInvalidOrder)
	}

	var total int64
	for i, item := range input.Items {
		if strings.TrimSpace(item.Name) == "" || item.Quantity <= 0 || item.Price <= 0 {
			return order.Order{}, fmt.Errorf("%w: item %d must have a name, positive quantity and price", order.ErrInvalidOrder, i+1)
		}
		if item.Price > (math.MaxInt64-total)/int64(item.Quantity) {
			return order.Order{}, fmt.Errorf("%w: total price exceeds int64", order.ErrInvalidOrder)
		}
		total += item.Price * int64(item.Quantity)
	}

	now := time.Now().UTC()
	value, err := s.repository.Create(ctx, order.Order{
		Items:      slices.Clone(input.Items),
		TotalPrice: total,
		Status:     order.StatusNew,
		CreatedAt:  now,
		History:    []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
	})
	if err != nil {
		return order.Order{}, fmt.Errorf("create order: %w", err)
	}
	return value, nil
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	value, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, fmt.Errorf("get order %d: %w", id, err)
	}
	return value, nil
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	values, err := s.repository.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return values, nil
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	switch status {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
	default:
		return order.Order{}, order.ErrInvalidStatus
	}

	s.statusMu.Lock()
	defer s.statusMu.Unlock()

	value, err := s.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	allowed := value.Status == order.StatusNew && (status == order.StatusProcessing || status == order.StatusCancelled) ||
		value.Status == order.StatusProcessing && (status == order.StatusCompleted || status == order.StatusCancelled)
	if !allowed {
		return order.Order{}, order.ErrInvalidStatusTransition
	}

	value.Status = status
	value.History = append(slices.Clone(value.History), order.StatusChange{
		Status:    status,
		ChangedAt: time.Now().UTC(),
	})
	updated, err := s.repository.Update(ctx, value)
	if err != nil {
		return order.Order{}, fmt.Errorf("update order %d: %w", id, err)
	}
	return updated, nil
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	value, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	history := slices.Clone(value.History)
	slices.SortStableFunc(history, func(a, b order.StatusChange) int {
		return a.ChangedAt.Compare(b.ChangedAt)
	})
	return history, nil
}
