package slave

// Server is the historical name of Slave.
// Deprecated: use Slave.
type Server = Slave

// SrvSession is the historical name of SlaveSession.
// Deprecated: use SlaveSession.
type SrvSession = SlaveSession

// ServerSpecial is the historical name of SlaveSpecial.
// Deprecated: use SlaveSpecial.
type ServerSpecial = SlaveSpecial

// ServerHandlerInterface is the historical name of Handler.
// Deprecated: use Handler.
type ServerHandlerInterface = Handler

// NewServer is kept for source compatibility with go-iecp5/cs104.
// Deprecated: use NewSlave.
func NewServer(h Handler) *Slave { return NewSlave(h) }

// NewServerSpecial is kept for source compatibility with go-iecp5/cs104.
// Deprecated: use NewSlaveSpecial.
func NewServerSpecial(h Handler, o *DialOption) SlaveSpecial { return NewSlaveSpecial(h, o) }
