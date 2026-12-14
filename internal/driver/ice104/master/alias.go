package master

// Client is the historical name of Master.
// Deprecated: use Master.
type Client = Master

// ClientOption is the historical name of Option.
// Deprecated: use Option.
type ClientOption = Option

// ClientHandlerInterface is the historical name of Handler.
// Deprecated: use Handler.
type ClientHandlerInterface = Handler

// NewClient is kept for source compatibility with go-iecp5/cs104.
// Deprecated: use NewMaster.
func NewClient(h Handler, o *Option) *Master { return NewMaster(h, o) }
