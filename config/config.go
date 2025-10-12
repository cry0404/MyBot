package config


import (
	//"github.com/spf13/viper"
)

type Config struct {
	Embedder 		EmbedderConfig
	ChatModel		ChatModelConfig
	Redis			RedisConfig
}

type EmbedderConfig struct {

}

type ChatModelConfig struct {

}

type RedisConfig struct {

}