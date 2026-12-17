-- +goose Up
-- AI insight per stock and trading day (B13): written by the ai-insight job for watchlist stocks
-- and on first view for others. One row per day, so reruns and weekends make no new AI calls.
CREATE TABLE ai_insights (
    symbol          TEXT NOT NULL REFERENCES symbols(symbol),
    as_of_date      DATE NOT NULL, -- trading day of the signal it was written from
    model           TEXT NOT NULL,
    score           INT NOT NULL,
    label           TEXT NOT NULL,
    change_percent  DOUBLE PRECISION NOT NULL,
    importance      TEXT NOT NULL CHECK (importance IN ('HIGH', 'MEDIUM', 'LOW')),
    summary         TEXT NOT NULL,
    points          JSONB NOT NULL, -- ["…", "…"]
    news            JSONB NOT NULL, -- [{headline, source, url, publishedAt, why, stance}]
    input_tokens    INT NOT NULL,
    output_tokens   INT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (symbol, as_of_date)
);

-- Market-wide news picked once a day by the job.
CREATE TABLE market_insights (
    as_of_date     DATE PRIMARY KEY,
    model          TEXT NOT NULL,
    items          JSONB NOT NULL, -- [{headline, source, url, publishedAt, why}]
    input_tokens   INT NOT NULL,
    output_tokens  INT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE market_insights;
DROP TABLE ai_insights;
