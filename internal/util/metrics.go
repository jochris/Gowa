package util

import (
	"fmt"
	"sync/atomic"
	"time"
)

var (
	metricCommands      atomic.Int64
	metricCommandErrors atomic.Int64
	metricCommandNanos  atomic.Int64
	metricConnects      atomic.Int64
	metricDisconnects   atomic.Int64
	metricPanics        atomic.Int64
)

func RecordCommand(duration time.Duration, err error) {
	metricCommands.Add(1)
	metricCommandNanos.Add(int64(duration))
	if err != nil {
		metricCommandErrors.Add(1)
	}
}

func RecordPanic()      { metricPanics.Add(1) }
func RecordConnect()    { metricConnects.Add(1) }
func RecordDisconnect() { metricDisconnects.Add(1) }

func MetricsReport() string {
	commands := metricCommands.Load()
	avg := time.Duration(0)
	if commands > 0 {
		avg = time.Duration(metricCommandNanos.Load() / commands)
	}
	return fmt.Sprintf(
		"- *Commands:* %d\n"+
			"- *Command Errors:* %d\n"+
			"- *Avg Command Latency:* %s\n"+
			"- *Connects:* %d\n"+
			"- *Disconnects:* %d\n"+
			"- *Panics Recovered:* %d",
		commands,
		metricCommandErrors.Load(),
		avg.Round(time.Millisecond),
		metricConnects.Load(),
		metricDisconnects.Load(),
		metricPanics.Load(),
	)
}
