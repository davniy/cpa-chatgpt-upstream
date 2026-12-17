//go:build !production

package main

/*
#include <stdint.h>
#include <stdlib.h>

typedef struct {
	void* ptr;
	size_t len;
} cliproxy_buffer;
*/
import "C"

import "unsafe"

// invokePluginCall calls the exported ABI entry point with Go values and
// releases the returned buffer through pluginFree. Go test files cannot import
// C, so tests use this helper under the default build; the shipped artifact is
// built with the production tag and omits it.
func invokePluginCall(method string, payload []byte) (int, []byte) {
	cMethod := C.CString(method)
	defer C.free(unsafe.Pointer(cMethod))
	var cData *C.uint8_t
	if len(payload) > 0 {
		ptr := C.CBytes(payload)
		defer C.free(ptr)
		cData = (*C.uint8_t)(ptr)
	}
	var out C.cliproxy_buffer
	rc := int(pluginCall(cMethod, cData, C.size_t(len(payload)), &out))
	var raw []byte
	if out.ptr != nil && out.len > 0 {
		raw = C.GoBytes(out.ptr, C.int(out.len))
	}
	pluginFree(out.ptr, out.len)
	return rc, raw
}
