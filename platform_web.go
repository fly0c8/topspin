//go:build js

package main

import "syscall/js"

const (
	onWeb         = true
	fineByDefault = false
)

const settingsKey = "topspin-options"

// storage runs f with the browser's local storage, which may be blocked and then throws.
func storage(f func(js.Value)) {
	defer func() { _ = recover() }()
	if s := js.Global().Get("localStorage"); s.Truthy() {
		f(s)
	}
}

func loadSettings() (b []byte) {
	storage(func(s js.Value) {
		if v := s.Call("getItem", settingsKey); v.Type() == js.TypeString {
			b = []byte(v.String())
		}
	})
	return
}

func saveSettings(b []byte) {
	storage(func(s js.Value) { s.Call("setItem", settingsKey, string(b)) })
}
