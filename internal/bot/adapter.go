package bot


type UnifiedMessage struct {

}

type UnifiedResponse struct{

}

type PlatformAdapter interface {
	Listen() (<-chan UnifiedMessage, error)

	Send(resp UnifiedResponse) error

	Start() error

	Stop() error
}