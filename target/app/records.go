package main

import (
	"fmt"
	"math/rand/v2"
	"time"
)

const timestampLayout = "2006-01-02T15:04:05.000Z"

type scenario struct {
	server string
	envVar string
}

var scenarios = []scenario{
	{server: "ABC", envVar: "DATABASE_URL"},
	{server: "Payment", envVar: "STRIPE_API_KEY"},
	{server: "Email", envVar: "SMTP_HOST"},
}

type generator struct {
	rnd         *rand.Rand
	scenarioIdx int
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

func (g *generator) failure(now time.Time, level string) string {
	s := g.nextScenario()

	verb := "warning"
	if level == "ERROR" {
		verb = "failed"
	}

	return fmt.Sprintf("%s [%s] Server %s %s: missing environment variable %s\n  run-id: %s\n  raw error: Error: %s is not set\n",
		timestamp(now), level, s.server, verb, s.envVar, g.uuid(), s.envVar)
}

func (g *generator) nextScenario() scenario {
	s := scenarios[g.scenarioIdx%len(scenarios)]
	g.scenarioIdx++
	return s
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
