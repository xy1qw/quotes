package quotes

//go:generate sqlc generate -f sqlc.yaml
//go:generate oapi-codegen -config oapi.client.yaml api/exchange_rate.client.yaml
//go:generate oapi-codegen -config oapi.server.yaml api/currency_quote.yaml
