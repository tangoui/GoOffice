package speech

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32           = windows.NewLazySystemDLL("ole32.dll")
	initializeCOM   = ole32.NewProc("CoInitializeEx")
	uninitializeCOM = ole32.NewProc("CoUninitialize")
	createCOM       = ole32.NewProc("CoCreateInstance")
	voiceCLSID      = windows.GUID{Data1: 0x96749377, Data2: 0x3391, Data3: 0x11D2, Data4: [8]byte{0x9E, 0xE3, 0, 0xC0, 0x4F, 0x79, 0x73, 0x96}}
	voiceIID        = windows.GUID{Data1: 0x6C44DF74, Data2: 0x72B9, Data3: 0x4992, Data4: [8]byte{0xA1, 0xEC, 0xEF, 0x99, 0x6E, 0x04, 0x22, 0xD4}}
)

const (
	sapiRelease          = 2
	sapiPause            = 16
	sapiResume           = 17
	sapiSpeak            = 20
	sapiSetRate          = 28
	sapiWaitUntilDone    = 32
	sapiAsync            = 1
	sapiPurgeBeforeSpeak = 2
	sapiPlainText        = 16
)

type sapiVoice struct{ vtable *[33]uintptr }

func SystemVoice(ctx context.Context, text string, controls func() Controls) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	status, _, _ := initializeCOM.Call(0, 2) // COINIT_APARTMENTTHREADED
	if err := sapiError(status); err != nil {
		return err
	}
	defer uninitializeCOM.Call()
	var voice *sapiVoice
	status, _, _ = createCOM.Call(uintptr(unsafe.Pointer(&voiceCLSID)), 0, 23,
		uintptr(unsafe.Pointer(&voiceIID)), uintptr(unsafe.Pointer(&voice)))
	if err := sapiError(status); err != nil || voice == nil {
		return ErrUnavailable
	}
	defer voice.call(sapiRelease)
	phrase, err := windows.UTF16PtrFromString(strings.ReplaceAll(text, "\x00", ""))
	if err != nil {
		return err
	}
	rate := int32(math.Round(10 * math.Log2(controls().Rate)))
	if err := sapiError(voice.call(sapiSetRate, uintptr(rate))); err != nil {
		return err
	}
	if err := sapiError(voice.call(sapiSpeak, uintptr(unsafe.Pointer(phrase)), sapiAsync|sapiPlainText, 0)); err != nil {
		return err
	}
	runtime.KeepAlive(phrase)
	defer voice.call(sapiSpeak, 0, sapiAsync|sapiPurgeBeforeSpeak, 0)
	return monitor(ctx, controls, func() (bool, error) {
		status := voice.call(sapiWaitUntilDone, 0)
		return status == 0, sapiError(status)
	}, func(paused bool) error {
		if paused {
			return sapiError(voice.call(sapiPause))
		}
		return sapiError(voice.call(sapiResume))
	})
}

func (v *sapiVoice) call(index int, args ...uintptr) uintptr {
	result, _, _ := syscall.SyscallN(v.vtable[index], append([]uintptr{uintptr(unsafe.Pointer(v))}, args...)...)
	runtime.KeepAlive(v)
	return result
}

func sapiError(status uintptr) error {
	if int32(status) < 0 {
		return fmt.Errorf("SAPI returned HRESULT 0x%08x", uint32(status))
	}
	return nil
}
