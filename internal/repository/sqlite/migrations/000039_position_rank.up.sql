-- Ranks order positions from the most senior (lower value) to the least
-- senior. Positions with equal ranks fall back to alphabetical order.
ALTER TABLE positions
ADD COLUMN rank INTEGER NOT NULL DEFAULT 100;

CREATE INDEX idx_positions_company_rank ON positions (company_id, rank);
