package main

import (
	"fmt"
	"math/rand/v2"
	"time"
)

const timestampLayout = "2006-01-02T15:04:05.000Z"

type scenario struct {
	server string
}

var scenarios = []scenario{
	{server: "ABC"},
	{server: "Payment"},
	{server: "Email"},
}

type workflow struct {
	queue        string
	workflowType string
	cause        string
}

// Fake workflow values for the POC. Do not use real queue names, hosts, or IDs.
var workflows = []workflow{
	{
		queue:        "demo-schedule-queue-staging",
		workflowType: "demoJobExecWorkflow",
		cause:        "getaddrinfo ENOTFOUND service.example.internal",
	},
	{
		queue:        "demo-payment-queue",
		workflowType: "demoPaymentWorkflow",
		cause:        "connect ECONNREFUSED 127.0.0.1:5432",
	},
	{
		queue:        "demo-email-queue",
		workflowType: "demoEmailWorkflow",
		cause:        "ETIMEDOUT",
	},
}

type generator struct {
	rnd         *rand.Rand
	workflowIdx int
}

func newGenerator() *generator {
	seed := uint64(time.Now().UnixNano())
	return &generator{
		rnd: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)),
	}
}

func (g *generator) info(now time.Time) string {
	if g.rnd.Float64() < 0.8 {
		return g.infoOneLine(now)
	}
	return g.infoMultiLine(now)
}

func (g *generator) warning(now time.Time) string {
	return g.failure(now, "WARN")
}

func (g *generator) error(now time.Time) string {
	return g.failure(now, "ERROR")
}

func (g *generator) infoOneLine(now time.Time) string {
	return fmt.Sprintf("%s [INFO] Server %s is running normally\n",
		timestamp(now), g.randomScenario().server)
}

func (g *generator) infoMultiLine(now time.Time) string {
	s := g.randomScenario()

	return fmt.Sprintf("%s [INFO] Server %s handled a request\n  run-id: %s\n  duration: %dms\n",
		timestamp(now), s.server, g.uuid(), g.rnd.IntN(200)+5)
}

// failure emits the real POC log shape: a JS util.inspect-style object, not
// JSON. Fluent Bit's multiline parser groups the block; extract.lua pulls the
// workflow fields and the first [cause] line.
func (g *generator) failure(now time.Time, level string) string {
	wf := g.nextWorkflow()

	return fmt.Sprintf(`%s [%s] Workflow failed {
  sdkComponent: 'worker',
  taskQueue: '%s',
  namespace: 'default',
  workflowId: 'demo-jobexec-%d-%s',
  runId: '%s',
  workflowType: '%s',
  error: [Error: Activity task failed] {
    [cause]: Error: %s
        at GetAddrInfoReqWrap.onlookupall [as oncomplete] (node:dns:122:26)
        at GetAddrInfoReqWrap.callbackTrampoline (node:internal/async_hooks:130:17) {
      [cause]: undefined
    }
  }
}
`, timestamp(now), level, wf.queue, g.rnd.IntN(1_000_000_000), g.uuid(),
		g.uuid(), wf.workflowType, wf.cause)
}

func (g *generator) nextWorkflow() workflow {
	wf := workflows[g.workflowIdx%len(workflows)]
	g.workflowIdx++
	return wf
}

func (g *generator) randomScenario() scenario {
	return scenarios[g.rnd.IntN(len(scenarios))]
}

func (g *generator) uuid() string {
	return g.hex(8) + "-" + g.hex(4) + "-" + g.hex(4) + "-" + g.hex(4) + "-" + g.hex(12)
}

func (g *generator) hex(n int) string {
	const digits = "0123456789abcdef"

	b := make([]byte, n)
	for i := range b {
		b[i] = digits[g.rnd.IntN(len(digits))]
	}
	return string(b)
}

func timestamp(t time.Time) string {
	return t.UTC().Format(timestampLayout)
}
