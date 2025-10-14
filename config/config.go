package config

import (
	"fmt"
	"github.com/spf13/viper"
	"strconv"
)

type LogLevel int

const (
	LogLevelDebug LogLevel = iota
	LogLevelInfo
	LogLevelWarn
	LogLevelError
)

func (l *LogLevel) UnmarshalText(text []byte) error {
	switch string(text) {
	case "debug":
		*l = LogLevelDebug
	case "info":
		*l = LogLevelInfo
	case "warn":
		*l = LogLevelWarn
	case "error":
		*l = LogLevelError
	default:
		if val, err := strconv.Atoi(string(text)); err == nil {
			*l = LogLevel(val)
			return nil
		}
		return fmt.Errorf("invalid log level: %s", text)
	}
	return nil
}

func (l LogLevel) String() string {
	switch l {
	case LogLevelDebug:
		return "debug"
	case LogLevelInfo:
		return "info"
	case LogLevelWarn:
		return "warn"
	case LogLevelError:
		return "error"
	default:
		return fmt.Sprintf("unknown(%d)", l)
	}
}

type Config struct {
	Embedder  EmbedderConfig  `mapstructure:"embedder"`
	ChatModel ChatModelConfig `mapstructure:"chat_model"`
	Redis     RedisConfig     `mapstructure:"redis"`
	RAG       RAGConfig       `mapstructure:"rag"`
	Bot       BotConfig       `mapstructure:"bot"`
	Log       LogLevel        `mapstructure:"log"`
}

type BotConfig struct {
	QQ QQConfig `mapstructure:"qq"`
}

type QQConfig struct {
	Enabled     bool   `mapstructure:"enabled"`
	NapCatWSURL string `mapstructure:"napcat_ws_url"`
	AccessToken string `mapstructure:"access_token"`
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

	viper.BindEnv("bot.qq.enabled", "ME_QQ_ENABLED")
	viper.BindEnv("bot.qq.napcat_ws_url", "ME_QQ_NAPCAT_WS_URL")
	viper.BindEnv("bot.qq.access_token", "ME_QQ_ACCESS_TOKEN")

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
	viper.SetDefault("log", "info")
	viper.SetDefault("bot.qq.enabled", false)
	viper.SetDefault("bot.qq.napcat_ws_url", "ws://localhost:3001")
	viper.SetDefault("bot.qq.access_token", "")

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
