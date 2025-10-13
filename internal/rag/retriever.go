package rag

import (
	"context"
	rr "github.com/cloudwego/eino-ext/components/retriever/redis"
	"github.com/cloudwego/eino/components/embedding"
	"github.com/redis/go-redis/v9"
)

func NewRetriever(client *redis.Client, embedder embedding.Embedder, indexName string) *rr.Retriever {
	ctx := context.Background()
	r, err := rr.NewRetriever(ctx, &rr.RetrieverConfig{
		Client:    client,
		Index:     indexName, // created index name
		Embedding: embedder,  // replace with real embedding.
	})

	if err != nil {
		return nil
	}
/*
	log.Println("=== Starting retrieval test ===")
	log.Printf("Querying for: 'docker'")

	docs, err := r.Retrieve(ctx, "docker")
	if err != nil {
		log.Printf("ERROR: %v", err) // 添加这行，看看是否有错误
		panic(err)
	}

	log.Printf("Retrieved %d documents", len(docs)) // 添加这行，看看返回多少

	for _, doc := range docs {
		fmt.Printf("id:%s, content:%v\n", doc.ID, doc.Content)
	}

	log.Println("=== Retrieval test complete ===") // 添加这行
	*/
	return r
}
