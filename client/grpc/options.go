package grpc

type Options struct {
	MaxRecvMsgSize int
	MaxSendMsgSize int
}

type Option func(*Options)

// MaxMsgSize sets both the maximum message size the client can receive and send.
// A value of 0 (default) keeps the gRPC library defaults (4MB receive, MaxInt32 send).
func MaxMsgSize(size int) Option {
	return func(opts *Options) {
		opts.MaxRecvMsgSize = size
		opts.MaxSendMsgSize = size
	}
}

// MaxRecvMsgSize sets the maximum message size in bytes the client can receive.
// A value of 0 (default) keeps the gRPC library default (4MB).
func MaxRecvMsgSize(size int) Option {
	return func(opts *Options) {
		opts.MaxRecvMsgSize = size
	}
}

// MaxSendMsgSize sets the maximum message size in bytes the client can send.
// A value of 0 (default) keeps the gRPC library default (MaxInt32).
func MaxSendMsgSize(size int) Option {
	return func(opts *Options) {
		opts.MaxSendMsgSize = size
	}
}

func newOptions(opts ...Option) Options {
	opt := Options{}
	for _, o := range opts {
		o(&opt)
	}
	return opt
}
