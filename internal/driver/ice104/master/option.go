// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package master

import (
	"crypto/tls"
	"net/url"
	"strings"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/protocol"
)

// Option 客户端配置
type Option struct {
	config            protocol.Config
	params            asdu.Params
	server            *url.URL      // 连接的服务器端
	autoReconnect     bool          // 是否启动重连
	reconnectInterval time.Duration // 重连间隔时间
	TLSConfig         *tls.Config   // tls配置
}

// NewOption with default config and default asdu.ParamsWide params
func NewOption() *Option {
	return &Option{
		protocol.DefaultConfig(),
		*asdu.ParamsWide,
		nil,
		true,
		protocol.DefaultReconnectInterval,
		nil,
	}
}

// SetConfig set config if config is valid it will use protocol.DefaultConfig()
func (sf *Option) SetConfig(cfg protocol.Config) *Option {
	if err := cfg.Valid(); err != nil {
		sf.config = protocol.DefaultConfig()
	} else {
		sf.config = cfg
	}
	return sf
}

// SetParams set asdu params if params is valid it will use asdu.ParamsWide
func (sf *Option) SetParams(p *asdu.Params) *Option {
	if err := p.Valid(); err != nil {
		sf.params = *asdu.ParamsWide
	} else {
		sf.params = *p
	}
	return sf
}

// SetReconnectInterval set tcp  reconnect the host interval when connect failed after try
func (sf *Option) SetReconnectInterval(t time.Duration) *Option {
	if t > 0 {
		sf.reconnectInterval = t
	}
	return sf
}

// SetAutoReconnect enable auto reconnect
func (sf *Option) SetAutoReconnect(b bool) *Option {
	sf.autoReconnect = b
	return sf
}

// SetTLSConfig set tls config
func (sf *Option) SetTLSConfig(t *tls.Config) *Option {
	sf.TLSConfig = t
	return sf
}

// AddRemoteServer adds a broker URI to the list of brokers to be used.
// The format should be scheme://host:port
// Default values for hostname is "127.0.0.1", for schema is "tcp://".
// An example broker URI would look like: tcp://foobar.com:1204
func (sf *Option) AddRemoteServer(server string) error {
	if len(server) > 0 && server[0] == ':' {
		server = "127.0.0.1" + server
	}
	if !strings.Contains(server, "://") {
		server = "tcp://" + server
	}
	remoteURL, err := url.Parse(server)
	if err != nil {
		return err
	}
	sf.server = remoteURL
	return nil
}
