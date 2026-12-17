package main

/*
#include <stdint.h>
#include <stdlib.h>

typedef struct {
	void* ptr;
	size_t len;
} cliproxy_buffer;

typedef int (*cliproxy_host_call_fn)(void*, const char*, const uint8_t*, size_t, cliproxy_buffer*);
typedef void (*cliproxy_host_free_fn)(void*, size_t);

typedef struct {
	uint32_t abi_version;
	void* host_ctx;
	cliproxy_host_call_fn call;
	cliproxy_host_free_fn free_buffer;
} cliproxy_host_api;

typedef int (*cliproxy_plugin_call_fn)(const char*, const uint8_t*, size_t, cliproxy_buffer*);
typedef void (*cliproxy_plugin_free_fn)(void*, size_t);
typedef void (*cliproxy_plugin_shutdown_fn)(void);

typedef struct {
	uint32_t abi_version;
	cliproxy_plugin_call_fn call;
	cliproxy_plugin_free_fn free_buffer;
	cliproxy_plugin_shutdown_fn shutdown;
} cliproxy_plugin_api;

extern int pluginCall(char*, uint8_t*, size_t, cliproxy_buffer*);
extern void pluginFree(void*, size_t);
extern void pluginShutdown(void);
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"unsafe"

	"github.com/davniy/cpa-chatgpt-upstream/internal/plugin"
)

var version = "0.2.3"

const abiVersion = 1

// dispatchPluginCall is a package-level seam used by tests to verify panic
// containment across the C ABI boundary.
var dispatchPluginCall = dispatch

func dispatch(method string, raw []byte) (any, error) {
	return plugin.Dispatch(version, method, raw)
}

type envelope struct {
	OK     bool           `json:"ok"`
	Result any            `json:"result,omitempty"`
	Error  *envelopeError `json:"error,omitempty"`
}

type envelopeError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeEnvelope(out *C.cliproxy_buffer, env envelope) C.int {
	payload, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		return 1
	}
	ptr := C.CBytes(payload)
	if ptr == nil {
		return 1
	}
	out.ptr = ptr
	out.len = C.size_t(len(payload))
	return 0
}

func writeErrorEnvelope(out *C.cliproxy_buffer, code, message string) {
	if out == nil {
		return
	}
	out.ptr = nil
	out.len = 0
	if writeEnvelope(out, envelope{OK: false, Error: &envelopeError{Code: code, Message: message}}) != 0 {
		out.ptr = nil
		out.len = 0
	}
}

func resetBuffer(out *C.cliproxy_buffer) {
	if out == nil {
		return
	}
	if out.ptr != nil {
		C.free(out.ptr)
	}
	out.ptr = nil
	out.len = 0
}

//export cliproxy_plugin_init
func cliproxy_plugin_init(host *C.cliproxy_host_api, p *C.cliproxy_plugin_api) (rc C.int) {
	defer func() {
		if recover() != nil {
			if p != nil {
				p.abi_version = 0
				p.call = nil
				p.free_buffer = nil
				p.shutdown = nil
			}
			rc = 1
		}
	}()
	if host == nil || host.abi_version != C.uint32_t(abiVersion) || p == nil {
		return 1
	}
	p.abi_version = C.uint32_t(abiVersion)
	p.call = C.cliproxy_plugin_call_fn(C.pluginCall)
	p.free_buffer = C.cliproxy_plugin_free_fn(C.pluginFree)
	p.shutdown = C.cliproxy_plugin_shutdown_fn(C.pluginShutdown)
	return 0
}

//export pluginCall
func pluginCall(method *C.char, data *C.uint8_t, n C.size_t, out *C.cliproxy_buffer) (rc C.int) {
	if out == nil {
		return 1
	}
	out.ptr = nil
	out.len = 0
	defer func() {
		if recovered := recover(); recovered != nil {
			resetBuffer(out)
			writeErrorEnvelope(out, "plugin_panic", fmt.Sprintf("plugin panic: %v", recovered))
			rc = 1
		}
	}()
	if method == nil || uint64(n) > 2147483647 || (data == nil && n != 0) {
		return 1
	}
	var raw []byte
	if n != 0 {
		raw = C.GoBytes(unsafe.Pointer(data), C.int(n))
	}
	result, err := dispatchPluginCall(C.GoString(method), raw)
	if err != nil {
		writeErrorEnvelope(out, "plugin_error", err.Error())
		return 1
	}
	if writeEnvelope(out, envelope{OK: true, Result: result}) != 0 {
		resetBuffer(out)
		return 1
	}
	return 0
}

//export pluginFree
func pluginFree(ptr unsafe.Pointer, _ C.size_t) {
	if ptr != nil {
		C.free(ptr)
	}
}

//export pluginShutdown
func pluginShutdown() {
	defer func() {
		_ = recover()
	}()
	_, _ = dispatchPluginCall("plugin.shutdown", nil)
}

func main() {}
