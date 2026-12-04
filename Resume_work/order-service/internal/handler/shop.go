package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"example.com/order-service/internal/auth"
	shopv1 "example.com/order-service/proto"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Shop struct {
	Catalog shopv1.CatalogClient
	Cart    shopv1.CartClient
	Logger  *slog.Logger
}

type ProductResponse struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Price int64  `json:"price"`
}

type CartItemInput struct {
	ProductID int64 `json:"product_id" minimum:"1"`
	Quantity  int32 `json:"quantity" minimum:"1"`
}

func (s *Shop) routes(r chi.Router) {
	r.Get("/api/v1/catalog", s.catalog)
	r.Get("/api/v1/cart", s.cart)
	r.Put("/api/v1/cart/items", s.putItem)
	r.Delete("/api/v1/cart", s.clear)
}

func (s *Shop) reply(w http.ResponseWriter, r *http.Request, value any, err error) {
	if err == nil {
		writeJSON(w, http.StatusOK, value)
		return
	}
	s.Logger.Error("gRPC request failed", "error", err, "path", r.URL.Path)
	switch status.Code(err) {
	case codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, "invalid cart item", "INVALID_CART_ITEM")
	case codes.NotFound:
		writeError(w, http.StatusNotFound, "product not found", "PRODUCT_NOT_FOUND")
	default:
		writeError(w, http.StatusServiceUnavailable, "service unavailable", "SERVICE_UNAVAILABLE")
	}
}

// catalog godoc
// @Summary Каталог товаров (gRPC Catalog)
// @Tags shop
// @Security BearerAuth
// @Produce json
// @Success 200 {array} ProductResponse
// @Failure 401 {object} errorResponse
// @Failure 503 {object} errorResponse
// @Router /api/v1/catalog [get]
func (s *Shop) catalog(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	result, err := s.Catalog.List(ctx, &shopv1.Empty{})
	if err != nil {
		s.reply(w, r, nil, err)
		return
	}
	items := make([]ProductResponse, 0, len(result.Items))
	for _, p := range result.Items {
		items = append(items, ProductResponse{p.Id, p.Name, p.Price})
	}
	s.reply(w, r, items, nil)
}

// cart godoc
// @Summary Корзина пользователя из JWT (gRPC Cart)
// @Tags shop
// @Security BearerAuth
// @Produce json
// @Success 200 {array} CartItemInput
// @Failure 401 {object} errorResponse
// @Failure 503 {object} errorResponse
// @Router /api/v1/cart [get]
func (s *Shop) cart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	result, err := s.Cart.Get(ctx, &shopv1.User{Id: auth.UserID(ctx)})
	if err != nil {
		s.reply(w, r, nil, err)
		return
	}
	items := make([]CartItemInput, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, CartItemInput{item.ProductId, item.Quantity})
	}
	s.reply(w, r, items, nil)
}

// putItem godoc
// @Summary Установить количество товара в корзине
// @Description Шлюз проверяет существование товара через Catalog; повторный PUT заменяет количество.
// @Tags shop
// @Security BearerAuth
// @Accept json
// @Produce json
// @Param item body CartItemInput true "Товар и количество"
// @Success 200 {object} healthResponse
// @Failure 400 {object} errorResponse
// @Failure 401 {object} errorResponse
// @Failure 403 {object} errorResponse
// @Failure 404 {object} errorResponse
// @Failure 503 {object} errorResponse
// @Router /api/v1/cart/items [put]
func (s *Shop) putItem(w http.ResponseWriter, r *http.Request) {
	var input CartItemInput
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.ProductID <= 0 || input.Quantity <= 0 {
		writeError(w, http.StatusBadRequest, "positive product_id and quantity required", "INVALID_CART_ITEM")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if _, err := s.Catalog.Get(ctx, &shopv1.ProductID{Id: input.ProductID}); err != nil {
		s.reply(w, r, nil, err)
		return
	}
	_, err := s.Cart.PutItem(ctx, &shopv1.PutItemRequest{UserId: auth.UserID(ctx), Item: &shopv1.CartItem{ProductId: input.ProductID, Quantity: input.Quantity}})
	s.reply(w, r, healthResponse{Status: "ok"}, err)
}

// clear godoc
// @Summary Очистить корзину пользователя
// @Tags shop
// @Security BearerAuth
// @Produce json
// @Success 200 {object} healthResponse
// @Failure 401 {object} errorResponse
// @Failure 403 {object} errorResponse
// @Failure 503 {object} errorResponse
// @Router /api/v1/cart [delete]
func (s *Shop) clear(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	_, err := s.Cart.Clear(ctx, &shopv1.User{Id: auth.UserID(ctx)})
	s.reply(w, r, healthResponse{Status: "ok"}, err)
}
