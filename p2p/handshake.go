package p2p

type HandshakeFunc func(any)

func NOPHandshakeFunc(any) error { return nil }
