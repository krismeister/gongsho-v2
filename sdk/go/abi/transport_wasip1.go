//go:build wasip1

package abi

import (
	"context"
	"encoding/json"
	"runtime"
	"unsafe"
)

//go:wasmimport platform_v1 call
func hostCall(reqPtr uint32, reqLen uint32) uint32

//go:wasmimport platform_v1 response_len
func hostResponseLen(handle uint32) uint32

//go:wasmimport platform_v1 response_read
func hostResponseRead(handle uint32, dstPtr uint32, dstCap uint32) uint32

//go:wasmimport platform_v1 response_drop
func hostResponseDrop(handle uint32)

type wasmTransport struct{}

func init() { Default = wasmTransport{} }

func (wasmTransport) Call(ctx context.Context, op string, args any) (json.RawMessage, error) {
	argBytes, err := json.Marshal(args)
	if err != nil {
		return nil, &Error{Code: CodeInvalidArgument, Message: "args marshal: " + err.Error()}
	}
	reqBytes, err := json.Marshal(Request{Op: op, Args: argBytes})
	if err != nil {
		return nil, &Error{Code: CodeInternal, Message: err.Error()}
	}
	if len(reqBytes) > MaxRPCBytes {
		return nil, &Error{Code: CodeLimitExceeded, Message: "request exceeds 1 MiB cap"}
	}
	var handle uint32
	if len(reqBytes) == 0 {
		handle = hostCall(0, 0)
	} else {
		ptr := uint32(uintptr(unsafe.Pointer(&reqBytes[0])))
		handle = hostCall(ptr, uint32(len(reqBytes)))
	}
	runtime.KeepAlive(reqBytes)
	if handle == 0 {
		return nil, &Error{Code: CodeInternal, Message: "transport failure (zero handle)"}
	}
	defer hostResponseDrop(handle)

	n := hostResponseLen(handle)
	if n == 0 || n > MaxRPCBytes {
		return nil, &Error{Code: CodeLimitExceeded, Message: "bad response length"}
	}
	out := make([]byte, n)
	got := hostResponseRead(handle, uint32(uintptr(unsafe.Pointer(&out[0]))), n)
	runtime.KeepAlive(out)
	if got != n {
		return nil, &Error{Code: CodeInternal, Message: "short response read"}
	}
	var resp Response
	if err := json.Unmarshal(out, &resp); err != nil {
		return nil, &Error{Code: CodeInternal, Message: "response unmarshal: " + err.Error()}
	}
	if !resp.OK {
		if resp.Error == nil {
			return nil, &Error{Code: CodeInternal, Message: "host error without body"}
		}
		return nil, resp.Error
	}
	return resp.Result, nil
}
