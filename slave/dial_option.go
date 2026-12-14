// Copyright 2020 thinkgos (thinkgo@aliyun.com).  All rights reserved.
// Use of this source code is governed by a version 3 of the GNU General
// Public License, license that can be found in the LICENSE file.

package slave

import (
	"crypto/tls"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/anviod/IEC-60870-5-104/asdu"
	"github.com/anviod/IEC-60870-5-104/protocol"
)

// DialOption 从站主动连接模式（特殊从站）的配置
type DialOption struct {
	config            protocol.Config
	params            asdu.Params
	server            *url.URL      // 连接的服务器端
	autoReconnect     bool          // 是否启动重连
	reconnectInterval time.Duration // 重连间隔时间
	TLSConfig         *tls.Config   // tls配置
	configErr         error         // SetConfig 校验失败时记录，Start 时显式回报
	paramsErr         error         // SetParams 校验失败时记录，Start 时显式回报
}

// NewDialOption with default config and default asdu.ParamsWide params
func NewDialOption() *DialOption {
	return &DialOption{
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
// SlaveSpecial.Start (see ConfigError). Keep the fluent chaining API.
func (sf *DialOption) SetConfig(cfg protocol.Config) *DialOption {
	if err := cfg.Valid(); err != nil {
		sf.configErr = fmt.Errorf("slave special: invalid config: %w", err)
	} else {
		sf.config = cfg
		sf.configErr = nil
	}
	return sf
}

// ConfigError returns the error recorded by a failed SetConfig, if any.
func (sf *DialOption) ConfigError() error { return sf.configErr }

// SetParams applies p. An invalid params is NOT silently replaced by
// defaults: the params stay unchanged, the error is stored and returned by
// SlaveSpecial.Start (see ParamsError). Keep the fluent chaining API.
func (sf *DialOption) SetParams(p *asdu.Params) *DialOption {
	if err := p.Valid(); err != nil {
		sf.paramsErr = fmt.Errorf("slave special: invalid params: %w", err)
	} else {
		sf.params = *p
		sf.paramsErr = nil
	}
	return sf
}

// ParamsError returns the error recorded by a failed SetParams, if any.
func (sf *DialOption) ParamsError() error { return sf.paramsErr }

// SetReconnectInterval set tcp  reconnect the host interval when connect failed after try
func (sf *DialOption) SetReconnectInterval(t time.Duration) *DialOption {
	if t > 0 {
		sf.reconnectInterval = t
	}
	return sf
}

// SetAutoReconnect enable auto reconnect
func (sf *DialOption) SetAutoReconnect(b bool) *DialOption {
	sf.autoReconnect = b
	return sf
}

// SetTLSConfig set tls config
func (sf *DialOption) SetTLSConfig(t *tls.Config) *DialOption {
	sf.TLSConfig = t
	return sf
}

// AddRemoteServer adds a broker URI to the list of brokers to be used.
// The format should be scheme://host:port
// Default values for hostname is "127.0.0.1", for schema is "tcp://".
// An example broker URI would look like: tcp://foobar.com:1204
func (sf *DialOption) AddRemoteServer(server string) error {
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
