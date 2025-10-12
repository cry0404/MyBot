package rag

import( 
	"os"
"context"
"github.com/cloudwego/eino/components/embedding"
"github.com/cloudwego/eino-ext/components/embedding/openai"
)


func NewEmbedder(ctx context.Context) embedding.Embedder{
	embedder, err := openai.NewEmbedder(ctx, &openai.EmbeddingConfig{
		APIKey: os.Getenv("EMBED_API_KEY"),
		Model: os.Getenv("MODEL_NAME"),
		BaseURL: os.Getenv("BASEURL"),
	})
	defer func() {
		recover()
	}()
	if err != nil {
		panic(err)
	}
	return embedder

}