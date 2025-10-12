package rag

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"log"
	"path/filepath"

	"github.com/cloudwego/eino-ext/components/document/transformer/splitter/markdown"
	ri "github.com/cloudwego/eino-ext/components/indexer/redis"
	"github.com/cloudwego/eino/components/document"
	"github.com/cloudwego/eino/components/embedding"
	"github.com/cloudwego/eino/schema"

	//"github.com/cloudwego/eino/components/embedding"
	//	"github.com/cloudwego/eino/schema"
	"github.com/redis/go-redis/v9"
)

// 这里是 indexer 注册索引
func Newindexer(client *redis.Client, embedder embedding.Embedder) *ri.Indexer {
	ctx := context.Background()
	//读取相关 md 文档
	indexer, err := ri.NewIndexer(ctx, &ri.IndexerConfig{
		Client:           client,
		KeyPrefix:        "me:", //代表 me 的构建
		DocumentToHashes: nil,
		BatchSize:        5,
		Embedding:        embedder,
	})
	if err != nil {
		log.Fatalf("failed to create indexer: %v", err)
	}

	return indexer
}

func NewSplitter(ctx context.Context) document.Transformer {
	splitter, err := markdown.NewHeaderSplitter(ctx, &markdown.HeaderConfig{
		Headers: map[string]string{
			"#":    "h1",
			"##":   "h2",
			"###":  "h3",
			"####": "h4",
		},
		TrimHeaders: false, //保留对应的小标题

	})

	if err != nil {
		return nil
	}

	return splitter
}


func IndexStore2Redis(splitter document.Transformer, indexer *ri.Indexer, dirPath string) error {


	return  indexStore2Redis(splitter, indexer, dirPath)
}
// 将对应有关信息存储到 redis 当中, 这里的 data 目录应该是作为映射到容器外的内容
func indexStore2Redis(splitter document.Transformer, indexer *ri.Indexer, dirPath string) error {

	_, err := os.Stat(dirPath)
	if os.IsExist(err) {
		_ = os.MkdirAll(dirPath, 0755)
		log.Fatal("please move your data to dirPath :", dirPath)

	}

	files, err := os.ReadDir(dirPath)

	if err != nil {
		return fmt.Errorf("failed to read dir: %v", err)
	}
	//这里可以考虑动态增量部分，开一个 go func 来监督文件夹变化
	var allDocs []*schema.Document
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".md" {
			continue
		}
		filePath := filepath.Join(dirPath, file.Name())
		content, err := os.ReadFile(filePath)

		if err != nil {
			log.Printf("failed to read file: %s", file.Name())
			continue
		}

		doc := &schema.Document{
			ID:      filePath,
			Content: string(content),
			MetaData: map[string]any{
				"filename": file.Name(),
				"filepath": filePath,
			},
		}

		allDocs = append(allDocs, doc)
	}

	//开始处理 docs

	if len(allDocs) == 0 {
		return fmt.Errorf("no markdown files found in: %v", dirPath)
	}

	splitDocs, err := splitter.Transform(context.Background(), allDocs)

	if err != nil {
		return fmt.Errorf("failed to split documents: %v", err)
	}

	for i, doc := range splitDocs {
		if doc.ID == "" {
			doc.ID = strconv.Itoa(i + 1)
		} else {
			doc.ID = fmt.Sprintf("%s_chunk_%d", doc.ID, i+1)
		}
	}

	ids, err := indexer.Store(context.Background(), splitDocs)
	if err != nil {
		return fmt.Errorf("failed to store documents: %w", err)
	}

	fmt.Printf("Successfully indexed %d documents (split from %d files)\n",
		len(ids), len(allDocs))
	return nil

}
