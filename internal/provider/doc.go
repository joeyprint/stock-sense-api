// Package provider will hold the Alpaca and Finnhub clients (B1, B3, B4)
// with a token-bucket rate limiter per provider (B6):
// Alpaca Basic 200 requests/min, Finnhub free about 60 requests/min.
package provider
