//go:build js && wasm

// Command testscript-wasm is the WebAssembly core of testscript.
//
// It exposes globalThis.__testscript with two functions, each taking and
// returning JSON strings:
//
//	plan(inputsJSON)                      -> planJSON
//	render(planJSON, resultsJSON, metaJSON, optionsJSON) -> outputJSON
//
// The host (Deno or Node.js) does all I/O: it reads the files, runs the
// jobs of the plan and writes the report.
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"

	"github.com/a-skua/testscript/internal/plan"
	"github.com/a-skua/testscript/internal/report"
)

func main() {
	api := js.Global().Get("Object").New()
	api.Set("plan", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return call(func() (any, error) {
			var inputs []plan.Input
			if err := json.Unmarshal([]byte(args[0].String()), &inputs); err != nil {
				return nil, fmt.Errorf("plan: %w", err)
			}
			return plan.Build(inputs), nil
		})
	}))
	api.Set("render", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return call(func() (any, error) {
			var p plan.Plan
			var results []report.Result
			var meta report.Meta
			var opts report.Options
			if err := json.Unmarshal([]byte(args[0].String()), &p); err != nil {
				return nil, fmt.Errorf("render: plan: %w", err)
			}
			if err := json.Unmarshal([]byte(args[1].String()), &results); err != nil {
				return nil, fmt.Errorf("render: results: %w", err)
			}
			if err := json.Unmarshal([]byte(args[2].String()), &meta); err != nil {
				return nil, fmt.Errorf("render: meta: %w", err)
			}
			if len(args) > 3 {
				if err := json.Unmarshal([]byte(args[3].String()), &opts); err != nil {
					return nil, fmt.Errorf("render: options: %w", err)
				}
			}
			return report.Render(&p, results, meta, opts)
		})
	}))
	js.Global().Set("__testscript", api)
	select {}
}

// call runs f and returns {"ok": value} or {"error": message} as JSON, so
// that a Go panic never takes the host down.
func call(f func() (any, error)) (out string) {
	defer func() {
		if r := recover(); r != nil {
			b, _ := json.Marshal(map[string]string{"error": fmt.Sprint(r)})
			out = string(b)
		}
	}()
	v, err := f()
	if err != nil {
		b, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(b)
	}
	b, err := json.Marshal(map[string]any{"ok": v})
	if err != nil {
		b, _ = json.Marshal(map[string]string{"error": err.Error()})
	}
	return string(b)
}
