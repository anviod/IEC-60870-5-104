// Command slave-special demonstrates the dial-out slave mode: the controlled
// station initiates the TCP connection to a known master address.
package main

import (
	"log"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/slave"
)

type handler struct{ slave.NoopHandler }

func main() {
	opt := slave.NewDialOption()
	if err := opt.AddRemoteServer("tcp://127.0.0.1:2404"); err != nil {
		log.Fatal(err)
	}

	srv := slave.NewSlaveSpecial(handler{}, opt)
	srv.LogMode(true)
	if err := srv.Start(); err != nil {
		log.Fatal(err)
	}
	defer srv.Close()

	select {}
}
