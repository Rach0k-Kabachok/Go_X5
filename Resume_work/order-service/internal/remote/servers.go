package remote

import (
	"context"
	"errors"
	"time"

	shopv1 "example.com/order-service/proto"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CatalogServer struct {
	shopv1.UnimplementedCatalogServer
	Pool *pgxpool.Pool
}

func (s *CatalogServer) List(ctx context.Context, _ *shopv1.Empty) (*shopv1.Products, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := s.Pool.Query(ctx, "SELECT id,name,price FROM catalog_products ORDER BY id")
	if err != nil {
		return nil, status.Error(codes.Internal, "catalog query failed")
	}
	defer rows.Close()
	result := &shopv1.Products{Items: []*shopv1.Product{}}
	for rows.Next() {
		p := new(shopv1.Product)
		if err = rows.Scan(&p.Id, &p.Name, &p.Price); err != nil {
			return nil, status.Error(codes.Internal, "catalog scan failed")
		}
		result.Items = append(result.Items, p)
	}
	if rows.Err() != nil {
		return nil, status.Error(codes.Internal, "catalog read failed")
	}
	return result, nil
}

func (s *CatalogServer) Get(ctx context.Context, in *shopv1.ProductID) (*shopv1.Product, error) {
	if in.Id <= 0 {
		return nil, status.Error(codes.InvalidArgument, "positive product id required")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	p := new(shopv1.Product)
	err := s.Pool.QueryRow(ctx, "SELECT id,name,price FROM catalog_products WHERE id=$1", in.Id).Scan(&p.Id, &p.Name, &p.Price)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, status.Error(codes.NotFound, "product not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "catalog query failed")
	}
	return p, nil
}

type CartServer struct {
	shopv1.UnimplementedCartServer
	Pool *pgxpool.Pool
}

func (s *CartServer) Get(ctx context.Context, in *shopv1.User) (*shopv1.CartItems, error) {
	if in.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "user required")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := s.Pool.Query(ctx, "SELECT product_id,quantity FROM cart_items WHERE user_id=$1 ORDER BY product_id", in.Id)
	if err != nil {
		return nil, status.Error(codes.Internal, "cart query failed")
	}
	defer rows.Close()
	result := &shopv1.CartItems{Items: []*shopv1.CartItem{}}
	for rows.Next() {
		item := new(shopv1.CartItem)
		if err = rows.Scan(&item.ProductId, &item.Quantity); err != nil {
			return nil, status.Error(codes.Internal, "cart scan failed")
		}
		result.Items = append(result.Items, item)
	}
	if rows.Err() != nil {
		return nil, status.Error(codes.Internal, "cart read failed")
	}
	return result, nil
}

func (s *CartServer) PutItem(ctx context.Context, in *shopv1.PutItemRequest) (*shopv1.Empty, error) {
	if in.UserId == "" || in.Item == nil || in.Item.ProductId <= 0 || in.Item.Quantity <= 0 {
		return nil, status.Error(codes.InvalidArgument, "user, product and positive quantity required")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.Pool.Exec(ctx, "INSERT INTO cart_items(user_id,product_id,quantity) VALUES($1,$2,$3) ON CONFLICT(user_id,product_id) DO UPDATE SET quantity=excluded.quantity", in.UserId, in.Item.ProductId, in.Item.Quantity)
	if err != nil {
		return nil, status.Error(codes.Internal, "cart write failed")
	}
	return &shopv1.Empty{}, nil
}

func (s *CartServer) Clear(ctx context.Context, in *shopv1.User) (*shopv1.Empty, error) {
	if in.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "user required")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err := s.Pool.Exec(ctx, "DELETE FROM cart_items WHERE user_id=$1", in.Id); err != nil {
		return nil, status.Error(codes.Internal, "cart delete failed")
	}
	return &shopv1.Empty{}, nil
}
