package chatModel


import (
    "context"
    "os"
    
    "github.com/cloudwego/eino/components/model"
    "github.com/cloudwego/eino-ext/components/model/openai"
)

func NewChatModel(ctx context.Context) model.ToolCallingChatModel {
    chatModel, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
        APIKey:  os.Getenv("OPENAI_API_KEY"),  
        Model:   os.Getenv("CHAT_MODEL_NAME"), 
        BaseURL: os.Getenv("BASEURL"),         
    })
    
    if err != nil {
        panic(err)
    }
    
    return chatModel
}