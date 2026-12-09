package speech

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var loadAVSpeech = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/AVFoundation.framework/AVFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	return err
})

func SystemVoice(ctx context.Context, text string, controls func() Controls) error {
	if err := loadAVSpeech(); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sel := objc.RegisterName
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	voice := objc.ID(objc.GetClass("AVSpeechSynthesizer")).Send(sel("new"))
	if voice == 0 {
		return ErrUnavailable
	}
	defer voice.Send(sel("release"))
	text = strings.ReplaceAll(text, "\x00", "")
	str := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), text)
	utterance := objc.ID(objc.GetClass("AVSpeechUtterance")).Send(sel("speechUtteranceWithString:"), str)
	if utterance == 0 {
		return ErrUnavailable
	}
	utterance.Send(sel("setRate:"), float32(min(.95, max(.15, controls().Rate*.5))))
	voice.Send(sel("speakUtterance:"), utterance)
	defer voice.Send(sel("stopSpeakingAtBoundary:"), uintptr(0))
	return monitor(ctx, controls, func() (bool, error) {
		return !objc.Send[bool](voice, sel("isSpeaking")), nil
	}, func(paused bool) error {
		if paused {
			voice.Send(sel("pauseSpeakingAtBoundary:"), uintptr(0))
		} else {
			voice.Send(sel("continueSpeaking"))
		}
		return nil
	})
}
