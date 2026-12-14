// Command slave-simulator is a minimal IEC104 controlled station.
package main

import (
	"log"

	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/asdu"
	"github.com/anviod/IEC-60870-5-104/internal/driver/ice104/slave"
)

type handler struct{ slave.NoopHandler }

func (handler) InterrogationHandler(c asdu.Connect, a *asdu.ASDU, qoi asdu.QualifierOfInterrogation) error {
	log.Printf("interrogation qoi=%d", qoi)
	_ = a.SendReplyMirror(c, asdu.ActivationCon)
	err := asdu.MeasuredValueNormal(c, false,
		asdu.CauseOfTransmission{Cause: asdu.InterrogatedByStation}, asdu.CommonAddr(1),
		asdu.MeasuredValueNormalInfo{
			Ioa:   1,
			Value: asdu.Normalize(16384),
			Qds:   asdu.QDSGood,
		})
	if err != nil {
		log.Printf("send measured value failed: %v", err)
	}
	return a.SendReplyMirror(c, asdu.ActivationTerm)
}

func main() {
	srv := slave.NewSlave(handler{})
	srv.SetOnConnectionHandler(func(asdu.Connect) { log.Println("master connected") })
	srv.SetConnectionLostHandler(func(asdu.Connect) { log.Println("master disconnected") })
	srv.LogMode(true)
	if err := srv.Start(":2404"); err != nil {
		log.Fatal(err)
	}
	defer srv.Close()

	select {}
}
