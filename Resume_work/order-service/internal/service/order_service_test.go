package service_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

type repositoryStub struct {
	create func(context.Context, order.Order) (order.Order, error)
	get    func(context.Context, int64) (order.Order, error)
	list   func(context.Context) ([]order.Order, error)
	update func(context.Context, order.Order) (order.Order, error)
}

func (r repositoryStub) Create(ctx context.Context, value order.Order) (order.Order, error) {
	return r.create(ctx, value)
}

func (r repositoryStub) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return r.get(ctx, id)
}

func (r repositoryStub) List(ctx context.Context) ([]order.Order, error) {
	return r.list(ctx)
}

func (r repositoryStub) Update(ctx context.Context, value order.Order) (order.Order, error) {
	return r.update(ctx, value)
}

func TestCreate(t *testing.T) {
	tests := []struct {
		name      string
		items     []order.Item
		wantTotal int64
		wantErr   error
	}{
		{name: "one item", items: []order.Item{{Name: "Keyboard", Quantity: 1, Price: 500000}}, wantTotal: 500000},
		{name: "sum of quantities and prices", items: []order.Item{
			{Name: "Keyboard", Quantity: 2, Price: 500000},
			{Name: "Mouse", Quantity: 3, Price: 150000},
		}, wantTotal: 1450000},
		{name: "maximum total", items: []order.Item{{Name: "Item", Quantity: 1, Price: math.MaxInt64}}, wantTotal: math.MaxInt64},
		{name: "nil items", wantErr: order.ErrInvalidOrder},
		{name: "empty items", items: []order.Item{}, wantErr: order.ErrInvalidOrder},
		{name: "empty name", items: []order.Item{{Quantity: 1, Price: 1}}, wantErr: order.ErrInvalidOrder},
		{name: "whitespace name", items: []order.Item{{Name: " \t\n", Quantity: 1, Price: 1}}, wantErr: order.ErrInvalidOrder},
		{name: "zero quantity", items: []order.Item{{Name: "Item", Price: 1}}, wantErr: order.ErrInvalidOrder},
		{name: "negative quantity", items: []order.Item{{Name: "Item", Quantity: -1, Price: 1}}, wantErr: order.ErrInvalidOrder},
		{name: "zero price", items: []order.Item{{Name: "Item", Quantity: 1}}, wantErr: order.ErrInvalidOrder},
		{name: "negative price", items: []order.Item{{Name: "Item", Quantity: 1, Price: -1}}, wantErr: order.ErrInvalidOrder},
		{name: "invalid later item", items: []order.Item{{Name: "Item", Quantity: 1, Price: 1}, {}}, wantErr: order.ErrInvalidOrder},
		{name: "multiplication overflow", items: []order.Item{{Name: "Item", Quantity: 2, Price: math.MaxInt64}}, wantErr: order.ErrInvalidOrder},
		{name: "addition overflow", items: []order.Item{
			{Name: "First", Quantity: 1, Price: math.MaxInt64},
			{Name: "Second", Quantity: 1, Price: 1},
		}, wantErr: order.ErrInvalidOrder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			repository := repositoryStub{create: func(_ context.Context, value order.Order) (order.Order, error) {
				called = true
				value.ID = 42
				return value, nil
			}}
			value, err := service.NewOrderService(repository).Create(context.Background(), order.CreateOrderInput{Items: tt.items})
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.False(t, called, "invalid data must not reach storage")
				return
			}
			require.NoError(t, err)
			require.True(t, called)
			require.Equal(t, int64(42), value.ID)
			require.Equal(t, tt.items, value.Items)
			require.Equal(t, tt.wantTotal, value.TotalPrice)
			require.Equal(t, order.StatusNew, value.Status)
			require.False(t, value.CreatedAt.IsZero())
			require.Equal(t, time.UTC, value.CreatedAt.Location())
			require.Equal(t, []order.StatusChange{{Status: order.StatusNew, ChangedAt: value.CreatedAt}}, value.History)
			value.Items[0].Name = "Changed"
			require.NotEqual(t, "Changed", tt.items[0].Name, "input items must be copied")
		})
	}
}

func TestGetByID(t *testing.T) {
	for _, tt := range []struct {
		name    string
		id      int64
		wantErr error
	}{
		{name: "existing", id: 7},
		{name: "missing", id: 8, wantErr: order.ErrOrderNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := order.Order{ID: 7, Status: order.StatusNew, TotalPrice: 100}
			repository := repositoryStub{get: func(_ context.Context, id int64) (order.Order, error) {
				require.Equal(t, tt.id, id)
				if id != want.ID {
					return order.Order{}, order.ErrOrderNotFound
				}
				return want, nil
			}}
			value, err := service.NewOrderService(repository).GetByID(context.Background(), tt.id)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, want, value)
		})
	}
}

func TestList(t *testing.T) {
	for _, tt := range []struct {
		name   string
		orders []order.Order
	}{
		{name: "empty", orders: []order.Order{}},
		{name: "creation order", orders: []order.Order{{ID: 1}, {ID: 2}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := repositoryStub{list: func(context.Context) ([]order.Order, error) {
				return tt.orders, nil
			}}
			values, err := service.NewOrderService(repository).List(context.Background())
			require.NoError(t, err)
			require.Equal(t, tt.orders, values)
		})
	}
}

func TestUpdateStatus(t *testing.T) {
	for _, tt := range []struct {
		from, to order.Status
		allowed  bool
	}{
		{order.StatusNew, order.StatusNew, false},
		{order.StatusNew, order.StatusProcessing, true},
		{order.StatusNew, order.StatusCompleted, false},
		{order.StatusNew, order.StatusCancelled, true},
		{order.StatusProcessing, order.StatusNew, false},
		{order.StatusProcessing, order.StatusProcessing, false},
		{order.StatusProcessing, order.StatusCompleted, true},
		{order.StatusProcessing, order.StatusCancelled, true},
		{order.StatusCompleted, order.StatusNew, false},
		{order.StatusCompleted, order.StatusProcessing, false},
		{order.StatusCompleted, order.StatusCompleted, false},
		{order.StatusCompleted, order.StatusCancelled, false},
		{order.StatusCancelled, order.StatusNew, false},
		{order.StatusCancelled, order.StatusProcessing, false},
		{order.StatusCancelled, order.StatusCompleted, false},
		{order.StatusCancelled, order.StatusCancelled, false},
	} {
		t.Run(string(tt.from)+" to "+string(tt.to), func(t *testing.T) {
			created := time.Now().Add(-time.Hour).UTC()
			original := order.Order{
				ID: 7, Status: tt.from, CreatedAt: created, TotalPrice: 100,
				Items:   []order.Item{{Name: "Item", Quantity: 1, Price: 100}},
				History: []order.StatusChange{{Status: tt.from, ChangedAt: created}},
			}
			updated := false
			repository := repositoryStub{
				get: func(_ context.Context, id int64) (order.Order, error) {
					require.Equal(t, original.ID, id)
					return original, nil
				},
				update: func(_ context.Context, value order.Order) (order.Order, error) {
					updated = true
					return value, nil
				},
			}
			value, err := service.NewOrderService(repository).UpdateStatus(context.Background(), original.ID, tt.to)
			if !tt.allowed {
				require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
				require.False(t, updated)
				return
			}
			require.NoError(t, err)
			require.True(t, updated)
			require.Equal(t, tt.to, value.Status)
			require.Equal(t, original.ID, value.ID)
			require.Equal(t, original.Items, value.Items)
			require.Equal(t, original.TotalPrice, value.TotalPrice)
			require.Equal(t, created, value.CreatedAt)
			require.Len(t, value.History, 2)
			require.Equal(t, original.History[0], value.History[0])
			require.Equal(t, tt.to, value.History[1].Status)
			require.False(t, value.History[1].ChangedAt.Before(value.History[0].ChangedAt))
			require.Len(t, original.History, 1)
		})
	}
}

func TestUpdateStatusUnknown(t *testing.T) {
	for _, status := range []order.Status{"", "unknown", "PROCESSING"} {
		t.Run(string(status), func(t *testing.T) {
			_, err := service.NewOrderService(repositoryStub{}).UpdateStatus(context.Background(), 1, status)
			require.ErrorIs(t, err, order.ErrInvalidStatus)
		})
	}
}

func TestHistory(t *testing.T) {
	created := time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC)
	want := []order.StatusChange{
		{Status: order.StatusNew, ChangedAt: created},
		{Status: order.StatusProcessing, ChangedAt: created.Add(time.Minute)},
		{Status: order.StatusCompleted, ChangedAt: created.Add(2 * time.Minute)},
	}
	for _, tt := range []struct {
		name    string
		history []order.StatusChange
	}{
		{name: "chronological", history: append([]order.StatusChange{}, want...)},
		{name: "unordered repository history", history: []order.StatusChange{want[2], want[0], want[1]}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			original := append([]order.StatusChange{}, tt.history...)
			repository := repositoryStub{get: func(_ context.Context, id int64) (order.Order, error) {
				require.Equal(t, int64(7), id)
				return order.Order{ID: id, History: tt.history}, nil
			}}
			history, err := service.NewOrderService(repository).History(context.Background(), 7)
			require.NoError(t, err)
			require.Equal(t, want, history)
			require.Equal(t, original, tt.history, "sorting must not mutate repository data")
			history[0].Status = order.StatusCancelled
			require.Equal(t, original, tt.history, "returned history must be a copy")
		})
	}
}

func TestRepositoryErrors(t *testing.T) {
	storageErr := errors.New("storage unavailable")
	for _, tt := range []struct {
		name            string
		err             error
		getBeforeUpdate bool
		run             func(*service.OrderService) error
	}{
		{name: "create", err: storageErr, run: func(s *service.OrderService) error {
			_, err := s.Create(context.Background(), order.CreateOrderInput{Items: []order.Item{{Name: "Item", Quantity: 1, Price: 1}}})
			return err
		}},
		{name: "get", err: storageErr, run: func(s *service.OrderService) error {
			_, err := s.GetByID(context.Background(), 7)
			return err
		}},
		{name: "list", err: storageErr, run: func(s *service.OrderService) error {
			_, err := s.List(context.Background())
			return err
		}},
		{name: "update missing order", err: order.ErrOrderNotFound, run: func(s *service.OrderService) error {
			_, err := s.UpdateStatus(context.Background(), 7, order.StatusProcessing)
			return err
		}},
		{name: "update write failure", err: storageErr, getBeforeUpdate: true, run: func(s *service.OrderService) error {
			_, err := s.UpdateStatus(context.Background(), 7, order.StatusProcessing)
			return err
		}},
		{name: "history missing order", err: order.ErrOrderNotFound, run: func(s *service.OrderService) error {
			_, err := s.History(context.Background(), 7)
			return err
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repository := repositoryStub{
				create: func(context.Context, order.Order) (order.Order, error) { return order.Order{}, tt.err },
				get: func(context.Context, int64) (order.Order, error) {
					if tt.getBeforeUpdate {
						return order.Order{ID: 7, Status: order.StatusNew}, nil
					}
					return order.Order{}, tt.err
				},
				list:   func(context.Context) ([]order.Order, error) { return nil, tt.err },
				update: func(context.Context, order.Order) (order.Order, error) { return order.Order{}, tt.err },
			}
			require.ErrorIs(t, tt.run(service.NewOrderService(repository)), tt.err)
		})
	}
}

func TestOrderLifecycle(t *testing.T) {
	for _, tt := range []struct {
		name string
		path []order.Status
	}{
		{name: "complete", path: []order.Status{order.StatusProcessing, order.StatusCompleted}},
		{name: "cancel new", path: []order.Status{order.StatusCancelled}},
		{name: "cancel processing", path: []order.Status{order.StatusProcessing, order.StatusCancelled}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stored order.Order
			save := func(_ context.Context, value order.Order) (order.Order, error) {
				value.ID = 1
				stored = value
				return value, nil
			}
			repository := repositoryStub{create: save, update: save, get: func(context.Context, int64) (order.Order, error) {
				return stored, nil
			}}
			s := service.NewOrderService(repository)
			value, err := s.Create(context.Background(), order.CreateOrderInput{Items: []order.Item{{Name: "Item", Quantity: 1, Price: 100}}})
			require.NoError(t, err)
			for _, status := range tt.path {
				_, err = s.UpdateStatus(context.Background(), value.ID, status)
				require.NoError(t, err)
			}
			history, err := s.History(context.Background(), value.ID)
			require.NoError(t, err)
			require.Len(t, history, len(tt.path)+1)
			require.Equal(t, order.StatusNew, history[0].Status)
			require.Equal(t, value.CreatedAt, history[0].ChangedAt)
			for i, status := range tt.path {
				require.Equal(t, status, history[i+1].Status)
				require.False(t, history[i+1].ChangedAt.Before(history[i].ChangedAt))
			}
		})
	}
}

func TestConcurrentStatusUpdates(t *testing.T) {
	stored := order.Order{ID: 1, Status: order.StatusNew, History: []order.StatusChange{{Status: order.StatusNew}}}
	repository := repositoryStub{
		get: func(context.Context, int64) (order.Order, error) { return stored, nil },
		update: func(_ context.Context, value order.Order) (order.Order, error) {
			stored = value
			return value, nil
		},
	}
	s := service.NewOrderService(repository)
	const count = 16
	results := make(chan error, count)
	start := make(chan struct{})
	for i := 0; i < count; i++ {
		go func() {
			<-start
			_, err := s.UpdateStatus(context.Background(), 1, order.StatusProcessing)
			results <- err
		}()
	}
	close(start)
	successes := 0
	for i := 0; i < count; i++ {
		if err := <-results; err == nil {
			successes++
		} else {
			require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
		}
	}
	require.Equal(t, 1, successes)
	require.Equal(t, order.StatusProcessing, stored.Status)
	require.Len(t, stored.History, 2)
}
