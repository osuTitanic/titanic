package chat

import (
	"github.com/osuTitanic/titanic/services/anchor/internal/clients/bancho"
)

type Message struct {
	sender  bancho.Client
	content string
	target  string
}

func NewMessage(sender bancho.Client, content string, target string) *Message {
	return &Message{
		sender:  sender,
		content: content,
		target:  target,
	}
}

func (msg *Message) Sender() string {
	return msg.sender.Name()
}

func (msg *Message) Content() string {
	return msg.content
}

func (msg *Message) Target() string {
	return msg.target
}

func (msg *Message) SenderId() int32 {
	return msg.sender.Id()
}
