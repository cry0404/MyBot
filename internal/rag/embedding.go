package rag

import (
	"context"
	"me/config"

	"github.com/cloudwego/eino-ext/components/embedding/openai"
	"github.com/cloudwego/eino/components/embedding"
)



func NewEmbedder(ctx context.Context, cfg config.EmbedderConfig) embedding.Embedder {
	embedder, err := openai.NewEmbedder(ctx, &openai.EmbeddingConfig{
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
		BaseURL: cfg.BaseURL,
	})
	if err != nil {
		panic(err)
	}
	return embedder
}
