package rag

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino-ext/components/document/transformer/splitter/markdown"
	ri "github.com/cloudwego/eino-ext/components/indexer/redis"
	"github.com/cloudwego/eino/components/document"
	"github.com/cloudwego/eino/components/embedding"
	"github.com/cloudwego/eino/schema"

	"github.com/redis/go-redis/v9"
)

const (
	maxFileSize        = 100 * 1024 * 1024 // 100MB 文件大小上限（超过直接跳过）
	largeFileThreshold = 1 * 1024 * 1024   // 1MB 以上视为大文件，需要分段读取
	segmentSize        = 500 * 1024        // 每段 500KB
	maxChunkRunes      = 2000              // 每个分块最大字符数
	storeBatchSize     = 50                // 每批次存储的分块数
	maxFilesPerBatch   = 10                // 每批次处理的文件数
	maxLinesPerSegment = 10000             // 每段最大行数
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

	// 分批处理文件
	var currentBatch []*schema.Document
	totalIndexed := 0
	totalFiles := 0
	skippedFiles := 0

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

		fileInfo, err := d.Info()
		if err != nil {
			log.Printf("Failed to get file info: %s, error: %v", path, err)
			return nil
		}

		// 跳过超大文件（超过上限）
		if fileInfo.Size() > maxFileSize {
			log.Printf("Skipping extremely large file (%.2f MB, exceeds limit): %s",
				float64(fileInfo.Size())/1024/1024, d.Name())
			skippedFiles++
			return nil
		}

		relPath, err := filepath.Rel(dirPath, path)
		if err != nil {
			relPath = path
		}

		totalFiles++

		if fileInfo.Size() > largeFileThreshold {
			log.Printf("Found LARGE markdown file [%d]: %s (%.2f MB) - will split into segments",
				totalFiles, relPath, float64(fileInfo.Size())/1024/1024)

			segments, err := readLargeFileInSegments(path, relPath, d.Name())
			if err != nil {
				log.Printf("Failed to read large file: %s, error: %v", path, err)
				return nil
			}

			log.Printf("  → Split into %d segments", len(segments))

			// 将所有段添加到当前批次
			for _, segment := range segments {
				currentBatch = append(currentBatch, segment)

				// 达到批次限制，处理当前批次
				if len(currentBatch) >= maxFilesPerBatch {
					indexed, err := processBatch(splitter, indexer, currentBatch, totalIndexed)
					if err != nil {
						log.Printf("Batch processing error (continuing): %v", err)
					} else {
						totalIndexed += indexed
					}
					currentBatch = nil
				}
			}
		} else {
			// 普通文件，一次性读取
			content, err := os.ReadFile(path)
			if err != nil {
				log.Printf("Failed to read file: %s, error: %v", path, err)
				return nil
			}

			doc := &schema.Document{
				ID:      path,
				Content: string(content),
				MetaData: map[string]any{
					"filename": d.Name(),
					"filepath": path,
					"relpath":  relPath,
				},
			}

			currentBatch = append(currentBatch, doc)
			log.Printf("✓ Found markdown file [%d]: %s (%.2f KB)",
				totalFiles, relPath, float64(fileInfo.Size())/1024)
		}

		// 达到批次文件数限制，处理当前批次
		if len(currentBatch) >= maxFilesPerBatch {
			indexed, err := processBatch(splitter, indexer, currentBatch, totalIndexed)
			if err != nil {
				log.Printf("Batch processing error (continuing): %v", err)
			} else {
				totalIndexed += indexed
			}
			currentBatch = nil // 清空当前批次
		}

		return nil
	})

	if err != nil {
		return fmt.Errorf("failed to walk directory: %v", err)
	}

	// 处理剩余的文件
	if len(currentBatch) > 0 {
		indexed, err := processBatch(splitter, indexer, currentBatch, totalIndexed)
		if err != nil {
			log.Printf("Final batch processing error: %v", err)
		} else {
			totalIndexed += indexed
		}
	}

	log.Printf("\n=== Indexing Summary ===")
	log.Printf("Total files found: %d", totalFiles)
	log.Printf("Files skipped: %d", skippedFiles)
	log.Printf("Chunks indexed: %d", totalIndexed)
	log.Printf("=======================\n")

	if totalFiles == 0 {
		return fmt.Errorf("no markdown files found in: %v", dirPath)
	}

	return nil
}

// readLargeFileInSegments 分段读取大文件，避免一次性加载过大内容
func readLargeFileInSegments(filePath, relPath, filename string) ([]*schema.Document, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	var segments []*schema.Document
	var currentSegment strings.Builder
	var lineCount int
	segmentIndex := 0

	scanner := bufio.NewScanner(file)
	// 设置更大的缓冲区，处理长行
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024) // 1MB 缓冲区

	for scanner.Scan() {
		line := scanner.Text()
		currentSegment.WriteString(line)
		currentSegment.WriteString("\n")
		lineCount++

		// 检查是否达到段的大小限制
		if lineCount >= maxLinesPerSegment || currentSegment.Len() >= segmentSize {
			// 创建一个段
			segmentIndex++
			segments = append(segments, &schema.Document{
				ID:      fmt.Sprintf("%s_segment_%d", filePath, segmentIndex),
				Content: currentSegment.String(),
				MetaData: map[string]any{
					"filename":      filename,
					"filepath":      filePath,
					"relpath":       relPath,
					"segment_index": segmentIndex,
					"is_segment":    true,
					"total_lines":   lineCount,
				},
			})

			// 重置计数器
			currentSegment.Reset()
			lineCount = 0
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading file: %w", err)
	}

	// 处理最后一个段（如果有剩余内容）
	if currentSegment.Len() > 0 {
		segmentIndex++
		segments = append(segments, &schema.Document{
			ID:      fmt.Sprintf("%s_segment_%d", filePath, segmentIndex),
			Content: currentSegment.String(),
			MetaData: map[string]any{
				"filename":      filename,
				"filepath":      filePath,
				"relpath":       relPath,
				"segment_index": segmentIndex,
				"is_segment":    true,
				"total_lines":   lineCount,
			},
		})
	}

	return segments, nil
}

// processBatch 处理一批文档：分块 -> 过滤 -> 存储
func processBatch(splitter document.Transformer, indexer *ri.Indexer, docs []*schema.Document, startIndex int) (int, error) {
	if len(docs) == 0 {
		return 0, nil
	}

	log.Printf("\n--- Processing batch of %d files ---", len(docs))

	// 分块
	splitDocs, err := splitter.Transform(context.Background(), docs)
	if err != nil {
		return 0, fmt.Errorf("failed to split documents: %w", err)
	}

	log.Printf("Split into %d chunks", len(splitDocs))

	// 过滤和处理分块
	validDocs := make([]*schema.Document, 0)
	for i, doc := range splitDocs {
		// 跳过空分块
		content := strings.TrimSpace(doc.Content)
		if len(content) == 0 {
			continue
		}

		// 检查和截断过长的分块
		runeCount := utf8.RuneCountInString(content)
		if runeCount > maxChunkRunes {
			runes := []rune(content)
			doc.Content = string(runes[:maxChunkRunes]) + "\n...[truncated]"
			log.Printf("Truncated chunk %d from %d to %d chars", i, runeCount, maxChunkRunes)
		} else {
			doc.Content = content
		}

		// 设置分块 ID
		if doc.ID == "" {
			doc.ID = fmt.Sprintf("chunk_%d", startIndex+len(validDocs)+1)
		} else {
			doc.ID = fmt.Sprintf("%s_chunk_%d", doc.ID, i+1)
		}

		validDocs = append(validDocs, doc)
	}

	if len(validDocs) == 0 {
		log.Printf("No valid chunks after filtering")
		return 0, nil
	}

	// 分批次存储（进一步细分，避免 API 限制）
	totalStored := 0
	for i := 0; i < len(validDocs); i += storeBatchSize {
		end := i + storeBatchSize
		if end > len(validDocs) {
			end = len(validDocs)
		}

		batch := validDocs[i:end]
		log.Printf("Storing chunks %d-%d of %d...", i+1, end, len(validDocs))

		ids, err := indexer.Store(context.Background(), batch)
		if err != nil {
			log.Printf("Failed to store batch %d-%d: %v", i+1, end, err)

			continue
		}

		totalStored += len(ids)
		log.Printf("✓ Stored %d chunks successfully", len(ids))
	}

	log.Printf("Batch complete: %d/%d chunks stored\n", totalStored, len(validDocs))
	return totalStored, nil
}
