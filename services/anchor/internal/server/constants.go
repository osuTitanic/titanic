package server

type ProtocolType uint8

const (
	ProtocolTypeTcp ProtocolType = iota
	ProtocolTypeHttp
	ProtocolTypeWs
)
