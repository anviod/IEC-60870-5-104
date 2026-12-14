// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package master

import (
	"crypto/tls"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

// Option 客户端配置
type Option struct {
	config            protocol.Config
	params            asdu.Params
	server            *url.URL      // 连接的服务器端
	autoReconnect     bool          // 是否启动重连
	reconnectInterval time.Duration // 重连间隔时间
	TLSConfig         *tls.Config   // tls配置
	configErr         error         // SetConfig 校验失败时记录，Start 时显式回报
	paramsErr         error         // SetParams 校验失败时记录，Start 时显式回报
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
		nil,
		nil,
	}
}

// SetConfig applies cfg. An invalid config is NOT silently replaced by
// defaults: the config stays unchanged, the error is stored and returned by
// StartContext / Start (see ConfigError). Keep the fluent chaining API.
func (sf *Option) SetConfig(cfg protocol.Config) *Option {
	if err := cfg.Valid(); err != nil {
		sf.configErr = fmt.Errorf("master: invalid config: %w", err)
	} else {
		sf.config = cfg
		sf.configErr = nil
	}
	return sf
}

// ConfigError returns the error recorded by a failed SetConfig, if any.
func (sf *Option) ConfigError() error { return sf.configErr }

// SetParams applies p. An invalid params is NOT silently replaced by
// defaults: the params stay unchanged, the error is stored and returned by
// StartContext / Start (see ParamsError). Keep the fluent chaining API.
func (sf *Option) SetParams(p *asdu.Params) *Option {
	if err := p.Valid(); err != nil {
		sf.paramsErr = fmt.Errorf("master: invalid params: %w", err)
	} else {
		sf.params = *p
		sf.paramsErr = nil
	}
	return sf
}

// ParamsError returns the error recorded by a failed SetParams, if any.
func (sf *Option) ParamsError() error { return sf.paramsErr }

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
