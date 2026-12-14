// Command master-simulator is a minimal IEC104 master (control centre).
package main

import (
	"log"
	"time"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/master"
)

type handler struct{ master.NoopHandler }

func main() {
	opt := master.NewOption()
	if err := opt.AddRemoteServer("tcp://127.0.0.1:2404"); err != nil {
		log.Fatal(err)
	}

	m := master.NewMaster(handler{}, opt)
	m.LogMode(true)
	m.SetOnConnectHandler(func(c *master.Master) {
		c.SendStartDt()
		// GI must wait for STARTDT confirmation (COT::ACT CON).
		go func() {
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				if c.IsActive() {
					_ = c.InterrogationCmd(
						asdu.CauseOfTransmission{Cause: asdu.Activation},
						asdu.CommonAddr(1), asdu.QOIStation)
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
		}()
	})
	if err := m.Start(); err != nil {
		log.Fatal(err)
	}
	defer m.Close()

	select {}
}
