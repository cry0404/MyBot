package main


import (

	"log"
	"context"
	"github.com/joho/godotenv"
	"ragTest/internal/rag"
	"ragTest/internal/redis"
	//ri "github.com/redis/go-redis/v9"
)
/*
type Config struct {
	redis  *ri.Client
	indexer
	retriever
	embedder
}*/

func main(){
	
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}
	indexName := "me"
	keyPrefix := "me:"
	dim := 1024
	ctx := context.Background()
	redis, err := redis.NewRedis(ctx, indexName, keyPrefix, dim)
	if err != nil{
		log.Fatal("create redis failed: ", err)
	}
	embedder := rag.NewEmbedder(ctx)
	splitter := rag.NewSplitter(ctx)
	indexer  := rag.Newindexer(redis, embedder)
	

	err = rag.IndexStore2Redis(splitter, indexer, "./posts")

	if err != nil {
		log.Fatal("failed to create index in redis: ", err)
	}

	_ = rag.NewRetriver(redis, embedder, indexName)





}