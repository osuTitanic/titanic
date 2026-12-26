package osu

import (
	"fmt"

	"github.com/Lekuruu/chio-go"
)

type PacketHandler[T any] func(client *OsuClient, data T) error

var PacketHandlers = make(map[chio.PacketId]PacketHandler[any])

func RegisterHandler[T any](id chio.PacketId, handler PacketHandler[T]) {
	PacketHandlers[id] = func(client *OsuClient, data any) error {
		if data == nil {
			var arg T
			return handler(client, arg)
		}

		packet, ok := data.(T)
		if !ok {
			return fmt.Errorf("packet %v: expected %T, got %T", id, new(T), data)
		}
		return handler(client, packet)
	}
}

func DispatchHandler(packet *chio.BanchoPacket, client *OsuClient) error {
	handler, ok := PacketHandlers[packet.Id]
	if !ok {
		return fmt.Errorf("unhandled packet: '%s'", packet.Id.String())
	}
	return handler(client, packet.Data)
}
