package memory_test

import (
	"context"
	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"github.com/stretchr/testify/require"
)

func TestRepositoryCopies(t *testing.T) {
	ctx := context.Background()
	repository := memory.NewOrderRepository()
	input := order.Order{
		Items:   []order.Item{{Name: "Keyboard", Quantity: 1, Price: 100}},
		History: []order.StatusChange{{Status: order.StatusNew}},
	}
	created, err := repository.Create(ctx, input)
	require.NoError(t, err)
	require.Equal(t, int64(1), created.ID)
	input.Items[0].Name = "Modified input"
	created.History[0].Status = order.StatusCancelled

	for _, tt := range []struct {
		name string
		read func() (order.Order, error)
	}{
		{name: "get", read: func() (order.Order, error) { return repository.GetByID(ctx, 1) }},
		{name: "list", read: func() (order.Order, error) {
			values, err := repository.List(ctx)
			require.NoError(t, err)
			require.Len(t, values, 1)
			return values[0], nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			value, err := tt.read()
			require.NoError(t, err)
			require.Equal(t, "Keyboard", value.Items[0].Name)
			require.Equal(t, order.StatusNew, value.History[0].Status)
			value.Items[0].Name = "Modified result"
			value.History[0].Status = order.StatusCancelled
			stored, err := repository.GetByID(ctx, 1)
			require.NoError(t, err)
			require.Equal(t, "Keyboard", stored.Items[0].Name)
			require.Equal(t, order.StatusNew, stored.History[0].Status)
		})
	}

	value, err := repository.GetByID(ctx, 1)
	require.NoError(t, err)
	value.Status = order.StatusProcessing
	updated, err := repository.Update(ctx, value)
	require.NoError(t, err)
	value.Items[0].Name = "Modified update input"
	updated.History[0].Status = order.StatusCancelled
	stored, err := repository.GetByID(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, order.StatusProcessing, stored.Status)
	require.Equal(t, "Keyboard", stored.Items[0].Name)
	require.Equal(t, order.StatusNew, stored.History[0].Status)
}

func TestRepositoryListAndMissing(t *testing.T) {
	ctx := context.Background()
	repository := memory.NewOrderRepository()
	values, err := repository.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{}, values)
	for i := 1; i <= 3; i++ {
		value, err := repository.Create(ctx, order.Order{})
		require.NoError(t, err)
		require.Equal(t, int64(i), value.ID)
	}
	values, err = repository.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{{ID: 1}, {ID: 2}, {ID: 3}}, values)
	for _, id := range []int64{-1, 0, 4} {
		_, err := repository.GetByID(ctx, id)
		require.ErrorIs(t, err, order.ErrOrderNotFound)
		_, err = repository.Update(ctx, order.Order{ID: id})
		require.ErrorIs(t, err, order.ErrOrderNotFound)
	}
}
