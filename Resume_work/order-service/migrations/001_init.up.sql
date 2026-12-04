CREATE TABLE orders (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    total_price BIGINT NOT NULL CHECK (total_price > 0),
    status TEXT NOT NULL CHECK (status IN ('new','processing','completed','cancelled')),
    created_at TIMESTAMPTZ NOT NULL
);
CREATE TABLE order_items (
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    price BIGINT NOT NULL CHECK (price > 0),
    PRIMARY KEY (order_id, position)
);
CREATE TABLE order_status_history (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('new','processing','completed','cancelled')),
    changed_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX history_order_id ON order_status_history(order_id, id);
CREATE TABLE catalog_products (
    id BIGINT PRIMARY KEY CHECK (id > 0),
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    price BIGINT NOT NULL CHECK (price > 0)
);
INSERT INTO catalog_products VALUES (1, 'Keyboard', 500000), (2, 'Mouse', 150000);
CREATE TABLE cart_items (
    user_id TEXT NOT NULL CHECK (length(user_id) > 0),
    product_id BIGINT NOT NULL CHECK (product_id > 0),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (user_id, product_id)
);
