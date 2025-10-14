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

	return indexStore2Redis(splitter, indexer, dirPath)
}

// 将对应有关信息存储到 redis 当中, 这里的 data 目录应该是作为映射到容器外的内容
// 支持递归遍历子目录，读取所有 .md 文件
func indexStore2Redis(splitter document.Transformer, indexer *ri.Indexer, dirPath string) error {

	_, err := os.Stat(dirPath)
	if os.IsNotExist(err) {
		_ = os.MkdirAll(dirPath, 0755)
		log.Printf("Created directory: %s. Please add your markdown files to this directory.", dirPath)
		return fmt.Errorf("directory created, please add markdown files to: %s", dirPath)
	}

	//这里可以考虑动态增量部分，开一个 go func 来监督文件夹变化
	var allDocs []*schema.Document

	// 使用 filepath.WalkDir 递归遍历所有子目录
	err = filepath.WalkDir(dirPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			log.Printf("Error accessing path %s: %v", path, err)
			return err
		}

		// 跳过目录，只处理文件
		if d.IsDir() {
			return nil
		}

		// 只处理 .md 文件
		if filepath.Ext(d.Name()) != ".md" {
			return nil
		}

		// 读取文件内容
		content, err := os.ReadFile(path)
		if err != nil {
			log.Printf("Failed to read file: %s, error: %v", path, err)
			return nil // 继续处理其他文件
		}

		// 计算相对路径，方便识别文件来源
		relPath, err := filepath.Rel(dirPath, path)
		if err != nil {
			relPath = path
		}

		doc := &schema.Document{
			ID:      path,
			Content: string(content),
			MetaData: map[string]any{
				"filename": d.Name(),
				"filepath": path,
				"relpath":  relPath, // 相对路径，如 "qq/xxx.md" 或 "wechat/xxx.md"
			},
		}

		allDocs = append(allDocs, doc)
		log.Printf("Found markdown file: %s", relPath)

		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to walk directory: %v", err)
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
