package config

import (
	"fmt"

	"github.com/spf13/viper"
)

type Config struct {
	Embedder  EmbedderConfig  `mapstructure:"embedder"`
	ChatModel ChatModelConfig `mapstructure:"chat_model"`
	Redis     RedisConfig     `mapstructure:"redis"`
	RAG       RAGConfig       `mapstructure:"rag"`
}

type EmbedderConfig struct {
	APIKey  string `mapstructure:"api_key"`
	Model   string `mapstructure:"model"`
	BaseURL string `mapstructure:"base_url"`
}

type ChatModelConfig struct {
	APIKey  string `mapstructure:"api_key"`
	Model   string `mapstructure:"model"`
	BaseURL string `mapstructure:"base_url"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type RAGConfig struct {
	IndexName string `mapstructure:"index_name"`
	KeyPrefix string `mapstructure:"key_prefix"`
	DocsDir   string `mapstructure:"docs_dir"`
	TopK      int    `mapstructure:"top_k"`
	Dimension int    `mapstructure:"dimension"`
}

func LoadConfig() (*Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AddConfigPath("./config")

	viper.SetEnvPrefix("ME")
	viper.AutomaticEnv()


	viper.BindEnv("embedder.api_key", "ME_EMBED_API_KEY")
	viper.BindEnv("embedder.model", "ME_EMBED_MODEL_NAME")
	viper.BindEnv("embedder.base_url", "ME_EMBED_BASEURL")

	viper.BindEnv("chat_model.api_key", "ME_OPENAI_API_KEY")
	viper.BindEnv("chat_model.model", "ME_CHAT_MODEL_NAME")
	viper.BindEnv("chat_model.base_url", "ME_OPENAI_BASE_URL")

	viper.BindEnv("redis.addr", "ME_REDIS_ADDR")
	viper.BindEnv("redis.password", "ME_REDIS_PASSWORD")
	viper.BindEnv("redis.db", "ME_REDIS_DB")

	viper.BindEnv("rag.index_name", "ME_INDEX_NAME")
	viper.BindEnv("rag.key_prefix", "ME_KEY_PREFIX")
	viper.BindEnv("rag.docs_dir", "ME_DOCS_DIR")
	viper.BindEnv("rag.top_k", "ME_TOP_K")
	viper.BindEnv("rag.dimension", "ME_DENSION") 


	viper.SetDefault("embedder.api_key", "")
	viper.SetDefault("embedder.model", "text-embedding-3-small")
	viper.SetDefault("embedder.base_url", "https://api.openai.com/v1")

	viper.SetDefault("chat_model.api_key", "")
	viper.SetDefault("chat_model.model", "gpt-4")
	viper.SetDefault("chat_model.base_url", "https://api.openai.com/v1")

	viper.SetDefault("redis.addr", "localhost:6379")
	viper.SetDefault("redis.password", "123456")
	viper.SetDefault("redis.db", 0)

	viper.SetDefault("rag.index_name", "me")
	viper.SetDefault("rag.key_prefix", "me:")
	viper.SetDefault("rag.docs_dir", "./posts")
	viper.SetDefault("rag.top_k", 5)
	viper.SetDefault("rag.dimension", 1024)

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			fmt.Println("配置文件未找到，使用默认值和环境变量")
		} else {
			return nil, fmt.Errorf("读取配置文件失败: %w", err)
		}
	}

	var config Config
	if err := viper.Unmarshal(&config); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}

	return &config, nil
}
